package engine

import (
	"errors"
	"os"
	"path/filepath"
)

// Store UI preferences separately from profiles, backups and the randomly
// assigned loopback origin. Mobile clients own their native language settings.
func DesktopLanguage(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "ui-language"))
	if err == nil && (string(b) == "en" || string(b) == "zh") {
		return string(b)
	}
	return ""
}

func (e *Engine) English() bool { return e.english.Load() }

func (e *Engine) desktopLanguage(value string) (any, error) {
	if e.mobile || (value != "" && value != "en" && value != "zh") {
		return nil, errors.New("不支持的界面语言")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if value == "" {
		value = DesktopLanguage(e.dir)
	} else if err := writeData(e.dir, "ui-language", []byte(value)); err != nil {
		return nil, errors.New("无法保存语言设置，请检查配置目录权限")
	}
	e.english.Store(value == "en")
	return map[string]string{"language": value}, nil
}
