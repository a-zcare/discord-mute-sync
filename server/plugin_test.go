package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestPluginWebSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alpha.sqlite")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise upgrades from the preceding schema with existing data.
	if _, err = db.Exec("DROP TABLE plugin_codes; PRAGMA user_version=1; INSERT INTO groups VALUES ('alpha','fixture'),('other','fixture')"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const actor = "10000000000000001"
	const peer = "10000000000000002"
	const target = "10000000000000004"
	for _, user := range []string{actor, peer} {
		for _, item := range []struct {
			query string
			args  []any
		}{
			{"INSERT INTO users VALUES (?, 'fixture')", []any{user}},
			{"INSERT INTO devices(id,user_id,seen) VALUES (?,?,0)", []any{user, user}},
			{"INSERT INTO sessions VALUES (?,?,?)", []any{hash(user), user, time.Now().Add(time.Hour).Unix()}},
			{"INSERT INTO group_members VALUES ('alpha',?,'member')", []any{user}},
		} {
			if _, err := db.Exec(item.query, item.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	a := &app{db: db, streams: make(map[string]map[chan struct{}]struct{})}
	srv := httptest.NewTLSServer(a.routes())
	defer srv.Close()
	a.origin = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	code := func(user string) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/group/alpha/plugin-code", bytes.NewBufferString("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(&http.Cookie{Name: "__Host-mute_session", Value: user})
		response, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var value struct{ Code string }
		if response.StatusCode != 200 || json.NewDecoder(response.Body).Decode(&value) != nil || len(value.Code) != 64 {
			t.Fatalf("pairing response %d", response.StatusCode)
		}
		return value.Code
	}
	dial := func(group, origin string, expected int) *websocket.Conn {
		t.Helper()
		conn, res, err := websocket.Dial(ctx, "wss:"+strings.TrimPrefix(srv.URL, "https:")+"/api/group/"+group+"/plugin-stream",
			&websocket.DialOptions{HTTPClient: srv.Client(), Subprotocols: []string{pluginProtocol}, HTTPHeader: http.Header{"Origin": {origin}}})
		if res == nil || res.StatusCode != expected {
			t.Fatalf("dial response %v: %v", res, err)
		}
		if conn != nil {
			t.Cleanup(func() { conn.CloseNow() })
		}
		return conn
	}
	write := func(conn *websocket.Conn, value any) {
		t.Helper()
		if err := wsjson.Write(ctx, conn, value); err != nil {
			t.Fatal(err)
		}
	}
	type frame struct {
		Type   string
		Events []event
		Target string
		Active bool
	}
	read := func(conn *websocket.Conn) frame {
		t.Helper()
		var message frame
		if err := wsjson.Read(ctx, conn, &message); err != nil {
			t.Fatal(err)
		}
		return message
	}
	const origin = "https://discord.com"
	dial("alpha", "https://other.example", 403)
	firstCode, peerCode := code(actor), code(peer)
	for _, attempt := range []struct{ group, account string }{{"alpha", peer}, {"other", actor}} {
		rejected := dial(attempt.group, origin, 101)
		write(rejected, pluginMessage{Type: "hello", Code: firstCode, Account: attempt.account})
		_, _, err := rejected.Read(ctx)
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("wrong group or account accepted: %v", err)
		}
	}
	first, second := dial("alpha", origin, 101), dial("alpha", origin, 101)
	write(first, pluginMessage{Type: "hello", Code: firstCode, Account: actor})
	write(second, pluginMessage{Type: "hello", Code: peerCode, Account: peer})
	if read(first).Type != "ready" || read(second).Type != "ready" {
		t.Fatal("ready expected")
	}
	active := true
	write(first, pluginMessage{Type: "mute", Target: target, Active: &active})
	var saved, echoed bool
	for range 2 {
		f := read(first)
		saved = saved || f.Type == "saved" && f.Target == target && f.Active
		echoed = echoed || f.Type == "events" && len(f.Events) == 1 && f.Events[0].Target == target
	}
	if !saved || !echoed {
		t.Fatal("sender did not receive persistence and echo")
	}
	f := read(second)
	if f.Type != "events" || len(f.Events) != 1 || f.Events[0].Actor != actor || !f.Events[0].Active {
		t.Fatalf("unexpected peer message: %#v", f)
	}
	code(actor)
	_, _, err = first.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("previous code remains active: %v", err)
	}
}
