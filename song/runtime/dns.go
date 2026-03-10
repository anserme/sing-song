package runtime

import "github.com/sagernet/sing-box/option"

// BuildDefaultDNS 生成一个固定的 DNS 配置：仅使用系统解析器。
// - 不启用 FakeIP / 规则 / 反向映射
// - 只填 servers，满足你的“只需配置 server”诉求
func BuildDefaultDNS() *option.DNSOptions {
	return &option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{
			Servers: []option.DNSServerOptions{
				{
					Type: "udp",        // 使用tls
					Tag:  "cloudflare", // 给个稳定的 tag，便于路由/调试引用
					Options: &option.RemoteDNSServerOptions{
						DNSServerAddressOptions: option.DNSServerAddressOptions{
							Server: "1.1.1.1",
						},
					},
				},
			},
			// Rules/Final/ReverseMapping 均不配置
		},
	}
}
