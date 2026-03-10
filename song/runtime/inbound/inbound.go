package inbound

import (
	"fmt"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
)

// BuildInbounds 统一入口：
// - proto：协议类型（因为 NodeInfo 里没有 type，这里由外部显式传入）
// - tls  ：可选 TLS 配置；对支持 TLS 的协议（trojan/naive/anytls/hysteria2）在此注入。
// 目前实现：ss / trojan / naive / anytls / hysteria2
func BuildInbounds(
	proto api.NodeType,
	node *api.NodeInfo,
	users *[]api.UserInfo,
	tls *option.InboundTLSOptions,
	proxyProtocol bool,
	tcpBrutal bool,
	upMbps int,
	downMbps int,
) ([]option.Inbound, error) {
	if node == nil {
		return nil, fmt.Errorf("nil node")
	}

	var (
		in  option.Inbound
		err error
	)

	switch proto {
	case api.NodeShadowsocks:
		in, err = BuildShadowsocksInbound(node, users, proxyProtocol, tcpBrutal, upMbps, downMbps)

	case api.NodeTrojan:
		in, err = BuildTrojanInbound(node, users, proxyProtocol, tcpBrutal, upMbps, downMbps)
		if err == nil && tls != nil {
			if opts, ok := in.Options.(*option.TrojanInboundOptions); ok {
				opts.InboundTLSOptionsContainer = option.InboundTLSOptionsContainer{TLS: tls}
			}
		}

	case api.NodeNaive:
		in, err = BuildNaiveInbound(node, users, proxyProtocol)
		if err == nil && tls != nil {
			if opts, ok := in.Options.(*option.NaiveInboundOptions); ok {
				opts.InboundTLSOptionsContainer = option.InboundTLSOptionsContainer{TLS: tls}
			}
		}

	case api.NodeAnyTLS:
		in, err = BuildAnyTLSInbound(node, users, proxyProtocol)
		if err == nil && tls != nil {
			if opts, ok := in.Options.(*option.AnyTLSInboundOptions); ok {
				opts.InboundTLSOptionsContainer = option.InboundTLSOptionsContainer{TLS: tls}
			}
		}

	case api.NodeHysteria2:
		in, err = BuildHysteria2Inbound(node, users, proxyProtocol)
		if err == nil && tls != nil {
			if opts, ok := in.Options.(*option.Hysteria2InboundOptions); ok {
				opts.InboundTLSOptionsContainer = option.InboundTLSOptionsContainer{TLS: tls}
			}
		}

	case api.NodeVLESS:
		in, err = BuildVLESSInbound(node, users, proxyProtocol, tcpBrutal, upMbps, downMbps)

	default:
		return nil, fmt.Errorf("unsupported inbound node type: %s", proto)
	}

	if err != nil {
		return nil, err
	}
	return []option.Inbound{in}, nil
}
