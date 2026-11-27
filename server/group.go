package main

import (
	"net/http"
	"time"
)

func (a *app) members(w http.ResponseWriter, r *http.Request) {
	_, role, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id,u.name,m.role,
		CASE WHEN ?='admin' THEN COALESCE(d.id,'') ELSE '' END,
		COALESCE(d.seen,0),COALESCE(s.revision,0)
		FROM group_members m JOIN users u ON u.id=m.user_id
		LEFT JOIN devices d ON d.user_id=u.id AND ?='admin' AND d.revoked=0
		AND NOT EXISTS(SELECT 1 FROM group_device_denials x WHERE x.group_id=m.group_id AND x.device_id=d.id)
		LEFT JOIN device_sync_states s ON s.device_id=d.id AND s.group_id=m.group_id
		WHERE m.group_id=? ORDER BY u.name,d.seen DESC`, role, role, r.PathValue("group"))
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer rows.Close()
	type member struct {
		User     string `json:"user"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Device   string `json:"device,omitempty"`
		Seen     int64  `json:"seen"`
		Revision int64  `json:"revision"`
	}
	list := []member{}
	for rows.Next() {
		var m member
		if err := rows.Scan(&m.User, &m.Name, &m.Role, &m.Device, &m.Seen, &m.Revision); err != nil {
			http.Error(w, "storage unavailable", 500)
			return
		}
		list = append(list, m)
	}
	if rows.Err() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	respond(w, map[string]any{"members": list, "admin": role == "admin"})
}

func (a *app) exceptions(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT target FROM personal_exceptions WHERE group_id=? AND user_id=?", r.PathValue("group"), id.user)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var target string
		if rows.Scan(&target) != nil {
			http.Error(w, "storage unavailable", 500)
			return
		}
		result = append(result, target)
	}
	if rows.Err() != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	respond(w, result)
}

func (a *app) confirm(w http.ResponseWriter, r *http.Request) {
	id, _, err := a.access(r)
	if err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var input struct {
		Target   string
		Revision int64
	}
	if !decode(w, r, &input) {
		return
	}
	if !snowflake.MatchString(input.Target) || input.Revision <= 0 {
		http.Error(w, "invalid confirmation", 400)
		return
	}
	group := r.PathValue("group")
	result, err := a.db.ExecContext(r.Context(), `INSERT OR IGNORE INTO manual_confirmations
	SELECT ?,?,?,?,? WHERE ?=(SELECT max(revision) FROM mute_events WHERE group_id=? AND target=?)`,
		group, id.device, input.Target, input.Revision, time.Now().Unix(), input.Revision, group, input.Target)
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "storage unavailable", 500)
		return
	}
	respond(w, map[string]bool{"recorded": changed == 1})
}
