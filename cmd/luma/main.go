// Desktop launcher. The control page and JSON API never bind to a LAN interface.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"luma.local/client/internal/desktop"
	"luma.local/client/internal/engine"
	"luma.local/client/internal/release"
)

//go:embed ui
var assets embed.FS

func handler(e *engine.Engine, host, secret string) http.Handler {
	root, _ := fs.Sub(assets, "ui")
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != host {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.URL.Path != "/api" {
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", 405)
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+host ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1 {
			http.Error(w, "Forbidden", 403)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, engine.MaxProfile*6))
		if err != nil {
			http.Error(w, "Payload too large", 413)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, e.Call(string(b)))
	})
}

func desktopEnglish(dir string) bool {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(base, "Luma")
	}
	return engine.DesktopLanguage(dir) == "en"
}

func main() {
	helper := flag.String("tun-helper", "", "系统虚拟网卡辅助进程")
	noOpen := flag.Bool("no-open", false, "只输出控制页地址")
	dir := flag.String("dir", "", "私有配置目录")
	incoming := flag.String("import", "", "导入订阅链接")
	usage := flag.Usage
	flag.Usage = func() {
		if desktopEnglish(*dir) {
			flag.VisitAll(func(f *flag.Flag) { f.Usage = desktop.Text(true, f.Usage) })
		}
		usage()
	}
	flag.Parse()
	if *incoming != "" && (flag.NArg() != 0 || *helper != "") {
		os.Exit(2)
	}
	if *helper != "" {
		if err := desktop.Helper(*helper); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := run(*dir, *noOpen, *incoming); err != nil {
		message := desktop.Text(desktopEnglish(*dir), err.Error())
		if desktop.Native && !*noOpen {
			desktop.Alert(message)
		} else {
			log.Print(message)
		}
		os.Exit(1)
	}
}

func run(dir string, noOpen bool, incoming string) error {
	if incoming != "" {
		if _, err := engine.InstallAddress(incoming); err != nil {
			return err
		}
	}
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(base, "Luma")
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	lock, err := desktop.Lock(path)
	if err != nil {
		if incoming != "" || (runtime.GOOS == "linux" && !noOpen) {
			return forwardLink(path, incoming)
		}
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	return launch(path, noOpen, lock, incoming)
}

func launch(path string, noOpen bool, lock *os.File, incoming string) error {
	e, err := engine.OpenDesktop(path, desktop.Keys{})
	if err != nil {
		return err
	}

	if incoming != "" {
		if err := e.OfferLink(incoming); err != nil {
			return err
		}
	}
	if desktop.Native && lock != nil && (runtime.GOOS != "linux" || !noOpen) {
		if err := desktop.Setup(e, lock); err != nil {
			return err
		}
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	var b [32]byte
	rand.Read(b[:])
	key := hex.EncodeToString(b[:])
	host := ln.Addr().String()
	url := "http://" + host + "/#" + key
	h, clearLink, err := linkHandler(path, host, e, handler(e, host, key), !noOpen)
	if err != nil {
		ln.Close()
		return err
	}
	defer clearLink()
	server := http.Server{Handler: h, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	updates := release.New(path)
	e.AttachUpdates(func(action, source, version string) (any, error) {
		if action == "openSupport" {
			// Never accept an external URL or command line from the web panel.
			const page = "https://github.com/changfengoss/clash-luma/blob/main/SPONSORS.md"
			var cmd *exec.Cmd
			switch runtime.GOOS {
			case "windows":
				cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", page)
			case "darwin":
				cmd = exec.Command("/usr/bin/open", page)
			default:
				cmd = exec.Command("/usr/bin/xdg-open", page)
			}
			if cmd.Start() != nil {
				return nil, fmt.Errorf("无法打开浏览器，请复制链接")
			}
			go cmd.Wait()
			return struct{}{}, nil
		}
		result, err := updates(action, source, version)
		if err == nil && action == "installUpdate" {
			cancel()
		}
		return result, err
	})
	stopBackground := e.Background(ctx)
	defer stopBackground()
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	if desktop.Native && !noOpen {
		err = desktop.Run(ctx, e, url, path, incoming == "")
	} else {
		stopWatch := desktop.WatchLocal(ctx, e)
		defer stopWatch()
		format := "Luma · mihomo %s\n个人控制页（含密钥，请勿分享） %s\n按 Ctrl+C 退出。\n"
		if e.English() {
			format = "Luma · mihomo %s\nPrivate control URL (contains a secret, do not share) %s\nPress Ctrl+C to quit.\n"
		}
		fmt.Printf(format, engine.Version, url)
		if !noOpen {
			go exec.Command("xdg-open", url).Run()
		}
		select {
		case <-ctx.Done():
		case err = <-done:
		}
	}
	_ = server.Close()
	if stopErr := e.Stop(); stopErr != nil {
		return stopErr
	}
	return err
}
