package service

import (
	"context"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"
	"net"
	"sync/atomic"
)

func (s *StatsLimiter) RoutedConnection(ctx context.Context, c net.Conn, md adapter.InboundContext, _ adapter.Rule, out adapter.Outbound) net.Conn {
	inTag, user, outTag := md.Inbound, md.User, out.Tag()

	var upCtr, downCtr []*atomic.Int64
	ci, co, cu := inTag != "" && s.inbounds[inTag], outTag != "" && s.outbounds[outTag], user != "" && s.users[user]
	if ci || co || cu {
		s.access.Lock()
		if ci {
			upCtr = append(upCtr, s.lc("inbound>>>"+inTag+">>>traffic>>>uplink"))
			downCtr = append(downCtr, s.lc("inbound>>>"+inTag+">>>traffic>>>downlink"))
		}
		if co {
			upCtr = append(upCtr, s.lc("outbound>>>"+outTag+">>>traffic>>>uplink"))
			downCtr = append(downCtr, s.lc("outbound>>>"+outTag+">>>traffic>>>downlink"))
		}
		if cu {
			u := s.lc("user>>>" + user + ">>>traffic>>>uplink")
			d := s.lc("user>>>" + user + ">>>traffic>>>downlink")
			upCtr, downCtr = append(upCtr, u), append(downCtr, d)
			if _, ok := s.userCtrs[user]; !ok {
				s.userCtrs[user] = userCtr{up: u, down: d}
			}
			// 新增：记录用户IP（新IP会覆盖旧IP）
			if md.Source.Addr.IsValid() {
				s.userIPs[user] = md.Source.Addr
			}
		}
		s.access.Unlock()
		c = bufio.NewInt64CounterConn(c, upCtr, downCtr)
	}

	// 限速（同用户共享）
	if user != "" {
		if lim := s.getLimiter(user); lim != nil {
			c = newRateConn(ctx, c, lim.up, lim.down)
		}
	}
	return c
}

func (s *StatsLimiter) RoutedPacketConnection(ctx context.Context, pc N.PacketConn, md adapter.InboundContext, _ adapter.Rule, out adapter.Outbound) N.PacketConn {
	inTag, user, outTag := md.Inbound, md.User, out.Tag()

	var upCtr, downCtr []*atomic.Int64
	ci, co, cu := inTag != "" && s.inbounds[inTag], outTag != "" && s.outbounds[outTag], user != "" && s.users[user]
	if ci || co || cu {
		s.access.Lock()
		if ci {
			upCtr = append(upCtr, s.lc("inbound>>>"+inTag+">>>traffic>>>uplink"))
			downCtr = append(downCtr, s.lc("inbound>>>"+inTag+">>>traffic>>>downlink"))
		}
		if co {
			upCtr = append(upCtr, s.lc("outbound>>>"+outTag+">>>traffic>>>uplink"))
			downCtr = append(downCtr, s.lc("outbound>>>"+outTag+">>>traffic>>>downlink"))
		}
		if cu {
			u := s.lc("user>>>" + user + ">>>traffic>>>uplink")
			d := s.lc("user>>>" + user + ">>>traffic>>>downlink")
			upCtr, downCtr = append(upCtr, u), append(downCtr, d)
			if _, ok := s.userCtrs[user]; !ok {
				s.userCtrs[user] = userCtr{up: u, down: d}
			}
			// 新增：记录用户IP（新IP会覆盖旧IP）
			if md.Source.Addr.IsValid() {
				s.userIPs[user] = md.Source.Addr
			}
		}
		s.access.Unlock()
		pc = bufio.NewInt64CounterPacketConn(pc, upCtr, nil, downCtr, nil)
	}

	if user != "" {
		if lim := s.getLimiter(user); lim != nil {
			pc = newRatePacketConn(ctx, pc, lim.up, lim.down)
		}
	}
	return pc
}

func (s *StatsLimiter) getLimiter(user string) *userLimiter {
	s.limitMu.RLock()
	lim := s.limiters[user]
	s.limitMu.RUnlock()
	return lim
}

// 计数器
func (s *StatsLimiter) lc(name string) *atomic.Int64 {
	if c, ok := s.counters[name]; ok {
		return c
	}
	c := &atomic.Int64{}
	s.counters[name] = c
	return c
}
