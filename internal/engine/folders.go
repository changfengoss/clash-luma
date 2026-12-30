package engine

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Folders only organize the library. They are never mihomo groups or filesystem paths.
type profileFolder struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Pinned    bool   `json:"pinned,omitempty"`
	Collapsed bool   `json:"collapsed,omitempty"`
}

var errFolder = errors.New("分组已变化，请重新选择")
var errFolderName = errors.New("请使用 1 至 40 个字符的分组名称")
var errDuplicateFolder = errors.New("分组名称已存在")

func folderIndex(folders []profileFolder, id string) int {
	return slices.IndexFunc(folders, func(f profileFolder) bool { return f.ID == id })
}
func validFolderName(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 40 && strings.IndexFunc(s, unicode.IsControl) < 0 &&
		s != "未分组" && !strings.EqualFold(s, "Ungrouped")
}
func validFolders(folders []profileFolder, entries []Profile) bool {
	ids, names, inboxes := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range folders {
		if f.ID == "" || len(f.ID) > 64 || ids[f.ID] || !validFolderName(f.Name) || names[strings.ToLower(f.Name)] {
			return false
		}
		ids[f.ID], names[strings.ToLower(f.Name)] = true, true
	}
	for _, p := range entries {
		if p.Folder != "" && !ids[p.Folder] {
			return false
		}
		if p.Inbox {
			if p.Folder == "" || p.URL != "" || inboxes[p.Folder] {
				return false
			}
			inboxes[p.Folder] = true
		}
	}
	return true
}

// Resolve by name across independent libraries, never by a foreign ID alone.
func importFolder(dst *[]profileFolder, src profileFolder) string {
	for _, f := range *dst {
		if strings.EqualFold(f.Name, src.Name) {
			return f.ID
		}
	}
	src.ID = newID()
	*dst = append(*dst, src)
	return src.ID
}
func folderName(folders []profileFolder, id string) string {
	if i := folderIndex(folders, id); i >= 0 {
		return folders[i].Name
	}
	return ""
}
func hasInbox(entries []Profile, folder, except string) bool {
	return slices.ContainsFunc(entries, func(p Profile) bool { return p.Inbox && p.Folder == folder && p.ID != except })
}
func (c *catalog) revealFolder(id string) {
	if i := folderIndex(c.Folders, id); i >= 0 && c.Folders[i].Collapsed {
		c.Folders = slices.Clone(c.Folders)
		c.Folders[i].Collapsed = false
	}
	if id == "" {
		c.LooseClosed = false
	}
}

// Folder probe labels include the profile's position in the catalog.
func sameFolderSources(before, after []Profile, id string) bool {
	for i := 0; i < max(len(before), len(after)); i++ {
		if (i >= len(before) || before[i].Folder != id) && (i >= len(after) || after[i].Folder != id) {
			continue
		}
		if i >= len(before) || i >= len(after) {
			return false
		}
		a, b := before[i], after[i]
		if a.Folder != b.Folder || a.ID != b.ID || a.Name != b.Name || a.YAML != b.YAML {
			return false
		}
	}
	return true
}

func (e *Engine) changeFolder(r Request) (any, error) {
	c := e.profiles
	c.Folders = slices.Clone(c.Folders)
	i := folderIndex(c.Folders, r.Folder)
	if r.Folder != "" && i < 0 {
		return nil, errFolder
	}
	switch r.Strategy {
	case "create", "rename":
		name := strings.TrimSpace(r.Value)
		if !validFolderName(name) {
			return nil, errFolderName
		}
		for j, f := range c.Folders {
			if (r.Strategy == "create" || j != i) && strings.EqualFold(f.Name, name) {
				return nil, errDuplicateFolder
			}
		}
		if r.Strategy == "create" {
			r.Folder = newID()
			c.Folders = append(c.Folders, profileFolder{ID: r.Folder, Name: name})
			if len(r.Names) > 0 {
				c.Entries = slices.Clone(c.Entries)
				for _, id := range r.Names {
					idx := c.index(id)
					if id == "" || idx < 0 {
						return nil, errChangedCatalog
					}
					c.Entries[idx].Folder = r.Folder
					c.Entries[idx].Inbox = false
				}
			}
		} else if i >= 0 {
			c.Folders[i].Name = name
		} else {
			return nil, errFolder
		}
	case "collapse":
		if i < 0 {
			c.LooseClosed = r.Enabled
		} else {
			c.Folders[i].Collapsed = r.Enabled
		}
	case "move":
		if len(r.Names) == 0 {
			return nil, errChangedCatalog
		}
		c.Entries = slices.Clone(c.Entries)
		for _, id := range r.Names {
			idx := c.index(id)
			if id == "" || idx < 0 {
				return nil, errChangedCatalog
			}
			p := &c.Entries[idx]
			p.Folder = r.Folder
			if p.Inbox && (r.Folder == "" || hasInbox(c.Entries, r.Folder, p.ID)) {
				p.Inbox = false
			}
		}
		c.revealFolder(r.Folder)
	case "pin", "up", "down", "delete":
		if i < 0 {
			return nil, errFolder
		}
		switch r.Strategy {
		case "pin":
			c.Folders[i].Pinned = r.Enabled
		case "up", "down":
			step := 1
			if r.Strategy == "up" {
				step = -1
			}
			for j := i + step; j >= 0 && j < len(c.Folders); j += step {
				if c.Folders[j].Pinned == c.Folders[i].Pinned {
					c.Folders[j], c.Folders[i] = c.Folders[i], c.Folders[j]
					break
				}
			}
		case "delete":
			c.Folders = slices.Delete(c.Folders, i, i+1)
			c.Entries = slices.Clone(c.Entries)
			for j, p := range c.Entries {
				if p.Folder == r.Folder {
					c.Entries[j].Folder = ""
					c.Entries[j].Inbox = false
				}
			}
			c.LooseClosed = false
		}
	default:
		return nil, errFolder
	}
	if err := e.commit(c); err != nil {
		return nil, err
	}
	return e.state(c.active()), nil
}

// The first standalone import creates a local destination, subsequent imports
// use the normal revision-checked append path. Never infer ownership from a name.
func (e *Engine) createInbox(r Request) (any, error) {
	if folderIndex(e.profiles.Folders, r.Folder) < 0 || hasInbox(e.profiles.Entries, r.Folder, "") {
		return nil, errFolder
	}
	if _, err := independentNodes(r.Value); err != nil {
		return nil, err
	}
	preview := importPreview{YAML: r.Value}
	if err := e.classifyNodes(&preview); err != nil {
		return nil, err
	}
	name := "本地节点"
	if r.Target == "en" {
		name = "Local nodes"
	}
	return e.changeProfile(Request{Action: "add", Folder: r.Folder, inbox: true, Profile: Profile{Name: name, Port: e.profiles.active().Port, YAML: preview.YAML}})
}

// Return profile IDs only. No provider access, URLs, credentials or YAML in replies.
func (e *Engine) searchProfiles(query string) []string {
	e.mu.Lock()
	items := slices.Clone(e.profiles.Entries)
	e.mu.Unlock()
	query = strings.ToLower(strings.TrimSpace(query))
	out := []string{}
	if query == "" {
		return out
	}
	for _, p := range items {
		var doc struct {
			Proxies []struct {
				Name string `yaml:"name"`
			} `yaml:"proxies"`
		}
		if yaml.Unmarshal([]byte(p.YAML), &doc) != nil {
			continue
		}
		for _, node := range doc.Proxies {
			if strings.Contains(strings.ToLower(node.Name), query) {
				out = append(out, p.ID)
				break
			}
		}
	}
	return out
}

func (c catalog) portable() portable {
	return portable{Entries: c.Entries, Current: c.Current, Folders: c.Folders}
}

// WebDAV transfers membership with the selected profile. Never rename a
// destination folder that may also contain profiles the user chose to skip.
func syncFolder(p *Profile, src []profileFolder, dst *[]profileFolder, entries []Profile) {
	if i := folderIndex(src, p.Folder); i >= 0 {
		f := src[i]
		f.Collapsed = false
		p.Folder = importFolder(dst, f)
		if p.Inbox && hasInbox(entries, p.Folder, p.ID) {
			p.Inbox = false
		}
	}
}
