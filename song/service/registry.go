package service

import (
	"github.com/sagernet/sing-box/song/service/model"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
)

// ==================== 接口定义 ====================

// SongServer 统计和限速服务接口
type SongServer interface {
	Name() string
	Start(stage adapter.StartStage) error
	Close() error
	StatsLimiter() adapter.ConnectionTracker

	// UpdateLimiter 运行时批量设置用户限速，单位 Mbps，0 表示不限速
	UpdateLimiter(opts model.SongStatsServiceOptions, burstWindow time.Duration)

	// GetAllUserTraffic 导出所有用户流量统计，reset 为 true 时清零后返回快照
	GetAllUserTraffic(reset bool) []model.UserTrafficStat
	GetAllUserIPs(clear bool) map[string]string
}

// ==================== 构造器模式 ====================

// SongServerConstructor 服务构造器函数类型
type SongServerConstructor func(logger log.Logger) (SongServer, error)

var songServerConstructor SongServerConstructor

// RegisterSongServerConstructor 注册服务构造器
func RegisterSongServerConstructor(constructor SongServerConstructor) {
	songServerConstructor = constructor
}

// NewSongServer 创建服务实例
func NewSongServer(logger log.Logger) (SongServer, error) {
	if songServerConstructor == nil {
		return nil, os.ErrInvalid
	}
	return songServerConstructor(logger)
}
