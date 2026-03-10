package api

// DetectRule 就两项：ID 与规则原文（纯字符串）。
// 形如：{"id":1,"rule":"google"} 或 {"id":2,"rule":"regexp:.*google\\.com"}，
// 我们一律当普通字符串存储，不做任何特殊语义处理。
type DetectRule struct {
	ID   int    `json:"id"`
	Rule string `json:"rule"`
}
