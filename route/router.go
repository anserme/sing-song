package route

import (
	"context"
	"github.com/sagernet/gvisor/pkg/sync"
	"os"
	"reflect"
	"runtime"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/process"
	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/libbox/platform"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/task"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

var _ adapter.Router = (*Router)(nil)

type Router struct {
	ctx          context.Context
	logger       log.ContextLogger
	inbound      adapter.InboundManager
	outbound     adapter.OutboundManager
	dns          adapter.DNSRouter
	dnsTransport adapter.DNSTransportManager
	connection   adapter.ConnectionManager
	network      adapter.NetworkManager
	rules        []adapter.Rule
	// 写侧互斥 / 读侧极短读锁（拿快照）
	rulesMu sync.RWMutex
	// 可选：存放被替换下来的旧规则集，延迟回收（避免读侧拿旧快照时被立刻 Close）
	staleRules [][]adapter.Rule
	// 审计记录：用户ID -> 触发的审计规则索引列表（不重复）
	auditRecords map[string][]int
	auditMu      sync.RWMutex

	needFindProcess   bool
	ruleSets          []adapter.RuleSet
	ruleSetMap        map[string]adapter.RuleSet
	processSearcher   process.Searcher
	pauseManager      pause.Manager
	trackers          []adapter.ConnectionTracker
	platformInterface platform.Interface
	needWIFIState     bool
	started           bool
}

func NewRouter(ctx context.Context, logFactory log.Factory, options option.RouteOptions, dnsOptions option.DNSOptions) *Router {
	return &Router{
		ctx:               ctx,
		logger:            logFactory.NewLogger("router"),
		inbound:           service.FromContext[adapter.InboundManager](ctx),
		outbound:          service.FromContext[adapter.OutboundManager](ctx),
		dns:               service.FromContext[adapter.DNSRouter](ctx),
		dnsTransport:      service.FromContext[adapter.DNSTransportManager](ctx),
		connection:        service.FromContext[adapter.ConnectionManager](ctx),
		network:           service.FromContext[adapter.NetworkManager](ctx),
		rules:             make([]adapter.Rule, 0, len(options.Rules)),
		ruleSetMap:        make(map[string]adapter.RuleSet),
		needFindProcess:   hasRule(options.Rules, isProcessRule) || hasDNSRule(dnsOptions.Rules, isProcessDNSRule) || options.FindProcess,
		pauseManager:      service.FromContext[pause.Manager](ctx),
		platformInterface: service.FromContext[platform.Interface](ctx),
		needWIFIState:     hasRule(options.Rules, isWIFIRule) || hasDNSRule(dnsOptions.Rules, isWIFIDNSRule),
	}
}

func (r *Router) Initialize(rules []option.Rule, ruleSets []option.RuleSet) error {
	for i, options := range rules {
		rule, err := R.NewRule(r.ctx, r.logger, options, false)
		if err != nil {
			return E.Cause(err, "parse rule[", i, "]")
		}
		r.rules = append(r.rules, rule)
	}
	for i, options := range ruleSets {
		if _, exists := r.ruleSetMap[options.Tag]; exists {
			return E.New("duplicate rule-set tag: ", options.Tag)
		}
		ruleSet, err := R.NewRuleSet(r.ctx, r.logger, options)
		if err != nil {
			return E.Cause(err, "parse rule-set[", i, "]")
		}
		r.ruleSets = append(r.ruleSets, ruleSet)
		r.ruleSetMap[options.Tag] = ruleSet
	}
	return nil
}

func (r *Router) Start(stage adapter.StartStage) error {
	monitor := taskmonitor.New(r.logger, C.StartTimeout)
	switch stage {
	case adapter.StartStateStart:
		var cacheContext *adapter.HTTPStartContext
		if len(r.ruleSets) > 0 {
			monitor.Start("initialize rule-set")
			cacheContext = adapter.NewHTTPStartContext(r.ctx)
			var ruleSetStartGroup task.Group
			for i, ruleSet := range r.ruleSets {
				ruleSetInPlace := ruleSet
				ruleSetStartGroup.Append0(func(ctx context.Context) error {
					err := ruleSetInPlace.StartContext(ctx, cacheContext)
					if err != nil {
						return E.Cause(err, "initialize rule-set[", i, "]")
					}
					return nil
				})
			}
			ruleSetStartGroup.Concurrency(5)
			ruleSetStartGroup.FastFail()
			err := ruleSetStartGroup.Run(r.ctx)
			monitor.Finish()
			if err != nil {
				return err
			}
		}
		if cacheContext != nil {
			cacheContext.Close()
		}
		needFindProcess := r.needFindProcess
		for _, ruleSet := range r.ruleSets {
			metadata := ruleSet.Metadata()
			if metadata.ContainsProcessRule {
				needFindProcess = true
			}
			if metadata.ContainsWIFIRule {
				r.needWIFIState = true
			}
		}
		if needFindProcess {
			if r.platformInterface != nil {
				r.processSearcher = r.platformInterface
			} else {
				monitor.Start("initialize process searcher")
				searcher, err := process.NewSearcher(process.Config{
					Logger:         r.logger,
					PackageManager: r.network.PackageManager(),
				})
				monitor.Finish()
				if err != nil {
					if err != os.ErrInvalid {
						r.logger.Warn(E.Cause(err, "create process searcher"))
					}
				} else {
					r.processSearcher = searcher
				}
			}
		}
	case adapter.StartStatePostStart:
		for i, rule := range r.rules {
			monitor.Start("initialize rule[", i, "]")
			err := rule.Start()
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "initialize rule[", i, "]")
			}
		}
		for _, ruleSet := range r.ruleSets {
			monitor.Start("post start rule_set[", ruleSet.Name(), "]")
			err := ruleSet.PostStart()
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "post start rule_set[", ruleSet.Name(), "]")
			}
		}
		r.started = true
		return nil
	case adapter.StartStateStarted:
		for _, ruleSet := range r.ruleSets {
			ruleSet.Cleanup()
		}
		runtime.GC()
	}
	return nil
}

func (r *Router) Close() error {
	monitor := taskmonitor.New(r.logger, C.StopTimeout)
	var err error
	for i, rule := range r.Rules() {
		monitor.Start("close rule[", i, "]")
		err = E.Append(err, rule.Close(), func(err error) error {
			return E.Cause(err, "close rule[", i, "]")
		})
		monitor.Finish()
	}
	for i, ruleSet := range r.ruleSets {
		monitor.Start("close rule-set[", i, "]")
		err = E.Append(err, ruleSet.Close(), func(err error) error {
			return E.Cause(err, "close rule-set[", i, "]")
		})
		monitor.Finish()
	}
	return err
}

func (r *Router) RuleSet(tag string) (adapter.RuleSet, bool) {
	ruleSet, loaded := r.ruleSetMap[tag]
	return ruleSet, loaded
}

func (r *Router) NeedWIFIState() bool {
	return r.needWIFIState
}

func (r *Router) Rules() []adapter.Rule {
	r.rulesMu.RLock()
	snapshot := r.rules
	r.rulesMu.RUnlock()
	return snapshot
}

func (r *Router) AppendTracker(tracker adapter.ConnectionTracker) {
	r.trackers = append(r.trackers, tracker)
}

func (r *Router) ResetNetwork() {
	r.network.ResetNetwork()
	r.dns.ResetNetwork()
}

// 便捷方法：接受 []option.Rule，编译为 []adapter.Rule 后，调用 ReplaceRulesCompiled 原子替换。
// 若其中任一规则编译失败，将返回错误且不会影响现网。
func (r *Router) ReplaceRulesOptions(opts []option.Rule) error {
	compiled := make([]adapter.Rule, 0, len(opts))
	for i, o := range opts {
		rule, err := R.NewRule(r.ctx, r.logger, o, false)
		if err != nil {
			return E.Cause(err, "parse rule[", i, "]")
		}
		compiled = append(compiled, rule)
	}
	return r.ReplaceRulesCompiled(compiled)
}

// ReplaceRulesCompiled 按值比较做差量替换：
// - newRules 中“新增”的先 Start（任一失败则回滚，不动现网）
// - “保留”的复用旧对象（不重启）
// - “移除”的在切换后 Close
// - 最终次序完全跟随 newRules
func (r *Router) ReplaceRulesCompiled(newRules []adapter.Rule) error {
	// 1) 读旧规则快照
	r.rulesMu.RLock()
	oldRules := r.rules
	r.rulesMu.RUnlock()

	// 2) 做一组“配对”映射：new[i] ↔ old[j]（按值相等）
	equal := func(a, b adapter.Rule) bool {
		if a == nil || b == nil {
			return a == b
		}
		if reflect.DeepEqual(a, b) {
			return true
		}
		// 兜底：同一对象也算相等
		va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
		if va.Kind() == reflect.Ptr && vb.Kind() == reflect.Ptr && va.Pointer() == vb.Pointer() {
			return true
		}
		return false
	}

	// 记录 old 中哪些元素已被匹配，避免重复配对
	oldMatched := make([]bool, len(oldRules))
	// newIndex -> oldIndex（-1 表示新增）
	matchIdx := make([]int, len(newRules))
	for i := range matchIdx {
		matchIdx[i] = -1
	}

	// 先配对：对每个 new，寻找一个还没被占用且“相等”的 old
	for i, nr := range newRules {
		for j, or := range oldRules {
			if !oldMatched[j] && equal(nr, or) {
				matchIdx[i] = j
				oldMatched[j] = true
				break
			}
		}
	}

	// 3) 统计“新增”和“移除”集合
	var addList []adapter.Rule
	var removeList []adapter.Rule

	for i, j := range matchIdx {
		if j == -1 {
			addList = append(addList, newRules[i])
		}
	}
	for j, used := range oldMatched {
		if !used {
			removeList = append(removeList, oldRules[j])
		}
	}

	// 4) 若路由已启动：先 Start 新增项（失败则回滚）
	if r.started {
		started := 0
		for i, rule := range addList {
			if err := rule.Start(); err != nil {
				for j := 0; j < started; j++ {
					_ = addList[j].Close()
				}
				return E.Cause(err, "start new rule[", i, "]")
			}
			started++
		}
	}

	// 5) 组装最终切片（以 newRules 顺序为准；保留的复用 old 对象）
	finalRules := make([]adapter.Rule, 0, len(newRules))
	for i, nr := range newRules {
		if j := matchIdx[i]; j >= 0 {
			finalRules = append(finalRules, oldRules[j]) // 复用旧对象
		} else {
			finalRules = append(finalRules, nr) // 新对象（若 started 已经 Start 过）
		}
	}

	// 6) 写锁内原子切换
	r.rulesMu.Lock()
	r.rules = finalRules
	r.rulesMu.Unlock()

	// 7) 释放锁后 Close 被移除的旧规则
	for i, rule := range removeList {
		if err := rule.Close(); err != nil {
			r.logger.Warn(E.Cause(err, "close removed rule[", i, "]"))
		}
	}

	return nil
}

// AddAuditRecord 添加审计记录（用户未触发过该规则索引时追加）
func (r *Router) AddAuditRecord(userID string, ruleIndex int) {
	if userID == "" {
		return
	}

	r.auditMu.Lock()
	defer r.auditMu.Unlock()

	// 初始化记录map
	if r.auditRecords == nil {
		r.auditRecords = make(map[string][]int)
	}

	// 检查该用户是否已触发过这个规则索引
	indices := r.auditRecords[userID]
	for _, idx := range indices {
		if idx == ruleIndex {
			return // 已存在，不重复添加
		}
	}

	// 追加新的规则索引
	r.auditRecords[userID] = append(indices, ruleIndex)
}

// GetAuditRecords 获取审计记录，返回 用户ID -> 触发的审计规则索引列表
// 如果 clear 为 true，获取后清空审计记录
func (r *Router) GetAuditRecords(clear bool) map[string][]int {
	r.auditMu.Lock()
	defer r.auditMu.Unlock()

	if r.auditRecords == nil {
		return make(map[string][]int)
	}

	// 深拷贝返回结果（避免外部修改影响内部数据）
	result := make(map[string][]int, len(r.auditRecords))
	for userID, indices := range r.auditRecords {
		copiedIndices := make([]int, len(indices))
		copy(copiedIndices, indices)
		result[userID] = copiedIndices
	}

	// 如果需要清空
	if clear {
		r.auditRecords = make(map[string][]int)
	}

	return result
}
