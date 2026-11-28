package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestDashboardInvitations(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "invite.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	const password = "fixture group password"
	exec("INSERT INTO groups VALUES ('friends',?),('other',?)", passwordHash(password, randomToken()), "unused")
	for _, user := range []string{"admin", "member", "new", "outsider"} {
		exec("INSERT INTO users VALUES (?,?)", user, user)
		exec("INSERT INTO devices(id,user_id,seen) VALUES (?,?,0)", user, user)
		exec("INSERT INTO sessions VALUES (?,?,?)", hash(user), user, time.Now().Add(time.Hour).Unix())
	}
	exec("INSERT INTO group_members VALUES ('friends','admin','admin'),('friends','member','member'),('other','outsider','admin')")
	const origin = "https://mutesync.example"
	a := &app{db: db, origin: origin, joinSlots: make(chan struct{}, 1), joinRate: rate.NewLimiter(100, 100)}
	handler := a.routes()
	call := func(method, path, user, requestOrigin, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}
		if user != "" {
			req.AddCookie(&http.Cookie{Name: "__Host-mute_session", Value: user})
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s (%s): status %d, want %d", method, path, user, res.Code, want)
		}
		return res
	}
	const path = "/api/group/friends/invitations"
	call("POST", path, "", origin, "{}", 403)
	call("POST", path, "member", origin, "{}", 403)
	call("POST", path, "outsider", origin, "{}", 403)
	call("POST", path, "admin", "https://other.example", "{}", 403)
	call("POST", path, "admin", "", "{}", 403)
	call("GET", path, "admin", origin, "", 405)
	call("POST", path, "admin", origin, `{"role":"admin"}`, 400)
	call("POST", path+"?role=admin", "admin", origin, "{}", 400)
	call("POST", path, "admin", origin, `{"password":"ignored"}`, 400)
	exec("INSERT INTO group_device_denials VALUES ('friends','admin')")
	call("POST", path, "admin", origin, "{}", 403)
	exec("DELETE FROM group_device_denials")
	var adminInfo struct {
		Groups      []string
		AdminGroups []string `json:"admin_groups"`
	}
	if err := json.Unmarshal(call("GET", "/api/me", "admin", "", "", 200).Body.Bytes(), &adminInfo); err != nil ||
		len(adminInfo.Groups) != 1 || adminInfo.Groups[0] != "friends" || len(adminInfo.AdminGroups) != 1 || adminInfo.AdminGroups[0] != "friends" {
		t.Fatalf("unexpected admin group metadata: %+v %v", adminInfo, err)
	}
	generate := func() string {
		t.Helper()
		res := call("POST", path, "admin", origin, "{}", 200)
		var invitation struct{ Code string }
		if json.Unmarshal(res.Body.Bytes(), &invitation) != nil || len(invitation.Code) != 64 || res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("invalid invitation response")
		}
		return invitation.Code
	}
	first, second := generate(), generate()
	if first == second {
		t.Fatal("duplicate invitations")
	}
	var role string
	var expires int64
	if err := db.QueryRow("SELECT role,expires FROM invitations WHERE hash=? AND group_id='friends'", hash(first)).Scan(&role, &expires); err != nil ||
		role != "member" || time.Until(time.Unix(expires, 0)) < invitationLifetime-time.Minute || time.Until(time.Unix(expires, 0)) > invitationLifetime {
		t.Fatalf("unexpected stored invitation role/expiration: %s %d %v", role, expires, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM audit_logs WHERE group_id='friends' AND actor='admin' AND action='invite member'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected two audit entries, got %d: %v", count, err)
	}
	redeem := func(code, user, group, suppliedPassword string, want int) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"group": group, "invitation": code, "password": suppliedPassword})
		if err != nil {
			t.Fatal(err)
		}
		call("POST", "/api/join", user, origin, string(body), want)
	}
	redeem(first, "new", "other", password, 403)
	redeem(first, "new", "friends", "wrong", 403)
	redeem(first, "new", "friends", password, 204)
	redeem(first, "outsider", "friends", password, 403)
	if err := db.QueryRow("SELECT role FROM group_members WHERE group_id='friends' AND user_id='new'").Scan(&role); err != nil || role != "member" {
		t.Fatalf("unexpected role on redemption: %s %v", role, err)
	}
	call("POST", path, "new", origin, "{}", 403)
	exec("UPDATE invitations SET expires=0 WHERE hash=?", hash(second))
	redeem(second, "outsider", "friends", password, 403)
}
