package desktop

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"luma.local/client/internal/device"
	"luma.local/client/internal/engine"
	"luma.local/client/internal/sysproxy"
)

const Native = true

//go:embed shell_linux.py
var linuxShell string

type linuxControls struct{ *sysproxy.Manager }

func (linuxControls) OpenTun() (io.ReadWriteCloser, error) {
	return device.Open()
}
func (linuxControls) OpenResidentTun() (io.ReadWriteCloser, error) { return device.OpenResident() }
func (linuxControls) RecoverTun(ctx context.Context) (io.ReadWriteCloser, error) {
	return device.RecoverResident(ctx)
}
func (linuxControls) TunServiceStatus() (engine.TunServiceStatus, error) {
	installed, running, busy, err := device.Status()
	return engine.TunServiceStatus{Supported: true, Installed: installed, Running: running, Busy: busy}, err
}
func (linuxControls) SetTunService(install bool) error { return device.Manage(install) }
func Helper(id string) error                           { return device.Helper(id) }
func Setup(e *engine.Engine, lock *os.File) error {
	m, err := sysproxy.Open(filepath.Dir(lock.Name()))
	if err != nil {
		return err
	}
	e.AttachDesktop(linuxControls{m})
	return nil
}
func Alert(message string) {
	fmt.Fprintln(os.Stderr, message)
	if _, err := os.Stat("/usr/bin/notify-send"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "/usr/bin/notify-send", "--", "Luma", message).Run()
	}
}

type windowStatus struct {
	English  bool   `json:"english"`
	Status   string `json:"status"`
	TunTitle string `json:"tunTitle"`
	CanPick  bool   `json:"canPick"`
	Guard    bool   `json:"guard"`
	Running  bool   `json:"running"`
	System   bool   `json:"system"`
	Busy     bool   `json:"busy"`
	Mode     string `json:"mode"`
	Present  bool   `json:"show"`
	Error    string `json:"error,omitempty"`
}

// The native UI is a child of the core. The control capability is sent over a
// private pipe, never in argv, a temporary file, the environment or console.
func Run(ctx context.Context, e *engine.Engine, url, path string, autoStart bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-c", linuxShell)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	missing := errors.New("无法创建 Luma 窗口。请安装 Python 3、PyGObject、GTK 3 和 WebKitGTK 4.1，或使用 luma -no-open")
	if cmd.Start() != nil {
		return missing
	}
	defer func() { in.Close(); cancel(); _ = cmd.Wait() }()
	send := json.NewEncoder(in)
	if send.Encode(map[string]any{"url": url, "english": e.English(), "labels": linuxLabels()}) != nil {
		return missing
	}
	lines := make(chan string, 4)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	e.OnImport(Present)
	defer e.OnImport(nil)
	stop := WatchLocal(ctx, e)
	defer stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	startup := time.NewTimer(25 * time.Second)
	defer startup.Stop()
	ready := false
	last := windowStatus{}
	for {
		var state windowStatus
		select {
		case <-ctx.Done():
			return nil
		case <-startup.C:
			if !ready {
				return errors.New("Luma 窗口加载超时，请检查 WebKitGTK 和本机回环连接")
			}
		case <-present:
			state.Present = true
		case op, ok := <-lines:
			if !ok {
				if !ready {
					return missing
				}
				return errors.New("Luma 窗口连接中断，已请求停止本地代理")
			}
			switch op {
			case "ready":
				if autoStart && !ready {
					e.StartPreferred()
				}
				ready = true
				state.Present = true
			case "quit":
				if err := e.Stop(); err == nil {
					return nil
				} else {
					state.Error = err.Error()
				}
			case "route", "health":
				e.QueuePanel(op)
				state.Present = true
			case "power", "system", "tun", "rule", "global", "direct":
				state.Error = toggle(e, map[string]int{"direct": directMode, "tun": tun, "power": power, "system": system, "rule": ruleMode, "global": globalMode}[op])
			default:
				continue
			}
		case <-tick.C:
		}
		if !ready {
			continue
		}
		s := e.Switches()
		state.English = s.English
		state.Error = Text(s.English, state.Error)
		state.Status, state.CanPick, state.Guard = statusTitle(s), canPick(s), s.Guard
		state.TunTitle = tunTitle(s)
		if s.Tun {
			state.TunTitle = Text(s.English, "关闭 TUN 模式")
		}
		state.Busy = s.Busy
		state.Running, state.System, state.Mode = s.Running, s.System, s.Mode
		if state == last && !state.Present && state.Error == "" {
			continue
		}
		if err := send.Encode(state); err != nil {
			return missing
		}
		last = state
	}
}

// Send only the static labels needed by the GTK shell.
func linuxLabels() map[string]string {
	labels := map[string]string{}
	for _, key := range []string{"界面进程异常退出，请重启 Luma。", "打开 Luma", "快速切换节点", "网络诊断", "启动代理", "开启系统代理", "TUN 模式", "规则模式", "全局模式", "直连模式", "退出 Luma", "停止代理", "关闭系统代理"} {
		labels[key] = Text(true, key)
	}
	return labels
}
