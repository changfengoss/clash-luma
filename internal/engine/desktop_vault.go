package engine

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const vaultFile = "device-key.json"

var errDeviceKey = errors.New("系统密钥不可用，已保留配置。请解锁原系统账户的密钥库后重试，或在新目录恢复加密备份")

type DeviceKeys interface {
	Seal(id string, key []byte) ([]byte, error)
	Open(id string, wrapped []byte) ([]byte, error)
}
type deviceEnvelope struct {
	Migrating bool     `json:"migrating,omitempty"`
	ID        string   `json:"id"`
	Wrapped   []byte   `json:"wrapped,omitempty"`
	Check     [32]byte `json:"check"`
}

func deviceCipher(m deviceEnvelope, keys DeviceKeys) (cipher.AEAD, error) {
	if keys == nil || len(m.ID) != 24 {
		return nil, errDeviceKey
	}
	if _, err := hex.DecodeString(m.ID); err != nil {
		return nil, errDeviceKey
	}
	key, err := keys.Open(m.ID, m.Wrapped)
	defer clear(key)
	if err != nil || len(key) != 32 || sha256.Sum256(key) != m.Check {
		return nil, errDeviceKey
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, errDeviceKey
	}
	return cipher.NewGCMWithRandomNonce(b)
}

// A missing or inaccessible device record must never turn a protected catalog
// into a new unencrypted one. A committed envelope can resume an interrupted migration.
func OpenDesktop(dir string, keys DeviceKeys) (*Engine, error) {
	var vault cipher.AEAD
	var m deviceEnvelope
	data, err := os.ReadFile(filepath.Join(dir, vaultFile))
	if err == nil {
		if json.Unmarshal(data, &m) != nil {
			return nil, errDeviceKey
		}
		if vault, err = deviceCipher(m, keys); err != nil {
			return nil, err
		}
		if !m.Migrating {
			for _, name := range []string{"profiles.json", "profile.json"} {
				f, err := os.Open(filepath.Join(dir, name))
				if name == "profile.json" && errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, errProtected
				}
				head := make([]byte, len(sealedHeader))
				_, err = io.ReadFull(f, head)
				f.Close()
				if err != nil || string(head) != sealedHeader {
					return nil, errProtected
				}
			}
		}
	} else if errors.Is(err, os.ErrNotExist) {
		for _, file := range []string{"profiles.json", "profile.json"} {
			f, readErr := os.Open(filepath.Join(dir, file))
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			if readErr != nil {
				return nil, errDeviceKey
			}
			head := make([]byte, len(sealedHeader))
			_, _ = f.Read(head)
			f.Close()
			if string(head) == sealedHeader {
				return nil, errDeviceKey
			}
		}
	} else {
		return nil, errDeviceKey
	}
	e, err := openEngine(dir, false, true, vault, false)
	if err != nil {
		return nil, err
	}
	e.deviceKeys = keys
	if m.Migrating {
		if err := e.finishMigration(m); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func (e *Engine) enableVault(r Request) (any, error) {
	if e.mobile || e.deviceKeys == nil || !r.Enabled || e.active != nil {
		return nil, errors.New("请先停止代理并确认加密")
	}
	if e.migrating {
		return nil, errors.New("迁移未完成，请保留密钥文件并重新启动 Luma")
	}
	if e.vault != nil {
		return e.state(e.profiles.active()), nil
	}
	// Validate both files before publishing a migration record.
	for _, file := range []string{"profiles.json", "profile.json"} {
		raw, err := os.ReadFile(filepath.Join(e.dir, file))
		if file == "profile.json" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errProtected
		}
		defer clear(raw)
		if file == "profiles.json" {
			var c catalog
			if json.Unmarshal(raw, &c) != nil || c.Current == "" || c.index("") < 0 {
				return nil, errProtected
			}
			for i, p := range c.Entries {
				if p.ID == "" || c.index(p.ID) != i {
					return nil, errProtected
				}
			}
		} else {
			var p Profile
			if json.Unmarshal(raw, &p) != nil || p.YAML == "" {
				return nil, errProtected
			}
		}
	}
	if _, err := os.Lstat(filepath.Join(e.dir, vaultFile)); !errors.Is(err, os.ErrNotExist) {
		return nil, errDeviceKey
	}
	key := make([]byte, 32)
	defer clear(key)
	rand.Read(key)
	m := deviceEnvelope{Migrating: true, ID: newID(), Check: sha256.Sum256(key)}
	wrapped, err := e.deviceKeys.Seal(m.ID, key)
	if err != nil {
		return nil, errDeviceKey
	}
	m.Wrapped = wrapped
	aead, err := deviceCipher(m, e.deviceKeys)
	if err != nil {
		return nil, err
	}
	// Check a round trip before touching either file.
	probe := aead.Seal(nil, nil, []byte("Luma"), nil)
	plain, err := aead.Open(nil, nil, probe, nil)
	if err != nil || !bytes.Equal(plain, []byte("Luma")) {
		return nil, errProtected
	}
	if err = writeJSON(e.dir, vaultFile, m); err != nil {
		return nil, err
	}
	e.vault = aead
	e.migrating = true
	if err = e.protectExisting(); err != nil || e.finishMigration(m) != nil {
		return nil, errors.New("迁移未完成，请保留密钥文件并重新启动 Luma")
	}
	return e.state(e.profiles.active()), nil
}

func (e *Engine) finishMigration(m deviceEnvelope) error {
	e.persistFailures()
	m.Migrating = false
	if err := writeJSON(e.dir, vaultFile, m); err != nil {
		return err
	}
	e.migrating = false
	return nil
}
