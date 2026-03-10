package service

import (
	"github.com/sagernet/sing-box/song/service/model"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
)

// ==================== 类型定义 ====================

// Server 统计和限速服务实现
type Server struct {
	logger  log.Logger
	tracker *StatsLimiter
}

var _ SongServer = (*Server)(nil)

// ==================== 构造器 ====================

// init 自动注册默认构造器
func init() {
	RegisterSongServerConstructor(NewServer)
}

// NewServer 创建服务实例
func NewServer(logger log.Logger) (SongServer, error) {
	return &Server{
		logger:  logger,
		tracker: NewStatsLimiter(logger),
	}, nil
}

// ==================== 生命周期方法 ====================

// Name 返回服务名称
func (s *Server) Name() string {
	return "song server"
}

// Start 启动服务，仅在 PostStart 阶段输出日志
func (s *Server) Start(stage adapter.StartStage) error {
	if stage != adapter.StartStatePostStart {
		return nil
	}
	s.logger.Info("song server ready (tracker + user-level rate limiting enabled)")
	return nil
}

// Close 关闭服务，释放资源
func (s *Server) Close() error {
	return nil
}

// ==================== 业务方法 ====================

// StatsLimiter 返回连接追踪器，供 Router 使用
func (s *Server) StatsLimiter() adapter.ConnectionTracker {
	return s.tracker
}

// UpdateLimiter 批量设置用户限速，单位 Mbps，0 表示不限速
func (s *Server) UpdateLimiter(opts model.SongStatsServiceOptions, burstWindow time.Duration) {
	s.tracker.UpdateLimiter(opts, burstWindow)
}

// GetAllUserTraffic 导出所有用户流量统计，reset 为 true 时清零
func (s *Server) GetAllUserTraffic(reset bool) []model.UserTrafficStat {
	return s.tracker.GetAllUserTraffic(reset)
}

// GetAllUserIPs 导出所有用户在线ip，clear 为 true 时清零
func (s *Server) GetAllUserIPs(clear bool) map[string]string {
	return s.tracker.GetAllUserIPs(clear)
}
