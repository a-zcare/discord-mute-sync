package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

//go:embed schema-v2.sql
var schemaV2 string

//go:embed schema-v3.sql
var schemaV3 string

var snowflake = regexp.MustCompile(`^[1-9][0-9]{16,19}$`)
var groupPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var noAccess = errors.New("access denied")
var conflictingOperation = errors.New("operation ID reused with different content")

func openDB(path string) (*sql.DB, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*sql.DB, error) { db.Close(); return nil, err }
	for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000"} {
		if _, err := db.Exec(pragma); err != nil {
			return fail(err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return fail(err)
	}
	var version int
	err = tx.QueryRow("PRAGMA user_version").Scan(&version)
	if err == nil && version > 3 {
		err = errors.New("unsupported database version")
	}
	if err == nil && version == 0 {
		_, err = tx.Exec(schema)
	}
	if err == nil && version < 2 {
		_, err = tx.Exec(schemaV2)
	}
	if err == nil && version < 3 {
		_, err = tx.Exec(schemaV3)
		if err == nil {
			_, err = tx.Exec("PRAGMA user_version=3")
		}
	}
	if err != nil {
		tx.Rollback()
		return fail(err)
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return db, nil
}

func randomToken() string {
	value := make([]byte, 32)
	rand.Read(value)
	return hex.EncodeToString(value)
}

func hash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func passwordHash(password, salt string) string {
	return salt + ":" + hex.EncodeToString(argon2.IDKey([]byte(password), []byte(salt), 2, 32*1024, 1, 32))
}

func validPassword(password, encoded string) bool {
	salt, _, ok := strings.Cut(encoded, ":")
	return ok && subtle.ConstantTimeCompare([]byte(encoded), []byte(passwordHash(password, salt))) == 1
}

type event struct {
	Revision int64  `json:"revision"`
	Target   string `json:"target"`
	Actor    string `json:"actor"`
	Active   bool   `json:"active"`
	Created  int64  `json:"created"`
}

func change(ctx context.Context, db *sql.DB, group string, id identity, target string, active bool) (bool, error) {
	return changeWithOperation(ctx, db, group, id, target, active, "")
}

func changeWithOperation(ctx context.Context, db *sql.DB, group string, id identity, target string, active bool, operation string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var allowed bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM group_members m JOIN devices d ON d.user_id=m.user_id
		WHERE m.group_id=? AND m.user_id=? AND d.id=? AND d.revoked=0
		AND EXISTS(SELECT 1 FROM sessions s WHERE s.device_id=d.id AND s.expires>?)
		AND NOT EXISTS(SELECT 1 FROM group_device_denials x WHERE x.group_id=m.group_id AND x.device_id=d.id)
	)`, group, id.user, id.device, time.Now().Unix()).Scan(&allowed)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, noAccess
	}
	if operation != "" {
		var recordedTarget string
		var recordedActive bool
		err := tx.QueryRowContext(ctx, "SELECT target,active FROM plugin_mutations WHERE group_id=? AND actor=? AND operation=?", group, id.user, operation).Scan(&recordedTarget, &recordedActive)
		if err == nil {
			if recordedTarget != target || recordedActive != active {
				return false, conflictingOperation
			}
			return false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO plugin_mutations VALUES (?,?,?,?,?)", group, id.user, operation, target, active); err != nil {
			return false, err
		}
	}
	actor := id.user
	now := time.Now().Unix()
	var result sql.Result
	if active {
		result, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO mute_sources VALUES (?,?,?,?)", group, target, actor, now)
	} else {
		result, err = tx.ExecContext(ctx, "DELETE FROM mute_sources WHERE group_id=? AND target=? AND actor=?", group, target, actor)
	}
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if count == 0 {
		return false, tx.Commit()
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO mute_events(group_id,target,actor,active,created) VALUES (?,?,?,?,?)", group, target, actor, active, now)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func events(ctx context.Context, db *sql.DB, group string, after int64) ([]event, error) {
	rows, err := db.QueryContext(ctx, "SELECT revision,target,actor,active,created FROM mute_events WHERE group_id=? AND revision>? ORDER BY revision LIMIT 250", group, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.Revision, &e.Target, &e.Actor, &e.Active, &e.Created); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
