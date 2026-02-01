package security

import (
	"context"

	"github.com/buya-v/godo/internal/orm/domain"
)

// RecordRule represents a record rule definition
type RecordRule struct {
	ID       int64
	Name     string
	Model    string
	Domain   domain.Domain
	Groups   []string
	Active   bool
	Global   bool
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

// ApplyRules applies record rules to a domain
func (rc *RuleChecker) ApplyRules(ctx context.Context, model string, baseDomain domain.Domain, userID int64, groups []string) (domain.Domain, error) {
	rules := rc.GetRules(model, userID, groups)
	
	if len(rules) == 0 {
		return baseDomain, nil
	}
	
	// Combine all rule domains with OR, then AND with base domain
	var ruleDomains []interface{}
	for _, rule := range rules {
		if len(rule.Domain) > 0 {
			ruleDomains = append(ruleDomains, rule.Domain)
		}
	}
	
	if len(ruleDomains) == 0 {
		return baseDomain, nil
	}
	
	// Combine rule domains with OR
	combinedRuleDomain := domain.Domain{}
	for i, rd := range ruleDomains {
		if i > 0 {
			combinedRuleDomain = append(combinedRuleDomain, "|")
		}
		if ruleDomain, ok := rd.(domain.Domain); ok {
			combinedRuleDomain = append(combinedRuleDomain, ruleDomain...)
		}
	}
	
	// AND with base domain
	if len(baseDomain) > 0 {
		finalDomain := domain.Domain{}
		finalDomain = append(finalDomain, baseDomain...)
		finalDomain = append(finalDomain, "&")
		finalDomain = append(finalDomain, combinedRuleDomain...)
		return finalDomain, nil
	}
	
	return combinedRuleDomain, nil
}

