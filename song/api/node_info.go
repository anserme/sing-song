package api

import "time"

// ---- 统一外层 ----

type NodeInfo struct {
	Basic  *NodeBasic `json:"basic,omitempty"` // 可省略
	Config NodeConfig `json:"config"`          // 协议信息（并集字段）
}

// 基础信息：拉/推间隔（秒），节点总限速（Mbps；0=不限）
type NodeBasic struct {
	PullIntervalSec int     `json:"pull_interval,omitempty"`
	PushIntervalSec int     `json:"push_interval,omitempty"`
	SpeedLimitMbps  float64 `json:"speed_limit,omitempty"`
}

// 节点类型（如需用到）
type NodeType string

const (
	NodeTrojan      NodeType = "trojan"
	NodeShadowsocks NodeType = "ss"
	NodeVLESS       NodeType = "vless"
	NodeHysteria2   NodeType = "hysteria"
	NodeAnyTLS      NodeType = "anytls"
	NodeTUIC        NodeType = "tuic"
	NodeNaive       NodeType = "naive"
)

// 所有协议的“并集字段”
// 兼容：ws/tcp/http/h2/grpc、reality、trojan、ss、hysteria、anytls(padding_scheme)、tuic(4字段)
type NodeConfig struct {
	// 通用
	Port       uint32 `json:"port"`
	StreamType string `json:"stream_type,omitempty"` // tcp/ws/http/h2/grpc
	TLSType    string `json:"tls_type,omitempty"`    // none/tls/reality

	// 传输可选
	Path        string `json:"path,omitempty"`         // ws/http
	ServiceName string `json:"service_name,omitempty"` // grpc

	// reality 可选
	Flow        string   `json:"flow,omitempty"`
	ServerNames []string `json:"server_names,omitempty"`
	PrivateKey  string   `json:"private_key,omitempty"`
	ShortIDs    []string `json:"short_ids,omitempty"`
	Dest        string   `json:"dest,omitempty"` // host:port

	// shadowsocks 可选
	Cipher   string `json:"cipher,omitempty"`
	Password string `json:"password,omitempty"` // ss2022 base64
	Obfs     string `json:"obfs,omitempty"`     // plain/simple_obfs_http
	Host     string `json:"host,omitempty"`     // simple_obfs_http

	// hysteria 可选
	ObfsPassword string `json:"obfs_password,omitempty"`
	UpMbps       uint32 `json:"up_mbps,omitempty"`
	DownMbps     uint32 `json:"down_mbps,omitempty"`

	// anytls 可选
	PaddingScheme []string `json:"padding_scheme,omitempty"` // 例如 ["stop=8","0=30-30",...]

	// tuic 可选
	CongestionControl string `json:"congestion_control,omitempty"` // 例: "cubic", "bbr"
	AuthTimeoutStr    string `json:"auth_timeout,omitempty"`       // "3s"
	ZeroRTTHandshake  bool   `json:"zero_rtt_handshake,omitempty"`
	HeartbeatStr      string `json:"heartbeat,omitempty"` // "10s"
}

// ---- 小工具（可选）----

func (b *NodeBasic) PullInterval() time.Duration {
	if b == nil || b.PullIntervalSec <= 0 {
		return 0
	}
	return time.Duration(b.PullIntervalSec) * time.Second
}

func (b *NodeBasic) PushInterval() time.Duration {
	if b == nil || b.PushIntervalSec <= 0 {
		return 0
	}
	return time.Duration(b.PushIntervalSec) * time.Second
}

// 1 Mbps = 1e6 bit/s
func (b *NodeBasic) SpeedLimitBps() uint64 {
	if b == nil || b.SpeedLimitMbps <= 0 {
		return 0
	}
	return uint64(b.SpeedLimitMbps * 1_000_000 / 8.0)
}

// TUIC: 把 "3s"/"10s" 解析成 Duration（解析失败返回 0）
func (c *NodeConfig) AuthTimeout() time.Duration {
	d, _ := time.ParseDuration(c.AuthTimeoutStr)
	return d
}
func (c *NodeConfig) Heartbeat() time.Duration {
	d, _ := time.ParseDuration(c.HeartbeatStr)
	return d
}
