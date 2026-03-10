package service

import (
	"net/netip"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/song/service/model"
)

// ==================== 类型定义 ====================

// StatsLimiter 提供流量统计和用户级令牌桶限速功能
type StatsLimiter struct {
	createdAt time.Time
	logger    log.Logger

	// 统计维度过滤
	confMu    sync.RWMutex
	inbounds  map[string]bool
	outbounds map[string]bool
	users     map[string]bool

	// 流量统计计数器
	access   sync.Mutex
	counters map[string]*atomic.Int64
	userCtrs map[string]userCtr
	userIPs  map[string]netip.Addr // 新增：用户当前连接IP

	// 用户限速器
	limitMu  sync.RWMutex
	limiters map[string]*userLimiter
}

// userCtr 存储单个用户的上下行流量计数器指针
type userCtr struct {
	up, down *atomic.Int64
}

// userLimiter 存储单个用户的上下行令牌桶限速器
type userLimiter struct {
	up, down *tokenBucket
}

var (
	_ adapter.ConnectionTracker = (*StatsLimiter)(nil)
)

// ==================== 构造函数 ====================

// NewStatsLimiter 创建新的统计限速器实例
func NewStatsLimiter(logger log.Logger) *StatsLimiter {
	return &StatsLimiter{
		createdAt: time.Now(),
		logger:    logger,
		inbounds:  make(map[string]bool), // ✅ 添加
		outbounds: make(map[string]bool), // ✅ 添加
		users:     make(map[string]bool), // ✅ 添加
		userIPs:   make(map[string]netip.Addr),
		counters:  make(map[string]*atomic.Int64),
		userCtrs:  make(map[string]userCtr),
		limiters:  make(map[string]*userLimiter),
	}
}

// ==================== 配置更新 ====================

// UpdateLimiter 更新统计维度过滤和用户限速配置
func (s *StatsLimiter) UpdateLimiter(opts model.SongStatsServiceOptions, burstWindow time.Duration) {
	// 更新统计维度过滤配置
	s.confMu.Lock()

	if opts.Inbounds != nil {
		if len(opts.Inbounds) == 0 {
			s.inbounds = make(map[string]bool)
		} else {
			m := make(map[string]bool, len(opts.Inbounds))
			for _, x := range opts.Inbounds {
				if x != "" {
					m[x] = true
				}
			}
			s.inbounds = m
		}
	}

	if opts.Outbounds != nil {
		if len(opts.Outbounds) == 0 {
			s.outbounds = make(map[string]bool)
		} else {
			m := make(map[string]bool, len(opts.Outbounds))
			for _, x := range opts.Outbounds {
				if x != "" {
					m[x] = true
				}
			}
			s.outbounds = m
		}
	}

	if opts.Users != nil {
		if len(opts.Users) == 0 {
			s.users = make(map[string]bool)
		} else {
			m := make(map[string]bool, len(opts.Users))
			for _, it := range opts.Users {
				if it.User != "" {
					m[it.User] = true
				}
			}
			s.users = m
		}
	}
	s.confMu.Unlock()

	// 更新用户限速配置
	if opts.Users != nil {
		s.limitMu.Lock()
		if len(opts.Users) == 0 {
			s.limiters = make(map[string]*userLimiter)
		} else {
			for _, it := range opts.Users {
				if it.User == "" {
					continue
				}

				// ✅ 如果上下行速度都是 0，删除限速器（或不创建）
				if it.UpMbps <= 0 && it.DownMbps <= 0 {
					delete(s.limiters, it.User)
					continue
				}

				upBps := MbpsToBps(it.UpMbps)
				downBps := MbpsToBps(it.DownMbps)
				upBurst := calcBurst(upBps, burstWindow)
				downBurst := calcBurst(downBps, burstWindow)

				// ✅ 确保 burst 至少有一个最小值（避免 0）
				if upBurst == 0 && upBps > 0 {
					upBurst = upBps // 至少 1 秒的突发
				}
				if downBurst == 0 && downBps > 0 {
					downBurst = downBps
				}

				if lim, ok := s.limiters[it.User]; ok {
					lim.up.SetRate(upBps, upBurst)
					lim.down.SetRate(downBps, downBurst)
				} else {
					s.limiters[it.User] = &userLimiter{
						up:   newTokenBucket(upBps, upBurst),
						down: newTokenBucket(downBps, downBurst),
					}
				}
			}
		}
		s.limitMu.Unlock()
	}
}

// ==================== 统计导出 ====================

// GetAllUserTraffic 获取所有用户的流量统计，reset 为 true 时重置计数器
func (s *StatsLimiter) GetAllUserTraffic(reset bool) []model.UserTrafficStat {
	s.access.Lock()
	defer s.access.Unlock()

	out := make([]model.UserTrafficStat, 0, len(s.userCtrs))
	for user, ctr := range s.userCtrs {
		var u, d int64
		if reset {
			u = ctr.up.Swap(0)
			d = ctr.down.Swap(0)
		} else {
			u = ctr.up.Load()
			d = ctr.down.Load()
		}
		out = append(out, model.UserTrafficStat{User: user, U: u, D: d})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].User < out[j].User })
	return out
}
