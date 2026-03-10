package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	_ "github.com/sagernet/sing-box/song/api/soga"
	_ "github.com/sagernet/sing-box/song/api/xboard"
	inboundrt "github.com/sagernet/sing-box/song/runtime/inbound"
)

// PanelClient 封装面板配置、API 客户端及缓存数据
type PanelClient struct {
	cfg    PanelConfig
	client api.API

	// 缓存的面板数据
	node        *api.NodeInfo
	users       []api.UserInfo
	detectRules []api.DetectRule

	// 检测规则ID到路由规则索引的映射 (DetectRule.ID -> rules数组中的索引)
	detectRuleIndexMap map[int]int

	outboundConfigs map[string]option.Outbound // 保存配置用于比较
}

// NewPanelClient 从文件加载配置并初始化面板客户端
func NewPanelClient(cfgPath string) (*PanelClient, error) {
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var pc PanelConfig
	if err := json.Unmarshal(data, &pc); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	client, err := newAPI(pc)
	if err != nil {
		return nil, err
	}

	return &PanelClient{
		cfg:    pc,
		client: client,
	}, nil
}

// newAPI 根据 panel_type 选择面板客户端
func newAPI(pc PanelConfig) (api.API, error) {
	// 兼容空 node_type 的情况
	nodeType := string(pc.NodeType)
	if nodeType == "" {
		// 根据不同面板设置默认值
		switch strings.ToLower(pc.PanelType) {
		case "soga":
			nodeType = "ss"
		case "xboard":
			nodeType = "vmess"
		default:
			nodeType = "vmess"
		}
	}

	// 默认超时 15s
	timeoutSec := 15
	// 如果 PanelConfig 有 TimeoutSec 字段，可以这样用：
	// if pc.TimeoutSec > 0 {
	//     timeoutSec = pc.TimeoutSec
	// }

	// 使用统一的工厂函数创建客户端
	return api.New(
		pc.PanelType,
		pc.APIHost,
		pc.NodeID,
		nodeType,
		pc.APIKey,
		timeoutSec,
	)
}

// BootstrapOptions 使用缓存的面板数据生成 sing-box 配置
func (p *PanelClient) BootstrapOptions(ctx context.Context) (option.Options, error) {
	if p.node == nil {
		return option.Options{}, fmt.Errorf("panel data not fetched, call FetchPanelData first")
	}

	// 组装 TLS（可为空）
	var tlsInbound *option.InboundTLSOptions
	if p.cfg.TLS != nil && p.cfg.TLS.IsEnabled() {
		tlsInbound = AssembleInboundTLSOptions(p.cfg.TLS)
	}

	// 组装 Inbounds（按节点协议）
	inbounds, err := inboundrt.BuildInbounds(p.cfg.NodeType, p.node, &p.users, tlsInbound, p.cfg.ProxyProtocol, p.cfg.TCPBrutal, p.cfg.UpMbps, p.cfg.DownMbps)
	if err != nil {
		return option.Options{}, fmt.Errorf("build inbounds: %w", err)
	}

	// 组装 Outbounds（包含 direct 与每个用户的级联 socks 出站）
	outbounds := BuildOutbounds(&p.users)

	// 初始化配置缓存
	if p.outboundConfigs == nil {
		p.outboundConfigs = make(map[string]option.Outbound)
	}

	// 保存初始 outbound 配置到缓存
	for _, outbound := range outbounds {
		if outbound.Tag != "" {
			p.outboundConfigs[outbound.Tag] = outbound
		}
	}

	// 组装 Route（默认规则 + 每个带 socks 的用户一条 route 规则 + 审计规则）
	// 同时获取检测规则ID到路由规则索引的映射
	route, detectRuleIndexMap := BuildRouteOptions(&p.users, &p.detectRules)

	// 存储映射到 PanelClient
	p.detectRuleIndexMap = detectRuleIndexMap

	// 固定的 DNS/LOG
	dns := BuildDefaultDNS()
	logOpt := BuildDefaultLog(p.cfg.LogLevel)

	// 汇总为 sing-box Options
	opts := option.Options{
		Log:       logOpt,
		DNS:       dns,
		Inbounds:  inbounds,
		Outbounds: outbounds,
		Route:     route,
	}

	return opts, nil
}
