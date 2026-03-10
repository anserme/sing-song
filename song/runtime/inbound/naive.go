package inbound

import (
	"fmt"
	"net/netip"
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildNaiveInbound 生成一个最小字段的 Naive 入站。
// - 监听地址固定 "0.0.0.0"
// - 监听端口：node.Config.Port
// - 多用户：来自 users（id 作为 username，password 作为密码；空密码跳过）
// - TLS 不在此处生成，由外部装配器按需填充 NaiveInboundOptions 的 TLS 容器。
func BuildNaiveInbound(node *api.NodeInfo, users *[]api.UserInfo, proxyProtocol bool) (option.Inbound, error) {
	if node == nil {
		return option.Inbound{}, fmt.Errorf("nil node")
	}
	if node.Config.Port == 0 {
		return option.Inbound{}, fmt.Errorf("naive inbound: empty port")
	}

	// 组装 users（auth.User: Username/Password）
	var nvUsers []auth.User
	if users != nil {
		nvUsers = make([]auth.User, 0, len(*users))
		for _, u := range *users {
			if u.Password == "" {
				continue
			}
			nvUsers = append(nvUsers, auth.User{
				Username: strconv.Itoa(u.ID), // 用 id 作为 username
				Password: u.Password,
			})
		}
	}

	// listen = "0.0.0.0"
	v4unspec := netip.AddrFrom4([4]byte{0, 0, 0, 0})
	l := badoption.Addr(v4unspec)

	opts := &option.NaiveInboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:        &l,
			ListenPort:    uint16(node.Config.Port),
			ProxyProtocol: proxyProtocol,
		},
		Users: nvUsers,
		// TLS/Network 等由外层按需补充
	}

	return option.Inbound{
		Type:    "naive",
		Tag:     "naive-in",
		Options: opts,
	}, nil
}

// BuildNaiveUsers 从用户信息构建 Naive 入站用户列表
func BuildNaiveUsers(users *[]api.UserInfo) []auth.User {
	if users == nil || len(*users) == 0 {
		return nil
	}

	nvUsers := make([]auth.User, 0, len(*users))
	for _, u := range *users {
		if u.Password == "" {
			continue
		}
		nvUsers = append(nvUsers, auth.User{
			Username: strconv.Itoa(u.ID), // 用 ID 作为用户名
			Password: u.Password,
		})
	}

	return nvUsers
}
