package engine

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Portable backups deliberately omit device-specific preferences, update
// sources, history and OS settings. Never serialize the live engine.
const backupHeader = "LUMA1."
const backupLimit = 8 << 20

type portable struct {
	Folders []profileFolder `json:"folders,omitempty"`
	Current string          `json:"current"`
	Entries []Profile       `json:"entries"`
}

func backupCipher(password string, salt []byte) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func encodeBackup(data portable, password string) (string, error) {
	plain, err := json.Marshal(data)
	if err != nil || len(plain) > backupLimit {
		return "", errors.New("备份内容超过 8 MiB 或无法序列化")
	}
	defer clear(plain)
	salt := make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return "", err
	}
	aead, err := backupCipher(password, salt)
	if err != nil {
		return "", err
	}
	dataBytes := aead.Seal(salt, nil, plain, []byte(backupHeader))
	return backupHeader + base64.StdEncoding.EncodeToString(dataBytes), nil
}
func decodeBackup(input, password string) (portable, error) {
	var data portable
	bad := errors.New("无法读取备份，请核对文件和密码")
	if !strings.HasPrefix(input, backupHeader) || len(input) > 11<<20 {
		return data, bad
	}
	raw, err := base64.StdEncoding.DecodeString(input[len(backupHeader):])
	if err != nil || len(raw) < 16+28 || len(raw) > backupLimit+16+28 {
		return data, bad
	}
	aead, err := backupCipher(password, raw[:16])
	if err != nil {
		return data, bad
	}
	plain, err := aead.Open(nil, nil, raw[16:], []byte(backupHeader))
	if err != nil {
		return data, bad
	}
	defer clear(plain)
	if json.Unmarshal(plain, &data) != nil || !validPortable(data) {
		return portable{}, bad
	}
	return data, nil
}
func validPortable(data portable) bool {
	if len(data.Entries) == 0 || data.Current == "" {
		return false
	}
	seen := map[string]bool{}
	for _, p := range data.Entries {
		if p.ID == "" || seen[p.ID] || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 60 || !allowedInterval(p.Hours) || (p.URL == "" && p.Hours != 0) || (p.URL != "" && (!validURL(p.URL) || len(p.URL) > 8192)) || !p.Monitor.valid() || !p.validExtras() {
			return false
		}
		seen[p.ID] = true
	}
	return seen[data.Current] && validFolders(data.Folders, data.Entries)
}

func validPassword(p string) bool {
	return utf8.RuneCountInString(p) >= 8 && len(p) <= 1024 && strings.TrimSpace(p) != ""
}
func (e *Engine) backup(r Request) (any, error) {
	if !validPassword(r.Password) {
		return nil, errors.New("备份密码至少需要 8 个字符，最长 1024 字节")
	}
	if r.Action == "backup" {
		encoded, err := encodeBackup(e.profiles.portable(), r.Password)
		if err != nil {
			return nil, err
		}
		if e.mobile {
			return map[string]string{"data": encoded}, nil
		}
		dir := filepath.Join(e.dir, "backups")
		if os.MkdirAll(dir, 0700) != nil {
			return nil, errors.New("无法创建备份目录")
		}
		f, err := os.CreateTemp(dir, "Luma-*.luma")
		if err != nil {
			return nil, errors.New("无法创建备份文件")
		}
		_, err = f.WriteString(encoded)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err != nil || closeErr != nil {
			_ = os.Remove(f.Name())
			return nil, errors.New("备份保存失败")
		}
		return map[string]string{"path": f.Name()}, nil
	}
	if e.active != nil {
		return nil, errors.New("请先断开代理或 VPN，再恢复配置")
	}
	if r.Archive != "" {
		raw, err := e.readArchive(r.Archive)
		if err != nil {
			return nil, err
		}
		r.Value = raw
	}
	data, err := decodeBackup(r.Value, r.Password)
	if err != nil {
		return nil, err
	}
	return e.restoreData(r, data)
}
