package runtime

// TLSConfig 描述了 TLS/ACME/Reality 的运行时配置（非面板返回）。
// - enabled / server_name 为显式字段
// - 其他全部可选（omitempty）
type TLSConfig struct {
	Enabled         bool           `json:"enabled"`                    // 显式开关
	ServerName      string         `json:"server_name"`                // 显式 SNI
	CertificatePath string         `json:"certificate_path,omitempty"` // 可选：证书文件路径
	KeyPath         string         `json:"key_path,omitempty"`         // 可选：私钥文件路径
	ACME            *ACMEConfig    `json:"acme,omitempty"`             // 可选：自动签发证书
	Reality         *RealityConfig `json:"reality,omitempty"`          // 可选：Reality 配置
}

// ACMEConfig 对应 acme 字段
type ACMEConfig struct {
	Domain                  []string              `json:"domain,omitempty"`
	DataDirectory           string                `json:"data_directory,omitempty"`
	DefaultServerName       string                `json:"default_server_name,omitempty"`
	Email                   string                `json:"email,omitempty"`
	Provider                string                `json:"provider,omitempty"` // e.g. "letsencrypt"
	DisableHTTPChallenge    bool                  `json:"disable_http_challenge,omitempty"`
	DisableTLSALPNChallenge bool                  `json:"disable_tls_alpn_challenge,omitempty"`
	DNS01Challenge          *DNS01ChallengeConfig `json:"dns01_challenge,omitempty"`
}

// DNS01ChallengeConfig 对应 acme.dns01_challenge
type DNS01ChallengeConfig struct {
	Provider string `json:"provider,omitempty"`  // e.g. "cloudflare"
	APIToken string `json:"api_token,omitempty"` // DNS 提供商的 Token
}

// RealityConfig 对应 reality 字段
type RealityConfig struct {
	Enabled    bool              `json:"enabled"`               // Reality 开关
	Handshake  *RealityHandshake `json:"handshake,omitempty"`   // 初始握手目标
	PrivateKey string            `json:"private_key,omitempty"` // 私钥
	ShortID    []string          `json:"short_id,omitempty"`    // 短 ID 列表
}

// RealityHandshake 对应 reality.handshake
type RealityHandshake struct {
	Server     string `json:"server,omitempty"`      // 例如 "google.com"
	ServerPort int    `json:"server_port,omitempty"` // 例如 443
}

// 小工具：是否启用 TLS
func (c *TLSConfig) IsEnabled() bool { return c != nil && c.Enabled }
