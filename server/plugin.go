package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const pluginProtocol = "mute-sync.alpha2"
const legacyPluginProtocol = "mute-sync.alpha1"

var operationID = regexp.MustCompile(`^[a-f0-9-]{36}$`)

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
	Type      string `json:"type"`
	Operation string `json:"operation,omitempty"`
	Revision  int64  `json:"revision,omitempty"`
	Code      string `json:"code,omitempty"`
	Account   string `json:"account,omitempty"`
	After     int64  `json:"after,omitempty"`
	Target    string `json:"target,omitempty"`
	Active    *bool  `json:"active,omitempty"`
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
	if !groupPattern.MatchString(r.PathValue("group")) || !(slices.Contains(websocketProtocols(r), pluginProtocol) || slices.Contains(websocketProtocols(r), legacyPluginProtocol)) {
		http.Error(w, "invalid plugin request", 400)
		return
	}
	if a.pluginHandshakes.Add(1) > 32 {
		a.pluginHandshakes.Add(-1)
		http.Error(w, "too many pending plugin connections", 429)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{origin}, Subprotocols: []string{pluginProtocol, legacyPluginProtocol}})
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
	modern := c.Subprotocol() == pluginProtocol
	var delivered atomic.Int64
	wakeup, unsubscribe := a.subscribe(group)
	defer unsubscribe()

	go func() {
		defer cancel()
		for {
			var request pluginMessage
			if err := wsjson.Read(ctx, c, &request); err != nil {
				return
			}
			current, err := a.pluginIdentity(ctx, group, hello.Code)
			if err != nil || current != id {
				c.Close(websocket.StatusPolicyViolation, "access revoked")
				return
			}
			if modern && request.Type == "delivery" && request.Revision > 0 && request.Revision <= delivered.Load() {
				_, err = a.db.ExecContext(ctx, "INSERT INTO device_sync_states VALUES (?,?,?) ON CONFLICT(group_id,device_id) DO UPDATE SET revision=max(revision,excluded.revision)", group, id.device, request.Revision)
				if err != nil {
					return
				}
				continue
			}
			if request.Type != "mute" || !snowflake.MatchString(request.Target) || request.Target == id.user || request.Active == nil ||
				(modern && !operationID.MatchString(request.Operation)) {
				c.Close(websocket.StatusPolicyViolation, "invalid mutation")
				return
			}
			changed, err := changeWithOperation(ctx, a.db, group, id, request.Target, *request.Active, request.Operation)
			if errors.Is(err, conflictingOperation) {
				c.Close(websocket.StatusPolicyViolation, "operation conflict")
				return
			}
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
			var through int64
			if modern && changed {
				if err := a.db.QueryRowContext(ctx, "SELECT COALESCE(max(revision),0) FROM mute_events WHERE group_id=? AND target=? AND actor=?", group, request.Target, id.user).Scan(&through); err != nil {
					return
				}
			}
			if write(map[string]any{"type": "saved", "changed": changed, "target": request.Target, "active": *request.Active, "operation": request.Operation, "through": through}) != nil {
				return
			}
		}
	}()

	after := hello.After
	if modern && after > 0 {
		var exists bool
		if err := a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM mute_events WHERE group_id=? AND revision=?)", group, after).Scan(&exists); err != nil {
			return
		}
		if !exists {
			if write(map[string]string{"type": "reset"}) != nil {
				return
			}
			after = 0
		}
	}
	delivered.Store(after)
	lastExceptions := ""
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	ready := false
	for {
		if current, err := a.pluginIdentity(ctx, group, hello.Code); err != nil || current != id {
			c.Close(websocket.StatusPolicyViolation, "access revoked")
			return
		}
		if modern {
			excluded, err := a.pluginExceptions(ctx, group, id.user)
			if err != nil {
				return
			}
			encoded, _ := json.Marshal(excluded)
			if string(encoded) != lastExceptions {
				if write(map[string]any{"type": "exceptions", "targets": excluded}) != nil {
					return
				}
				lastExceptions = string(encoded)
			}
		}
		batch, err := events(ctx, a.db, group, after)
		if err != nil {
			return
		}
		if len(batch) > 0 {
			delivered.Store(batch[len(batch)-1].Revision)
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
			if modern && write(map[string]string{"type": "heartbeat"}) != nil {
				return
			}
			deadline, stop := context.WithTimeout(ctx, 5*time.Second)
			err := c.Ping(deadline)
			stop()
			if err != nil {
				return
			}
		}
	}
}

func (a *app) pluginExceptions(ctx context.Context, group, user string) ([]string, error) {
	rows, err := a.db.QueryContext(ctx, "SELECT target FROM personal_exceptions WHERE group_id=? AND user_id=? ORDER BY target", group, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []string{}
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}
