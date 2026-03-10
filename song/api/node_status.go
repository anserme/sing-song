package api

// NodeStatus 是上报的节点状态载体。
// cpu: 上次提交至本次提交的平均 CPU 使用率（百分比，0~100）
// mem/swap/disk: 总量与已用，单位字节
// uptime: 系统已运行时间，秒
type NodeStatus struct {
	CPU    float64  `json:"cpu"`    // 平均 CPU 使用率（%）
	Mem    ByteStat `json:"mem"`    // 内存
	Swap   ByteStat `json:"swap"`   // 交换区
	Disk   ByteStat `json:"disk"`   // 磁盘
	Uptime uint64   `json:"uptime"` // 秒
}

// ByteStat 代表某类资源的总量与已用（字节）
type ByteStat struct {
	Total uint64 `json:"total"` // 总字节数
	Used  uint64 `json:"used"`  // 已用字节数
}

// UsedPercent 返回使用率百分比（0~100；Total=0 时返回 0）
func (b ByteStat) UsedPercent() float64 {
	if b.Total == 0 {
		return 0
	}
	return float64(b.Used) * 100.0 / float64(b.Total)
}
