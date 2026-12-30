package engine

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"
)

// Import endpoints only. No inbound listeners, routes, DNS, external files or
// provider-supplied operations are passed to the local core.
type outboundTLS struct {
	Enabled       *bool
	ServerName    string
	SNI           string `json:"server_name"`
	Insecure      bool
	AllowInsecure bool
	DisableSNI    bool `json:"disable_sni"`
	ALPN          []string
	Fingerprint   string
	UTLS          struct {
		Enabled     bool
		Fingerprint string
	}
	Reality struct {
		Enabled   bool
		PublicKey string `json:"public_key"`
		ShortID   string `json:"short_id"`
	}
	PublicKey                        string
	ShortID                          string
	Certificate                      json.RawMessage
	CertificatePath                  string          `json:"certificate_path"`
	CertificatePins                  json.RawMessage `json:"certificate_public_key_sha256"`
	PinnedPeerCertificateChainSha256 json.RawMessage
}

type outboundTransport struct {
	Type, Path, Host, ServiceName string
	Service                       string `json:"service_name"`
	Headers                       map[string]any
	EarlyData                     int    `json:"max_early_data"`
	EarlyHeader                   string `json:"early_data_header_name"`
}

type outboundStream struct {
	Network, Security                             string
	TLSSettings, RealitySettings                  outboundTLS
	WSSettings, GRPCSettings, HTTPUpgradeSettings outboundTransport
	TCPSettings                                   struct{ Header struct{ Type string } }
}

type outboundAccount struct {
	ID, Security, Flow, Encryption string
	AlterID                        json.Number
}

type outboundServer struct {
	Address, Password, Method string
	Port                      json.Number
	Users                     []outboundAccount
}

type outboundRecord struct {
	Type, Protocol, Tag                            string
	Server, UUID, Password, Method, Security, Flow string
	Port                                           json.Number `json:"server_port"`
	AlterID                                        json.Number `json:"alter_id"`
	PacketEncoding                                 string      `json:"packet_encoding"`
	Detour, Plugin                                 string
	TLS                                            outboundTLS
	Transport                                      outboundTransport
	Obfs                                           *struct{ Type, Password string }
	Congestion                                     string `json:"congestion_control"`
	Relay                                          string `json:"udp_relay_mode"`
	Settings                                       struct{ VNext, Servers []outboundServer }
	StreamSettings                                 outboundStream
	ProxySettings                                  struct{ Tag string }
}

var errOutbound = errors.New("无法导入代理出站，请检查协议、服务器、端口、凭据和传输方式")

func outboundIssue(code, field string) *editorFault {
	return &editorFault{errOutbound, editorIssue{Section: "outbounds", Code: code, Field: field}}
}

// A valid mihomo JSON document is also YAML. Leave such documents untouched.
func parseOutbounds(src string, decoded bool) (importPreview, bool, error) {
	data := []byte(src)
	var rows []json.RawMessage
	var empty importPreview
	bad := func(code string, field string) (importPreview, bool, error) {
		fault := outboundIssue(code, field)
		fault.detail.Decoded = decoded
		return empty, true, fault
	}
	if src[0] == '[' {
		if json.Unmarshal(data, &rows) != nil {
			return bad("outboundJSON", "")
		}
	} else {
		var root map[string]json.RawMessage
		if err := json.Unmarshal(data, &root); err != nil {
			// A flow-style YAML mapping can begin with '{' too.
			if !strings.HasPrefix(strings.TrimSpace(src[1:]), "\"") {
				return empty, false, nil
			}
			var syntax *json.SyntaxError
			fault := outboundIssue("outboundJSON", "")
			fault.detail.Decoded = decoded
			if errors.As(err, &syntax) {
				fault.detail.Line = 1 + strings.Count(src[:min(len(src), int(syntax.Offset))], "\n")
			}
			return empty, true, fault
		}
		if root["add"] != nil && root["id"] != nil && root["port"] != nil && root["outbounds"] == nil && root["proxies"] == nil {
			// The raw V2RayN VMess record is the payload of a vmess:// URI.
			doc, err := parseImport("vmess://"+base64.StdEncoding.EncodeToString(data), false)
			if err != nil {
				return bad("outboundJSON", "vmess")
			}
			doc.Format = "V2RayN JSON"
			if decoded {
				doc.Format = "Base64 " + doc.Format
			}
			return doc, true, nil
		}
		if list, found := root["outbounds"]; found {
			if root["proxies"] != nil || json.Unmarshal(list, &rows) != nil {
				return bad("outboundJSON", "outbounds")
			}
		} else if root["protocol"] != nil || root["server_port"] != nil || (root["type"] != nil && root["server"] != nil) {
			rows = []json.RawMessage{data}
		} else if root["proxies"] != nil || root["proxy-providers"] != nil || root["proxy-groups"] != nil || root["rules"] != nil || root["mixed-port"] != nil || root["dns"] != nil {
			return empty, false, nil
		} else {
			return bad("outboundJSON", "outbounds")
		}
	}
	if len(rows) > 4096 {
		return bad("outboundCount", "outbounds")
	}
	var nodes []map[string]any
	remaining := MaxProfile
	format := ""
	for i, row := range rows {
		var rec outboundRecord
		fail := func(f *editorFault) (importPreview, bool, error) {
			f.detail.Item = i + 1
			f.detail.Decoded = decoded
			return empty, true, f
		}
		var header struct{ Type, Protocol string }
		if json.Unmarshal(row, &header) != nil || (header.Type == "") == (header.Protocol == "") {
			return fail(outboundIssue("outboundJSON", "type / protocol"))
		}
		// Ignore only well-known non-node outbounds. Never import a direct
		// fallback or partially replace a subscription with broken endpoints.
		switch strings.ToLower(header.Type) {
		case "direct", "block", "dns", "selector", "urltest":
			continue
		}
		switch strings.ToLower(header.Protocol) {
		case "freedom", "blackhole", "dns", "loopback":
			continue
		}
		if json.Unmarshal(row, &rec) != nil {
			return fail(outboundIssue("outboundJSON", ""))
		}
		current := "sing-box"
		if rec.Protocol != "" {
			current = "V2Ray"
		}
		if format == "" {
			format = current
		} else if current != format {
			format = "sing-box / V2Ray"
		}
		add := func(node map[string]any) *editorFault {
			if len(nodes) >= 4096 {
				return outboundIssue("outboundCount", "outbounds")
			}
			// One transport definition can be shared by many V2Ray accounts.
			b, err := json.Marshal(node)
			remaining -= len(b)
			if err != nil || remaining < 0 {
				return outboundIssue("outboundCount", "outbounds")
			}
			nodes = append(nodes, node)
			return nil
		}
		if fault := rec.convert(add); fault != nil {
			return fail(fault)
		}
	}
	if len(nodes) == 0 {
		return bad("emptyNodes", "outbounds")
	}
	if decoded {
		format = "Base64 " + format
	}
	result, err := importNodes(nodes, format+" JSON")
	return result, true, err
}

func (r *outboundRecord) convert(add func(map[string]any) *editorFault) *editorFault {
	if r.Detour != "" || r.ProxySettings.Tag != "" || r.Plugin != "" {
		return outboundIssue("outboundChain", "detour / plugin")
	}
	kind := strings.ToLower(r.Type)
	stream := r.StreamSettings
	v2 := r.Protocol != ""
	if v2 {
		kind = strings.ToLower(r.Protocol)
		switch strings.ToLower(stream.Security) {
		case "tls":
			r.TLS = stream.TLSSettings
		case "reality":
			r.TLS = stream.RealitySettings
		case "", "none":
		default:
			return outboundIssue("outboundTransport", "security")
		}
		switch strings.ToLower(stream.Network) {
		case "", "tcp", "raw":
			if h := stream.TCPSettings.Header.Type; h != "" && h != "none" {
				return outboundIssue("outboundTransport", "tcpSettings")
			}
		case "ws":
			r.Transport = stream.WSSettings
		case "grpc":
			r.Transport = stream.GRPCSettings
		case "httpupgrade":
			r.Transport = stream.HTTPUpgradeSettings
		default:
			return outboundIssue("outboundTransport", "network")
		}
		r.Transport.Type = strings.ToLower(stream.Network)
	}
	switch kind {
	case "shadowsocks":
		kind = "ss"
	case "vless", "vmess", "trojan", "ss":
	case "anytls", "hysteria2", "tuic":
		if v2 {
			return outboundIssue("outboundProtocol", "protocol")
		}
	default:
		return outboundIssue("outboundProtocol", "type / protocol")
	}
	template := map[string]any{"name": r.Tag, "type": kind, "udp": true}
	if fault := r.options(template, kind); fault != nil {
		return fault
	}
	emit := func(s outboundServer, u outboundAccount) *editorFault {
		if strings.TrimSpace(s.Address) == "" || strings.ContainsAny(s.Address, "/@?#\\") || strings.IndexFunc(s.Address, func(c rune) bool { return unicode.IsControl(c) || unicode.IsSpace(c) }) >= 0 {
			return outboundIssue("outboundServer", "server / address")
		}
		port, err := strconv.Atoi(string(s.Port))
		if err != nil || port < 1 || port > 65535 {
			return outboundIssue("port", "port")
		}
		n := make(map[string]any, len(template)+6)
		for k, v := range template {
			n[k] = v
		}
		n["server"], n["port"] = s.Address, port
		if kind == "vmess" || kind == "vless" || kind == "tuic" {
			if strings.TrimSpace(u.ID) == "" {
				return outboundIssue("missing", "uuid / id")
			}
			n["uuid"] = u.ID
		}
		if kind != "vmess" && kind != "vless" {
			if s.Password == "" {
				return outboundIssue("missing", "password")
			}
			n["password"] = s.Password
		}
		switch kind {
		case "vless":
			if u.Flow != "" {
				n["flow"] = u.Flow
			}
			if u.Encryption != "" && u.Encryption != "none" {
				n["encryption"] = u.Encryption
			}
		case "vmess":
			aid := 0
			if u.AlterID != "" {
				aid, err = strconv.Atoi(string(u.AlterID))
				if err != nil || aid < 0 || aid > 65535 {
					return outboundIssue("outboundJSON", "alterId")
				}
			}
			if u.Security == "" {
				u.Security = "auto"
			}
			n["alterid"], n["cipher"] = aid, u.Security
		case "ss":
			if s.Method == "" {
				return outboundIssue("missing", "method")
			}
			n["cipher"] = s.Method
		}
		return add(n)
	}
	if !v2 {
		return emit(outboundServer{Address: r.Server, Port: r.Port, Password: r.Password, Method: r.Method},
			outboundAccount{ID: r.UUID, Flow: r.Flow, Security: r.Security, AlterID: r.AlterID})
	}
	if kind == "vmess" || kind == "vless" {
		if len(r.Settings.VNext) == 0 {
			return outboundIssue("missing", "settings.vnext")
		}
		for _, server := range r.Settings.VNext {
			if len(server.Users) == 0 {
				return outboundIssue("missing", "users")
			}
			for _, user := range server.Users {
				if fault := emit(server, user); fault != nil {
					return fault
				}
			}
		}
	} else {
		if len(r.Settings.Servers) == 0 {
			return outboundIssue("missing", "settings.servers")
		}
		for _, server := range r.Settings.Servers {
			if fault := emit(server, outboundAccount{}); fault != nil {
				return fault
			}
		}
	}
	return nil
}

func (r *outboundRecord) options(n map[string]any, kind string) *editorFault {
	tls := r.TLS
	if tls.DisableSNI || len(tls.Certificate) > 0 || tls.CertificatePath != "" || len(tls.CertificatePins) > 0 || len(tls.PinnedPeerCertificateChainSha256) > 0 {
		return outboundIssue("outboundCert", "tls")
	}
	isV := kind == "vmess" || kind == "vless"
	reality := tls.Reality.Enabled || strings.EqualFold(r.StreamSettings.Security, "reality")
	secured := tls.Enabled != nil && *tls.Enabled || strings.EqualFold(r.StreamSettings.Security, "tls") || reality
	if kind == "ss" && secured {
		return outboundIssue("outboundTransport", "tls")
	}
	if !isV && kind != "ss" && tls.Enabled != nil && !*tls.Enabled {
		return outboundIssue("tls", "tls.enabled")
	}
	if isV {
		n["tls"] = secured
		if r.PacketEncoding != "" {
			n["packet-encoding"] = r.PacketEncoding
		}
	}
	if secured || !isV && kind != "ss" {
		if tls.Insecure || tls.AllowInsecure {
			n["skip-cert-verify"] = true
		}
		serverName := tls.SNI
		if serverName == "" {
			serverName = tls.ServerName
		}
		if serverName != "" {
			if isV {
				n["servername"] = serverName
			} else {
				n["sni"] = serverName
			}
		}
		if len(tls.ALPN) > 0 {
			n["alpn"] = tls.ALPN
		}
		fp := tls.Fingerprint
		if tls.UTLS.Enabled {
			fp = tls.UTLS.Fingerprint
		}
		if reality {
			key, sid := tls.PublicKey, tls.ShortID
			if tls.Reality.Enabled {
				key, sid = tls.Reality.PublicKey, tls.Reality.ShortID
			}
			if key == "" || (!isV && kind != "trojan") || tls.Enabled != nil && !*tls.Enabled {
				return outboundIssue("outboundTransport", "reality")
			}
			n["reality-opts"] = map[string]any{"public-key": key, "short-id": sid}
			if fp == "" {
				fp = "chrome"
			}
		}
		if fp != "" {
			n["client-fingerprint"] = fp
		}
	}
	if kind == "tuic" {
		if r.Congestion != "" {
			n["congestion-controller"] = r.Congestion
		}
		if r.Relay != "" {
			n["udp-relay-mode"] = r.Relay
		}
	}
	if kind == "hysteria2" && r.Obfs != nil {
		if r.Obfs.Type != "salamander" || r.Obfs.Password == "" {
			return outboundIssue("outboundTransport", "obfs")
		}
		n["obfs"], n["obfs-password"] = r.Obfs.Type, r.Obfs.Password
	}
	t := r.Transport
	if t.Type == "" || t.Type == "tcp" || t.Type == "raw" {
		return nil
	}
	if !isV && kind != "trojan" {
		return outboundIssue("outboundTransport", "transport")
	}
	switch t.Type {
	case "ws", "httpupgrade":
		opts := map[string]any{"path": t.Path}
		headers := map[string]string{}
		for k, v := range t.Headers {
			if entries, ok := v.([]any); ok && len(entries) == 1 {
				v = entries[0]
			}
			s, ok := v.(string)
			if !ok || strings.ContainsAny(k+s, "\r\n") {
				return outboundIssue("outboundTransport", "headers")
			}
			headers[k] = s
		}
		if t.Host != "" {
			headers["Host"] = t.Host
		}
		if len(headers) > 0 {
			opts["headers"] = headers
		}
		if t.Type == "httpupgrade" {
			opts["v2ray-http-upgrade"] = true
		}
		if t.EarlyData > 0 {
			opts["max-early-data"] = t.EarlyData
		}
		if t.EarlyHeader != "" {
			opts["early-data-header-name"] = t.EarlyHeader
		}
		n["network"], n["ws-opts"] = "ws", opts
	case "grpc":
		if t.Service == "" {
			t.Service = t.ServiceName
		}
		n["network"], n["grpc-opts"] = "grpc", map[string]any{"grpc-service-name": t.Service}
	default:
		return outboundIssue("outboundTransport", "transport")
	}
	return nil
}
