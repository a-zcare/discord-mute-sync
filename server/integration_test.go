package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/time/rate"
)

func TestGroupSync(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mustExec := func(db *sql.DB, query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(db, "INSERT INTO groups VALUES ('one','fixture'),('two','fixture')")
	actors := []string{"10000000000000001", "10000000000000002", "10000000000000003"}
	for i, actor := range actors {
		mustExec(db, "INSERT INTO users VALUES (?, 'fixture')", actor)
		mustExec(db, "INSERT INTO devices(id,user_id,seen) VALUES (?,?,0)", actor, actor)
		mustExec(db, "INSERT INTO sessions VALUES (?,?,?)", hash(actor), actor, time.Now().Add(time.Hour).Unix())
		if i == 0 {
			mustExec(db, "INSERT INTO group_members VALUES ('one',?,'admin')", actor)
		} else {
			mustExec(db, "INSERT INTO group_members VALUES ('one',?,'member')", actor)
		}
	}
	mustExec(db, "INSERT INTO group_members VALUES ('two',?,'member')", actors[0])
	const invitation = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const password = "fixture group password"
	mustExec(db, "UPDATE groups SET password_hash=? WHERE id='two'", passwordHash(password, randomToken()))
	mustExec(db, "INSERT INTO invitations VALUES (?,'two',?,'member')", hash(invitation), time.Now().Add(time.Hour).Unix())
	a := &app{db: db, streams: make(map[string]map[chan struct{}]struct{}), joinSlots: make(chan struct{}, 1), joinRate: rate.NewLimiter(10, 10)}
	srv := httptest.NewUnstartedServer(a.routes())
	srv.StartTLS()
	defer srv.Close()
	a.origin = srv.URL
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	post := func(actor, path string, value any, want int) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(&http.Cookie{Name: "__Host-mute_session", Value: actor})
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", path, res.StatusCode, want)
		}
	}
	connect := func(actor, path string, want int) *websocket.Conn {
		t.Helper()
		header := http.Header{"Origin": {srv.URL}, "Cookie": {"__Host-mute_session=" + actor}}
		c, res, err := websocket.Dial(ctx, strings.Replace(srv.URL, "https:", "wss:", 1)+path, &websocket.DialOptions{HTTPClient: srv.Client(), HTTPHeader: header})
		if res == nil || res.StatusCode != want {
			t.Fatalf("connect returned %v: %v", res, err)
		}
		if c != nil {
			t.Cleanup(func() { c.CloseNow() })
		}
		return c
	}
	read := func(c *websocket.Conn, actor string, active bool) event {
		t.Helper()
		var batch []event
		if err := wsjson.Read(ctx, c, &batch); err != nil {
			t.Fatal(err)
		}
		if len(batch) != 1 || batch[0].Actor != actor || batch[0].Active != active {
			t.Fatalf("unexpected batch: %#v", batch)
		}
		return batch[0]
	}
	const base = "/api/group/one"
	const target = "10000000000000004"
	set := func(actor string, active bool) {
		post(actor, base+"/mute", map[string]any{"target": target, "active": active}, 200)
	}
	b := connect(actors[1], base+"/stream", 101)
	connect(actors[1], "/api/group/two/stream", 403)
	post(actors[1], "/api/join", map[string]string{"group": "two", "invitation": invitation, "password": "incorrect"}, 403)
	post(actors[1], "/api/join", map[string]string{"group": "two", "invitation": invitation, "password": password}, 204)
	post(actors[2], "/api/join", map[string]string{"group": "two", "invitation": invitation, "password": password}, 403)
	connect(actors[2], "/api/group/two/stream", 403)
	set(actors[0], true)
	first := read(b, actors[0], true)
	set(actors[0], true)
	set(actors[1], true)
	second := read(b, actors[1], true)
	if second.Revision != first.Revision+1 {
		t.Fatal("duplicate persisted")
	}
	c := connect(actors[2], base+"/stream?after=1", 101)
	read(c, actors[1], true)
	set(actors[0], false)
	third := read(b, actors[0], false)
	read(c, actors[0], false)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM mute_sources WHERE target=?", target).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected one remaining initiator: %d %v", count, err)
	}
	post(actors[1], base+"/ack", map[string]int64{"revision": third.Revision}, 204)
	post(actors[1], base+"/exception", map[string]any{"target": target, "active": true}, 204)
	post(actors[2], base+"/confirm", map[string]any{"target": target, "revision": third.Revision}, 200)
	if err := db.QueryRow("SELECT count(*) FROM manual_confirmations WHERE target=?", target).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected one confirmation: %d %v", count, err)
	}
	mustExec(db, "UPDATE users SET name='renamed' WHERE id=?", actors[1])
	if err := db.QueryRow("SELECT count(*) FROM mute_sources WHERE actor=? AND target=?", actors[1], target).Scan(&count); err != nil || count != 1 {
		t.Fatalf("renaming changed the mute source: %d %v", count, err)
	}
	post(actors[0], base+"/revoke", map[string]string{"user": actors[1], "device": actors[1]}, 204)
	_, _, err = b.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("expected revoked websocket: %v", err)
	}
	post(actors[1], base+"/mute", map[string]any{"target": target, "active": false}, 403)
	path := filepath.Join(t.TempDir(), "backup.sqlite")
	if err := admin(db, []string{"backup", path}); err != nil {
		t.Fatal(err)
	}
	backup, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	saved, err := events(ctx, backup, "one", 0)
	if err != nil || len(saved) != 3 {
		t.Fatalf("backup events: %v %v", saved, err)
	}
}
