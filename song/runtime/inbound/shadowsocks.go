package inbound

import (
	"fmt"
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// Shadowsocks inbound（修正版：listen 显式设为 0.0.0.0）
func BuildShadowsocksInbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool, tcpBrutal bool, upMbps int, downMbps int) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("shadowsocks inbound: empty port")
	}
	if node.Config.Cipher == "" {
		return option.Inbound{}, fmt.Errorf("shadowsocks inbound: empty cipher(method)")
	}

	// 组装 users
	var ssUsers []option.ShadowsocksUser
	if users != nil {
		ssUsers = make([]option.ShadowsocksUser, 0, len(*users))
		for _, u := range *users {
			if u.Password == "" {
				continue
			}
			ssUsers = append(ssUsers, option.ShadowsocksUser{
				Name:     strconv.Itoa(u.ID), // 用 id 作为 name
				Password: u.Password,
			})
		}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.ShadowsocksInboundOptions{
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
		Method:   node.Config.Cipher,
		Password: node.Config.Password, // 可为空，仅走多用户
		Users:    ssUsers,
	}

	return option.Inbound{
		Type:    "shadowsocks",
		Tag:     "shadowsocks-in",
		Options: opts,
	}, nil
}

// BuildShadowsocksUsers 从用户信息构建 Shadowsocks 用户列表
func BuildShadowsocksUsers(users *[]api.UserInfo) []option.ShadowsocksUser {
	if users == nil || len(*users) == 0 {
		return nil
	}

	ssUsers := make([]option.ShadowsocksUser, 0, len(*users))
	for _, u := range *users {
		if u.Password == "" {
			continue
		}
		ssUsers = append(ssUsers, option.ShadowsocksUser{
			Name:     strconv.Itoa(u.ID), // 用 ID 作为用户名
			Password: u.Password,
		})
	}

	return ssUsers
}
