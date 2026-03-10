package runtime

import "github.com/sagernet/sing-box/song/api"

/* ---------------- config.json 基础字段 ---------------- */

// PanelConfig 描述面板连接及TLS配置
type PanelConfig struct {
	PanelType      string       `json:"panel_type"`                // 面板类型，如 "soga"
	APIHost        string       `json:"api_host"`                  // 面板地址
	APIKey         string       `json:"api_key"`                   // 面板 API 密钥
	NodeID         int          `json:"node_id"`                   // 节点 ID
	NodeType       api.NodeType `json:"node_type,omitempty"`       // 节点类型，如 "ss" / "vless" / "trojan"
	UpdateEverySec int          `json:"update_interval,omitempty"` // 更新间隔（秒），<=0 使用默认
	LogLevel       string       `json:"log_level,omitempty"`       // 日志等级
	LogFile        string       `json:"log_file,omitempty"`        // 日志文件路径
	LogConsole     bool         `json:"log_console,omitempty"`     // 是否输出到控制台
	InboundTagHint string       `json:"in_tag,omitempty"`          // 入站标识提示，可选
	ProxyProtocol  bool         `json:"proxy_protocol,omitempty"`  // 是否开启 ProxyProtocol

	TCPBrutal bool `json:"tcp_brutal,omitempty"` // 是否启用 tcp_brutal
	UpMbps    int  `json:"up_mbps,omitempty"`    // 上行 Mbps
	DownMbps  int  `json:"down_mbps,omitempty"`  // 下行 Mbps

	TLS *TLSConfig `json:"tls,omitempty"` // TLS 配置
}
