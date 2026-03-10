package api

import (
	"net"
	"sort"
	"strings"
)

type OnlineUser struct {
	ID  int      `json:"id"`            // 用户 id
	IPs []string `json:"ips,omitempty"` // 该用户当前活跃的 IP 列表（可空）
}

// Normalize ：去重、过滤非法 IP、排序（便于比较/传输去抖）
func (o *OnlineUser) Normalize() {
	if o == nil || len(o.IPs) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(o.IPs))
	out := make([]string, 0, len(o.IPs))
	for _, ip := range o.IPs {
		ip = strings.TrimSpace(ip)
		if ip == "" || net.ParseIP(ip) == nil {
			continue
		}
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		out = append(out, ip)
	}
	sort.Strings(out)
	o.IPs = out
}

// NormalizeOnlineUsers ：批量规范化（在上报前调用一下更稳）
func NormalizeOnlineUsers(list []OnlineUser) []OnlineUser {
	for i := range list {
		list[i].Normalize()
	}
	return list
}
