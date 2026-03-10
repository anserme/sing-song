package runtime

import (
	"fmt"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/song/api"
	"strconv"
)

func (p *PanelClient) ReportUserTraffic(b *box.Box) error {
	if p.node == nil {
		return fmt.Errorf("panel data not fetched, call FetchPanelData first")
	}

	// 从 box 获取内部服务列表
	services := b.SongServer()

	// 遍历查找 SongServer
	var songServer adapter.SongServer
	for _, svc := range services {
		if ss, ok := svc.(adapter.SongServer); ok {
			songServer = ss
			break
		}
	}

	if songServer == nil {
		return fmt.Errorf("song server not found in box")
	}

	// 导出用户流量统计（reset=false 不清零，根据需求改为 true）
	stats := songServer.GetAllUserTraffic(true)

	// 直接转换为 API 格式
	traffics := make([]api.UserTraffic, 0, len(stats))
	for _, stat := range stats {
		// stat.User 是字符串形式的用户 ID，如 "562"
		userID, err := strconv.Atoi(stat.User)
		if err != nil {
			// 如果转换失败，跳过这条记录
			continue
		}

		traffics = append(traffics, api.UserTraffic{
			ID: userID,
			U:  uint64(stat.U),
			D:  uint64(stat.D),
		})
	}

	// 上报到面板
	if len(traffics) > 0 {
		if err := p.client.ReportUserTraffic(&traffics); err != nil {
			return fmt.Errorf("report user traffic: %w", err)
		}
	}

	return nil
}

func (p *PanelClient) ReportNodeOnlineUsers(b *box.Box) error {
	if p.node == nil {
		return fmt.Errorf("panel data not fetched, call FetchPanelData first")
	}

	// 从 box 获取内部服务列表
	services := b.SongServer()

	// 遍历查找 SongServer
	var songServer adapter.SongServer
	for _, svc := range services {
		if ss, ok := svc.(adapter.SongServer); ok {
			songServer = ss
			break
		}
	}

	if songServer == nil {
		return fmt.Errorf("song server not found in box")
	}

	// 获取所有用户的在线 IP（根据 clear 参数决定是否清除记录）
	userIPMap := songServer.GetAllUserIPs(true)

	// 转换为 API 格式
	onlineUsers := make([]api.OnlineUser, 0, len(userIPMap))
	for userStr, ip := range userIPMap {
		// userStr 是字符串形式的用户 ID，如 "562"
		userID, err := strconv.Atoi(userStr)
		if err != nil {
			// 如果转换失败，跳过这条记录
			continue
		}

		onlineUsers = append(onlineUsers, api.OnlineUser{
			ID:  userID,
			IPs: []string{ip}, // 每个用户当前只有一个 IP
		})
	}

	// 规范化数据（去重、过滤非法 IP、排序）
	onlineUsers = api.NormalizeOnlineUsers(onlineUsers)

	// 上报到面板
	if len(onlineUsers) > 0 {
		if err := p.client.ReportNodeOnlineUsers(&onlineUsers); err != nil {
			return fmt.Errorf("report node online users: %w", err)
		}
	}

	return nil
}

// ReportIllegalUsers 获取并上报用户触发的审计记录
func (p *PanelClient) ReportIllegalUsers(b *box.Box) error {
	if p.node == nil {
		return fmt.Errorf("panel data not fetched, call FetchPanelData first")
	}

	// 从 box 获取 router
	router := b.SongRouter()

	// 获取审计记录并清空
	auditRecords := router.GetAuditRecords(true)

	// 构建规则索引到审计规则 ID 的反向映射
	indexToAuditID := make(map[int]int)
	for auditID, ruleIndex := range p.detectRuleIndexMap {
		indexToAuditID[ruleIndex] = auditID
	}

	// 转换为 API 格式
	detectResults := make([]api.DetectResult, 0)
	for userStr, ruleIndices := range auditRecords {
		// 转换用户 ID（字符串 -> int）
		userID, err := strconv.Atoi(userStr)
		if err != nil {
			// 跳过无效的用户 ID
			continue
		}

		// 为每个规则索引创建一个 DetectResult
		for _, ruleIndex := range ruleIndices {
			// 通过反向映射获取审计规则 ID
			auditID, exists := indexToAuditID[ruleIndex]
			if !exists {
				// 如果找不到对应的审计规则 ID，跳过
				continue
			}

			detectResults = append(detectResults, api.DetectResult{
				UserID:  userID,
				AuditID: auditID,
			})
		}
	}

	// 规范化数据（去重、过滤无效项、排序）
	detectResults = api.NormalizeDetectResults(detectResults)

	// 上报到面板
	if len(detectResults) > 0 {
		if err := p.client.ReportIllegal(&detectResults); err != nil {
			return fmt.Errorf("report illegal users: %w", err)
		}
	}

	return nil
}
