package runtime

import (
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
)

// AssembleInboundTLSOptions 把运行时 TLS 配置转换为 sing-box 的 InboundTLSOptions。
// - cfg 为 nil 或未启用时返回 nil
// - 不做“证书路径 vs. ACME 二选一”的校验，原样映射
// - Reality 仅在 cfg.Reality.Enabled==true 时生成
func AssembleInboundTLSOptions(cfg *TLSConfig) *option.InboundTLSOptions {
	if cfg == nil || !cfg.Enabled {
		return nil
	}

	tls := &option.InboundTLSOptions{
		Enabled:    true,
		ServerName: cfg.ServerName,
	}

	// 证书路径（可选）
	if cfg.CertificatePath != "" {
		tls.CertificatePath = cfg.CertificatePath
	}
	if cfg.KeyPath != "" {
		tls.KeyPath = cfg.KeyPath
	}

	// ACME（可选）
	if cfg.ACME != nil {
		if acme := assembleInboundACME(cfg.ACME); acme != nil {
			tls.ACME = acme
		}
	}

	// Reality（可选）
	if cfg.Reality != nil && cfg.Reality.Enabled {
		if r := assembleInboundReality(cfg.Reality); r != nil {
			tls.Reality = r
		}
	}

	return tls
}

// —— 内部构造：ACME ——
// 仅实现示例中的 cloudflare（dns01_challenge.api_token）。
// 其它 provider 为避免触发 sing-box 的严格校验，直接忽略（不生成 dns01_challenge）。
func assembleInboundACME(a *ACMEConfig) *option.InboundACMEOptions {
	if a == nil {
		return nil
	}
	out := &option.InboundACMEOptions{
		Domain:                  badoption.Listable[string](append([]string(nil), a.Domain...)),
		DataDirectory:           a.DataDirectory,
		DefaultServerName:       a.DefaultServerName,
		Email:                   a.Email,
		Provider:                a.Provider, // 例如 "letsencrypt"
		DisableHTTPChallenge:    a.DisableHTTPChallenge,
		DisableTLSALPNChallenge: a.DisableTLSALPNChallenge,
	}

	// dns01_challenge（仅 cloudflare）
	if a.DNS01Challenge != nil && a.DNS01Challenge.Provider == "cloudflare" {
		out.DNS01Challenge = &option.ACMEDNS01ChallengeOptions{
			Provider: "cloudflare",
			CloudflareOptions: option.ACMEDNS01CloudflareOptions{
				APIToken: a.DNS01Challenge.APIToken,
			},
		}
		// 注意：若设置其他 provider，sing-box 的序列化会校验 provider 值并期望对应子结构；
		// 为避免错误，这里仅在 cloudflare 时生成，其他值直接忽略（不生成 dns01_challenge）。
	}

	return out
}

// —— 内部构造：Reality ——
// 把你的 RealityConfig 映射到 InboundRealityOptions。
// Handshake 仅需要 server/server_port；private_key/short_id 直接映射。
func assembleInboundReality(r *RealityConfig) *option.InboundRealityOptions {
	if r == nil || !r.Enabled {
		return nil
	}
	out := &option.InboundRealityOptions{
		Enabled:    true,
		PrivateKey: r.PrivateKey,
	}
	if len(r.ShortID) > 0 {
		out.ShortID = badoption.Listable[string](append([]string(nil), r.ShortID...))
	}
	if r.Handshake != nil {
		out.Handshake.Server = r.Handshake.Server
		out.Handshake.ServerPort = uint16(r.Handshake.ServerPort)
	}
	return out
}
