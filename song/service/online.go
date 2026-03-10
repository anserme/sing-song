package service

import "net/netip"

// GetAllUserIPs 获取所有用户的当前连接IP，clear 为 true 时清除所有记录
func (s *StatsLimiter) GetAllUserIPs(clear bool) map[string]string {
	s.access.Lock()
	defer s.access.Unlock()

	result := make(map[string]string, len(s.userIPs))
	for user, addr := range s.userIPs {
		if addr.IsValid() {
			result[user] = addr.String()
		}
	}

	// 如果需要清除，清空所有IP记录
	if clear {
		s.userIPs = make(map[string]netip.Addr)
	}

	return result
}
