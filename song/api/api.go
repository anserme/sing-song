package api

import (
	"fmt"
	"strings"
)

// 面板统一接口（保持你的定义）
type API interface {
	GetNodeInfo() (*NodeInfo, error)
	GetUserList() (*[]UserInfo, error)
	ReportNodeStatus(*NodeStatus) error
	ReportNodeOnlineUsers(*[]OnlineUser) error
	ReportUserTraffic(*[]UserTraffic) error
	GetNodeRule() (*[]DetectRule, error)
	ReportIllegal(*[]DetectResult) error
	Debug()
}

// Builder: 适配器构造函数签名（按你现在的入参）
type Builder func(apiHost string, nodeID int, nodeType, nodeKey string, timeoutSec int) (API, error)

var registry = map[string]Builder{}

// 适配器在自己的包里 init() 时调用
func Register(name string, b Builder) {
	k := strings.ToLower(strings.TrimSpace(name))
	if k == "" {
		panic("api.Register: empty name")
	}
	if _, ok := registry[k]; ok {
		panic("api.Register: duplicate name: " + k)
	}
	registry[k] = b
}

// 工厂：根据 panelType 找到对应 Builder 并创建
func New(panelType, apiHost string, nodeID int, nodeType, nodeKey string, timeoutSec int) (API, error) {
	k := strings.ToLower(strings.TrimSpace(panelType))
	b, ok := registry[k]
	if !ok {
		return nil, fmt.Errorf("unknown panel type: %s", panelType)
	}
	return b(apiHost, nodeID, nodeType, nodeKey, timeoutSec)
}
