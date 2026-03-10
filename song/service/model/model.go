package model

// SongStatsServiceOptions 统计服务配置选项
type SongStatsServiceOptions struct {
	Enabled   bool
	Inbounds  []string
	Outbounds []string
	Users     []UserLimitMbps
}

// UserLimitMbps 用户限速配置，单位 Mbps，0 表示不限制
type UserLimitMbps struct {
	User     string  `json:"user"`
	UpMbps   float64 `json:"up_mbps"`
	DownMbps float64 `json:"down_mbps"`
}

// UserTrafficStat 用户流量统计，单位字节
type UserTrafficStat struct {
	User string `json:"user"`
	U    int64  `json:"u"`
	D    int64  `json:"d"`
}
