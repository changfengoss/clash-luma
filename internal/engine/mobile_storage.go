package engine

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/metacubex/mihomo/config"
)

// Only the native clients supply the key, never the WebView or a subscription.
// Keep the file name in the authenticated data to bind the catalog format.
const sealedHeader = "LUMA-PROFILE-1\x00"

var errProtected = errors.New("无法解密本机配置，已保留原文件。请检查设备密钥或从加密备份恢复")

func NewProtected(dir string, library bool, key []byte, store bool) (*Engine, error) {
	if len(key) != 32 {
		return nil, errProtected
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errProtected
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errProtected
	}
	return openEngine(dir, true, library, aead, store)
}

func (e *Engine) writeProfile(name string, v any) error {
	if e.vault == nil {
		return writeJSON(e.dir, name, v)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	defer clear(data)
	raw := e.vault.Seal([]byte(sealedHeader), nil, data, []byte(sealedHeader+name))
	return writeData(e.dir, name, raw)
}

func (e *Engine) readProfile(name string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(e.dir, name))
	if err != nil || e.vault == nil {
		return data, err
	}
	if !bytes.HasPrefix(data, []byte(sealedHeader)) {
		return nil, errProtected
	}
	plain, err := e.vault.Open(nil, nil, data[len(sealedHeader):], []byte(sealedHeader+name))
	if err != nil {
		return nil, errProtected
	}
	return plain, nil
}

// Migrate in place using an atomic replacement only after a successful decode.
// Never rewrite a file on a wrong key, a truncated record or an invalid schema.
func (e *Engine) protectExisting() error {
	for _, name := range []string{"profiles.json", "profile.json"} {
		b, err := os.ReadFile(filepath.Join(e.dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if bytes.HasPrefix(b, []byte(sealedHeader)) {
			data, err := e.readProfile(name)
			clear(data)
			if err != nil {
				return err
			}
			continue
		}
		if name == "profiles.json" {
			var c catalog
			if json.Unmarshal(b, &c) != nil || c.Current == "" || c.index("") < 0 {
				return errProtected
			}
			for i, p := range c.Entries {
				if p.ID == "" || c.index(p.ID) != i {
					return errProtected
				}
			}
		} else {
			var p Profile
			if json.Unmarshal(b, &p) != nil || p.YAML == "" {
				return errProtected
			}
		}
		err = e.writeProfile(name, json.RawMessage(b))
		if err == nil {
			roundtrip, check := e.readProfile(name)
			if check != nil || !json.Valid(roundtrip) {
				err = errProtected
			}
			clear(roundtrip)
		}
		clear(b)
		if err != nil {
			return err
		}
	}
	return nil
}

var errStoreNode = errors.New("商店版仅支持指定的加密协议，请检查节点类型、TLS 设置和外部节点提供器")

var errMissingEndpoint = errors.New("商店版需先导入含加密节点的配置，直连示例仅供查看")

// Restrict mobile store builds before the core can initialize providers. A
// remote provider may replace its nodes after validation, so reject that path.
func validateStoreNodes(raw *config.RawConfig) error {
	if len(raw.ProxyProvider) != 0 {
		return atItem(errStoreNode, "provider", "proxy-providers", -1, "")
	}
	for i, n := range raw.Proxy {
		// Normalize the VMess spelling used by V2Ray exports on the parsed
		// copy only. Keep rejecting colliding keys and other case variants.
		if aid, ok := n["alterId"]; ok && n["type"] == "vmess" {
			if _, conflict := n["alterid"]; !conflict {
				n["alterid"] = aid
				delete(n, "alterId")
			}
		}
		for key := range n {
			if key != strings.ToLower(key) {
				return atItem(errStoreNode, "lowercase", "proxies", i, "")
			}
		}
		if v, ok := n["skip-cert-verify"]; ok {
			if _, valid := v.(bool); !valid {
				return atItem(errStoreNode, "certificate", "proxies", i, "skip-cert-verify")
			}
		}
		if n["type"] == nil {
			return atItem(errStoreNode, "missing", "proxies", i, "type")
		}
		switch n["type"] {
		case "ss":
			switch n["cipher"] {
			case "aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
			default:
				return atItem(errStoreNode, "cipher", "proxies", i, "cipher")
			}
		case "vmess", "vless", "http", "socks5":
			if n["tls"] != true {
				return atItem(errStoreNode, "tls", "proxies", i, "tls")
			}
			// Plain UDP association isn't protected by a TLS control channel.
			if n["type"] == "socks5" && n["udp"] != nil && n["udp"] != false {
				return atItem(errStoreNode, "socksUDP", "proxies", i, "udp")
			}
		case "trojan", "hysteria", "hysteria2", "tuic", "anytls":
		case "wireguard":
			return atItem(errStoreNode, "wireguard", "proxies", i, "type")
		default:
			return atItem(errStoreNode, "secure", "proxies", i, "type")
		}
	}
	return nil
}
