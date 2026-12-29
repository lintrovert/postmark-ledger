package hota

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"
)

type Entry struct {
	Version   string `json:"version"`
	Build     int64  `json:"build"`
	Channel   string `json:"channel,omitempty"`
	Notes     string `json:"notes"`
	Published int64  `json:"published,omitempty"`
	Bytes     int64  `json:"bytes,omitempty"`
	Hash      string `json:"sha256,omitempty"`
}

func (r release) entry() Entry {
	return Entry{r.Version, r.Build, r.Channel, r.Notes, r.Published, r.Bytes, r.Hash}
}

type News struct {
	Monitor   bool   `json:"monitor,omitempty"`
	Current   Entry  `json:"current"`
	Available *Entry `json:"available,omitempty"`
}
type Status struct {
	News
	App     string `json:"app"`
	Domain  string `json:"domain"`
	Edition string `json:"edition"`
	Policy  string `json:"policy"`

	AcceptPush bool   `json:"accept_push"`
	PushURL    string `json:"push_url"`

	Source     string `json:"source"`
	Platform   string `json:"platform"`
	Ready      bool   `json:"ready"`
	Demo       bool   `json:"demo"`
	Channel    string `json:"channel"`
	Automatic  bool   `json:"automatic"`
	Checking   bool   `json:"checking"`
	Installing bool   `json:"installing"`
	LastCheck  int64  `json:"last_check,omitempty"`
	Problem    string `json:"problem,omitempty"`
	Deferred   bool   `json:"deferred"`
	Result     string `json:"result,omitempty"`
	Changed    int64  `json:"changed,omitempty"`
}
type checkpoint struct {
	Version   string
	Build     int64
	Hash      string
	Published int64
}
type preferences struct {
	Channel, Policy   string
	AcceptPush        bool
	DeferredByChannel map[string]string
	Highest           map[string]checkpoint
	Accepted          map[string]envelope
}
type Manager struct {
	mu                                sync.Mutex
	config                            Config
	prefs                             preferences
	ready, demo, checking, installing bool
	problem                           string
	lastCheck                         int64
	offer                             *release

	current Entry
	slot    slot
	ctx     context.Context
	cancel  context.CancelFunc
	restart chan struct{}
}

func New(c Config, worker, demo bool, webRoot ...string) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{config: c, demo: demo, prefs: preferences{Channel: "release", Policy: "manual", Highest: map[string]checkpoint{}}, current: Entry{Version: ReleaseName, Build: Build, Notes: CurrentNotes}, ctx: ctx, cancel: cancel, restart: make(chan struct{})}
	if demo {
		m.problem = "演示环境不连接更新源，不会更改程序。"
		return m
	}
	m.ready = worker && c.Problem() == ""
	if !m.ready {
		m.problem = c.Problem()
		if m.problem == "" {
			m.problem = "在线升级需启用托管启动并提供网页目录。"
		}
		return m
	}
	var web string
	if len(webRoot) > 0 {
		web = webRoot[0]
	}
	if c.prepareDir(web) != nil {
		m.ready = false
		m.problem = "请使用独立、受限的更新目录。"
		return m
	}
	if err := loadJSON(c.Dir, "preferences.json", &m.prefs); err != nil && !os.IsNotExist(err) || !validChannel(m.prefs.Channel) || !validPolicy(m.prefs.Policy) || m.prefs.Highest == nil {
		m.problem = "更新偏好无法读取，请检查更新目录。"
		m.prefs = preferences{Channel: "release", Policy: "manual"}
		m.ready = false
		return m
	}
	m.refreshLocked()
	m.restoreOfferLocked()
	go m.background()
	return m
}
func (m *Manager) restoreOfferLocked() {
	m.offer = nil
	signed, ok := m.prefs.Accepted[m.prefs.Channel]
	if !ok {
		return
	}
	r, err := m.config.verify(signed, m.prefs.Channel, true)
	if err == nil && r.Build > Build && r.Minimum <= Build && compareVersion(r.Version, Version) > 0 && m.prefs.Highest[r.Channel].Hash == r.Hash {
		m.offer = &r
	}
}
func validPolicy(policy string) bool {
	return policy == "manual" || policy == "notify" || policy == "auto"
}
func (m *Manager) Close()                   { m.cancel() }
func (m *Manager) Restart() <-chan struct{} { return m.restart }
func (m *Manager) background() {
	// 不依赖有没有浏览器在线。自动安装默认关闭，升级失败后不自动重装同一个构建。
	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-timer.C:
			_ = m.Check(m.ctx, true)
			timer.Reset(6 * time.Hour)
		}
	}
}
func (m *Manager) refreshLocked() {
	if !m.ready {
		return
	}
	s, err := m.config.loadSlot()
	if err != nil {
		m.ready = false
		m.problem = "读取已安装版本失败，暂停更新。"
		return
	}
	m.slot = s
	if s.Active != nil {
		if r, err := m.config.verify(*s.Active, "", false); err == nil && r.Build == Build {
			m.current = r.entry()
			m.current.Version = ReleaseName
		}
	}
}
func (m *Manager) skippedLocked(e Entry) bool {
	return e.Hash != "" && m.prefs.DeferredByChannel[e.Channel] == e.Hash || e.Build != 0 && m.slot.Failed == e.Build
}
func (m *Manager) visibleLocked() bool {
	return m.offer != nil && m.offer.Expires > time.Now().Unix() && m.offer.Channel == m.prefs.Channel && m.offer.Build > Build && compareVersion(m.offer.Version, Version) > 0
}
func (m *Manager) News(admin bool) News {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshLocked()
	news := News{Current: m.current}
	if admin {
		news.Monitor = m.ready && (m.prefs.AcceptPush || m.prefs.Policy != "manual")
		if m.visibleLocked() && !m.skippedLocked(m.offer.entry()) {
			e := m.offer.entry()
			news.Available = &e
		}
	}
	return news
}
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshLocked()
	var e *Entry
	if m.visibleLocked() {
		entry := m.offer.entry()
		e = &entry
	}
	return Status{
		News: News{Current: m.current, Available: e},
		App:  Product, Domain: Domain, Edition: m.config.Edition, Policy: m.prefs.Policy, PushURL: PushPath, AcceptPush: m.ready && m.prefs.AcceptPush,
		Source: Source, Platform: Platform, Ready: m.ready, Demo: m.demo, Channel: m.prefs.Channel, Automatic: m.prefs.Policy == "auto", Checking: m.checking, Installing: m.installing, LastCheck: m.lastCheck, Problem: m.problem, Deferred: e != nil && m.skippedLocked(*e), Result: m.slot.Result, Changed: m.slot.Changed}
}

var busy = errors.New("正在检查或安装更新，请稍后再试")
var inactive = errors.New("在线更新尚未配置完成")

func (m *Manager) saveLocked(p preferences) error {
	if err := saveJSON(m.config.Dir, "preferences.json", p); err != nil {
		return errors.New("无法保存更新设置，请检查更新目录权限")
	}
	m.prefs = p
	return nil
}
func (m *Manager) Configure(channel, policy string, acceptPush bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return inactive
	}
	if m.checking || m.installing {
		return busy
	}
	if !validChannel(channel) || !validPolicy(policy) {
		return errors.New("无效的更新通道或更新方式")
	}
	p := m.prefs
	changed := channel != p.Channel
	p.Channel, p.Policy, p.AcceptPush = channel, policy, acceptPush
	if err := m.saveLocked(p); err != nil {
		return err
	}
	if changed {
		m.lastCheck = 0
		m.offer = nil
		if m.ready {
			m.problem = ""
		}
	}
	m.restoreOfferLocked()
	return nil
}
func (m *Manager) Defer(hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return inactive
	}
	if m.checking || m.installing {
		return busy
	}
	if !m.visibleLocked() || m.offer.Hash != hash {
		return errors.New("当前可用版本已变化，请刷新页面")
	}
	p := m.prefs
	p.DeferredByChannel = map[string]string{}
	for k, v := range m.prefs.DeferredByChannel {
		p.DeferredByChannel[k] = v
	}
	p.DeferredByChannel[m.prefs.Channel] = hash
	return m.saveLocked(p)
}
func (m *Manager) acceptLocked(r release) error {
	prior := m.prefs.Highest[r.Channel]
	switch {
	case prior.Build > 0 && (r.Build < prior.Build || compareVersion(r.Version, prior.Version) < 0 || r.Published < prior.Published ||
		(r.Version == prior.Version) != (r.Hash == prior.Hash) || (r.Build == prior.Build) != (r.Version == prior.Version)):
		return errors.New("发布信息倒退或同版本内容发生变化，已阻止更新")
	case r.Minimum > Build:
		return errors.New("需要先升级到兼容的基础版本，此更新不会自动安装")
	case (r.Build > Build) != (compareVersion(r.Version, Version) > 0):
		return errors.New("版本与构建号的顺序不匹配，已停止更新")
	}
	p := m.prefs
	p.Highest = map[string]checkpoint{}
	p.Accepted = map[string]envelope{}
	for k, v := range m.prefs.Highest {
		p.Highest[k] = v
	}
	for k, v := range m.prefs.Accepted {
		p.Accepted[k] = v
	}
	p.Highest[r.Channel] = checkpoint{Version: r.Version, Build: r.Build, Hash: r.Hash, Published: r.Published}
	p.Accepted[r.Channel] = r.Signed
	if err := m.saveLocked(p); err != nil {
		return err
	}
	m.problem = ""
	m.lastCheck = time.Now().Unix()
	if r.Build > Build {
		m.offer = &r
	} else {
		m.offer = nil
	}
	return nil
}
func (m *Manager) Check(ctx context.Context, scheduled bool) error {
	m.mu.Lock()
	if !m.ready {
		m.mu.Unlock()
		return inactive
	}
	if scheduled && m.prefs.Policy == "manual" {
		m.mu.Unlock()
		return nil
	}
	if m.installing || m.checking {
		m.mu.Unlock()
		return busy
	}
	channel := m.prefs.Channel
	m.checking = true
	m.mu.Unlock()
	r, err := m.config.latest(ctx, channel)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshLocked()
	m.checking = false
	m.lastCheck = time.Now().Unix()
	if !m.ready {
		return inactive
	}
	if err == nil {
		err = m.acceptLocked(r)
	}
	if err != nil {
		m.offer = nil
		m.problem = err.Error()
		return err
	}
	if scheduled && m.prefs.Policy == "auto" && m.visibleLocked() && !m.skippedLocked(r.entry()) {
		m.installLocked(r)
	}
	return nil
}
func (m *Manager) Install(build int64, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready {
		return inactive
	}
	if m.installing || m.checking {
		return busy
	}
	if !m.visibleLocked() || m.offer.Build != build || m.offer.Hash != hash {
		return errors.New("请先检查更新并确认当前版本")
	}
	m.installLocked(*m.offer)
	return nil
}
func (m *Manager) installLocked(r release) {
	m.installing = true
	m.problem = ""
	go func() {
		err := m.config.stage(m.ctx, r)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.ctx.Err() != nil {
			return
		}
		if err != nil {
			m.installing = false
			m.problem = err.Error()
			return
		}
		close(m.restart)
	}()
}
