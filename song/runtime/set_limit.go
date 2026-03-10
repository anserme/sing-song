package runtime

import (
	"fmt"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/song/service/model"
	"strconv"
	"time"
)

// UpdateUserLimits 从 box 中获取 SongServer 并批量设置用户限速
func (p *PanelClient) UpdateUserLimits(b *box.Box) error {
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

	// 转换为 UserLimitMbps 格式
	userLimits := make([]model.UserLimitMbps, 0, len(p.users))
	for _, user := range p.users {
		userID := strconv.Itoa(user.ID)

		// SpeedLimitMbps 同时应用于上行和下行
		userLimits = append(userLimits, model.UserLimitMbps{
			User:     userID,
			UpMbps:   user.SpeedLimitMbps,
			DownMbps: user.SpeedLimitMbps,
		})
	}

	// 构造配置选项
	opts := model.SongStatsServiceOptions{
		Users: userLimits,
	}

	// 更新限速，burstWindow 设置为 2 秒（允许短时突发）
	songServer.UpdateLimiter(opts, 2*time.Second)

	return nil
}
