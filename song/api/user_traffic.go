package api

import "sort"

// UserTraffic 用于上报“上一窗口”用户流量（单位：字节）
type UserTraffic struct {
	ID int    `json:"id"` // 用户 id
	U  uint64 `json:"u"`  // 上传字节
	D  uint64 `json:"d"`  // 下载字节
}

// IsZero：该用户在本窗口是否无流量
func (t UserTraffic) IsZero() bool { return t.U == 0 && t.D == 0 }

// Add：累加一段流量（内部做饱和防溢出）
func (t *UserTraffic) Add(up, down uint64) {
	const max = ^uint64(0)
	if max-t.U < up {
		t.U = max
	} else {
		t.U += up
	}
	if max-t.D < down {
		t.D = max
	} else {
		t.D += down
	}
}

// NormalizeUserTraffic：
// - 合并同 ID（相加 U/D）
// - 丢弃全 0 的项
// - 返回按 id 升序的切片（便于去抖/对比）
func NormalizeUserTraffic(list []UserTraffic) []UserTraffic {
	if len(list) == 0 {
		return list
	}
	m := make(map[int]*UserTraffic, len(list))
	for i := range list {
		u := list[i]
		if u.IsZero() {
			continue
		}
		if ex, ok := m[u.ID]; ok {
			ex.Add(u.U, u.D)
		} else {
			copy := u
			m[u.ID] = &copy
		}
	}
	out := make([]UserTraffic, 0, len(m))
	for _, v := range m {
		if !v.IsZero() {
			out = append(out, *v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// SumUserTraffic：求一批用户的总上下行（字节）
func SumUserTraffic(list []UserTraffic) (totalU, totalD uint64) {
	for _, u := range list {
		totalU, totalD = totalU+u.U, totalD+u.D
	}
	return
}
