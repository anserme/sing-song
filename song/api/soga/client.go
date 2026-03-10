package soga

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/song/api"
)

// 注册到工厂
func init() { api.Register("soga", NewClient) }

// 确保实现接口
var _ api.API = (*Client)(nil)

type Client struct {
	baseURL   string
	nodeID    int
	nodeType  string
	apiKey    string
	http      *http.Client
	userAgent string

	mu        sync.RWMutex // 保护下列字段
	etagNode  string
	etagUsers string
	etagRules string

	cacheNode  *api.NodeInfo
	cacheUsers []api.UserInfo
	cacheRules []api.DetectRule
}

func NewClient(apiHost string, nodeID int, nodeType, nodeKey string, timeoutSec int) (api.API, error) {
	apiHost = strings.TrimRight(strings.TrimSpace(apiHost), "/")
	if apiHost == "" {
		return nil, fmt.Errorf("soga: empty webapi_url")
	}
	if nodeID <= 0 {
		return nil, fmt.Errorf("soga: invalid node id")
	}
	if strings.TrimSpace(nodeKey) == "" {
		return nil, fmt.Errorf("soga: empty webapi_key")
	}
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	return &Client{
		baseURL:   apiHost,
		nodeID:    nodeID,
		nodeType:  nodeType,
		apiKey:    nodeKey,
		http:      &http.Client{Timeout: time.Duration(timeoutSec) * time.Second},
		userAgent: "sing-song-soga/1.0",
	}, nil
}

func (c *Client) Debug() {}

// ----------------- 无感缓存的 GET -----------------

// GetNodeInfo: GET /api/v1/node  → 命中304时返回本地缓存
func (c *Client) GetNodeInfo() (*api.NodeInfo, error) {
	url := c.baseURL + "/api/v1/node"

	// 读取当前 ETag 的快照
	c.mu.RLock()
	prevETag := c.etagNode
	c.mu.RUnlock()

	var fresh api.NodeInfo
	status, newETag, err := c.getJSON(url, &fresh, prevETag)
	if err != nil {
		// 网络/解析失败，不兜底（也可以按需改成有缓存则返回缓存）
		return nil, err
	}

	switch status {
	case http.StatusOK:
		// 更新缓存与 ETag
		c.mu.Lock()
		c.cacheNode = cloneNodeInfo(&fresh)
		c.etagNode = newETag
		ret := cloneNodeInfo(c.cacheNode)
		c.mu.Unlock()
		return ret, nil

	case http.StatusNotModified:
		// 返回缓存
		c.mu.RLock()
		defer c.mu.RUnlock()
		if c.cacheNode == nil {
			return nil, fmt.Errorf("soga: 304 but no cache for node")
		}
		return cloneNodeInfo(c.cacheNode), nil

	default:
		return nil, fmt.Errorf("soga: unexpected status %d", status)
	}
}

// GetUserList: GET /api/v1/users
func (c *Client) GetUserList() (*[]api.UserInfo, error) {
	url := c.baseURL + "/api/v1/users"

	c.mu.RLock()
	prevETag := c.etagUsers
	c.mu.RUnlock()

	var fresh []api.UserInfo
	status, newETag, err := c.getJSON(url, &fresh, prevETag)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		c.mu.Lock()
		c.cacheUsers = cloneUsers(fresh)
		c.etagUsers = newETag
		ret := cloneUsers(c.cacheUsers)
		c.mu.Unlock()
		return &ret, nil

	case http.StatusNotModified:
		c.mu.RLock()
		defer c.mu.RUnlock()
		if c.cacheUsers == nil {
			return nil, fmt.Errorf("soga: 304 but no cache for users")
		}
		ret := cloneUsers(c.cacheUsers)
		return &ret, nil

	default:
		return nil, fmt.Errorf("soga: unexpected status %d", status)
	}
}

// GetNodeRule: GET /api/v1/audit_rules
func (c *Client) GetNodeRule() (*[]api.DetectRule, error) {
	url := c.baseURL + "/api/v1/audit_rules"

	c.mu.RLock()
	prevETag := c.etagRules
	c.mu.RUnlock()

	var fresh []api.DetectRule
	status, newETag, err := c.getJSON(url, &fresh, prevETag)
	if err != nil {
		return nil, err
	}

	// ✅ 处理规则，去掉 regexp: 前缀
	for i := range fresh {
		fresh[i].Rule = strings.TrimPrefix(fresh[i].Rule, "regexp:")
	}

	switch status {
	case http.StatusOK:
		c.mu.Lock()
		c.cacheRules = cloneRules(fresh)
		c.etagRules = newETag
		ret := cloneRules(c.cacheRules)
		c.mu.Unlock()
		return &ret, nil

	case http.StatusNotModified:
		c.mu.RLock()
		defer c.mu.RUnlock()
		if c.cacheRules == nil {
			return nil, fmt.Errorf("soga: 304 but no cache for rules")
		}
		ret := cloneRules(c.cacheRules)
		return &ret, nil

	default:
		return nil, fmt.Errorf("soga: unexpected status %d", status)
	}
}

// ----------------- POST：统一返回 {code,message} -----------------

func (c *Client) ReportUserTraffic(list *[]api.UserTraffic) error {
	url := c.baseURL + "/api/v1/traffic"
	if list != nil {
		norm := api.NormalizeUserTraffic(*list)
		return c.postJSON(url, &norm)
	}
	return c.postJSON(url, list)
}

func (c *Client) ReportNodeOnlineUsers(list *[]api.OnlineUser) error {
	url := c.baseURL + "/api/v1/alive_ip"
	if list != nil {
		norm := api.NormalizeOnlineUsers(*list)
		return c.postJSON(url, &norm)
	}
	return c.postJSON(url, list)
}

func (c *Client) ReportIllegal(list *[]api.DetectResult) error {
	return c.postJSON(c.baseURL+"/api/v1/audit_log", list)
}

func (c *Client) ReportNodeStatus(st *api.NodeStatus) error {
	return c.postJSON(c.baseURL+"/api/v1/status", st)
}

// ----------------- HTTP 基元 -----------------

type postResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *Client) withCommonHeaders(req *http.Request) {
	req.Header.Set("API-KEY", c.apiKey)
	req.Header.Set("NODE-ID", strconv.Itoa(c.nodeID))
	if t := strings.TrimSpace(c.nodeType); t != "" {
		req.Header.Set("NODE-TYPE", t)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
}

// getJSON：带 ETag 的 GET，返回 (status, newETag, err)
// - 200：解析 JSON，返回新 ETag
// - 304：不读 body，返回 304 与（若有）新 ETag
func (c *Client) getJSON(url string, out any, prevETag string) (int, string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	c.withCommonHeaders(req)
	if prevETag != "" {
		// 兼容大小写
		req.Header.Set("If-None-Match", prevETag)
		req.Header.Set("IF-NONE-MATCH", prevETag)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()

	status := resp.StatusCode
	newETag := resp.Header.Get("ETag")
	if newETag == "" {
		newETag = resp.Header.Get("ETAG")
	}

	switch status {
	case http.StatusNotModified:
		return status, newETag, nil
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return status, newETag, err
		}
		return status, newETag, nil
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return status, newETag, fmt.Errorf("GET %s -> %d: %s", url, status, string(b))
	}
}

func (c *Client) postJSON(url string, payload any) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		return err
	}
	c.withCommonHeaders(req)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	// 尝试解析 {code,message}；若 body 为空且 2xx，也视作成功
	if len(bytes.TrimSpace(body)) == 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	var pr postResp
	if err := json.Unmarshal(body, &pr); err != nil {
		return fmt.Errorf("POST %s -> %d: decode failed: %v, body=%s", url, resp.StatusCode, err, string(body))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if pr.Message == "" {
			pr.Message = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("POST %s -> %d: %s", url, resp.StatusCode, pr.Message)
	}
	if pr.Code != 0 {
		if pr.Message == "" {
			pr.Message = "non-zero code"
		}
		return fmt.Errorf("POST %s: code=%d, msg=%s", url, pr.Code, pr.Message)
	}
	return nil
}

// ----------------- 拷贝工具（避免外部修改内部缓存） -----------------

func cloneNodeInfo(in *api.NodeInfo) *api.NodeInfo {
	if in == nil {
		return nil
	}
	out := *in
	if in.Basic != nil {
		b := *in.Basic
		out.Basic = &b
	}
	// 深拷贝 NodeConfig 的切片字段
	out.Config.ServerNames = append([]string(nil), in.Config.ServerNames...)
	out.Config.ShortIDs = append([]string(nil), in.Config.ShortIDs...)
	return &out
}

func cloneUsers(in []api.UserInfo) []api.UserInfo {
	if in == nil {
		return nil
	}
	out := make([]api.UserInfo, len(in))
	copy(out, in)
	return out
}

func cloneRules(in []api.DetectRule) []api.DetectRule {
	if in == nil {
		return nil
	}
	out := make([]api.DetectRule, len(in))
	copy(out, in)
	return out
}
