package runtime

import (
	"fmt"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/song/api"
)

// FetchPanelData 从面板获取节点、用户和审计规则数据并缓存
func (p *PanelClient) FetchPanelData() error {
	node, err := p.client.GetNodeInfo()
	if err != nil {
		return fmt.Errorf("get node info: %w", err)
	}
	p.node = node

	ulPtr, err := p.client.GetUserList()
	if err != nil {
		return fmt.Errorf("get user list: %w", err)
	}
	if ulPtr != nil {
		p.users = *ulPtr
	} else {
		p.users = []api.UserInfo{}
	}

	log.Debug("在线用户数量：", len(p.users))

	rlPtr, err := p.client.GetNodeRule()
	if err != nil {
		return fmt.Errorf("get node rule: %w", err)
	}
	if rlPtr != nil {
		p.detectRules = *rlPtr
	} else {
		p.detectRules = []api.DetectRule{}
	}

	return nil
}
