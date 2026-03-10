package api

import "sort"

// DetectResult 表示一次审计命中：哪个用户命中了哪条规则。
type DetectResult struct {
	UserID  int `json:"user_id"`  // 用户 id
	AuditID int `json:"audit_id"` // 审计规则 id
}

// Valid 基础校验
func (d DetectResult) Valid() bool {
	return d.UserID > 0 && d.AuditID > 0
}

// NormalizeDetectResults：
// 1) 丢弃无效项（id<=0）
// 2) 对 (user_id, audit_id) 去重
// 3) 按 user_id 升序、同 user 再按 audit_id 升序排序
func NormalizeDetectResults(list []DetectResult) []DetectResult {
	type pair struct{ u, a int }
	seen := make(map[pair]struct{}, len(list))
	out := make([]DetectResult, 0, len(list))
	for _, r := range list {
		if !r.Valid() {
			continue
		}
		key := pair{r.UserID, r.AuditID}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UserID != out[j].UserID {
			return out[i].UserID < out[j].UserID
		}
		return out[i].AuditID < out[j].AuditID
	})
	return out
}

// GroupDetectResultsByUser：把结果按用户分组（每个用户对应去重后的 audit_id 列表）
func GroupDetectResultsByUser(list []DetectResult) map[int][]int {
	m := make(map[int]map[int]struct{}) // user -> set(audit_id)
	for _, r := range list {
		if !r.Valid() {
			continue
		}
		if m[r.UserID] == nil {
			m[r.UserID] = make(map[int]struct{})
		}
		m[r.UserID][r.AuditID] = struct{}{}
	}
	out := make(map[int][]int, len(m))
	for uid, set := range m {
		aids := make([]int, 0, len(set))
		for aid := range set {
			aids = append(aids, aid)
		}
		sort.Ints(aids)
		out[uid] = aids
	}
	return out
}
