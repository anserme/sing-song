package runtime

import (
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
)

// BuildOutbounds
//   - 默认包含一个 { "type": "direct", "tag": "direct" } 出站
//   - 对于存在级联 SOCKS 的用户（SocksHost+SocksPort），按用户 ID 生成一个 socks 出站，tag=用户ID
//     供路由规则里使用：{ "auth_user": ["<id>"], "action": "route", "outbound": "<id>" }
func BuildOutbounds(users *[]api.UserInfo) []option.Outbound {
	outs := []option.Outbound{
		// 直接出站（用于 route.final 或兜底）
		{Type: "direct", Tag: "direct"},
	}

	if users == nil {
		return outs
	}

	for _, u := range *users {
		if u.SOCKSHost == "" || u.SOCKSPort == 0 {
			continue
		}
		uid := strconv.Itoa(u.ID)

		// 构造 socks 出站
		socks := &option.SOCKSOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     u.SOCKSHost,
				ServerPort: u.SOCKSPort,
			},
			Version: "5",
		}
		if u.SOCKSUser != "" {
			socks.Username = u.SOCKSUser
			socks.Password = u.SOCKSPassword
		}

		outs = append(outs, option.Outbound{
			Type:    "socks",
			Tag:     uid,
			Options: socks,
		})
	}

	return outs
}
