package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const pluginProtocol = "mute-sync.alpha1"

func (a *app) pluginCode(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	code := randomToken()
	_, err = a.db.ExecContext(r.Context(), `INSERT OR REPLACE INTO plugin_codes(group_id,device_id,hash,expires) VALUES (?,?,?,?)`,
		r.PathValue("group"), id.device, hash(code), time.Now().Add(8*time.Hour).Unix())
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	a.notify(r.PathValue("group"))
	respond(w, map[string]string{"code": code})
}

func (a *app) pluginIdentity(ctx context.Context, group, code string) (identity, error) {
	var id identity
	if len(code) != 64 {
		return id, noAccess
	}
	err := a.db.QueryRowContext(ctx, `SELECT d.user_id,d.id FROM plugin_codes p
		JOIN devices d ON d.id=p.device_id
		JOIN group_members m ON m.group_id=p.group_id AND m.user_id=d.user_id
		WHERE p.group_id=? AND p.hash=? AND p.expires>? AND d.revoked=0
		AND EXISTS(SELECT 1 FROM sessions s WHERE s.device_id=d.id AND s.expires>?)
		AND NOT EXISTS(SELECT 1 FROM group_device_denials x WHERE x.group_id=p.group_id AND x.device_id=d.id)`,
		group, hash(code), time.Now().Unix(), time.Now().Unix()).Scan(&id.user, &id.device)
	return id, err
}

type pluginMessage struct {
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	Account string `json:"account,omitempty"`
	After   int64  `json:"after,omitempty"`
	Target  string `json:"target,omitempty"`
	Active  *bool  `json:"active,omitempty"`
}

func websocketProtocols(r *http.Request) []string {
	var enabled []string
	for _, header := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, token := range strings.Split(header, ",") {
			enabled = append(enabled, strings.TrimSpace(token))
		}
	}
	return enabled
}

func (a *app) pluginStream(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "https://discord.com" && origin != "https://ptb.discord.com" && origin != "https://canary.discord.com" {
		http.Error(w, "forbidden", 403)
		return
	}
	if !groupPattern.MatchString(r.PathValue("group")) || !slices.Contains(websocketProtocols(r), pluginProtocol) {
		http.Error(w, "invalid plugin request", 400)
		return
	}
	if a.pluginHandshakes.Add(1) > 32 {
		a.pluginHandshakes.Add(-1)
		http.Error(w, "too many pending plugin connections", 429)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{origin}, Subprotocols: []string{pluginProtocol}})
	if err != nil {
		a.pluginHandshakes.Add(-1)
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(2048)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	var hello pluginMessage
	login, endLogin := context.WithTimeout(ctx, 5*time.Second)
	err = wsjson.Read(login, c, &hello)
	endLogin()
	a.pluginHandshakes.Add(-1)
	if err != nil {
		return
	}
	group := r.PathValue("group")
	id, err := a.pluginIdentity(ctx, group, hello.Code)
	if err != nil || hello.Type != "hello" || id.user != hello.Account || hello.After < 0 {
		c.Close(websocket.StatusPolicyViolation, "invalid or expired pairing")
		return
	}
	write := func(value any) error {
		deadline, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		return wsjson.Write(deadline, c, value)
	}
	wakeup, unsubscribe := a.subscribe(group)
	defer unsubscribe()

	go func() {
		defer cancel()
		for {
			var request pluginMessage
			if err := wsjson.Read(ctx, c, &request); err != nil {
				return
			}
			if request.Type != "mute" || !snowflake.MatchString(request.Target) || request.Target == id.user || request.Active == nil {
				c.Close(websocket.StatusPolicyViolation, "invalid mutation")
				return
			}
			current, err := a.pluginIdentity(ctx, group, hello.Code)
			if err != nil || current != id {
				c.Close(websocket.StatusPolicyViolation, "access revoked")
				return
			}
			changed, err := change(ctx, a.db, group, id, request.Target, *request.Active)
			if errors.Is(err, noAccess) || errors.Is(err, sql.ErrNoRows) {
				c.Close(websocket.StatusPolicyViolation, "access revoked")
				return
			}
			if err != nil {
				if write(map[string]string{"type": "error", "message": "Storage unavailable"}) != nil {
					return
				}
				continue
			}
			if changed {
				a.notify(group)
			}
			if write(map[string]any{"type": "saved", "changed": changed, "target": request.Target, "active": *request.Active}) != nil {
				return
			}
		}
	}()

	after := hello.After
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	ready := false
	for {
		if current, err := a.pluginIdentity(ctx, group, hello.Code); err != nil || current != id {
			c.Close(websocket.StatusPolicyViolation, "access revoked")
			return
		}
		batch, err := events(ctx, a.db, group, after)
		if err != nil {
			return
		}
		if len(batch) > 0 {
			if write(map[string]any{"type": "events", "events": batch}) != nil {
				return
			}
			after = batch[len(batch)-1].Revision
			continue
		}
		if !ready {
			if write(map[string]string{"type": "ready"}) != nil {
				return
			}
			ready = true
		}
		select {
		case <-ctx.Done():
			return
		case <-wakeup:
		case <-ticker.C:
			deadline, stop := context.WithTimeout(ctx, 5*time.Second)
			err := c.Ping(deadline)
			stop()
			if err != nil {
				return
			}
		}
	}
}
