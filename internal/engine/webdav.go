package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// A single encrypted .luma document in an existing collection. Neither
// server credentials nor the encryption passphrase are catalog fields.
const davFile = "Luma-sync.luma"
const davLimit = 11 << 20

type davInput struct {
	Directory string `json:"directory"`
	User      string `json:"user"`
	Secret    string `json:"secret"`
}
type davRemote struct {
	davInput
	directory string
	account   string
	client    http.Client
}
type davDocument struct {
	encoded, tag string
	exists       bool
}

func (d davDocument) writable() bool {
	if !d.exists {
		return true
	}
	// RFC 9110 If-Match needs a strong, single entity tag.
	t := d.tag
	if len(t) < 2 || len(t) > 1024 || t[0] != '"' || t[len(t)-1] != '"' {
		return false
	}
	for i := 1; i < len(t)-1; i++ {
		if t[i] < 0x21 || t[i] == 0x22 || t[i] == 0x7f {
			return false
		}
	}
	return true
}

type davTicket struct {
	token, account, digest, tag string
	until                       time.Time
}
type davLink struct {
	Peer string `json:"peer"`
	Hash string `json:"hash"`
}
type davBase struct {
	Account  string             `json:"account"`
	Saved    int64              `json:"saved"`
	Document string             `json:"document"`
	Links    map[string]davLink `json:"links"`
}
type davRow struct {
	LocalFolder  string `json:"localFolder,omitempty"`
	RemoteFolder string `json:"remoteFolder,omitempty"`
	Name         string `json:"name"`
	Remote       string `json:"remote,omitempty"`
	Status       string `json:"status"`
	LocalRules   int    `json:"localRules"`
	RemoteRules  int    `json:"remoteRules"`
	LocalStars   int    `json:"localStars"`
	RemoteStars  int    `json:"remoteStars"`
	local, peer  int
}

var errDavChanged = errors.New("云端文件已变化，请重新对比")
var errDavStale = errors.New("本地配置或同步预览已变化，请重新对比")
var errDavNetwork = errors.New("无法连接 WebDAV，请检查网络、证书和目录地址")
var errDavWrite = errors.New("无法确认云端写入结果，本机未修改，请重新对比")
var errDavReadOnly = errors.New("服务器未提供强 ETag，仅支持下载")
var errDavChoice = errors.New("同步选择无效，请重新对比")

func davHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
func (e *Engine) remoteDAV(input davInput) (*davRemote, error) {
	raw := strings.TrimSpace(input.Directory)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || strings.ContainsAny(raw, "?#") || strings.Contains(u.Path, "\\") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return nil, errors.New("请输入不含账号、查询参数和片段的 HTTPS 目录地址")
	}
	if input.User == "" || input.Secret == "" || len(input.User) > 512 || len(input.Secret) > 4096 || strings.Contains(input.User, ":") || strings.IndexFunc(input.User+input.Secret, unicode.IsControl) >= 0 {
		return nil, errors.New("请输入 WebDAV 用户名和应用密码")
	}
	dir := strings.TrimRight(u.String(), "/") + "/"
	d := &davRemote{davInput: input, directory: dir, account: davHash(dir + "\x00" + input.User)}
	d.client = http.Client{Transport: e.davTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if d.client.Transport == nil {
		d.client.Transport = &http.Transport{DisableCompression: true, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 25 * time.Second, IdleConnTimeout: 10 * time.Second}
	}
	return d, nil
}

func (d *davRemote) request(ctx context.Context, method string, doc davDocument, body string) (davDocument, error) {
	dest := d.directory + davFile
	if method == "PROPFIND" {
		dest = d.directory
		body = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`
	}
	req, err := http.NewRequestWithContext(ctx, method, dest, strings.NewReader(body))
	if err != nil {
		return davDocument{}, errDavNetwork
	}
	req.SetBasicAuth(d.User, d.Secret)
	req.Header.Set("Cache-Control", "no-cache, no-store")
	req.Header.Set("User-Agent", "Luma-WebDAV")
	switch method {
	case "PROPFIND":
		req.Header.Set("Depth", "0")
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	case "PUT":
		if !doc.writable() {
			return davDocument{}, errDavReadOnly
		}
		if doc.exists {
			req.Header.Set("If-Match", doc.tag)
		} else {
			req.Header.Set("If-None-Match", "*")
		}
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := d.client.Do(req)
	if err != nil {
		if method == "PUT" {
			return davDocument{}, errDavWrite
		}
		return davDocument{}, errDavNetwork
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return davDocument{}, errors.New("WebDAV 认证失败或目录权限不足")
	case 404:
		if method == "GET" {
			return davDocument{}, nil
		}
		return davDocument{}, errors.New("请先在 WebDAV 中创建同步目录")
	case 412:
		return davDocument{}, errDavChanged
	case 409, 423:
		return davDocument{}, errors.New("目录不存在或文件已锁定")
	case 507:
		return davDocument{}, errors.New("WebDAV 剩余空间不足")
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return davDocument{}, errors.New("WebDAV 不跟随重定向，请填写最终目录地址")
	}
	switch method {
	case "PROPFIND":
		if res.StatusCode == 207 {
			return davDocument{}, nil
		}
	case "GET":
		if res.StatusCode != 200 {
			break
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, davLimit+1))
		if err != nil {
			return davDocument{}, errDavNetwork
		}
		if len(raw) > davLimit || !strings.HasPrefix(string(raw), backupHeader) {
			return davDocument{}, errors.New("云端文件格式错误或超过 11 MiB")
		}
		tag := ""
		if len(res.Header.Values("ETag")) == 1 {
			tag = res.Header.Get("ETag")
		}
		return davDocument{string(raw), tag, true}, nil
	case "PUT":
		if res.StatusCode == 201 || res.StatusCode == 200 || res.StatusCode == 204 {
			return davDocument{}, nil
		}
	}
	return davDocument{}, errors.New("WebDAV 请求失败，请检查服务器支持和文件权限")
}

// Strip device and runtime state. Rule set contents are shared, their
// refresh timers remain local. Provider quota and node counters never travel.
func davProfile(p Profile) Profile {
	p.Revision, p.Updated, p.Usage, p.Hours, p.Port = 0, 0, nil, 0, 7890
	p.Policy.Sets = slices.Clone(p.Policy.Sets)
	for i := range p.Policy.Sets {
		p.Policy.Sets[i].Hours = 0
		p.Policy.Sets[i].Updated = 0
	}
	return p
}
func davFingerprint(p Profile, folders []profileFolder) string {
	p.Folder = folderName(folders, p.Folder)
	p = davProfile(p)
	p.ID = ""
	raw, _ := json.Marshal(p)
	defer clear(raw)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func davRows(c catalog, remote portable, account string) ([]davRow, int64) {
	var base davBase
	if c.DAV != nil && c.DAV.Account == account {
		base = *c.DAV
	}
	byID := map[string]int{}
	bySource := map[string][]int{}
	counts := map[string]int{}
	for j, p := range remote.Entries {
		byID[p.ID] = j
		key := identity(p)
		bySource[key] = append(bySource[key], j)
	}
	for _, p := range c.Entries {
		counts[identity(p)]++
	}
	used := map[int]bool{}
	rows := []davRow{}
	for i, p := range c.Entries {
		row := davRow{LocalFolder: folderName(c.Folders, p.Folder), Name: p.Name, Status: "localOnly", local: i, peer: -1, LocalRules: len(p.Policy.Extra), LocalStars: len(p.Favorites)}
		key := identity(p)
		link := base.Links[p.ID]
		if j, ok := byID[link.Peer]; ok && p.URL == remote.Entries[j].URL {
			row.peer = j
		} else if len(bySource[key]) == 1 && counts[key] == 1 {
			row.peer = bySource[key][0]
		} else if len(bySource[key]) > 1 || counts[key] > 1 {
			row.Status = "duplicate"
		}
		if row.peer >= 0 {
			j := row.peer
			q := remote.Entries[j]
			row.Remote = q.Name
			row.RemoteFolder = folderName(remote.Folders, q.Folder)
			row.RemoteStars = len(q.Favorites)
			row.RemoteRules = len(q.Policy.Extra)
			a, b := davFingerprint(p, c.Folders), davFingerprint(q, remote.Folders)
			switch {
			case used[j] || counts[key] > 1 || len(bySource[identity(q)]) > 1:
				row.Status = "duplicate"
			case a == b:
				row.Status = "same"
			case link.Peer == q.ID && link.Hash == a:
				row.Status = "remoteChanged"
			case link.Peer == q.ID && link.Hash == b:
				row.Status = "localChanged"
			default:
				row.Status = "conflict"
			}
			used[j] = true
		}
		rows = append(rows, row)
	}
	for j, p := range remote.Entries {
		if used[j] {
			continue
		}
		status := "remoteOnly"
		if counts[identity(p)] > 0 || len(bySource[identity(p)]) > 1 {
			status = "duplicate"
		}
		rows = append(rows, davRow{RemoteFolder: folderName(remote.Folders, p.Folder), Remote: p.Name, Status: status, local: -1, peer: j, RemoteRules: len(p.Policy.Extra), RemoteStars: len(p.Favorites)})
	}
	return rows, base.Saved
}

func localizeDAV(p Profile, old *Profile) Profile {
	p = davProfile(p)
	p.ID = newID()
	p.Revision = 1
	if old == nil {
		return p
	}
	p.ID, p.Revision, p.Port, p.Hours, p.Usage, p.Updated = old.ID, old.Revision+1, old.Port, old.Hours, old.Usage, old.Updated
	for i, v := range p.Policy.Sets {
		for _, prev := range old.Policy.Sets {
			if prev.Name == v.Name && prev.URL == v.URL {
				p.Policy.Sets[i].Hours = prev.Hours
				p.Policy.Sets[i].Updated = prev.Updated
				break
			}
		}
	}
	return p
}

type davPlan struct {
	c             catalog
	cloud         portable
	send, receive int
	replaced      []string
}

func (e *Engine) planDAV(data portable, rows []davRow, choices []string, account string) (davPlan, error) {
	plan := davPlan{c: e.profiles, cloud: data}
	if len(choices) != len(rows) {
		return plan, errDavChoice
	}
	plan.c.Entries = slices.Clone(plan.c.Entries)
	plan.c.Folders = slices.Clone(plan.c.Folders)
	plan.cloud.Folders = slices.Clone(plan.cloud.Folders)
	plan.cloud.Entries = slices.Clone(plan.cloud.Entries)
	base := &davBase{Account: account, Links: map[string]davLink{}}
	old := plan.c.DAV
	plan.c.DAV = base
	for i, row := range rows {
		var p, q Profile
		li, ri := row.local, row.peer
		if li >= 0 {
			p = plan.c.Entries[li]
		}
		if ri >= 0 {
			q = plan.cloud.Entries[ri]
		}
		choice := choices[i]
		if choice == "skip" {
			if row.Status == "same" {
				base.Links[p.ID] = davLink{q.ID, davFingerprint(p, plan.c.Folders)}
			} else if li >= 0 && ri >= 0 && old != nil && old.Account == account && old.Links[p.ID].Peer == q.ID {
				base.Links[p.ID] = old.Links[p.ID]
			}
			continue
		}
		if row.Status == "duplicate" || row.Status == "same" {
			return plan, errDavChoice
		}
		if choice != "push" && choice != "pull" && choice != "merge" {
			return plan, errDavChoice
		}
		if (choice != "pull" && li < 0) || (choice != "push" && ri < 0) {
			return plan, errDavChoice
		}
		if choice == "merge" {
			peerID := q.ID
			q = unionLocal(p, q)
			q.ID = peerID
		}
		if choice != "push" {
			if e.active != nil {
				return plan, errors.New("请先断开代理或 VPN，再下载或合并配置")
			}
			var prev *Profile
			if li >= 0 {
				prev = &plan.c.Entries[li]
				if prev.URL != "" && prev.YAML != q.YAML {
					raw, err := prev.prepare(e.mobile)
					if err != nil {
						return plan, err
					}
					if err = plan.c.remember(*prev, len(raw.Proxy)); err != nil {
						return plan, err
					}
					plan.replaced = append(plan.replaced, prev.ID)
				}
			}
			p = localizeDAV(q, prev)
			if choice == "pull" {
				syncFolder(&p, data.Folders, &plan.c.Folders, plan.c.Entries)
			}
			if !p.validExtras() {
				return plan, errCoreConfig
			}
			cfg, err := e.prepareChange(&p, false)
			if err != nil {
				return plan, errors.New("所选配置未通过本机校验，未同步任何内容")
			}
			release(cfg)
			if li < 0 {
				plan.c.Entries = append(plan.c.Entries, p)
			} else {
				if prev.YAML != p.YAML {
					plan.c.setMix(p.ID, nil)
				}
				plan.c.Entries[li] = p
			}
			plan.receive++
		}
		if choice != "pull" {
			peer := q.ID
			if ri < 0 {
				peer = newID()
			}
			q = davProfile(p)
			q.ID = peer
			syncFolder(&q, plan.c.Folders, &plan.cloud.Folders, plan.cloud.Entries)
			if ri < 0 {
				plan.cloud.Entries = append(plan.cloud.Entries, q)
			} else {
				plan.cloud.Entries[ri] = q
			}
			if plan.cloud.Current == "" {
				plan.cloud.Current = peer
			}
			plan.send++
		}
		base.Links[p.ID] = davLink{q.ID, davFingerprint(q, plan.cloud.Folders)}
	}
	return plan, nil
}

func (e *Engine) webDAV(r Request) (any, error) {
	if !e.davMu.TryLock() {
		return nil, errors.New("已有 WebDAV 请求正在执行")
	}
	defer e.davMu.Unlock()
	d, err := e.remoteDAV(r.DAV)
	if err != nil {
		return nil, err
	}
	defer d.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if r.Action == "davTest" {
		_, err = d.request(ctx, "PROPFIND", davDocument{}, "")
		return map[string]bool{"ok": err == nil}, err
	}
	if r.Action != "davStatus" && (!validPassword(r.Password) || r.Password == r.DAV.Secret) {
		return nil, errors.New("请设置独立的同步密码，至少 8 个字符，不能与应用密码相同")
	}
	e.mu.Lock()
	serial := e.davSerial
	ticket := e.davPreview
	if r.Action == "davApply" {
		if !r.Enabled || ticket == nil || ticket.token != r.Token || ticket.account != d.account || time.Now().After(ticket.until) {
			e.mu.Unlock()
			return nil, errDavStale
		}
		e.davPreview = nil
	} else if r.Action == "davCompare" {
		e.davPreview = nil
	}
	e.mu.Unlock()
	doc, err := d.request(ctx, "GET", davDocument{}, "")
	if err != nil {
		return nil, err
	}
	digest := davHash(doc.encoded)
	if r.Action == "davStatus" {
		e.mu.Lock()
		defer e.mu.Unlock()
		b := e.profiles.DAV
		if b == nil || b.Account != d.account {
			return nil, errDavStale
		}
		return map[string]bool{"changed": b.Document != digest, "exists": doc.exists}, nil
	}
	if r.Action == "davApply" && (digest != ticket.digest || doc.tag != ticket.tag) {
		return nil, errDavChanged
	}
	var data portable
	if doc.exists {
		data, err = decodeBackup(doc.encoded, r.Password)
		if err != nil {
			return nil, errors.New("云端文件无法解密，请检查同步密码和文件完整性")
		}
	}
	e.mu.Lock()
	if serial != e.davSerial {
		e.mu.Unlock()
		return nil, errDavStale
	}
	rows, last := davRows(e.profiles, data, d.account)
	if r.Action == "davCompare" {
		token := newID()
		e.davPreview = &davTicket{token, d.account, digest, doc.tag, time.Now().Add(5 * time.Minute)}
		e.mu.Unlock()
		return map[string]any{"rows": rows, "last": last, "token": token, "exists": doc.exists, "writable": doc.writable()}, nil
	}
	plan, err := func() (davPlan, error) {
		defer e.mu.Unlock()
		return e.planDAV(data, rows, r.Choices, d.account)
	}()
	if err != nil {
		return nil, err
	}
	if plan.send > 0 {
		if !validPortable(plan.cloud) {
			return nil, errDavChoice
		}
		if !doc.writable() {
			return nil, errDavReadOnly
		}
		encoded, err := encodeBackup(plan.cloud, r.Password)
		if err != nil {
			return nil, err
		}
		e.mu.Lock()
		changed := serial != e.davSerial
		e.mu.Unlock()
		if changed {
			return nil, errDavStale
		}
		if _, err = d.request(ctx, "PUT", doc, encoded); err != nil {
			return nil, err
		}
		after, err := d.request(ctx, "GET", davDocument{}, "")
		if err != nil || after.encoded != encoded {
			return nil, errDavWrite
		}
		digest = davHash(encoded)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	err = errDavStale
	if serial == e.davSerial && (plan.receive == 0 || e.active == nil) {
		plan.c.DAV.Document = digest
		plan.c.DAV.Saved = time.Now().UnixMilli()
		err = e.commit(plan.c)
	}
	if err != nil {
		if plan.send != 0 {
			return nil, errors.New("云端已写入，本机保存未完成，请重新对比")
		}
		return nil, err
	}
	for _, id := range plan.replaced {
		e.clearFailure(id)
	}
	e.events.add("info", "客户端", "WebDAV 同步完成")
	return map[string]any{"state": e.state(e.profiles.active()), "sent": plan.send, "received": plan.receive, "saved": plan.c.DAV.Saved}, nil
}
