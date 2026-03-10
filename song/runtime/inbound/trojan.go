package inbound

import (
	"fmt"
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildTrojanInbound 生成一个最小字段的 Trojan 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - 多用户：来自 users（id 作为 name，password 作为密码；空密码跳过）
// - TLS 不在此处生成，由外部装配器按需填充 TrojanInboundOptions 的 TLS 容器。
func BuildTrojanInbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool, tcpBrutal bool, upMbps int, downMbps int) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("trojan inbound: empty port")
	}

	// 组装 trojan users（仅使用密码，id 作为 name）
	var tjUsers []option.TrojanUser
	if users != nil {
		tjUsers = make([]option.TrojanUser, 0, len(*users))
		for _, u := range *users {
			if u.Password == "" {
				continue
			}
			tjUsers = append(tjUsers, option.TrojanUser{
				Name:     strconv.Itoa(u.ID),
				Password: u.Password,
			})
		}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.TrojanInboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:        &l,
			ListenPort:    uint16(node.Config.Port),
			ProxyProtocol: proxyProtocol,
		},
		Multiplex: &option.InboundMultiplexOptions{
			Enabled: true,
			Padding: false,
			Brutal: &option.BrutalOptions{
				Enabled:  tcpBrutal,
				UpMbps:   upMbps,
				DownMbps: downMbps,
			},
		},
		Users: tjUsers,
		// TLS/Transport/Fallback 等均由外层按需填充
	}

	return option.Inbound{
		Type:    "trojan",
		Tag:     "trojan-in",
		Options: opts,
	}, nil
}

// BuildTrojanUsers 从用户信息构建 Trojan 用户列表
func BuildTrojanUsers(users *[]api.UserInfo) []option.TrojanUser {
	if users == nil || len(*users) == 0 {
		return nil
	}

	tjUsers := make([]option.TrojanUser, 0, len(*users))
	for _, u := range *users {
		if u.Password == "" {
			continue
		}
		tjUsers = append(tjUsers, option.TrojanUser{
			Name:     strconv.Itoa(u.ID), // 用 ID 作为 name
			Password: u.Password,
		})
	}

	return tjUsers
}
