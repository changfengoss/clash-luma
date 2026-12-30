package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type restoreTicket struct {
	token  string
	digest [32]byte
	until  time.Time
}
type conflict struct {
	Name    string `json:"name"`
	Local   string `json:"local,omitempty"`
	Matches int    `json:"matches"`
	Changed bool   `json:"changed,omitempty"`
	Stars   int    `json:"stars"`
	Rules   int    `json:"rules"`
}

func identity(p Profile) string {
	if p.URL != "" {
		return "r:" + p.URL
	}
	return "l:" + p.YAML
}
func unionLocal(local, added Profile) Profile {
	local.Favorites = slices.Clone(local.Favorites)
	for _, name := range added.Favorites {
		if !slices.Contains(local.Favorites, name) {
			local.Favorites = append(local.Favorites, name)
		}
	}
	labels := maps.Clone(added.Labels)
	if labels == nil {
		labels = map[string]nodeLabel{}
	}
	maps.Copy(labels, local.Labels)
	local.Labels = labels
	local.Policy.Extra = slices.Clone(local.Policy.Extra)
	for _, r := range added.Policy.Extra {
		if !slices.ContainsFunc(local.Policy.Extra, func(v customRule) bool { return r.Text == v.Text }) {
			local.Policy.Extra = append(local.Policy.Extra, r)
		}
	}
	local.Policy.Sets = slices.Clone(local.Policy.Sets)
	for _, set := range added.Policy.Sets {
		if !slices.ContainsFunc(local.Policy.Sets, func(v localSet) bool { return set.Name == v.Name }) {
			local.Policy.Sets = append(local.Policy.Sets, set)
		}
	}
	return local
}

// Compare the portable representation. Empty optional slices are omitted
// from a backup even when the running editor has materialized them.
// Ignore bookkeeping fields which restore always replaces or retains locally.
func sameSettings(a, b Profile) bool {
	if a.YAML != b.YAML {
		return false
	}
	normalize := func(p Profile) ([]byte, error) {
		p.YAML, p.ID = "", ""
		p.Updated, p.Revision, p.Usage = 0, 0, nil
		return json.Marshal(p)
	}
	left, err := normalize(a)
	if err != nil {
		return false
	}
	defer clear(left)
	right, err := normalize(b)
	defer clear(right)
	return err == nil && bytes.Equal(left, right)
}

// Match remote sources by exact URL, local files by exact content. Profile
// display names and foreign IDs are deliberately not identity keys.
func (e *Engine) restoreData(r Request, data portable) (any, error) {
	index := map[string][]int{}
	for i, p := range e.profiles.Entries {
		key := identity(p)
		index[key] = append(index[key], i)
	}
	if r.Action == "previewBackup" {
		rows := make([]conflict, 0, len(data.Entries))
		names := make([]string, 0, len(data.Entries))
		repeated := false
		input := map[string]bool{}
		for _, p := range data.Entries {
			key := identity(p)
			if input[key] {
				repeated = true
			}
			input[key] = true
			matches := index[key]
			row := conflict{Name: p.Name, Matches: len(matches), Stars: len(p.Favorites), Rules: len(p.Policy.Extra)}
			if len(matches) == 1 {
				local := e.profiles.Entries[matches[0]]
				row.Local = local.Name
				row.Changed = !sameSettings(local, p)
			}
			rows = append(rows, row)
			names = append(names, p.Name)
		}
		e.restorePreview = &restoreTicket{newID(), sha256.Sum256([]byte(r.Value)), time.Now().Add(5 * time.Minute)}
		return map[string]any{"names": names, "rows": rows, "token": e.restorePreview.token, "repeated": repeated}, nil
	}
	if !r.Enabled {
		return nil, errors.New("请先确认恢复")
	}
	switch r.Strategy {
	case "", "append", "skip", "merge", "replace":
	default:
		return nil, errChangedCatalog
	}
	if r.Strategy != "" || r.Token != "" {
		t := e.restorePreview
		if t == nil || t.token != r.Token || t.digest != sha256.Sum256([]byte(r.Value)) || !time.Now().Before(t.until) {
			return nil, errors.New("预览已过期或配置已变化，请重新预览")
		}
	}
	c := e.profiles
	c.Entries = slices.Clone(c.Entries)
	c.Folders = slices.Clone(c.Folders)
	remap := map[string]string{}
	for _, f := range data.Folders {
		remap[f.ID] = importFolder(&c.Folders, f)
	}
	var replaced []string
	seen := map[string]bool{}
	for _, p := range data.Entries {
		key := identity(p)
		p.Folder = remap[p.Folder]
		matched := index[key]
		current := p.ID == data.Current
		if r.Strategy == "skip" && (len(matched) > 0 || seen[key]) {
			continue
		}
		update := r.Strategy == "merge" || r.Strategy == "replace"
		if update && (len(matched) > 1 || seen[key]) {
			return nil, errors.New("存在多份同源配置，请改用追加或跳过重复")
		}
		seen[key] = true
		idx := -1
		if update && len(matched) == 1 {
			idx = matched[0]
			old := c.Entries[idx]
			if r.Strategy == "merge" {
				p = unionLocal(old, p)
			} else {
				if old.URL != "" && old.YAML != p.YAML {
					raw, err := old.prepare(e.mobile)
					if err != nil {
						return nil, err
					}
					if err := c.remember(old, len(raw.Proxy)); err != nil {
						return nil, err
					}
				}
				p.Usage = old.Usage
				c.GeoAuto = maps.Clone(c.GeoAuto)
				delete(c.GeoAuto, old.ID)
				replaced = append(replaced, old.ID)
			}
			p.ID = old.ID
			p.Revision = old.Revision + 1
		} else {
			p.ID = newID()
			p.Revision = 1
		}
		if p.Inbox && hasInbox(c.Entries, p.Folder, p.ID) {
			p.Inbox = false
		}
		if e.shared != nil {
			p.Hours = 0
			p.Policy.Sets = slices.Clone(p.Policy.Sets)
			for i := range p.Policy.Sets {
				p.Policy.Sets[i].Hours = 0
			}
		}
		if !p.validExtras() {
			return nil, errCoreConfig
		}
		cfg, err := e.prepareChange(&p, false)
		if err != nil {
			return nil, errors.New("备份中有无效配置，未导入任何内容")
		}
		release(cfg)
		if idx < 0 {
			c.Entries = append(c.Entries, p)
		} else {
			c.Entries[idx] = p
		}
		if current && (r.Strategy == "" || r.Strategy == "append") {
			c.Current = p.ID
		}
	}
	if err := e.commit(c); err != nil {
		return nil, err
	}
	for _, id := range replaced {
		e.clearFailure(id)
	}
	e.events.add("info", "客户端", "已恢复加密备份")
	return e.state(c.active()), nil
}

// Local opt-in rotation. The passphrase never enters the settings file.
// No background service is started. Stopping the process disarms the timer.
type archiveSchedule struct {
	password []byte
	timer    *time.Timer
}
type archiveInfo struct {
	Key   string `json:"key"`
	Saved int64  `json:"saved"`
}

var autoSlots = []string{"daily-1.luma", "daily-2.luma", "daily-3.luma"}

func (e *Engine) archiveDir() string { return filepath.Join(e.dir, "backups", "daily") }
func (e *Engine) archives() []archiveInfo {
	list := []archiveInfo{}
	for _, name := range autoSlots {
		info, err := os.Lstat(filepath.Join(e.archiveDir(), name))
		if err == nil && info.Mode().IsRegular() {
			list = append(list, archiveInfo{name, info.ModTime().UnixMilli()})
		}
	}
	slices.SortFunc(list, func(a, b archiveInfo) int {
		if a.Saved > b.Saved {
			return -1
		}
		if a.Saved < b.Saved {
			return 1
		}
		return 0
	})
	return list
}
func (e *Engine) readArchive(key string) (string, error) {
	bad := errors.New("无法读取本机自动备份")
	if !slices.Contains(autoSlots, key) {
		return "", bad
	}
	path := filepath.Join(e.archiveDir(), key)
	if f, err := os.Lstat(path); err != nil || !f.Mode().IsRegular() || f.Size() > 11<<20 {
		return "", bad
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", bad
	}
	return string(b), nil
}
func (e *Engine) rotateArchive(password string) error {
	encoded, err := encodeBackup(e.profiles.portable(), password)
	if err != nil {
		return err
	}
	if os.MkdirAll(e.archiveDir(), 0700) != nil {
		return errors.New("无法创建备份目录")
	}
	list := e.archives()
	name := autoSlots[0]
	for _, slot := range autoSlots {
		if !slices.ContainsFunc(list, func(item archiveInfo) bool { return item.Key == slot }) {
			name = slot
			break
		}
	}
	if len(list) == len(autoSlots) {
		name = list[len(list)-1].Key
	}
	return writeData(e.archiveDir(), name, []byte(encoded))
}
func (e *Engine) disarmArchive() {
	if s := e.autoArchive; s != nil {
		s.timer.Stop()
		clear(s.password)
		e.autoArchive = nil
	}
}
func (e *Engine) archiveAction(r Request, p Profile) (any, error) {
	if r.Action == "archiveList" {
		return e.archives(), nil
	}
	if !r.Enabled {
		e.disarmArchive()
		return e.state(p), nil
	}
	if !validPassword(r.Password) {
		return nil, errors.New("备份密码至少需要 8 个字符，最长 1024 字节")
	}
	if err := e.rotateArchive(r.Password); err != nil {
		return nil, err
	}
	e.disarmArchive()
	s := &archiveSchedule{password: []byte(r.Password)}
	e.autoArchive = s
	const interval = 24 * time.Hour
	s.timer = time.AfterFunc(interval, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.autoArchive != s {
			return
		}
		if (e.shared != nil && e.syncCatalog() != nil) || e.rotateArchive(string(s.password)) != nil {
			e.events.add("warn", "客户端", "自动备份失败，保留之前的副本")
		}
		s.timer.Reset(interval)
	})
	return e.state(p), nil
}
