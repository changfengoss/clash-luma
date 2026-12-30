package engine

import (
	"bytes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const (
	draftFile     = "editor-draft.bin"
	draftKeyFile  = "editor-key.json"
	draftHeader   = "LUMA-EDITOR-1\x00"
	draftLifetime = 24 * time.Hour
)

var errDraft = errors.New("草稿不可用，请检查系统密钥或删除旧草稿")
var errDraftConflict = errors.New("已有未恢复的草稿，请先恢复或删除")

// Not part of the catalog, event log, export or WebDAV data. Even on a
// desktop with a plaintext catalog the temporary file is always encrypted.
type editorDraft struct {
	ID        string    `json:"id,omitempty"`
	Revision  uint64    `json:"revision,omitempty"`
	Profile   Profile   `json:"profile"`
	LoadedURL string    `json:"loadedURL,omitempty"`
	Form      *nodeEdit `json:"form,omitempty"`
	Token     string    `json:"token"`
	Updated   int64     `json:"updated"`
	Detached  bool      `json:"detached,omitempty"`
}
type draftStorage struct {
	Mode    string `json:"mode"`
	Pending bool   `json:"pending"`
}

// Desktop users can opt into a separate key without migrating their catalog.
// Keys.Seal uses the platform key store. Never generate a plaintext fallback.
func (e *Engine) draftCipher(create bool) (cipher.AEAD, error) {
	if e.migrating {
		return nil, errDraft
	}
	if e.draftKey != nil {
		return e.draftKey, nil
	}
	keyFile := filepath.Join(e.dir, draftKeyFile)
	if !e.mobile && e.deviceKeys != nil {
		data, err := os.ReadFile(keyFile)
		var m deviceEnvelope
		switch {
		case err == nil:
			if json.Unmarshal(data, &m) != nil {
				return nil, errDraft
			}
		case !errors.Is(err, os.ErrNotExist):
			return nil, errDraft
		case e.vault != nil:
			return e.vault, nil
		case !create:
			return nil, errDraft
		default:
			key := make([]byte, 32)
			defer clear(key)
			rand.Read(key)
			m = deviceEnvelope{ID: newID(), Check: sha256.Sum256(key)}
			m.Wrapped, err = e.deviceKeys.Seal(m.ID, key)
			if err != nil || writeJSON(e.dir, draftKeyFile, m) != nil {
				return nil, errDraft
			}
		}
		aead, err := deviceCipher(m, e.deviceKeys)
		if err != nil {
			return nil, errDraft
		}
		e.draftKey = aead
		return aead, nil
	}
	if e.vault == nil {
		return nil, errDraft
	}
	return e.vault, nil
}

func (e *Engine) draftStatus() draftStorage {
	status := draftStorage{}
	if e.vault != nil {
		status.Mode = "on"
	} else if e.deviceKeys != nil {
		status.Mode = "optIn"
		if _, err := os.Lstat(filepath.Join(e.dir, draftKeyFile)); err == nil {
			status.Mode = "on"
		}
	}
	if status.Mode == "" {
		return status
	}
	path := filepath.Join(e.dir, draftFile)
	if f, err := os.Lstat(path); err == nil {
		if time.Since(f.ModTime()) >= draftLifetime && os.Remove(path) == nil {
			return status
		}
		status.Pending = true
	}
	return status
}

func (e *Engine) readDraft() (editorDraft, error) {
	var d editorDraft
	path := filepath.Join(e.dir, draftFile)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 7*MaxProfile {
		return d, errDraft
	}
	aead, err := e.draftCipher(false)
	if err != nil {
		return d, err
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte(draftHeader)) {
		return d, errDraft
	}
	data, err := aead.Open(nil, nil, b[len(draftHeader):], []byte(draftHeader+draftFile))
	if err != nil {
		return d, errDraft
	}
	defer clear(data)
	if json.Unmarshal(data, &d) != nil || d.Token == "" {
		return editorDraft{}, errDraft
	}
	if time.Since(time.Unix(d.Updated, 0)) >= draftLifetime {
		if os.Remove(path) != nil {
			return editorDraft{}, errDraft
		}
		return editorDraft{}, nil
	}
	return d, nil
}

func (e *Engine) draftAction(r Request) (any, error) {
	path := filepath.Join(e.dir, draftFile)
	if r.Action == "draftEnable" {
		if !r.Enabled {
			return nil, errDraft
		}
		if _, err := e.draftCipher(true); err != nil {
			return nil, err
		}
		return e.draftStatus(), nil
	}
	if r.Action == "draftDrop" && r.Enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, errDraft
		}
		return e.draftStatus(), nil
	}
	old, err := e.readDraft()
	if err != nil {
		return nil, err
	}
	if r.Action == "draftRead" {
		if old.Token == "" {
			return nil, errDraft
		}
		if old.ID != "" {
			i := e.profiles.index(old.ID)
			if i < 0 || e.profiles.Entries[i].Revision != old.Revision || e.profiles.Mixes[old.ID] != nil {
				// A sync, timed refresh or deletion must not be overwritten by a stale draft.
				old.ID = ""
				old.Revision = 0
				old.Detached = true
				old.Profile.URL = ""
				old.Profile.Hours = 0
				old.LoadedURL = ""
				old.Profile.LocalNodes = nil
				old.Profile.Usage = nil
			}
		}
		return old, nil
	}
	if r.Token != old.Token {
		return nil, errDraftConflict
	}
	if r.Action == "draftDrop" {
		if old.Token != "" && os.Remove(path) != nil {
			return nil, errDraft
		}
		return e.draftStatus(), nil
	}
	if r.Draft == nil {
		return nil, errDraft
	}
	d := *r.Draft
	p := d.Profile
	if len(p.YAML) > MaxProfile || len(p.URL) > 8192 || len(d.LoadedURL) > 8192 || len(p.Name) > 512 || len(p.LocalNodes) > 256 {
		return nil, errDraft
	}
	if d.ID != "" && (e.profiles.index(d.ID) < 0 || len(d.ID) > 128) {
		return nil, errChangedCatalog
	}
	d.Token = newID()
	d.Updated = time.Now().Unix()
	d.Detached = false
	aead, err := e.draftCipher(false)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, errDraft
	}
	defer clear(data)
	if len(data) > 6*MaxProfile {
		return nil, errDraft
	}
	raw := aead.Seal([]byte(draftHeader), nil, data, []byte(draftHeader+draftFile))
	if err = writeData(e.dir, draftFile, raw); err != nil {
		return nil, errDraft
	}
	return map[string]string{"token": d.Token}, nil
}
