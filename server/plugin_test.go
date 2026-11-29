package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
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
	const offline = "10000000000000003"
	const target = "10000000000000004"
	for _, user := range []string{actor, peer, offline} {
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
	var requests sync.WaitGroup
	handler := a.routes()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		defer requests.Done()
		handler.ServeHTTP(w, r)
	}))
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
		Type    string
		Events  []event
		Targets []string
		Target  string
		Active  bool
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
	firstCode, peerCode, offlineCode := code(actor), code(peer), code(offline)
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
	for _, conn := range []*websocket.Conn{first, second} {
		if read(conn).Type != "exceptions" || read(conn).Type != "ready" {
			t.Fatal("initial exceptions and ready expected")
		}
	}
	active := true
	firstMutation := pluginMessage{Type: "mute", Target: target, Active: &active, Operation: "10000000-0000-0000-0000-000000000001"}
	write(first, firstMutation)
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
	firstRevision := f.Events[0].Revision
	write(second, pluginMessage{Type: "delivery", Revision: firstRevision})
	if _, err := db.Exec("INSERT INTO personal_exceptions VALUES ('alpha',?,?)", offline, target); err != nil {
		t.Fatal(err)
	}
	a.notify("alpha")

	// The second source must remain when the first source is removed.
	write(second, pluginMessage{Type: "mute", Target: target, Active: &active, Operation: "10000000-0000-0000-0000-000000000002"})
	if f := read(first); f.Type != "events" || f.Events[0].Actor != peer {
		t.Fatalf("second source: %#v", f)
	}
	for range 2 {
		read(second)
	}
	inactive := false
	write(first, pluginMessage{Type: "mute", Target: target, Active: &inactive, Operation: "10000000-0000-0000-0000-000000000003"})
	for range 2 {
		read(first)
	}
	if f := read(second); f.Type != "events" || f.Events[0].Active {
		t.Fatalf("remove event: %#v", f)
	}
	write(first, firstMutation)
	if f := read(first); f.Type != "saved" {
		t.Fatalf("duplicate not acknowledged: %#v", f)
	}
	var sources int
	if err := db.QueryRow("SELECT count(*) FROM mute_sources WHERE target=?", target).Scan(&sources); err != nil || sources != 1 {
		t.Fatalf("stale replay recreated source: %d %v", sources, err)
	}
	code(actor)
	_, _, err = first.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("previous code remains active: %v", err)
	}
	second.CloseNow()
	srv.Close()
	requests.Wait()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	a = &app{db: reopened, streams: make(map[string]map[chan struct{}]struct{})}
	srv = httptest.NewTLSServer(a.routes())
	defer srv.Close()
	a.origin = srv.URL
	third := dial("alpha", origin, 101)
	write(third, pluginMessage{Type: "hello", Code: offlineCode, Account: offline, After: firstRevision})
	if f := read(third); f.Type != "exceptions" || len(f.Targets) != 1 || f.Targets[0] != target {
		t.Fatalf("missing personal exception: %#v", f)
	}
	if f := read(third); f.Type != "events" || len(f.Events) != 2 || f.Events[0].Actor != peer || f.Events[1].Active {
		t.Fatalf("offline replay: %#v", f)
	}
	if f := read(third); f.Type != "ready" {
		t.Fatalf("reconnect: %#v", f)
	}
	var acknowledged int64
	if err := reopened.QueryRow("SELECT revision FROM device_sync_states WHERE group_id='alpha' AND device_id=?", peer).Scan(&acknowledged); err != nil || acknowledged != firstRevision {
		t.Fatalf("delivery not persisted: %d %v", acknowledged, err)
	}

	rejoined := dial("alpha", origin, 101)
	write(rejoined, pluginMessage{Type: "hello", Code: peerCode, Account: peer, After: firstRevision})
	for _, kind := range []string{"exceptions", "events", "ready"} {
		if f := read(rejoined); f.Type != kind {
			t.Fatalf("peer reconnect: %#v", f)
		}
	}
	write(rejoined, pluginMessage{Type: "mute", Target: target, Active: &inactive, Operation: "10000000-0000-0000-0000-000000000004"})
	if f := read(third); f.Type != "events" || f.Events[0].Active {
		t.Fatalf("final removal: %#v", f)
	}
	for range 2 {
		read(rejoined)
	}
	if err := reopened.QueryRow("SELECT count(*) FROM mute_sources WHERE target=?", target).Scan(&sources); err != nil || sources != 0 {
		t.Fatalf("final source remained: %d %v", sources, err)
	}

}
