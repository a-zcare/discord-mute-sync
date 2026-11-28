package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a-zcare/discord-mute-sync/web"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
)

type app struct {
	db               *sql.DB
	origin           string
	oauth            oauth2.Config
	mu               sync.Mutex
	streams          map[string]map[chan struct{}]struct{}
	joinSlots        chan struct{}
	joinRate         *rate.Limiter
	loginRate        *rate.Limiter
	pluginHandshakes atomic.Int32
}

type identity struct{ user, device string }

func main() {
	path := os.Getenv("MUTE_DB")
	if path == "" {
		path = "mute.sqlite"
	}
	db, err := openDB(path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if len(os.Args) > 1 {
		if err := admin(db, os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	origin := strings.TrimRight(os.Getenv("MUTE_ORIGIN"), "/")
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		log.Fatal("MUTE_ORIGIN must be an HTTPS origin")
	}
	clientID, secret := os.Getenv("DISCORD_CLIENT_ID"), os.Getenv("DISCORD_CLIENT_SECRET")
	if clientID == "" || secret == "" {
		log.Fatal("Discord OAuth2 configuration missing")
	}
	a := &app{db: db, origin: origin, streams: make(map[string]map[chan struct{}]struct{}), joinSlots: make(chan struct{}, 1), joinRate: rate.NewLimiter(2, 6), loginRate: rate.NewLimiter(5, 20)}
	a.oauth = oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: origin + "/oauth/callback", Scopes: []string{"identify"}, Endpoint: oauth2.Endpoint{AuthURL: "https://discord.com/oauth2/authorize", TokenURL: "https://discord.com/api/oauth2/token", AuthStyle: oauth2.AuthStyleInHeader}}
	addr := os.Getenv("MUTE_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("listening at %s", addr)
	server := &http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func admin(db *sql.DB, args []string) error {
	switch {
	case len(args) == 2 && args[0] == "create-group" && groupPattern.MatchString(args[1]):
		password, err := io.ReadAll(io.LimitReader(os.Stdin, 1025))
		if err != nil {
			return err
		}
		value := strings.TrimRight(string(password), "\r\n")
		if len(value) < 12 || len(value) > 256 {
			return errors.New("provide a 12–256 byte group password on stdin")
		}
		_, err = db.Exec("INSERT INTO groups VALUES (?,?)", args[1], passwordHash(value, randomToken()))
		return err
	case len(args) == 3 && args[0] == "invite" && (args[2] == "admin" || args[2] == "member"):
		token := randomToken()
		_, err := db.Exec("INSERT INTO invitations VALUES (?,?,?,?)", hash(token), args[1], time.Now().Add(invitationLifetime).Unix(), args[2])
		if err == nil {
			fmt.Println(token)
		}
		return err
	case len(args) == 2 && args[0] == "backup":
		f, err := os.OpenFile(args[1], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		_, err = db.Exec("VACUUM INTO ?", args[1])
		if err != nil {
			os.Remove(args[1])
		}
		return err
	default:
		return errors.New("commands: create-group GROUP, invite GROUP admin|member, backup PATH")
	}
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", web.Handler)
	mux.Handle("GET /app.js", web.Handler)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := a.db.PingContext(r.Context()); err != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /oauth/start", a.login)
	mux.HandleFunc("GET /oauth/callback", a.callback)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("POST /api/join", a.join)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("POST /api/group/{group}/mute", a.mute)
	mux.HandleFunc("POST /api/group/{group}/ack", a.ack)
	mux.HandleFunc("POST /api/group/{group}/exception", a.exception)
	mux.HandleFunc("GET /api/group/{group}/exceptions", a.exceptions)
	mux.HandleFunc("GET /api/group/{group}/members", a.members)
	mux.HandleFunc("POST /api/group/{group}/confirm", a.confirm)
	mux.HandleFunc("POST /api/group/{group}/revoke", a.revoke)
	mux.HandleFunc("GET /api/group/{group}/stream", a.stream)
	mux.HandleFunc("GET /api/group/{group}/plugin-stream", a.pluginStream)
	mux.HandleFunc("POST /api/group/{group}/plugin-code", a.pluginCode)
	mux.HandleFunc("POST /api/group/{group}/invitations", a.inviteMember)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' wss:"+strings.TrimPrefix(a.origin, "https:")+"; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Method == "POST" && r.Header.Get("Origin") != a.origin {
			http.Error(w, "forbidden", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func cookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	if !a.loginRate.Allow() {
		http.Error(w, "try again later", 429)
		return
	}
	state, verifier := randomToken(), oauth2.GenerateVerifier()
	cookie(w, "__Host-mute_oauth", state+"."+verifier, 300)
	http.Redirect(w, r, a.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), 303)
}

func (a *app) callback(w http.ResponseWriter, r *http.Request) {
	if !a.loginRate.Allow() {
		http.Error(w, "try again later", 429)
		return
	}
	c, err := r.Cookie("__Host-mute_oauth")
	cookie(w, "__Host-mute_oauth", "", -1)
	if err != nil {
		http.Error(w, "invalid OAuth state", 400)
		return
	}
	state, verifier, ok := strings.Cut(c.Value, ".")
	if !ok || subtle.ConstantTimeCompare([]byte(state), []byte(r.URL.Query().Get("state"))) != 1 {
		http.Error(w, "invalid OAuth state", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	token, err := a.oauth.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		http.Error(w, "Discord authorization failed", 401)
		return
	}
	res, err := a.oauth.Client(ctx, token).Get("https://discord.com/api/v10/users/@me")
	if err != nil {
		http.Error(w, "Discord unavailable", 502)
		return
	}
	defer res.Body.Close()
	var user struct {
		ID       string
		Username string
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 32768)).Decode(&user) != nil || !snowflake.MatchString(user.ID) {
		http.Error(w, "Discord identity unavailable", 502)
		return
	}
	session, device := randomToken(), randomToken()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "INSERT INTO users VALUES (?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name", user.ID, user.Username)
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO devices(id,user_id,seen) VALUES (?,?,?)", device, user.ID, time.Now().Unix())
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO sessions VALUES (?,?,?)", hash(session), device, time.Now().Add(30*24*time.Hour).Unix())
	}
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	cookie(w, "__Host-mute_session", session, 30*24*3600)
	http.Redirect(w, r, "/", 303)
}

func (a *app) identity(r *http.Request) (identity, error) {
	var id identity
	c, err := r.Cookie("__Host-mute_session")
	if err != nil {
		return id, noAccess
	}
	err = a.db.QueryRowContext(r.Context(), "SELECT d.user_id,d.id FROM sessions s JOIN devices d ON d.id=s.device_id WHERE s.hash=? AND s.expires>? AND d.revoked=0", hash(c.Value), time.Now().Unix()).Scan(&id.user, &id.device)
	return id, err
}

func (a *app) access(r *http.Request) (identity, string, error) {
	id, err := a.identity(r)
	if err != nil {
		return id, "", err
	}
	var role string
	err = a.db.QueryRowContext(r.Context(), "SELECT role FROM group_members m WHERE group_id=? AND user_id=? AND NOT EXISTS(SELECT 1 FROM group_device_denials d WHERE d.group_id=m.group_id AND d.device_id=?)", r.PathValue("group"), id.user, id.device).Scan(&role)
	return id, role, err
}

func decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(dest) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid request", 400)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}

func (a *app) me(w http.ResponseWriter, r *http.Request) {
	id, err := a.identity(r)
	if err != nil {
		http.Error(w, "sign in required", 401)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT m.group_id,m.role FROM group_members m WHERE user_id=? AND NOT EXISTS(SELECT 1 FROM group_device_denials d WHERE d.group_id=m.group_id AND d.device_id=?) ORDER BY m.group_id", id.user, id.device)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer rows.Close()
	groups, adminGroups := []string{}, []string{}
	for rows.Next() {
		var group, role string
		if rows.Scan(&group, &role) != nil {
			http.Error(w, "storage unavailable", 500)
			return
		}
		groups = append(groups, group)
		if role == "admin" {
			adminGroups = append(adminGroups, group)
		}
	}
	if rows.Err() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	respond(w, map[string]any{"user": id.user, "groups": groups, "admin_groups": adminGroups})
}

func (a *app) join(w http.ResponseWriter, r *http.Request) {
	id, err := a.identity(r)
	if err != nil {
		http.Error(w, "sign in required", 401)
		return
	}
	select {
	case a.joinSlots <- struct{}{}:
		defer func() { <-a.joinSlots }()
	default:
		http.Error(w, "try again later", 429)
		return
	}
	if !a.joinRate.Allow() {
		http.Error(w, "try again later", 429)
		return
	}
	var input struct{ Group, Invitation, Password string }
	if !decode(w, r, &input) {
		return
	}
	if !groupPattern.MatchString(input.Group) || len(input.Invitation) != 64 || len(input.Password) > 256 {
		http.Error(w, "invalid invitation", 400)
		return
	}
	ctx := r.Context()
	var encoded, role string
	inv := hash(input.Invitation)
	err = a.db.QueryRowContext(ctx, "SELECT g.password_hash,i.role FROM invitations i JOIN groups g ON g.id=i.group_id WHERE i.hash=? AND i.group_id=? AND i.expires>?", inv, input.Group, time.Now().Unix()).Scan(&encoded, &role)
	if err != nil || !validPassword(input.Password, encoded) {
		http.Error(w, "invalid invitation or password", 403)
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "DELETE FROM invitations WHERE hash=? AND expires>?", inv, time.Now().Unix())
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		http.Error(w, "invitation expired", 403)
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO group_members VALUES (?,?,?) ON CONFLICT DO NOTHING", input.Group, id.user, role)
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	w.WriteHeader(204)
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("__Host-mute_session"); err == nil {
		if _, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE hash=?", hash(c.Value)); err != nil {
			http.Error(w, "storage unavailable", 500)
			return
		}
	}
	cookie(w, "__Host-mute_session", "", -1)
	w.WriteHeader(204)
}

func (a *app) mute(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var input struct {
		Target string
		Active *bool
	}
	if !decode(w, r, &input) {
		return
	}
	if !snowflake.MatchString(input.Target) || input.Target == id.user || input.Active == nil {
		http.Error(w, "invalid mute", 400)
		return
	}
	group := r.PathValue("group")
	changed, err := change(r.Context(), a.db, group, id, input.Target, *input.Active)
	if errors.Is(err, noAccess) {
		http.Error(w, "forbidden", 403)
		return
	}
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	if changed {
		a.notify(group)
	}
	respond(w, map[string]bool{"saved": true, "changed": changed})
}

func (a *app) ack(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var input struct{ Revision int64 }
	if !decode(w, r, &input) {
		return
	}
	group := r.PathValue("group")
	var exists bool
	err = a.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM mute_events WHERE group_id=? AND revision=?)", group, input.Revision).Scan(&exists)
	if err != nil || !exists {
		http.Error(w, "invalid revision", 400)
		return
	}
	_, err = a.db.ExecContext(r.Context(), "INSERT INTO device_sync_states VALUES (?,?,?) ON CONFLICT(group_id,device_id) DO UPDATE SET revision=max(revision,excluded.revision)", group, id.device, input.Revision)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	w.WriteHeader(204)
}

func (a *app) exception(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var input struct {
		Target string
		Active *bool
	}
	if !decode(w, r, &input) {
		return
	}
	if !snowflake.MatchString(input.Target) || input.Active == nil {
		http.Error(w, "invalid exception", 400)
		return
	}
	query := "DELETE FROM personal_exceptions WHERE group_id=? AND user_id=? AND target=?"
	if *input.Active {
		query = "INSERT OR IGNORE INTO personal_exceptions VALUES (?,?,?)"
	}
	_, err = a.db.ExecContext(r.Context(), query, r.PathValue("group"), id.user, input.Target)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	a.notify(r.PathValue("group"))
	w.WriteHeader(204)
}

func (a *app) revoke(w http.ResponseWriter, r *http.Request) {
	id, role, err := a.access(r)
	if err != nil || role != "admin" {
		http.Error(w, "forbidden", 403)
		return
	}
	var input struct{ User, Device string }
	if !decode(w, r, &input) {
		return
	}
	if !snowflake.MatchString(input.User) || input.User == id.user {
		http.Error(w, "invalid member", 400)
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer tx.Rollback()
	group := r.PathValue("group")
	if input.Device == "" {
		_, err = tx.ExecContext(ctx, "DELETE FROM group_members WHERE group_id=? AND user_id=?", group, input.User)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO group_device_denials SELECT ?,d.id FROM devices d JOIN group_members m ON m.user_id=d.user_id AND m.group_id=? WHERE d.id=? AND d.user_id=?", group, group, input.Device, input.User)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(group_id,actor,action,created) VALUES (?,?,?,?)", group, id.user, "revoke "+input.User, time.Now().Unix())
	}
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	a.notify(group)
	w.WriteHeader(204)
}

func (a *app) notify(group string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.streams[group] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (a *app) stream(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != a.origin {
		http.Error(w, "forbidden", 403)
		return
	}
	_, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	group := r.PathValue("group")
	after := int64(0)
	if value := r.URL.Query().Get("after"); value != "" {
		after, err = strconv.ParseInt(value, 10, 64)
		if err != nil || after < 0 {
			http.Error(w, "invalid revision", 400)
			return
		}
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := c.CloseRead(r.Context())
	wakeup, unsubscribe := a.subscribe(group)
	defer unsubscribe()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if _, _, err := a.access(r); err != nil {
			c.Close(websocket.StatusPolicyViolation, "access revoked")
			return
		}
		batch, err := events(ctx, a.db, group, after)
		if err != nil {
			return
		}
		if len(batch) > 0 {
			write, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = wsjson.Write(write, c, batch)
			cancel()
			if err != nil {
				return
			}
			after = batch[len(batch)-1].Revision
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wakeup:
		case <-ticker.C:
			ping, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = c.Ping(ping)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (a *app) subscribe(group string) (<-chan struct{}, func()) {
	wakeup := make(chan struct{}, 1)
	a.mu.Lock()
	if a.streams[group] == nil {
		a.streams[group] = make(map[chan struct{}]struct{})
	}
	a.streams[group][wakeup] = struct{}{}
	a.mu.Unlock()
	return wakeup, func() {
		a.mu.Lock()
		delete(a.streams[group], wakeup)
		if len(a.streams[group]) == 0 {
			delete(a.streams, group)
		}
		a.mu.Unlock()
	}
}
