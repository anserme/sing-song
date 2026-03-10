package inbound

import (
	"fmt"
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildHysteria2Inbound 生成最小字段的 hysteria2 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - up_mbps/down_mbps：来自 node.Config.UpMbps / DownMbps
// - obfs：type 固定 "salamander"，password 来自 node.Config.ObfsPassword（为空则不输出 obfs）
// - users：来自 users（id -> name，password 必填；空密码跳过）
// - TLS 不在此处生成，由外层装配器填充 InboundTLSOptionsContainer。
func BuildHysteria2Inbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("hysteria2 inbound: empty port")
	}

	// 组装 users
	var hyUsers []option.Hysteria2User
	if users != nil {
		hyUsers = make([]option.Hysteria2User, 0, len(*users))
		for _, u := range *users {
			if u.Password == "" {
				continue
			}
			hyUsers = append(hyUsers, option.Hysteria2User{
				Name:     strconv.Itoa(u.ID),
				Password: u.Password,
			})
		}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.Hysteria2InboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:        &l,
			ListenPort:    uint16(node.Config.Port),
			ProxyProtocol: proxyProtocol,
		},
		UpMbps:   int(node.Config.UpMbps),
		DownMbps: int(node.Config.DownMbps),
		Users:    hyUsers,
		// TLS / Masquerade / IgnoreClientBandwidth / BrutalDebug 等由外层按需填充
	}

	// obfs：type 固定 "salamander"，password 从 config 取；为空则不设置 obfs
	if pw := node.Config.ObfsPassword; pw != "" {
		opts.Obfs = &option.Hysteria2Obfs{
			Type:     "salamander",
			Password: pw,
		}
	}

	return option.Inbound{
		Type:    "hysteria2",
		Tag:     "hy2-in",
		Options: opts,
	}, nil
}

// BuildHysteria2Users 从用户信息构建 Hysteria2 用户列表
func BuildHysteria2Users(users *[]api.UserInfo) []option.Hysteria2User {
	if users == nil || len(*users) == 0 {
		return nil
	}

	hyUsers := make([]option.Hysteria2User, 0, len(*users))
	for _, u := range *users {
		if u.Password == "" {
			continue
		}
		hyUsers = append(hyUsers, option.Hysteria2User{
			Name:     strconv.Itoa(u.ID), // 用 ID 作为 name
			Password: u.Password,
		})
	}

	return hyUsers
}
