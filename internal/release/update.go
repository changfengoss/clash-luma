// Package release checks a user-selected HTTPS channel. It only stages an
// authenticated package. Only a separately confirmed native installer can launch.
package release

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Version = "1.1.0-beta.29"
const sizeLimit = 256 << 20

//go:embed verify.pub
var public []byte

type stagedInstaller struct{ source, version, path, digest string }
type service struct {
	staged         *stagedInstaller
	launch         func(string) error
	root, platform string
	key            ed25519.PublicKey
	client         *http.Client
	mu             sync.Mutex
}
type manifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}
type result struct {
	Verified  bool   `json:"verified,omitempty"`
	Digest    string `json:"digest,omitempty"`
	Auto      bool   `json:"auto,omitempty"`
	Checked   bool   `json:"checked,omitempty"`
	Installer bool   `json:"installer,omitempty"`
	URL       string `json:"url,omitempty"`
	Version   string `json:"version,omitempty"`
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
}

var invalid = errors.New("更新清单格式或签名无效")
var invalidURL = errors.New("请输入有效的 HTTPS 更新清单地址")

func New(root string) func(string, string, string) (any, error) {
	block, _ := pem.Decode(public)
	if block == nil {
		panic("missing Luma verification key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		panic(err)
	}
	s := &service{launch: openInstaller, root: root, key: key.(ed25519.PublicKey), platform: runtime.GOOS, client: &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || r.URL.User != nil {
			return invalidURL
		}
		return nil
	}}}
	return s.run
}

// Compare major, minor, patch, channel and sequence, in that order.
type releaseVersion [5]uint16

func (v releaseVersion) newer(other releaseVersion) bool {
	return slices.Compare(v[:], other[:]) > 0
}

func version(v string) (releaseVersion, error) {
	core, suffix, preview := strings.Cut(v, "-")
	var n releaseVersion
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return releaseVersion{}, invalid
	}
	for i, part := range parts {
		x, err := strconv.ParseUint(part, 10, 16)
		if err != nil || strconv.FormatUint(x, 10) != part {
			return releaseVersion{}, invalid
		}
		n[i] = uint16(x)
	}
	if !preview {
		n[3] = 2
		return n, nil
	}
	channel, seq, _ := strings.Cut(suffix, ".")
	switch channel {
	case "beta":
		n[3] = 0
	case "rc":
		n[3] = 1
	default:
		return releaseVersion{}, invalid
	}
	x, err := strconv.ParseUint(seq, 10, 16)
	if err != nil || x == 0 || x >= 65535 || strconv.FormatUint(x, 10) != seq {
		return releaseVersion{}, invalid
	}
	n[4] = uint16(x)
	return n, nil
}

// Keep stable clients on stable releases even when a channel is shared.
// Test users can move to a newer preview or graduate to the final version.
func (v releaseVersion) offers(next releaseVersion) bool {
	return next.newer(v) && (v[3] != 2 || next[3] == 2)
}

func (s *service) fetch(u *url.URL, out io.Writer, limit int64) error {
	r, err := s.client.Get(u.String())
	if err != nil {
		return errors.New("无法连接更新服务")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("更新服务返回 HTTP %d", r.StatusCode)
	}
	count, err := io.Copy(out, io.LimitReader(r.Body, limit+1))
	if err != nil || count <= 0 || count > limit {
		return errors.New("下载中断或文件超出大小限制")
	}
	return nil
}

// An opt-in belongs to one manually verified channel. Replacing the URL
// cannot silently transfer the user's permission to a different server.
type checkPolicy struct {
	Channel string
	Attempt int64
}

func channelKey(source string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(source))) }
func (s *service) run(action, source, wanted string) (any, error) {
	if !s.mu.TryLock() {
		return nil, errors.New("正在检查或下载更新")
	}
	defer s.mu.Unlock()
	config := filepath.Join(s.root, "update-url")
	dir := filepath.Join(s.root, "updates")
	policy := filepath.Join(s.root, "update-check.json")
	saved, _ := os.ReadFile(config)
	b, _ := os.ReadFile(policy)
	var pref checkPolicy
	auto := len(saved) > 0 && json.Unmarshal(b, &pref) == nil && pref.Channel == channelKey(string(saved))
	record := func(channel string) error {
		b, _ := json.Marshal(checkPolicy{channelKey(channel), time.Now().Unix()})
		if os.WriteFile(policy, b, 0600) != nil {
			return errors.New("无法保存自动检查设置")
		}
		return nil
	}
	switch action {
	case "updateInfo":
		channel := string(saved)
		if channel == "" {
			channel = GitHub
		}
		return result{URL: channel, Version: Version, Auto: auto, Verified: len(saved) > 0}, nil
	case "autoDisable", "resetUpdateURL":
		if err := os.Remove(policy); err != nil && !os.IsNotExist(err) {
			return nil, errors.New("无法关闭自动检查")
		}
		if action == "resetUpdateURL" {
			s.staged = nil
			if err := os.Remove(config); err != nil && !os.IsNotExist(err) {
				return nil, errors.New("无法保存更新源")
			}
			return result{URL: GitHub}, nil
		}
		return result{}, nil
	case "autoEnable":
		// The built-in repository is fixed even before its first signed release.
		if source == GitHub && string(saved) != source {
			if err := os.WriteFile(config, []byte(source), 0600); err != nil {
				return nil, errors.New("无法保存更新源")
			}
			saved = []byte(source)
		}
		if len(saved) == 0 || string(saved) != source {
			return nil, errors.New("请先手动检查并验证此更新源")
		}
		if err := record(source); err != nil {
			return nil, err
		}
		return result{Auto: true}, nil
	case "autoCheck":
		now := time.Now().Unix()
		if !auto || (pref.Attempt <= now && now-pref.Attempt < 86400) {
			return result{Auto: auto}, nil
		}
		// Record before I/O so an unavailable channel cannot cause a retry loop.
		source = string(saved)
		if err := record(source); err != nil {
			return nil, err
		}
		action = "checkUpdate"
	case "installUpdate":
		return result{}, s.install(source, wanted)
	case "updateFolder", "backupFolder":
		if action == "backupFolder" {
			dir = filepath.Join(s.root, "backups")
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return nil, errors.New("目录尚不存在")
		}
		cmd := "/usr/bin/open"
		if s.platform == "linux" {
			cmd = "/usr/bin/xdg-open"
		} else if s.platform == "windows" {
			cmd = "explorer.exe"
		}
		c := exec.Command(cmd, dir)
		if err := c.Start(); err != nil {
			return nil, errors.New("无法打开下载目录")
		}
		go c.Wait()
		return result{}, nil
	case "checkUpdate", "downloadUpdate":
	default:
		return nil, invalid
	}
	if s.platform == "android" && source != GitHub {
		return nil, invalidURL
	}
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(source) > 4096 {
		return nil, invalidURL
	}
	var selected string
	if source == GitHub {
		u, selected, err = s.githubFeed()
		if err != nil {
			return nil, err
		}
	}
	var buf strings.Builder
	if err = s.fetch(u, &buf, 32768); err != nil {
		return nil, err
	}
	var envelope struct {
		Payload   string
		Signature string
	}
	if json.Unmarshal([]byte(buf.String()), &envelope) != nil {
		return nil, invalid
	}
	body, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return nil, invalid
	}
	sig, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || !ed25519.Verify(s.key, body, sig) {
		return nil, invalid
	}
	var m manifest
	if json.Unmarshal(body, &m) != nil || selected != "" && m.Version != selected {
		return nil, invalid
	}
	next, err := version(m.Version)
	if err != nil {
		return nil, err
	}
	current, _ := version(Version)
	answer := result{Version: m.Version, Available: current.offers(next), Auto: auto && source == string(saved)}
	target := map[string]string{"windows": "Windows-x64", "darwin": "macOS-universal", "linux": "Linux-x64", "android": "Android-universal"}[s.platform]
	name := "Luma-" + m.Version + "-" + target + ".zip"
	installer := map[string]string{"windows": "Windows-x64-Setup.exe", "darwin": "macOS-universal.dmg", "linux": "Linux-x64.deb"}[s.platform]
	if s.platform == "android" {
		name = "Luma-" + m.Version + "-Android-universal.apk"
	}
	if s.platform == "linux" {
		name = "Luma-" + m.Version + "-Linux-x64.tar.gz"
	}
	native := "Luma-" + m.Version + "-" + installer
	if installer != "" && m.Files[native] != "" {
		name = native
		answer.Installer = true
	}
	digest, problem := hex.DecodeString(m.Files[name])
	if target == "" || (problem != nil || len(digest) != sha256.Size) {
		return nil, invalid
	}
	if action == "checkUpdate" {
		answer.Checked = true
		if answer.Auto {
			if err = record(source); err != nil {
				return nil, err
			}
		} else if string(saved) != source {
			if err = os.Remove(policy); err != nil && !os.IsNotExist(err) {
				return nil, errors.New("无法重置自动检查设置")
			}
		}
		// Remember only a verified channel.
		if err = os.WriteFile(config, []byte(source), 0600); err != nil {
			return nil, errors.New("无法保存更新源")
		}
		return answer, nil
	}
	if !answer.Available || wanted != m.Version {
		return nil, errors.New("版本已变化或不是新版本，请重新检查")
	}
	if target == "" {
		return nil, errors.New("当前平台没有可用安装包")
	}
	if os.MkdirAll(dir, 0700) != nil {
		return nil, errors.New("无法创建更新目录")
	}
	f, err := os.CreateTemp(dir, ".luma-*.part")
	if err != nil {
		return nil, errors.New("无法创建临时文件")
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	err = s.fetch(u.ResolveReference(&url.URL{Path: name}), io.MultiWriter(h, f), sizeLimit)
	if closeErr := f.Close(); err != nil {
		return nil, err
	} else if closeErr != nil {
		return nil, errors.New("无法保存更新文件")
	}
	if hex.EncodeToString(h.Sum(nil)) != m.Files[name] {
		return nil, errors.New("安装包校验失败，已丢弃下载文件")
	}
	answer.Digest = m.Files[name]
	answer.Path = filepath.Join(dir, name)
	if err = os.Rename(f.Name(), answer.Path); err != nil {
		return nil, errors.New("无法保存已验证的安装包")
	}
	s.staged = nil
	if answer.Installer {
		s.staged = &stagedInstaller{source, m.Version, answer.Path, m.Files[name]}
	}
	return answer, nil
}

// Metadata and path come only from the verified download in this process.
// Re-read the bytes immediately before opening the native UI.
func (s *service) install(source, wanted string) error {
	f := s.staged
	if f == nil || f.source != source || f.version != wanted || s.launch == nil {
		return errors.New("请重新下载并验证安装包")
	}
	s.staged = nil
	bad := errors.New("安装包已改变或无法读取，请重新下载")
	st, err := os.Lstat(f.path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > sizeLimit {
		return bad
	}
	file, err := os.Open(f.path)
	if err != nil {
		return bad
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return bad
	}
	h := sha256.New()
	if _, err = io.Copy(h, io.LimitReader(file, sizeLimit+1)); err != nil || hex.EncodeToString(h.Sum(nil)) != f.digest {
		return bad
	}
	if s.launch(f.path) != nil {
		return errors.New("系统未能打开安装包，请检查发布者签名和系统权限")
	}
	return nil
}

func openInstaller(path string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command(path)
	case "linux":
		c = exec.Command("/usr/bin/xdg-open", path)
	case "darwin":
		c = exec.Command("/usr/bin/open", path)
	default:
		return invalid
	}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
