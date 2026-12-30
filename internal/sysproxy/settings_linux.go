package sysproxy

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

//go:embed gnome.py
var gnomeSettings string

type gnome struct{}

func Open(dir string) (*Manager, error) { return open(dir, linuxBackend{}) }
func (gnome) target() (string, error) {
	for _, id := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(id, "GNOME") || strings.EqualFold(id, "GNOME-Classic") {
			return "gnome", nil
		}
	}
	return "", errors.New("自动设置支持 GNOME 和 KDE。请启动本地代理并在系统设置中手动填写本机地址和端口")
}
func transaction(target string, before, after values) (values, error) {
	failed := errors.New("无法访问 GNOME 系统代理，请检查 dconf-cli、桌面会话和代理设置权限")
	if target != "gnome" {
		return nil, failed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	input, _ := json.Marshal([]values{before, after})
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", gnomeSettings)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.Output()
	var actual values
	if err != nil || json.Unmarshal(output, &actual) != nil || len(actual) != 8 {
		return nil, failed
	}
	return actual, nil
}
func (gnome) read(target string) (values, error) { return transaction(target, nil, nil) }
func (gnome) desired(_ values, port int) values {
	v := values{"mode": "'manual'", "http/use-authentication": "false"}
	for _, scheme := range []string{"http", "https", "socks"} {
		v[scheme+"/host"] = "'127.0.0.1'"
		v[scheme+"/port"] = strconv.Itoa(port)
	}
	return v
}
func (gnome) write(target string, before, after values) error {
	_, err := transaction(target, before, after)
	return err
}
