package inbound

import (
	"fmt"
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildAnyTLSInbound 生成最小字段的 anytls 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - users：来自 users（id -> name，password -> password；空密码跳过）
// - padding_scheme：来自 node.Config.PaddingScheme
// - TLS 不在此处生成，由外层装配器填充 InboundTLSOptionsContainer。
func BuildAnyTLSInbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("anytls inbound: empty port")
	}

	// 组装 users
	var atUsers []option.AnyTLSUser
	if users != nil {
		atUsers = make([]option.AnyTLSUser, 0, len(*users))
		for _, u := range *users {
			if u.Password == "" {
				continue
			}
			atUsers = append(atUsers, option.AnyTLSUser{
				Name:     strconv.Itoa(u.ID),
				Password: u.Password,
			})
		}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.AnyTLSInboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:        &l,
			ListenPort:    uint16(node.Config.Port),
			ProxyProtocol: proxyProtocol,
		},
		Users: atUsers,
	}
	// padding_scheme
	if len(node.Config.PaddingScheme) > 0 {
		opts.PaddingScheme = badoption.Listable[string](node.Config.PaddingScheme)
	}

	return option.Inbound{
		Type:    "anytls",
		Tag:     "anytls-in",
		Options: opts,
	}, nil
}

// BuildAnyTLSUsers 从用户信息构建 AnyTLS 用户列表
func BuildAnyTLSUsers(users *[]api.UserInfo) []option.AnyTLSUser {
	if users == nil || len(*users) == 0 {
		return nil
	}

	atUsers := make([]option.AnyTLSUser, 0, len(*users))
	for _, u := range *users {
		if u.Password == "" {
			continue
		}
		atUsers = append(atUsers, option.AnyTLSUser{
			Name:     strconv.Itoa(u.ID), // 用 ID 作为 name
			Password: u.Password,
		})
	}

	return atUsers
}
