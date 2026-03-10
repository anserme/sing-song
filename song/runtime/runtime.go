package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/sagernet/sing/common/json"
	"reflect"
	"strconv"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	E "github.com/sagernet/sing/common/exceptions"
)

// RuntimeUpdate 使用缓存的面板数据动态更新 box 中的用户、outbound 和 route
func (p *PanelClient) RuntimeUpdate(ctx context.Context, b *box.Box) error {
	if p.node == nil {
		return fmt.Errorf("panel data not fetched, call FetchPanelData first")
	}

	// 更新 Inbound 用户
	err := p.updateInboundUsers(b, &p.users)
	if err != nil {
		return fmt.Errorf("update inbound users: %w", err)
	}

	// 更新 Outbounds
	outbounds := BuildOutbounds(&p.users)
	err = p.updateOutbounds(ctx, b, outbounds)
	if err != nil {
		return fmt.Errorf("update outbounds: %w", err)
	}

	// 更新 Route（直接构建规则数组，同时获取检测规则映射）
	rules, detectRuleIndexMap := BuildRuleOptions(&p.users, &p.detectRules)

	// 存储映射到 PanelClient
	p.detectRuleIndexMap = detectRuleIndexMap

	err = p.updateRoute(b, rules)
	if err != nil {
		return fmt.Errorf("update route: %w", err)
	}

	return nil
}

// updateInboundUsers 更新 inbound 中的用户列表
func (p *PanelClient) updateInboundUsers(b *box.Box, users *[]api.UserInfo) error {
	inboundManager := b.Inbound()

	// 根据节点类型确定 inbound tag
	var inboundTag string
	switch p.cfg.NodeType {
	case "shadowsocks", "ss":
		inboundTag = "shadowsocks-in"
	case "trojan":
		inboundTag = "trojan-in"
	case "hysteria2", "hy2":
		inboundTag = "hysteria2-in"
	case "anytls":
		inboundTag = "anytls-in"
	case "vless":
		inboundTag = "vless-in"
	default:
		return fmt.Errorf("unsupported node type: %s", p.cfg.NodeType)
	}

	// 获取 inbound 实例
	inbound, ok := inboundManager.Get(inboundTag)
	if !ok {
		return fmt.Errorf("inbound not found: %s", inboundTag)
	}

	// 构建用户名和密码列表
	userNames := make([]string, 0, len(*users))
	passwords := make([]string, 0, len(*users))
	for _, u := range *users {
		// 根据节点类型选择使用 UUID 或 Password
		var credential string
		if p.cfg.NodeType == "vless" {
			credential = u.UUID
		} else {
			credential = u.Password
		}

		if credential == "" {
			continue
		}

		userNames = append(userNames, strconv.Itoa(u.ID))
		passwords = append(passwords, credential)
	}

	// 直接调用 UpdateUsers
	if updater, ok := inbound.(interface {
		UpdateUsers(users []string, passwords []string) error
	}); ok {
		return updater.UpdateUsers(userNames, passwords)
	}

	return fmt.Errorf("inbound %s does not have UpdateUsers method", inboundTag)
}

// updateOutbounds 更新 outbound 配置
func (p *PanelClient) updateOutbounds(ctx context.Context, b *box.Box, outbounds []option.Outbound) error {
	outboundManager := b.Outbound()
	router := b.Router()

	// 确保配置缓存已初始化
	if p.outboundConfigs == nil {
		p.outboundConfigs = make(map[string]option.Outbound)
	}

	// 获取当前所有 outbound 的 tag
	allOutbounds := outboundManager.Outbounds()
	currentTags := make(map[string]bool)
	for _, out := range allOutbounds {
		currentTags[out.Tag()] = true
	}

	// 构建新配置的 tag 集合和 map
	newTags := make(map[string]bool)
	newOutboundsMap := make(map[string]option.Outbound)
	for _, outbound := range outbounds {
		if outbound.Tag == "" {
			continue
		}
		newTags[outbound.Tag] = true
		newOutboundsMap[outbound.Tag] = outbound
	}

	// 情况1 & 情况3：新增的 tag 或 tag 存在但 options 变了
	for tag, newOutbound := range newOutboundsMap {
		oldOutbound, hasOldConfig := p.outboundConfigs[tag]
		existsInRuntime := currentTags[tag]

		if existsInRuntime && hasOldConfig {
			// 情况3：tag 存在，检查 options 是否变化
			if reflect.DeepEqual(oldOutbound, newOutbound) {
				// 配置完全相同（Tag、Type、Options 都相同），跳过
				continue
			}

			// Options 变了，先移除旧的
			err := outboundManager.Remove(tag)
			if err != nil {
				return E.Cause(err, "remove outdated outbound[", tag, "]")
			}
		} else if existsInRuntime {
			// tag 存在但没有旧配置（比如程序重启后），先移除
			err := outboundManager.Remove(tag)
			if err != nil {
				return E.Cause(err, "remove existing outbound[", tag, "]")
			}
		}

		// 创建新的 outbound（无论是新增还是更新）
		err := p.createOutbound(ctx, outboundManager, router, tag, newOutbound)
		if err != nil {
			return err
		}

		// 更新配置缓存
		p.outboundConfigs[tag] = newOutbound
	}

	// 情况2：删除不再需要的 tag
	for _, out := range allOutbounds {
		tag := out.Tag()
		if !newTags[tag] {
			err := outboundManager.Remove(tag)
			if err != nil {
				// 忽略删除失败的错误，继续处理其他 outbound
				continue
			}
			// 从配置缓存中删除
			delete(p.outboundConfigs, tag)
		}
	}

	return nil
}

// createOutbound 创建新的 outbound
func (p *PanelClient) createOutbound(ctx context.Context, outboundManager adapter.OutboundManager,
	router adapter.Router, tag string, outboundOption option.Outbound) error {

	outboundCtx := ctx
	if tag != "" {
		outboundCtx = adapter.WithContext(outboundCtx, &adapter.InboundContext{
			Outbound: tag,
		})
	}

	err := outboundManager.Create(
		outboundCtx,
		router,
		nil, // logger 可以从 box 获取
		tag,
		outboundOption.Type,
		outboundOption.Options,
	)
	if err != nil {
		return E.Cause(err, "create outbound[", tag, "]")
	}

	return nil
}

// calculateOutboundHash 计算 outbound 配置的 SHA256 哈希值
func calculateOutboundHash(outbound option.Outbound) string {
	// 将整个 outbound 配置序列化为 JSON
	data, err := json.Marshal(outbound)
	if err != nil {
		// 序列化失败，返回空字符串（会触发更新）
		return ""
	}

	// 计算 SHA256 哈希
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash)
}

// updateRoute 更新路由规则
func (p *PanelClient) updateRoute(b *box.Box, rules []option.Rule) error {
	router := b.SongRouter()

	// 更新路由规则（包括审计规则）
	if len(rules) > 0 {
		err := router.ReplaceRulesOptions(rules)
		if err != nil {
			return fmt.Errorf("replace route rules: %w", err)
		}
	}

	return nil
}
