package main

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
)

const invitationLifetime = 24 * time.Hour

func (a *app) inviteMember(w http.ResponseWriter, r *http.Request) {
	session, err := r.Cookie("__Host-mute_session")
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var input *struct{}
	if !decode(w, r, &input) {
		return
	}
	if input == nil || r.URL.RawQuery != "" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	group := r.PathValue("group")
	now := time.Now()
	var actor string
	err = tx.QueryRowContext(ctx, `SELECT d.user_id FROM sessions s
		JOIN devices d ON d.id=s.device_id
		JOIN group_members m ON m.user_id=d.user_id AND m.group_id=?
		WHERE s.hash=? AND s.expires>? AND d.revoked=0 AND m.role='admin'
		AND NOT EXISTS(SELECT 1 FROM group_device_denials x WHERE x.group_id=m.group_id AND x.device_id=d.id)`,
		group, hash(session.Value), now.Unix()).Scan(&actor)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	code := randomToken()
	_, err = tx.ExecContext(ctx, "INSERT INTO invitations(hash,group_id,expires,role) VALUES (?,?,?,'member')", hash(code), group, now.Add(invitationLifetime).Unix())
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(group_id,actor,action,created) VALUES (?,?,'invite member',?)", group, actor, now.Unix())
	}
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", http.StatusInternalServerError)
		return
	}
	respond(w, map[string]string{"code": code})
}
