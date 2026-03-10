package runtime

import (
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildRuleOptions 仅生成 route.rules 的切片。
// 规则集：sniff → hijack-dns → 拒绝内网 → 拒绝 BT → 审计规则(reject regex) → 按用户级联 SOCKS 的路由
// 返回规则数组和检测规则ID到索引的映射
func BuildRuleOptions(users *[]api.UserInfo, detectRules *[]api.DetectRule) ([]option.Rule, map[int]int) {
	var rules []option.Rule
	detectRuleIndexMap := make(map[int]int)

	// 1) sniff
	rules = append(rules, option.Rule{
		DefaultOptions: option.DefaultRule{
			RuleAction: option.RuleAction{Action: "sniff"},
		},
	})

	// 2) DNS 劫持
	//rules = append(rules, option.Rule{
	//	DefaultOptions: option.DefaultRule{
	//		RawDefaultRule: option.RawDefaultRule{
	//			Protocol: badoption.Listable[string]{"dns"},
	//		},
	//		RuleAction: option.RuleAction{Action: "hijack-dns"},
	//	},
	//})

	// 3) 拒绝内网
	rules = append(rules, option.Rule{
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{
				IPIsPrivate: true,
			},
			RuleAction: option.RuleAction{
				Action: "reject",
				RejectOptions: option.RejectActionOptions{
					Method: "default",
				},
			},
		},
	})

	// 4) 拒绝 BT
	rules = append(rules, option.Rule{
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{
				Protocol: badoption.Listable[string]{"bittorrent"},
			},
			RuleAction: option.RuleAction{
				Action: "reject",
				RejectOptions: option.RejectActionOptions{
					Method: "default",
				},
			},
		},
	})

	// 5) 审计规则：每条 DetectRule.Rule 作为 domain_regex → reject
	if detectRules != nil {
		for _, dr := range *detectRules {
			if dr.Rule == "" {
				continue
			}
			// 记录当前检测规则在rules数组中的索引
			ruleIndex := len(rules)
			detectRuleIndexMap[dr.ID] = ruleIndex

			rules = append(rules, option.Rule{
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{
						DomainRegex: badoption.Listable[string]{dr.Rule},
					},
					RuleAction: option.RuleAction{
						Action: "reject",
						RejectOptions: option.RejectActionOptions{
							Method: "default",
						},
					},
				},
			})
		}
	}

	// 6) 用户级联 SOCKS：有 socks_host + socks_port 的用户 → 按 auth_user 路由到对应 outbound（同名 uid）
	if users != nil {
		for _, u := range *users {
			if u.SOCKSHost != "" && u.SOCKSPort != 0 {
				uid := strconv.Itoa(u.ID)
				rules = append(rules, option.Rule{
					DefaultOptions: option.DefaultRule{
						RawDefaultRule: option.RawDefaultRule{
							AuthUser: badoption.Listable[string]{uid},
						},
						RuleAction: option.RuleAction{
							Action:       "route",
							RouteOptions: option.RouteActionOptions{Outbound: uid},
						},
					},
				})
			}
		}
	}

	return rules, detectRuleIndexMap
}
