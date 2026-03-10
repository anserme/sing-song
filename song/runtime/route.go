package runtime

import (
	"strconv"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/song/api"
	"github.com/sagernet/sing/common/json/badoption"
)

// BuildRouteOptions：基础规则 +（可选）按 detectRules 追加 reject(domain_regex=rule) + 用户级 SOCKS 路由
// 返回路由配置和检测规则ID到索引的映射
func BuildRouteOptions(users *[]api.UserInfo, detectRules *[]api.DetectRule) (*option.RouteOptions, map[int]int) {
	var rules []option.Rule
	detectRuleIndexMap := make(map[int]int)

	// 1) sniff
	rules = append(rules, option.Rule{
		DefaultOptions: option.DefaultRule{
			RuleAction: option.RuleAction{Action: "sniff"},
		},
	})

	//// 2) DNS 劫持
	//rules = append(rules, option.Rule{
	//  DefaultOptions: option.DefaultRule{
	//      RawDefaultRule: option.RawDefaultRule{
	//          Protocol: badoption.Listable[string]{"dns"},
	//      },
	//      RuleAction: option.RuleAction{Action: "hijack-dns"},
	//  },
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

	// 6) 为带级联 SOCKS 的用户追加路由（基于 auth_user 命中）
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

	return &option.RouteOptions{
		Final:               "direct",
		AutoDetectInterface: true,
		Rules:               rules,
	}, detectRuleIndexMap
}
