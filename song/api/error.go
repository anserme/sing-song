package api

import "errors"

const (
	UserNotModified = "users not modified"
	NodeNotModified = "node not modified"
	RuleNotModified = "rules not modified"
)

var (
	ErrUsersNotModified = errors.New(UserNotModified)
	ErrNodeNotModified  = errors.New(NodeNotModified)
	ErrRuleNotModified  = errors.New(RuleNotModified)
)
