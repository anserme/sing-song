package inbound

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildVLESSInbound 生成最小字段的 VLESS 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - users：来自 users（id -> name，UUID -> UUID；空密码跳过）
// BuildVLESSInbound 生成最小字段的 VLESS 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - users：来自 users（id -> name，UUID -> UUID；空密码跳过）
func BuildVLESSInbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool, tcpBrutal bool, upMbps int, downMbps int) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("VLESS inbound: empty port")
	}

	// 组装 users
	var vlessUsers []option.VLESSUser
	if users != nil {
		vlessUsers = make([]option.VLESSUser, 0, len(*users))
		for _, u := range *users {
			if u.UUID == "" {
				continue
			}
			vlessUsers = append(vlessUsers, option.VLESSUser{
				Name: strconv.Itoa(u.ID),
				UUID: u.UUID,
			})
		}
	}

	// 解析 Dest 为 server:port
	parts := strings.Split(node.Config.Dest, ":")
	if len(parts) != 2 {
		return option.Inbound{}, fmt.Errorf("invalid dest format, expected 'server:port', got: %s", node.Config.Dest)
	}
	server := parts[0]
	port, err := strconv.ParseUint(parts[1], 10, 16)
	if err != nil {
		return option.Inbound{}, fmt.Errorf("invalid port in dest '%s': %w", node.Config.Dest, err)
	}
	serverPort := uint16(port)

	// 转换 ShortIDs 为 badoption.Listable[string]
	var shortIDs badoption.Listable[string]
	if node.Config.ShortIDs != nil && len(node.Config.ShortIDs) > 0 {
		shortIDs = badoption.Listable[string](node.Config.ShortIDs)
	} else {
		shortIDs = badoption.Listable[string]{}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.VLESSInboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:        &l,
			ListenPort:    uint16(node.Config.Port),
			ProxyProtocol: proxyProtocol,
		},
		InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
			TLS: &option.InboundTLSOptions{
				Enabled:    true,
				ServerName: server,
				Reality: &option.InboundRealityOptions{
					Enabled: true,
					Handshake: option.InboundRealityHandshakeOptions{
						ServerOptions: option.ServerOptions{
							Server:     server,
							ServerPort: serverPort,
						},
					},
					PrivateKey: node.Config.PrivateKey,
					ShortID:    shortIDs,
				},
			},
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
		Users: vlessUsers,
	}

	return option.Inbound{
		Type:    "vless",
		Tag:     "vless-in",
		Options: opts,
	}, nil
}

// BuildVLESSUsers 从用户信息构建 VLESS 用户列表
func BuildVLESSUsers(users *[]api.UserInfo) []option.VLESSUser {
	if users == nil || len(*users) == 0 {
		return nil
	}

	atUsers := make([]option.VLESSUser, 0, len(*users))
	for _, u := range *users {
		if u.UUID == "" {
			continue
		}
		atUsers = append(atUsers, option.VLESSUser{
			Name: strconv.Itoa(u.ID), // 用 ID 作为 name
			UUID: u.UUID,
		})
	}

	return atUsers
}
