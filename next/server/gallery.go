package main

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const libraryDemoSchema = `
CREATE TABLE postmark_images (id INTEGER PRIMARY KEY AUTOINCREMENT,letter_id INTEGER NOT NULL REFERENCES postmark_letters ON DELETE CASCADE,image_data BLOB,thumbnail BLOB,width INTEGER,height INTEGER,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_office_presets(id INTEGER PRIMARY KEY AUTOINCREMENT,office_key TEXT UNIQUE,name TEXT,address TEXT,postal_code TEXT,recipient TEXT,notes TEXT,longitude REAL,latitude REAL,revision INTEGER DEFAULT 1);
CREATE TABLE postmark_replacements(original_id INTEGER PRIMARY KEY REFERENCES postmark_units ON DELETE CASCADE,replacement_id INTEGER UNIQUE REFERENCES postmark_units ON DELETE CASCADE);
`

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/letter-images", galleryRead, "cards", "gallery")
		s.Handle("POST /api/letter-images", galleryWrite, "cards", "gallery", "manage_records")
		s.Handle("DELETE /api/letter-images", galleryWrite, "cards", "gallery", "remove_records")
		s.Handle("GET /api/workdesk", deskRead, "cards")
		s.Handle("POST /api/workdesk", deskUpdate, "cards", "manage_records")
	})
}
func positiveParam(c *RequestContext, field string) int64 {
	id, _ := strconv.ParseInt(c.R.URL.Query().Get(field), 10, 64)
	return max(0, id)
}

func galleryRead(c *RequestContext) error {
	q := c.R.URL.Query()
	if q.Has("id") {
		id := positiveParam(c, "id")
		imageData, err := withLetters(c, false, func(t *letterStore) ([]byte, error) {
			field := "image_data"
			if q.Get("size") == "thumb" {
				field = "thumbnail"
			}
			var b []byte
			err := t.one("SELECT "+field+" FROM "+t.table("images")+" WHERE id=?", id).Scan(&b)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, apiError(404, "未找到该图片。")
			}
			return b, err
		})
		if err != nil {
			return err
		}
		c.W.Header().Set("Content-Type", "image/jpeg")
		_, err = c.W.Write(imageData)
		return err
	}
	rows, err := withLetters(c, false, func(t *letterStore) ([]map[string]any, error) {
		var args []any
		filter := " WHERE i.letter_id=?"
		page := max(1, min(1000000, positiveParam(c, "page")))
		if q.Get("gallery") == "1" {
			filter = ""
			if term := strings.TrimSpace(q.Get("q")); term != "" {
				filter = " WHERE instr(l.institution_name,?)>0 OR instr(l.requested_postmark,?)>0 OR instr(l.letter_no,?)>0"
				args = []any{term, term, term}
			}
		} else {
			args = []any{positiveParam(c, "letter_id")}
		}
		args = append(args, (page-1)*24)
		out := []map[string]any{}
		stmt := "SELECT i.id,i.letter_id,i.width,i.height,i.created_at,l.letter_no,l.institution_name,l.requested_postmark FROM " + t.table("images") + " i JOIN " + t.table("letters") + " l ON l.id=i.letter_id" + filter + " ORDER BY i.id DESC LIMIT 25 OFFSET ?"
		err := t.each(stmt, func(r *sql.Rows) error {
			var id, l, w, h int64
			var date, no, office, stamp string
			if err := r.Scan(&id, &l, &w, &h, &date, &no, &office, &stamp); err != nil {
				return err
			}
			out = append(out, map[string]any{"id": id, "letter_id": l, "width": w, "height": h, "created_at": date, "letter_no": no, "institution_name": office, "requested_postmark": stamp})
			return nil
		}, args...)
		return out, err
	})
	if err != nil {
		return err
	}
	if q.Get("gallery") == "1" {
		return c.JSON(200, map[string]any{"rows": rows[:min(len(rows), 24)], "has_more": len(rows) > 24})
	}
	return c.JSON(200, rows)
}

func galleryWrite(c *RequestContext) error {
	if c.R.Method == "DELETE" {
		id := positiveParam(c, "id")
		_, err := withLetters(c, true, func(t *letterStore) (int, error) {
			result, err := t.tx.ExecContext(c.Context(), "DELETE FROM "+t.table("images")+" WHERE id=?", id)
			if err != nil {
				return 0, err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return 0, apiError(404, "未找到该图片。")
			}
			return 1, nil
		})
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]bool{"deleted": true})
	}
	id := positiveParam(c, "letter_id")
	if id == 0 {
		return apiError(422, "请选择已回收信件。")
	}
	if err := c.R.ParseMultipartForm(8 << 20); err != nil {
		return apiError(422, "请上传不超过 8 MB 的图片。")
	}
	defer c.R.MultipartForm.RemoveAll()
	file, header, err := c.R.FormFile("image")
	if err != nil {
		return apiError(422, "请选择图片。")
	}
	defer file.Close()
	if header.Size > 8<<20 {
		return apiError(413, "图片超过 8 MB。")
	}
	raw, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil || len(raw) > 8<<20 {
		return apiError(422, "无法读取图片。")
	}
	kind := http.DetectContentType(raw)
	if kind != "image/jpeg" && kind != "image/png" {
		return apiError(422, "请使用 JPEG 或 PNG 图片。")
	}
	full, preview, err := normalizedJPEG(raw, "data:"+kind+";base64")
	if err != nil {
		return err
	}
	dims, _, err := image.DecodeConfig(bytes.NewReader(full))
	if err != nil {
		return apiError(422, "图片无效。")
	}
	photoID, err := withLetters(c, true, func(t *letterStore) (int64, error) {
		p, err := t.load(id)
		if err != nil {
			return 0, err
		}
		if p.Letter.RecordKind == "postmark" && p.Letter.ReturnedDate == nil {
			return 0, apiError(422, "请先登记回收日期。")
		}
		var count int
		if err = t.one("SELECT COUNT(*) FROM "+t.table("images")+" WHERE letter_id=?", id).Scan(&count); err != nil {
			return 0, err
		}
		if count >= 6 {
			return 0, apiError(422, "每封信最多 6 张图片。")
		}
		return t.insert("INSERT INTO "+t.table("images")+" (letter_id,image_data,thumbnail,width,height) VALUES(?,?,?,?,?)", id, full, preview, dims.Width, dims.Height)
	})
	if err != nil {
		return err
	}
	return c.JSON(201, map[string]int64{"id": photoID})
}
