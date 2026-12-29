package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"filippo.io/age"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (h archiveHeader) plan() (databasePlan, error) {
	p := databasePlan{tables: h.Tables, prefixes: h.Prefixes}
	if h.Format != "postmark-archive-v1" || h.Version != hota.Version || h.Edition != hota.Edition || len(h.Tables) == 0 || len(h.Files) > 3 {
		return p, archiveInvalid
	}
	defs, e := tableDefinitions()
	if e != nil {
		return p, e
	}
	allowed := map[string]tableDefinition{}
	for _, d := range defs {
		allowed[d.name] = d
	}
	prefixes := map[string]bool{"": true}
	for _, prefix := range h.Prefixes {
		if !postgresMemberPrefix.MatchString(prefix) || prefixes[prefix] {
			return p, archiveInvalid
		}
		prefixes[prefix] = true
	}
	names := map[string]bool{}
	for _, row := range h.Tables {
		d, exists := allowed[row.Base]
		if !exists || !tablePattern.MatchString(row.Target) || !strings.HasSuffix(row.Target, row.Base) || !prefixes[strings.TrimSuffix(row.Target, row.Base)] ||
			!slices.Equal(row.Keys, d.keys) || row.Count < 0 || row.NextID < 0 || names[row.Target] || row.Source != "" || (!d.identity && row.NextID != 0) {
			return p, archiveInvalid
		}
		names[row.Target] = true
	}
	for prefix := range prefixes {
		if !names[prefix+"qsl_admin_accounts"] || !names[prefix+"postmark_letters"] {
			return p, archiveInvalid
		}
	}
	if !names["qsl_platform_users"] || !names["admin_sessions"] || !names["qsl_platform_settings"] {
		return p, archiveInvalid
	}
	for _, name := range h.Files {
		if !slices.Contains([]string{"site.env", "references.json", "offices.sqlite"}, name) || names[name] {
			return p, archiveInvalid
		}
		names[name] = true
	}
	return p, nil
}

func readArchive(ctx context.Context, src io.Reader, pass string, db *sql.DB, confirm, out string) error {
	identity, e := age.NewScryptIdentity(pass)
	if e != nil {
		return e
	}
	identity.SetMaxWorkFactor(18)
	stream, e := age.Decrypt(src, identity)
	if e != nil {
		return e
	}
	dec := json.NewDecoder(stream)
	dec.DisallowUnknownFields()
	var h archiveHeader
	var settings map[string]string
	if e = dec.Decode(&h); e != nil {
		return e
	}
	plan, e := h.plan()
	if e != nil {
		return e
	}
	if e = dec.Decode(&settings); e != nil {
		return e
	}
	for key := range settings {
		if !slices.Contains([]string{"POSTMARK_ROOT_USERNAME", "POSTMARK_ROOT_VERSION", "POSTMARK_SITE_HOST", "POSTMARK_SITE_NAME", "POSTMARK_AI_MASTER_KEY"}, key) {
			return archiveInvalid
		}
	}
	var tx *sql.Tx
	pg := isPostgres(db)
	if db != nil {
		conn, done, e := utcConnection(ctx, db)
		if e != nil {
			return e
		}
		defer done()
		name, e := databaseName(ctx, conn, pg)
		if e != nil || confirm == "" || name != confirm {
			return archiveInvalid
		}
		release, e := acquireDBLock(ctx, conn, pg, "postmark-init-"+authDigest(name)[:32])
		if e != nil {
			return e
		}
		defer release()
		if e = databaseEmpty(ctx, conn, pg); e != nil {
			return e
		}
		if !filepath.IsAbs(out) {
			return archiveInvalid
		}
		if e = os.Mkdir(out, 0700); e != nil {
			return e
		}
		// 恢复资料仅落在新目录。失败时保留目录待人工比对，不覆盖或自动切换原站。
		if !pg {
			if e = createCopyTables(ctx, conn, false, plan); e != nil {
				return e
			}
			for _, t := range h.Tables {
				if t.NextID > 1 {
					if _, e = conn.ExecContext(ctx, "ALTER TABLE "+quoteTable(t.Target)+" AUTO_INCREMENT="+strconv.FormatInt(t.NextID, 10)); e != nil {
						return e
					}
				}
			}
		}
		tx, e = conn.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if pg {
			if e = createCopyTables(ctx, tx, true, plan); e != nil {
				return e
			}
		}
	}
	seals := make([]tableSeal, len(h.Tables))
	for i, t := range h.Tables {
		if e = ctx.Err(); e != nil {
			return e
		}
		seals[i], e = readArchiveTable(ctx, dec, t, tx)
		if e != nil {
			return e
		}
	}
	for _, name := range h.Files {
		if tx == nil {
			if e = readArchiveFile(dec, name, io.Discard); e != nil {
				return e
			}
		} else {
			path := filepath.Join(out, name)
			if e = newPrivateFile(path, func(f *os.File) error { return readArchiveFile(dec, name, f) }); e != nil {
				return e
			}
			if name == "offices.sqlite" {
				if e = checkOfficeFile(ctx, path); e != nil {
					return e
				}
			}
		}
	}
	var end string
	if dec.Decode(&end) != nil || end != "complete" || dec.Decode(&end) != io.EOF {
		return archiveInvalid
	}
	if tx == nil {
		return nil
	}
	if e = verifyCopy(ctx, tx, pg, plan, seals, true, func(string, int, int64) {}); e != nil {
		return e
	}
	for i, t := range h.Tables {
		if pg && t.NextID > 0 {
			if _, e = tx.ExecContext(ctx, "SELECT setval(pg_get_serial_sequence(?, 'id'), ?, false)", t.Target, max(t.NextID, seals[i].lastID+1)); e != nil {
				return e
			}
		}
		// 对账后清除归档时的登录凭据、验证码和未发送的找回邮件。
		var q string
		switch t.Base {
		case "admin_sessions", "admin_session_details", "qsl_recovery_mail":
			q = "DELETE FROM " + quoteTable(t.Target)
		case "qsl_password_resets":
			q = "UPDATE " + quoteTable(t.Target) + " SET token_hash=NULL,expires_at=0"
		case "admin_email_verifications":
			q = "UPDATE " + quoteTable(t.Target) + " SET challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0"
		}
		if q != "" {
			if _, e = tx.ExecContext(ctx, q); e != nil {
				return e
			}
		}
	}
	if e = newPrivateFile(filepath.Join(out, "recovery-settings.json"), func(f *os.File) error { return json.NewEncoder(f).Encode(settings) }); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return newPrivateFile(filepath.Join(out, "RESTORED"), func(f *os.File) error { _, err := io.WriteString(f, h.Version); return err })
}
func readArchiveTable(ctx context.Context, d *json.Decoder, t copyTable, tx *sql.Tx) (tableSeal, error) {
	var seal tableSeal
	if e := d.Decode(&seal.cols); e != nil {
		return seal, e
	}
	if len(seal.cols) == 0 || len(seal.cols) > 512 || !slices.IsSorted(seal.cols) {
		return seal, archiveInvalid
	}
	for i, col := range seal.cols {
		if !tablePattern.MatchString(col) || i > 0 && col == seal.cols[i-1] {
			return seal, archiveInvalid
		}
	}
	var statement *sql.Stmt
	if tx != nil {
		names, e := columnNames(ctx, tx, quoteTable(t.Target))
		if e != nil {
			return seal, e
		}
		slices.Sort(names)
		if !slices.Equal(names, seal.cols) {
			return seal, copyUnsupported
		}
		if t.Count > 0 {
			q := "INSERT INTO " + quoteTable(t.Target) + "(" + orderedColumns(names) + ") VALUES(?" + strings.Repeat(",?", len(names)-1) + ")"
			statement, e = tx.PrepareContext(ctx, q)
			if e != nil {
				return seal, e
			}
			defer statement.Close()
		}
	}
	sum := sha256.New()
	for seal.n < t.Count {
		if err := ctx.Err(); err != nil {
			return seal, err
		}
		var row [][]byte
		if err := d.Decode(&row); err != nil {
			return seal, err
		}
		if len(row) != len(seal.cols) {
			return seal, archiveInvalid
		}
		args := make([]any, len(row))
		for j, b := range row {
			col := seal.cols[j]
			if b != nil {
				if col == "photo" || col == "thumbnail" || col == "encrypted_config" || col == "image_data" || t.Base == "postmark_agent_history" && col == "payload" {
					args[j] = b
				} else {
					args[j] = string(b)
				}
				if col == "id" {
					if id, e := strconv.ParseInt(string(b), 10, 64); e == nil {
						seal.lastID = max(seal.lastID, id)
					}
				}
			}
			sealValue(sum, args[j])
		}
		if statement != nil {
			if _, e := statement.ExecContext(ctx, args...); e != nil {
				return seal, e
			}
		}
		seal.n++
	}
	if e := d.Decode(&seal.digest); e != nil {
		return seal, e
	}
	if !bytes.Equal(sum.Sum(nil), seal.digest[:]) {
		return seal, copyMismatch
	}
	return seal, nil
}
func readArchiveFile(d *json.Decoder, name string, dest io.Writer) error {
	var info archiveExtra
	if err := d.Decode(&info); err != nil {
		return err
	}
	if info.Name != name || info.Size < 0 || info.Size > 64<<30 || name != "offices.sqlite" && info.Size > 16<<20 {
		return archiveInvalid
	}
	h := sha256.New()
	for left := info.Size; left > 0; {
		var raw []byte
		if err := d.Decode(&raw); err != nil {
			return err
		}
		if len(raw) == 0 || len(raw) > 128<<10 || int64(len(raw)) > left {
			return archiveInvalid
		}
		if _, err := dest.Write(raw); err != nil {
			return err
		}
		h.Write(raw)
		left -= int64(len(raw))
	}
	var digest []byte
	if err := d.Decode(&digest); err != nil || !bytes.Equal(digest, h.Sum(nil)) {
		return copyMismatch
	}
	return nil
}
