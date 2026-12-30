package sysproxy

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const groupHeader = "[Proxy Settings]"
const absent = "\x00"

var proxyKeys = []string{"ProxyType", "httpProxy", "httpsProxy", "socksProxy"}
var kdeError = errors.New("无法修改 KDE 代理，请检查 kioslaverc 权限、锁定项或带账号的代理地址")

type linuxBackend struct{ gnome }

func (linuxBackend) target() (string, error) {
	for _, desk := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(desk, "KDE") || strings.EqualFold(desk, "Plasma") {
			return "kde", nil
		}
	}
	return gnome{}.target()
}
func (linuxBackend) read(target string) (values, error) {
	if target != "kde" {
		return gnome{}.read(target)
	}
	file, err := readKDE()
	return file.values, err
}
func (linuxBackend) desired(v values, port int) values {
	if _, ok := v["ProxyType"]; !ok {
		return gnome{}.desired(v, port)
	}
	addr := "127.0.0.1 " + strconv.Itoa(port)
	return values{"ProxyType": "1", "httpProxy": "http://" + addr, "httpsProxy": "http://" + addr, "socksProxy": "socks://" + addr}
}

type kdeFile struct {
	path, raw string
	lines     []string
	values    values
	at        map[string]int
	end       int
}

// Read only the four user overrides. Keep comments, exceptions, PAC and
// unrelated groups in place. Reject locked, ambiguous or credentialed entries.
func readKDE() (kdeFile, error) {
	var f kdeFile
	dir, err := os.UserConfigDir()
	if err != nil {
		return f, kdeError
	}
	f.path = filepath.Join(dir, "kioslaverc")
	st, err := os.Lstat(f.path)
	if err == nil {
		if !st.Mode().IsRegular() || st.Size() > 1<<20 {
			return f, kdeError
		}
		data, err := os.ReadFile(f.path)
		if err != nil || !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
			return f, kdeError
		}
		f.raw = string(data)
	} else if !os.IsNotExist(err) {
		return f, kdeError
	}
	f.values = values{}
	f.at = map[string]int{}
	for _, key := range proxyKeys {
		f.values[key] = absent
	}
	f.lines = strings.SplitAfter(f.raw, "\n")
	f.end = -1
	inGroup := false
	for i, raw := range f.lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			if line == "[$i]" || strings.HasPrefix(line, groupHeader) && line != groupHeader {
				return f, kdeError
			}
			inGroup = line == groupHeader
			if inGroup {
				if f.end >= 0 {
					return f, kdeError
				}
				f.end = i + 1
			}
			continue
		}
		if !inGroup {
			continue
		}
		f.end = i + 1
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		plain, _, _ := strings.Cut(key, "[")
		if !slices.Contains(proxyKeys, plain) {
			continue
		}
		if plain != key || f.values[key] != absent || strings.ContainsAny(val, "@\r\n") {
			return f, kdeError
		}
		f.values[key] = val
		f.at[key] = i
	}
	return f, nil
}
func (linuxBackend) write(target string, before, after values) error {
	if target != "kde" {
		return gnome{}.write(target, before, after)
	}
	f, err := readKDE()
	if err != nil {
		return err
	}
	if !maps.Equal(f.values, before) {
		return errChanged
	}
	if len(after) != len(proxyKeys) {
		return kdeError
	}
	var extra strings.Builder
	if f.end < 0 {
		f.end = len(f.lines)
		if len(f.raw) > 0 && !strings.HasSuffix(f.raw, "\n") {
			extra.WriteByte('\n')
		}
		extra.WriteString(groupHeader + "\n")
	} else if f.end == len(f.lines) && !strings.HasSuffix(f.raw, "\n") {
		extra.WriteByte('\n')
	}
	for _, key := range proxyKeys {
		val, ok := after[key]
		if !ok || val != absent && strings.ContainsAny(val, "@\x00\r\n") {
			return kdeError
		}
		line := ""
		if val != absent {
			line = key + "=" + val + "\n"
		}
		if i, ok := f.at[key]; ok {
			f.lines[i] = line
		} else {
			extra.WriteString(line)
		}
	}
	body := strings.Join(f.lines[:f.end], "") + extra.String() + strings.Join(f.lines[f.end:], "")
	dir := filepath.Dir(f.path)
	if os.MkdirAll(dir, 0700) != nil {
		return kdeError
	}
	tmp, err := os.CreateTemp(dir, ".luma-kio-")
	if err != nil {
		return kdeError
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(body)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return kdeError
	}
	current, err := readKDE()
	if err != nil || current.raw != f.raw {
		return errChanged
	}
	if os.Rename(tmp.Name(), f.path) != nil {
		return kdeError
	}
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "/usr/bin/dbus-send", "--session", "--type=signal", "/KIO/Scheduler", "org.kde.KIO.Scheduler.reparseSlaveConfiguration", "string:").Run()
	}
	return nil
}
