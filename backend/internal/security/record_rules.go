package security

import (
	"context"

	"github.com/buya-v/godo/internal/orm/domain"
)

// RecordRule represents a record rule definition
type RecordRule struct {
	ID     int64
	Name   string
	Model  string
	Domain domain.Domain
	Groups []string
	Active bool
	Global bool
}

// RuleChecker checks record rules
type RuleChecker struct {
	rules map[string][]*RecordRule // model -> rules
}

// NewRuleChecker creates a new rule checker
func NewRuleChecker() *RuleChecker {
	return &RuleChecker{
		rules: make(map[string][]*RecordRule),
	}
}

// AddRule adds a record rule
func (rc *RuleChecker) AddRule(rule *RecordRule) {
	if rc.rules[rule.Model] == nil {
		rc.rules[rule.Model] = []*RecordRule{}
	}
	rc.rules[rule.Model] = append(rc.rules[rule.Model], rule)
}

// GetRules returns rules for a model
func (rc *RuleChecker) GetRules(model string, userID int64, groups []string) []*RecordRule {
	allRules := rc.rules[model]
	if len(allRules) == 0 {
		return nil
	}

	userGroups := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		userGroups[g] = struct{}{}
	}

	var applicableRules []*RecordRule
	addedRules := make(map[*RecordRule]bool)

	for _, rule := range allRules {
		if !rule.Active {
			continue
		}

		if addedRules[rule] {
			continue
		}

		applies := false
		if rule.Global {
			applies = true
		} else {
			for _, ruleGroup := range rule.Groups {
				if _, ok := userGroups[ruleGroup]; ok {
					applies = true
					break
				}
			}
		}

		if applies {
			applicableRules = append(applicableRules, rule)
			addedRules[rule] = true
		}
	}

	return applicableRules
}

// HasRules reports whether any record rule is loaded for the model at all. It
// is an in-memory lookup that lets a caller skip the by-id rule check without
// resolving the caller's groups or issuing a query.
func (rc *RuleChecker) HasRules(model string) bool {
	return len(rc.rules[model]) > 0
}

// HasApplicableRules reports whether any active rule with a non-empty domain
// applies to the caller's groups. A global rule applies to everyone; a
// group-bound rule applies only to a member of one of its groups. The check is
// purely in-memory and mirrors GetRules/ApplyRules: a rule with an empty domain
// contributes nothing, and a non-global rule with no groups applies to nobody.
func (rc *RuleChecker) HasApplicableRules(model string, groups []string) bool {
	allRules := rc.rules[model]
	if len(allRules) == 0 {
		return false
	}

	userGroups := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		userGroups[g] = struct{}{}
	}

	for _, rule := range allRules {
		if !rule.Active || len(rule.Domain) == 0 {
			continue
		}
		if rule.Global {
			return true
		}
		for _, ruleGroup := range rule.Groups {
			if _, ok := userGroups[ruleGroup]; ok {
				return true
			}
		}
	}
	return false
}

// unionGroupRules folds the group rules that apply to a user into the
// reference's strictly binary prefix OR, OR(r1, OR(r2, ...)). Odoo gives "|"
// exactly two operands, so a flat ["|", r1, r2, r3] would mean
// (r1 OR r2) AND r3, dropping the user out of the third group's rule.
func unionGroupRules(rules []*RecordRule) []interface{} {
	union := domain.Operand(rules[len(rules)-1].Domain)
	for i := len(rules) - 2; i >= 0; i-- {
		union = []interface{}{"|", domain.Operand(rules[i].Domain), union}
	}
	return union
}

// ApplyRules applies record rules to a domain.
//
// Record rules follow Odoo semantics: rules bound to a user's groups are ORed
// together (a user in several groups sees the union of every group's records),
// while group-less global rules are ANDed with that union. The caller's base
// domain is ANDed in front of everything.
//
// The parser inspects logical-group operands with .([]interface{}) type
// assertions, so every operand is normalized through domain.Operand: the named
// domain.Domain type would be skipped silently, and operator strings embedded
// in leaf position ("|" between two flattened leaves) are discarded too,
// turning an intended union into an AND or malformed SQL.
func (rc *RuleChecker) ApplyRules(ctx context.Context, model string, baseDomain domain.Domain, userID int64, groups []string) (domain.Domain, error) {
	rules := rc.GetRules(model, userID, groups)

	if len(rules) == 0 {
		return baseDomain, nil
	}

	var globalRules, groupRules []*RecordRule
	for _, rule := range rules {
		if len(rule.Domain) == 0 {
			continue
		}
		if rule.Global {
			globalRules = append(globalRules, rule)
		} else {
			groupRules = append(groupRules, rule)
		}
	}

	if len(globalRules) == 0 && len(groupRules) == 0 {
		return baseDomain, nil
	}

	// A lone rule applied to an empty base domain is returned unchanged so its
	// original shape (and therefore its SQL) survives untouched.
	if len(baseDomain) == 0 && len(globalRules)+len(groupRules) == 1 {
		var single domain.Domain
		if len(globalRules) == 1 {
			single = globalRules[0].Domain
		} else {
			single = groupRules[0].Domain
		}
		out := make(domain.Domain, len(single))
		copy(out, single)
		return out, nil
	}

	// AND operands: base domain, each global rule, then the group-rule union.
	operands := make([]interface{}, 0, 1+len(globalRules)+1)
	if len(baseDomain) > 0 {
		operands = append(operands, domain.Operand(baseDomain))
	}
	for _, rule := range globalRules {
		operands = append(operands, domain.Operand(rule.Domain))
	}
	switch len(groupRules) {
	case 0:
	case 1:
		operands = append(operands, domain.Operand(groupRules[0].Domain))
	default:
		// Union the group rules pairwise: the reference's "|" takes exactly
		// two operands, so a flat ["|", r1, r2, r3] would be read as
		// (r1 OR r2) AND r3 instead of a union of all three.
		operands = append(operands, unionGroupRules(groupRules))
	}

	if len(operands) == 1 {
		return domain.Domain{operands[0]}, nil
	}
	result := make(domain.Domain, 0, len(operands)+1)
	result = append(result, "&")
	result = append(result, operands...)
	return result, nil
}
