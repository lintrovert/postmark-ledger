package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		// 访客须显式请求 public=1，普通列表始终要求有效会话。
		s.Public("GET /api/stamp-atlas", stampAtlasGet)
		s.Handle("POST /api/stamp-atlas", stampAtlasPost, "cards")
	})
}

const atlasColumns = "scope,country,province,city,district,office_kind,office_name,address,postal_code,stamp_name,stamp_no,stamp_kind,device,upper_ring,lower_ring,longitude,latitude"

type atlasInfo struct {
	Scope      string   `json:"scope"`
	Country    string   `json:"country"`
	Province   string   `json:"province"`
	City       string   `json:"city"`
	District   string   `json:"district"`
	OfficeKind string   `json:"office_kind"`
	OfficeName string   `json:"office_name"`
	Address    string   `json:"address"`
	PostalCode string   `json:"postal_code"`
	StampName  string   `json:"stamp_name"`
	StampNo    string   `json:"stamp_no"`
	StampKind  string   `json:"stamp_kind"`
	Device     string   `json:"device"`
	UpperRing  string   `json:"upper_ring"`
	LowerRing  string   `json:"lower_ring"`
	Longitude  *float64 `json:"longitude"`
	Latitude   *float64 `json:"latitude"`
}

type atlasCommand struct {
	atlasInfo
	ID         string `json:"id"`
	Revision   int    `json:"revision"`
	Action     string `json:"action"`
	ReasonCode string `json:"reason_code"`
	GuestOpen  *bool  `json:"guest_open"`
	Photo      string `json:"photo"`
}
type atlasCard struct {
	*atlasInfo
	ID         string `json:"id"`
	Revision   int    `json:"revision"`
	UpdatedAt  string `json:"updated_at"`
	Visibility string `json:"visibility"`
	OfficeKey  string `json:"office_key,omitempty"`
	HasPhoto   bool   `json:"has_photo,omitempty"`
	ReasonCode string `json:"reason_code,omitempty"`
}

func (v *atlasInfo) values() []any {
	return []any{v.Scope, v.Country, v.Province, v.City, v.District, v.OfficeKind, v.OfficeName, v.Address, v.PostalCode, v.StampName, v.StampNo, v.StampKind, v.Device, v.UpperRing, v.LowerRing, v.Longitude, v.Latitude}
}

func atlasKind(s string) string {
	switch s {
	case "景戳", "风景戳", "风景日戳（景戳）":
		return "风景日戳"
	case "文化戳":
		return "文化日戳"
	case "普通戳", "日戳":
		return "普通日戳"
	}
	return s
}

var atlasIDRE = regexp.MustCompile(`^[a-f0-9]{32}$`)
var atlasOfficeRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var atlasAreaRE = regexp.MustCompile(`^[0-9]{6}$`)
var atlasDeviceRE = regexp.MustCompile(`[、,，/]+`)
var atlasReasons = []string{"imprint", "inscription", "office", "classification", "duplicate", "other"}

func (v *atlasInfo) normalize() error {
	for _, field := range []struct {
		value *string
		limit int
	}{
		{&v.Scope, 16}, {&v.Country, 100}, {&v.Province, 6}, {&v.City, 6}, {&v.District, 6}, {&v.OfficeKind, 60}, {&v.OfficeName, 160},
		{&v.Address, 500}, {&v.PostalCode, 20}, {&v.StampName, 160}, {&v.StampNo, 60}, {&v.StampKind, 60}, {&v.Device, 60}, {&v.UpperRing, 180}, {&v.LowerRing, 180},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if !agentText(*field.value, field.limit) {
			return apiError(422, "邮戳字段过长或格式无效。")
		}
	}
	if v.Scope == "" {
		v.Scope = "domestic"
	}
	if v.StampName == "" || v.Scope != "domestic" && v.Scope != "international" {
		return apiError(422, "请填写戳名并选择地区范围。")
	}
	if v.Scope == "domestic" {
		v.Country = "中国大陆"
		if v.Province != "" && (!atlasAreaRE.MatchString(v.Province) || !strings.HasSuffix(v.Province, "0000")) ||
			v.City != "" && (!atlasAreaRE.MatchString(v.City) || v.Province == "" || v.City[:2] != v.Province[:2]) ||
			v.District != "" && (!atlasAreaRE.MatchString(v.District) || v.City == "" || v.District[:2] != v.City[:2]) {
			return apiError(422, "请核对省市区县代码。")
		}
	} else {
		v.Province, v.City, v.District = "", "", ""
	}
	if (v.Longitude == nil) != (v.Latitude == nil) || v.Longitude != nil && (math.Abs(*v.Longitude) > 180 || math.Abs(*v.Latitude) > 90) {
		return apiError(422, "请同时填写有效的经纬度，或全部留空。")
	}
	if v.Longitude != nil {
		*v.Longitude = math.Round(*v.Longitude*1e6) / 1e6
		*v.Latitude = math.Round(*v.Latitude*1e6) / 1e6
	}
	switch v.OfficeKind {
	case "支局":
		v.OfficeKind = "邮政支局"
	case "所":
		v.OfficeKind = "邮政所"
	}
	v.StampKind = atlasKind(v.StampKind)
	tags := []string{}
	for _, s := range atlasDeviceRE.Split(v.Device, -1) {
		s = strings.TrimSpace(s)
		if s == "回魔" {
			s = "回墨"
		}
		tags = append(tags, s)
	}
	v.Device = strings.Join(agentUnique(tags), "、")
	return nil
}

func (row atlasCard) key() string {
	v := row.atlasInfo
	var location, unknown string
	if v.Address == "" {
		if v.Longitude != nil && v.Latitude != nil {
			location = fmt.Sprintf("%.6f,%.6f", *v.Longitude, *v.Latitude)
		}
		if v.OfficeName == "" {
			unknown = row.ID
		}
	}
	// 网点名相同但地址不同要分开，无地址时再按坐标区分。
	data, _ := json.Marshal([]string{v.Scope, strings.ToLower(strings.TrimSpace(v.Country)), v.Province, v.City, v.District,
		strings.ToLower(strings.TrimSpace(v.OfficeName)), strings.ToLower(strings.TrimSpace(v.Address)), location, unknown})
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// 上传仅保留重新编码的 JPEG 像素，并在解码前限制尺寸。
func atlasPhoto(s string) ([]byte, []byte, error) {
	if s == "" {
		return nil, nil, nil
	}
	header, encoded, ok := strings.Cut(s, ",")
	bad := apiError(422, "请输入有效的 JPEG 或 PNG 戳图，图片不超过 1400 KB、1200 万像素。")
	if !ok || header != "data:image/jpeg;base64" && header != "data:image/png;base64" {
		return nil, nil, bad
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) > 1400*1024 {
		return nil, nil, bad
	}
	return normalizedJPEG(raw, header)
}

func normalizedJPEG(raw []byte, header string) ([]byte, []byte, error) {
	bad := apiError(422, "请使用有效的 JPEG 或 PNG，图像不超过 1200 万像素。")
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || header != "data:image/"+format+";base64" || config.Width < 1 || config.Height < 1 || config.Width > 8000 || config.Height > 8000 || config.Width*config.Height > 12000000 {
		return nil, nil, bad
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, bad
	}
	full := image.NewRGBA(src.Bounds())
	draw.Draw(full, full.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(full, full.Bounds(), src, src.Bounds().Min, draw.Over)
	ratio := min(1.0, 320.0/float64(max(config.Width, config.Height)))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(config.Width)*ratio)), max(1, int(float64(config.Height)*ratio))))
	for y := 0; y < thumb.Bounds().Dy(); y++ {
		for x := 0; x < thumb.Bounds().Dx(); x++ {
			thumb.SetRGBA(x, y, full.RGBAAt(int(float64(x)/ratio), int(float64(y)/ratio)))
		}
	}
	var pic, preview bytes.Buffer
	if jpeg.Encode(&pic, full, &jpeg.Options{Quality: 91}) != nil || jpeg.Encode(&preview, thumb, &jpeg.Options{Quality: 84}) != nil {
		return nil, nil, bad
	}
	return pic.Bytes(), preview.Bytes(), nil
}

type atlasDemoStore struct {
	once sync.Once
	db   *sql.DB
	err  error
}

func (s *atlasDemoStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}
func atlasDB(c *RequestContext) (*sql.DB, error) {
	if !c.Server.Demo {
		return c.DB, nil
	}
	val, _ := c.Server.State.LoadOrStore("atlas.demo", &atlasDemoStore{})
	s := val.(*atlasDemoStore)
	s.once.Do(func() {
		s.db, s.err = sql.Open("sqlite", ":memory:")
		if s.err != nil {
			return
		}
		s.db.SetMaxOpenConns(1)
		for _, name := range []string{"postmark_atlas", memberPrefix(demoUserID) + "postmark_atlas", "postmark_atlas_shared"} {
			_, s.err = s.db.Exec("CREATE TABLE " + quoteTable(name) + `(id TEXT PRIMARY KEY,owner_id TEXT,revision INT DEFAULT 1,visibility TEXT DEFAULT 'private',
                scope TEXT,country TEXT,province TEXT,city TEXT,district TEXT,office_kind TEXT,office_name TEXT,address TEXT,postal_code TEXT,stamp_name TEXT,
                stamp_no TEXT,stamp_kind TEXT,device TEXT,upper_ring TEXT,lower_ring TEXT,longitude REAL,latitude REAL,photo BLOB,thumbnail BLOB,updated_at TEXT)`)
			if s.err != nil {
				return
			}
		}
		_, s.err = s.db.Exec(`CREATE TABLE postmark_atlas_policy(id INTEGER PRIMARY KEY,guest_open INTEGER);
            CREATE TABLE postmark_atlas_reviews(id INTEGER PRIMARY KEY,stamp_id TEXT,revision INT,actor TEXT,review_source TEXT,decision TEXT,created_at TEXT);
            CREATE TABLE postmark_atlas_review_notes(review_id INTEGER PRIMARY KEY,reason_code TEXT);
            INSERT INTO postmark_atlas(id,owner_id,visibility,scope,country,province,city,district,office_kind,office_name,address,postal_code,stamp_name,stamp_no,stamp_kind,device,upper_ring,lower_ring,longitude,latitude,updated_at)
            VALUES('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','root','private','domestic','中国大陆','','','','邮政所','样例路邮政所','示例市东区样例路1号','000001','样例园风景日戳（演示）','','风景日戳','回墨','','',100.01,20.01,'2026-01-01 00:00:00');
            INSERT INTO postmark_atlas_shared SELECT * FROM postmark_atlas;
            UPDATE postmark_atlas_shared SET visibility='approved';`)
	})
	return s.db, s.err
}

func atlasConflict() error {
	return apiError(409, "邮戳已变更或当前状态不允许操作，请刷新列表后核对。")
}

func stampAtlasPost(c *RequestContext) error {
	var in atlasCommand
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Action == "" {
		in.Action = "save"
	}
	if in.ID != "" && (!atlasIDRE.MatchString(in.ID) || in.Revision < 1) {
		return apiError(422, "请核对投稿编号和版本。")
	}
	reviewer := slices.Contains([]string{"approve", "reject", "revoke", "policy"}, in.Action)
	if reviewer {
		if !c.User.Root {
			return apiError(403, "仅站点管理员可审核投稿或设置访客权限。")
		}
	} else {
		if !c.Allow("manage_records") || in.Action == "delete" && !c.Allow("remove_records") {
			return apiError(403, "没有修改此投稿的权限。")
		}
		if in.Photo != "" && !c.Allow("gallery") {
			return apiError(403, "没有上传戳图的权限。")
		}
	}
	db, err := atlasDB(c)
	if err != nil {
		return err
	}
	if in.Action == "policy" {
		if in.GuestOpen == nil {
			return apiError(422, "请明确是否开放访客浏览。")
		}
		q := "INSERT INTO " + c.SharedTable("postmark_atlas_policy") + "(id,guest_open) VALUES(1,?)"
		if c.Server.Demo || c.Server.postgres() {
			q += " ON CONFLICT(id) DO UPDATE SET guest_open=excluded.guest_open"
		} else {
			q += " ON DUPLICATE KEY UPDATE guest_open=VALUES(guest_open)"
		}
		if _, err = db.ExecContext(c.Context(), q, *in.GuestOpen); err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"guest_open": *in.GuestOpen})
	}
	if in.ID == "" && in.Action != "save" && in.Action != "submit" {
		return apiError(422, "请指定已有的投稿。")
	}
	if !reviewer && !slices.Contains([]string{"submit", "save", "delete", "withdraw", "resubmit"}, in.Action) {
		return apiError(422, "未知投稿操作。")
	}
	var photo, thumb []byte
	if !reviewer && in.Action != "delete" && in.Action != "withdraw" {
		if err = in.normalize(); err != nil {
			return err
		}
		photo, thumb, err = atlasPhoto(in.Photo)
		if err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(c.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state string
	if reviewer {
		state, err = atlasModerate(c, tx, &in)
	} else {
		state, err = atlasWrite(c, tx, &in, photo, thumb)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"id": in.ID, "revision": in.Revision, "visibility": state})
}

func atlasModerate(c *RequestContext, tx *sql.Tx, in *atlasCommand) (string, error) {
	before, after := "pending", "rejected"
	if in.Action == "approve" {
		after = "approved"
	}
	if in.Action == "revoke" {
		before = "approved"
	}
	if in.ReasonCode == "" {
		in.ReasonCode = "other"
	}
	if in.Action != "approve" && !slices.Contains(atlasReasons, in.ReasonCode) {
		return "", apiError(422, "请使用预设的退回原因。")
	}
	result, err := tx.ExecContext(c.Context(), "UPDATE "+c.SharedTable("postmark_atlas_shared")+" SET visibility=? WHERE id=? AND revision=? AND visibility=?", after, in.ID, in.Revision, before)
	if err != nil {
		return "", err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return "", atlasConflict()
	}
	var note string
	if in.Action != "approve" {
		note = in.ReasonCode
	}
	return after, atlasAudit(c, tx, in, "root", "manual", in.Action, note)
}
func atlasAudit(c *RequestContext, tx *sql.Tx, in *atlasCommand, actor, source, decision, note string) error {
	ctx := c.Context()
	id, err := insertRecordID(c, tx, "INSERT INTO postmark_atlas_reviews(stamp_id,revision,actor,review_source,decision,created_at) VALUES(?,?,?,?,?,?)", in.ID, in.Revision, actor, source, decision, dbTime(time.Now()))
	if err != nil || note == "" {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO postmark_atlas_review_notes(review_id,reason_code) VALUES(?,?)", id, note)
	return err
}

func atlasWrite(c *RequestContext, tx *sql.Tx, in *atlasCommand, photo, thumb []byte) (string, error) {
	mine, shared := c.Table("postmark_atlas"), c.SharedTable("postmark_atlas_shared")
	owner, ctx := c.User.ID, c.Context()
	if in.ID != "" {
		var revision int
		var state sql.NullString
		lock := c.Server.lock()
		if c.Server.postgres() {
			lock = " FOR UPDATE OF o"
		}
		err := tx.QueryRowContext(ctx, "SELECT o.revision,p.visibility FROM "+mine+" o LEFT JOIN "+shared+" p ON p.id=o.id AND p.owner_id=o.owner_id AND p.revision=o.revision WHERE o.id=? AND o.owner_id=?"+lock, in.ID, owner).Scan(&revision, &state)
		if errors.Is(err, sql.ErrNoRows) || err == nil && revision != in.Revision {
			return "", atlasConflict()
		}
		if err != nil {
			return "", err
		}
		switch in.Action {
		case "delete":
			if _, err = tx.ExecContext(ctx, "DELETE FROM "+shared+" WHERE id=? AND owner_id=?", in.ID, owner); err != nil {
				return "", err
			}
			_, err = tx.ExecContext(ctx, "DELETE FROM "+mine+" WHERE id=? AND owner_id=?", in.ID, owner)
			return "deleted", err
		case "withdraw":
			if state.String != "pending" {
				return "", atlasConflict()
			}
			if _, err = tx.ExecContext(ctx, "UPDATE "+shared+" SET visibility='rejected' WHERE id=? AND owner_id=? AND revision=? AND visibility='pending'", in.ID, owner, in.Revision); err != nil {
				return "", err
			}
			return "rejected", atlasAudit(c, tx, in, owner, "manual", "withdraw", "")
		case "resubmit", "submit":
			if state.String != "rejected" {
				return "", atlasConflict()
			}
		default:
			if state.String != "approved" {
				return "", atlasConflict()
			}
		}
		values := in.values()
		fields := strings.ReplaceAll(atlasColumns, ",", "=?,") + "=?"
		if photo != nil || state.String == "rejected" {
			fields += ",photo=?,thumbnail=?"
			values = append(values, photo, thumb)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE "+mine+" SET revision=revision+1,updated_at=?,"+fields+" WHERE id=? AND owner_id=?", append(append([]any{dbTime(time.Now())}, values...), in.ID, owner)...); err != nil {
			return "", err
		}
		in.Revision++
	} else {
		var id [16]byte
		rand.Read(id[:])
		in.ID = hex.EncodeToString(id[:])
		in.Revision = 1
		args := append([]any{in.ID, owner, dbTime(time.Now()), photo, thumb}, in.values()...)
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+mine+"(id,owner_id,updated_at,photo,thumbnail,"+atlasColumns+") VALUES(?"+strings.Repeat(",?", len(args)-1)+")", args...); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+shared+" WHERE id=? AND owner_id=?", in.ID, owner); err != nil {
		return "", err
	}
	copyFields := "id,owner_id,revision,updated_at,photo,thumbnail," + atlasColumns
	if _, err := tx.ExecContext(ctx, "INSERT INTO "+shared+"("+copyFields+",visibility) SELECT "+copyFields+",'pending' FROM "+mine+" WHERE id=? AND owner_id=?", in.ID, owner); err != nil {
		return "", err
	}
	return "pending", atlasAudit(c, tx, in, "system", "system", "validated", "")
}
