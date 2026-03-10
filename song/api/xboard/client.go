package xboard

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/song/api"
)

func init() {
	// 注册 xboard 适配器
	api.Register("xboard", New)
}

// 确保实现接口
var _ api.API = (*Client)(nil)

// Client xboard 面板客户端
type Client struct {
	apiHost    string
	nodeID     int
	nodeType   string
	token      string
	httpClient *http.Client
	debug      bool

	mu sync.RWMutex // 保护下列字段

	// ETag 缓存
	etagConfig string
	etagUsers  string

	// 数据缓存
	cacheNodeInfo  *api.NodeInfo
	cacheUserList  []api.UserInfo
	cacheRawConfig map[string]interface{} // 用于提取 routes
}

// New 创建 xboard 客户端（符合 api.Builder 签名）
func New(apiHost string, nodeID int, nodeType, nodeKey string, timeoutSec int) (api.API, error) {
	if apiHost == "" {
		return nil, errors.New("apiHost is required")
	}
	if nodeKey == "" {
		return nil, errors.New("nodeKey (token) is required")
	}

	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	return &Client{
		apiHost:  strings.TrimRight(apiHost, "/"),
		nodeID:   nodeID,
		nodeType: nodeType,
		token:    nodeKey,
		httpClient: &http.Client{
			Timeout: time.Duration(timeoutSec) * time.Second,
		},
	}, nil
}

// Debug 开启调试模式
func (c *Client) Debug() {
	c.debug = true
	log.Printf("[xboard] Debug mode enabled for node %d", c.nodeID)
}

// request 发送 HTTP 请求
func (c *Client) request(method, path string, body interface{}, etag string) (*http.Response, error) {
	// 转换 nodeType
	nodeTypeParam := c.convertNodeType()

	// 构建 URL
	url := fmt.Sprintf("%s%s?node_id=%d&node_type=%s&token=%s",
		c.apiHost, path, c.nodeID, nodeTypeParam, c.token)

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewBuffer(data)

		if c.debug {
			log.Printf("[xboard] Request body: %s", string(data))
		}
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	if c.debug {
		log.Printf("[xboard] %s %s", method, path)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	if c.debug {
		log.Printf("[xboard] Response status: %d", resp.StatusCode)
	}

	return resp, nil
}

// convertNodeType 转换节点类型为 API 参数
func (c *Client) convertNodeType() string {
	switch strings.ToLower(c.nodeType) {
	case "ss", "shadowsocks":
		return "shadowsocks"
	case "v2ray", "vmess":
		return "vmess"
	case "vless":
		return "vless"
	case "trojan":
		return "trojan"
	case "hysteria", "hysteria2":
		return "hysteria"
	case "tuic":
		return "tuic"
	case "anytls":
		return "anytls"
	case "naive":
		return "naive"
	default:
		return strings.ToLower(c.nodeType)
	}
}

// GetNodeInfo 获取节点配置
func (c *Client) GetNodeInfo() (*api.NodeInfo, error) {
	path := "/api/v1/server/UniProxy/config"

	c.mu.RLock()
	etag := c.etagConfig
	c.mu.RUnlock()

	resp, err := c.request("GET", path, nil, etag)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// 304 Not Modified - 返回缓存
	if resp.StatusCode == http.StatusNotModified {
		c.mu.RLock()
		cached := c.cacheNodeInfo
		c.mu.RUnlock()

		if cached != nil {
			if c.debug {
				log.Printf("[xboard] Node config not modified (304), using cache")
			}
			return cached, nil
		}
		return nil, errors.New("node config not modified but no cache")
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	nodeInfo, err := c.parseNodeInfo(result)
	if err != nil {
		return nil, fmt.Errorf("parse node info: %w", err)
	}

	// 更新缓存和 ETag
	c.mu.Lock()
	c.cacheNodeInfo = nodeInfo
	c.cacheRawConfig = result
	if newETag := resp.Header.Get("ETag"); newETag != "" {
		c.etagConfig = newETag
	}
	c.mu.Unlock()

	if c.debug {
		log.Printf("[xboard] Got node info: port=%d, stream=%s, tls=%s",
			nodeInfo.Config.Port, nodeInfo.Config.StreamType, nodeInfo.Config.TLSType)
	}

	return nodeInfo, nil
}

// parseNodeInfo 解析节点信息
func (c *Client) parseNodeInfo(data map[string]interface{}) (*api.NodeInfo, error) {
	nodeInfo := &api.NodeInfo{
		Basic:  &api.NodeBasic{},
		Config: api.NodeConfig{},
	}

	// ========== 解析 Basic ==========

	// base_config
	if bc, ok := data["base_config"].(map[string]interface{}); ok {
		if pushInterval, ok := bc["push_interval"].(float64); ok {
			nodeInfo.Basic.PushIntervalSec = int(pushInterval)
		}
		if pullInterval, ok := bc["pull_interval"].(float64); ok {
			nodeInfo.Basic.PullIntervalSec = int(pullInterval)
		}
	}

	// ========== 解析 Config ==========

	// server_port
	if port, ok := data["server_port"].(float64); ok {
		nodeInfo.Config.Port = uint32(port)
	} else {
		return nil, errors.New("server_port not found")
	}

	// network -> stream_type
	if network, ok := data["network"].(string); ok {
		nodeInfo.Config.StreamType = network
	}

	// tls -> tls_type
	if tls, ok := data["tls"].(float64); ok {
		switch int(tls) {
		case 0:
			nodeInfo.Config.TLSType = "none"
		case 1:
			nodeInfo.Config.TLSType = "tls"
		case 2:
			nodeInfo.Config.TLSType = "reality"
		}
	}

	// flow
	if flow, ok := data["flow"].(string); ok {
		nodeInfo.Config.Flow = flow
	}

	// networkSettings
	if ns, ok := data["networkSettings"].(map[string]interface{}); ok {
		// path
		if path, ok := ns["path"].(string); ok {
			nodeInfo.Config.Path = path
		}

		// serviceName (gRPC)
		if serviceName, ok := ns["serviceName"].(string); ok {
			nodeInfo.Config.ServiceName = serviceName
		}

		// host (从 headers 或 host 字段)
		if headers, ok := ns["headers"].(map[string]interface{}); ok {
			if host, ok := headers["Host"].(string); ok && host != "" {
				nodeInfo.Config.Host = host
			}
		}
		if host, ok := ns["host"].(string); ok && host != "" {
			nodeInfo.Config.Host = host
		}
	}

	// tls_settings (REALITY)
	if nodeInfo.Config.TLSType == "reality" {
		if ts, ok := data["tls_settings"].(map[string]interface{}); ok {
			// server_port
			serverPort := "443"
			if sp, ok := ts["server_port"].(string); ok && sp != "" {
				serverPort = sp
			}

			// server_names
			var serverName string
			if sn, ok := ts["server_name"].(string); ok && sn != "" {
				serverName = sn
				nodeInfo.Config.ServerNames = []string{sn}
			}

			// dest: 使用 ServerNames[0] + server_port 拼接
			if serverName != "" {
				nodeInfo.Config.Dest = serverName + ":" + serverPort
			}

			// private_key
			if pk, ok := ts["private_key"].(string); ok {
				nodeInfo.Config.PrivateKey = pk
			}

			// short_id -> short_ids
			if sid, ok := ts["short_id"].(string); ok && sid != "" {
				nodeInfo.Config.ShortIDs = []string{sid}
			}
		}
	}

	// Shadowsocks 专用字段
	if cipher, ok := data["cipher"].(string); ok {
		nodeInfo.Config.Cipher = cipher
	}
	if serverKey, ok := data["server_key"].(string); ok {
		nodeInfo.Config.Password = serverKey // ss2022 的 password
	}
	if obfs, ok := data["obfs"].(string); ok {
		nodeInfo.Config.Obfs = obfs
	}

	// Trojan/其他协议的 host/server_name
	if host, ok := data["host"].(string); ok && host != "" {
		nodeInfo.Config.Host = host
	}
	if serverName, ok := data["server_name"].(string); ok && serverName != "" {
		nodeInfo.Config.Host = serverName
	}

	// Hysteria 相关
	if obfsPassword, ok := data["obfs_password"].(string); ok {
		nodeInfo.Config.ObfsPassword = obfsPassword
	}
	if upMbps, ok := data["up_mbps"].(float64); ok {
		nodeInfo.Config.UpMbps = uint32(upMbps)
	}
	if downMbps, ok := data["down_mbps"].(float64); ok {
		nodeInfo.Config.DownMbps = uint32(downMbps)
	}

	// TUIC 相关
	if cc, ok := data["congestion_control"].(string); ok {
		nodeInfo.Config.CongestionControl = cc
	}
	if authTimeout, ok := data["auth_timeout"].(string); ok {
		nodeInfo.Config.AuthTimeoutStr = authTimeout
	}
	if zeroRTT, ok := data["zero_rtt_handshake"].(bool); ok {
		nodeInfo.Config.ZeroRTTHandshake = zeroRTT
	}
	if heartbeat, ok := data["heartbeat"].(string); ok {
		nodeInfo.Config.HeartbeatStr = heartbeat
	}

	// AnyTLS padding_scheme
	if ps, ok := data["padding_scheme"].([]interface{}); ok {
		schemes := make([]string, 0, len(ps))
		for _, p := range ps {
			if s, ok := p.(string); ok {
				schemes = append(schemes, s)
			}
		}
		if len(schemes) > 0 {
			nodeInfo.Config.PaddingScheme = schemes
		}
	}

	return nodeInfo, nil
}

// GetUserList 获取用户列表
func (c *Client) GetUserList() (*[]api.UserInfo, error) {
	path := "/api/v1/server/UniProxy/user"

	c.mu.RLock()
	etag := c.etagUsers
	c.mu.RUnlock()

	resp, err := c.request("GET", path, nil, etag)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	// 304 Not Modified - 返回缓存
	if resp.StatusCode == http.StatusNotModified {
		c.mu.RLock()
		cached := c.cacheUserList
		c.mu.RUnlock()

		if cached != nil {
			if c.debug {
				log.Printf("[xboard] User list not modified (304), using cache (%d users)", len(cached))
			}
			return &cached, nil
		}
		return nil, errors.New("user list not modified but no cache")
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var result struct {
		Users []struct {
			ID          int     `json:"id"`
			UUID        string  `json:"uuid"`
			SpeedLimit  float64 `json:"speed_limit"`
			DeviceLimit int     `json:"device_limit"`
		} `json:"users"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	// 转换为 UserInfo
	userList := make([]api.UserInfo, len(result.Users))
	for i, user := range result.Users {
		u := api.UserInfo{
			ID: user.ID,
		}

		// UUID 和 Password 根据节点类型分配
		nodeTypeLC := strings.ToLower(c.nodeType)
		switch nodeTypeLC {
		case "vless":
			u.UUID = user.UUID
		case "trojan", "shadowsocks", "ss", "hysteria", "hysteria2", "anytls", "naive":
			u.Password = user.UUID
			// ss2022 需要将 uuid 截取后 base64 编码作为密码
			if nodeTypeLC == "shadowsocks" || nodeTypeLC == "ss" {
				if c.cacheNodeInfo != nil {
					cipher := c.cacheNodeInfo.Config.Cipher
					switch cipher {
					case "2022-blake3-aes-128-gcm":
						if len(user.UUID) >= 16 {
							u.Password = base64.StdEncoding.EncodeToString([]byte(user.UUID[:16]))
						}
					case "2022-blake3-aes-256-gcm":
						if len(user.UUID) >= 32 {
							u.Password = base64.StdEncoding.EncodeToString([]byte(user.UUID[:32]))
						}
					}
				}
			}
		case "tuic":
			u.UUID = user.UUID
			u.Password = user.UUID // tuic 需要两者
		default:
			// 兜底：都填上
			u.UUID = user.UUID
			u.Password = user.UUID
		}

		// 速度限制 (Mbps)
		if user.SpeedLimit > 0 {
			u.SpeedLimitMbps = user.SpeedLimit
		}

		// 设备限制
		if user.DeviceLimit > 0 {
			u.DeviceLimit = user.DeviceLimit
		}

		userList[i] = u
	}

	// 更新缓存和 ETag
	c.mu.Lock()
	c.cacheUserList = userList
	if newETag := resp.Header.Get("ETag"); newETag != "" {
		c.etagUsers = newETag
	}
	c.mu.Unlock()

	if c.debug {
		log.Printf("[xboard] Got %d users (new data)", len(userList))
	}

	return &userList, nil
}

// ReportUserTraffic 上报用户流量
func (c *Client) ReportUserTraffic(userTraffic *[]api.UserTraffic) error {
	if userTraffic == nil || len(*userTraffic) == 0 {
		return nil
	}

	path := "/api/v1/server/UniProxy/push"

	// 转换为 xboard 格式: map[string][]int64
	// xboard 格式: {"1": [upload, download]}
	data := make(map[string][]int64)
	for _, t := range *userTraffic {
		data[strconv.Itoa(t.ID)] = []int64{int64(t.U), int64(t.D)}
	}

	resp, err := c.request("POST", path, data, "")
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	if c.debug {
		log.Printf("[xboard] Reported traffic for %d users", len(*userTraffic))
	}

	return nil
}

// ReportNodeOnlineUsers 上报在线用户
func (c *Client) ReportNodeOnlineUsers(onlineUsers *[]api.OnlineUser) error {
	if onlineUsers == nil || len(*onlineUsers) == 0 {
		return nil
	}

	path := "/api/v1/server/UniProxy/alive"

	// 转换为 xboard 格式: map[string][]string
	// xboard 格式: {"1": ["ip:port", ...]}
	// 注意：我们的 OnlineUser 只有 IP，需要拼接端口 42427
	data := make(map[string][]string)
	for _, u := range *onlineUsers {
		uid := strconv.Itoa(u.ID)
		for _, ip := range u.IPs {
			ipPort := fmt.Sprintf("%s:42427", ip)
			data[uid] = append(data[uid], ipPort)
		}
	}

	resp, err := c.request("POST", path, data, "")
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	if c.debug {
		totalIPs := 0
		for _, u := range *onlineUsers {
			totalIPs += len(u.IPs)
		}
		log.Printf("[xboard] Reported %d users with %d IPs", len(*onlineUsers), totalIPs)
	}

	return nil
}

// GetNodeRule 获取检测规则
func (c *Client) GetNodeRule() (*[]api.DetectRule, error) {
	c.mu.RLock()
	rawConfig := c.cacheRawConfig
	c.mu.RUnlock()

	if rawConfig == nil {
		return nil, errors.New("node config not loaded, call GetNodeInfo first")
	}

	// 从 routes 中提取 block 规则
	var rules []api.DetectRule

	if routes, ok := rawConfig["routes"].([]interface{}); ok {
		for _, route := range routes {
			if r, ok := route.(map[string]interface{}); ok {
				action, _ := r["action"].(string)
				if action != "block" {
					continue
				}

				id := 0
				if rid, ok := r["id"].(float64); ok {
					id = int(rid)
				}

				if match, ok := r["match"].([]interface{}); ok {
					var patterns []string
					for _, m := range match {
						if ms, ok := m.(string); ok {
							patterns = append(patterns, ms)
						}
					}

					if len(patterns) > 0 {
						// 合并多个模式为一个规则字符串
						ruleStr := strings.Join(patterns, "|")
						rules = append(rules, api.DetectRule{
							ID:   id,
							Rule: ruleStr,
						})
					}
				}
			}
		}
	}

	if c.debug {
		log.Printf("[xboard] Got %d detection rules", len(rules))
	}

	return &rules, nil
}

// ReportNodeStatus 上报节点状态（xboard 暂不支持，空实现）
func (c *Client) ReportNodeStatus(nodeStatus *api.NodeStatus) error {
	if c.debug {
		log.Printf("[xboard] ReportNodeStatus called (not implemented)")
	}
	return nil
}

// ReportIllegal 上报违规检测（xboard 暂不支持，空实现）
func (c *Client) ReportIllegal(detectResults *[]api.DetectResult) error {
	if c.debug {
		log.Printf("[xboard] ReportIllegal called (not implemented)")
	}
	return nil
}
