package api

import (
	"errors"
	"fmt"
)

// UserInfo 统一承载不同协议的用户字段（并集模型）。
// 直接 json.Unmarshal 面板返回的用户数组即可。
type UserInfo struct {
	ID int `json:"id"`

	// 身份凭据（按节点类型使用）
	UUID     string `json:"uuid,omitempty"`     // vless / tuic
	Password string `json:"password,omitempty"` // trojan/ss/hysteria/anytls/naive / tuic

	// 限制项（0 表示不限制）
	SpeedLimitMbps float64 `json:"speed_limit,omitempty"`  // 用户限速，Mbps
	DeviceLimit    int     `json:"device_limit,omitempty"` // 允许的 IP 数
	TCPLimit       int     `json:"tcp_limit,omitempty"`    // TCP 连接数

	// 可选：级联 SOCKS（不一定出现）
	SOCKSHost     string `json:"socks_host,omitempty"`
	SOCKSPort     uint16 `json:"socks_port,omitempty"`
	SOCKSUser     string `json:"socks_username,omitempty"`
	SOCKSPassword string `json:"socks_password,omitempty"`
}

// -------- 便捷方法 --------

// SpeedLimitBps 将 Mbps → Bytes/s（0 表示不限）
func (u *UserInfo) SpeedLimitBps() uint64 {
	if u == nil || u.SpeedLimitMbps <= 0 {
		return 0
	}
	return uint64(u.SpeedLimitMbps * 1_000_000 / 8.0)
}

// HasSOCKSUpstream 是否配置了级联 SOCKS
func (u *UserInfo) HasSOCKSUpstream() bool {
	return u.SOCKSHost != "" && u.SOCKSPort != 0
}

// ValidateFor 按节点类型校验用户必需字段
func (u *UserInfo) ValidateFor(nt NodeType) error {
	if u == nil {
		return errors.New("nil user")
	}
	if u.ID <= 0 {
		return errors.New("invalid user id")
	}
	switch nt {
	case NodeVLESS:
		if u.UUID == "" {
			return errors.New("vless requires uuid")
		}
	case NodeTrojan, NodeShadowsocks, NodeHysteria2, NodeAnyTLS, NodeNaive:
		if u.Password == "" {
			return fmt.Errorf("%s requires password", nt)
		}
	case NodeTUIC:
		if u.UUID == "" || u.Password == "" {
			return errors.New("tuic requires both uuid and password")
		}
	default:
		// 未知类型时不强校验，留给上层决定
	}
	return nil
}

// CredFor 按节点类型返回需要用到的凭据（uuid/password）
func (u *UserInfo) CredFor(nt NodeType) (uuid string, password string, err error) {
	if err = u.ValidateFor(nt); err != nil {
		return "", "", err
	}
	switch nt {
	case NodeVLESS:
		return u.UUID, "", nil
	case NodeTrojan, NodeShadowsocks, NodeHysteria2, NodeAnyTLS, NodeNaive:
		return "", u.Password, nil
	case NodeTUIC:
		return u.UUID, u.Password, nil
	default:
		// 兜底：都返回，交给上层判断
		return u.UUID, u.Password, nil
	}
}
