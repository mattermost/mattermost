// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

type Registry struct {
	rules   []Rule
	byCode  map[string]Rule
	retired map[string]struct{}
}

func NewRegistry() *Registry {
	return &Registry{
		rules:   []Rule{},
		byCode:  map[string]Rule{},
		retired: map[string]struct{}{},
	}
}

func (r *Registry) Register(rules ...Rule) {
	for _, rule := range rules {
		r.rules = append(r.rules, rule)
		r.byCode[rule.Code] = rule
	}
}

// Retire records the codes of rules that were removed or renamed. Their stored findings are no
// longer evaluated and age out through retention without being reported as missing rules.
func (r *Registry) Retire(codes ...string) {
	for _, code := range codes {
		r.retired[code] = struct{}{}
	}
}

func (r *Registry) IsRetired(code string) bool {
	_, ok := r.retired[code]
	return ok
}

func (r *Registry) Rules() []Rule {
	rules := make([]Rule, len(r.rules))
	copy(rules, r.rules)

	slices.SortStableFunc(rules, func(a, b Rule) int {
		return strings.Compare(a.Code, b.Code)
	})

	return rules
}

func (r *Registry) Get(code string) (Rule, bool) {
	rule, ok := r.byCode[code]
	return rule, ok
}

func (r *Registry) Len() int {
	return len(r.rules)
}

func (r *Registry) Validate() error {
	var validationErrs []error

	areas := map[model.HealthArea]struct{}{}
	for _, area := range model.AllHealthAreas() {
		areas[area] = struct{}{}
	}

	seen := map[string]struct{}{}
	for _, rule := range r.rules {
		if rule.Code == "" {
			validationErrs = append(validationErrs, errors.New("rule code cannot be empty"))
		} else {
			if _, ok := seen[rule.Code]; ok {
				validationErrs = append(validationErrs, fmt.Errorf("duplicate rule code %q", rule.Code))
			}
			seen[rule.Code] = struct{}{}
			if r.IsRetired(rule.Code) {
				validationErrs = append(validationErrs, fmt.Errorf("rule code %q is retired", rule.Code))
			}
		}

		if rule.Eval == nil && rule.EvalNode == nil {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q must define Eval and/or EvalNode", rule.Code))
		}

		if rule.TitleID == "" {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q title id cannot be empty", rule.Code))
		}
		if rule.RemediationID == "" {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q remediation id cannot be empty", rule.Code))
		}

		if _, ok := areas[rule.Area]; !ok {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q has unknown area %q", rule.Code, rule.Area))
		}

		if !rule.Severity.IsValid() {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q has unknown severity %q", rule.Code, rule.Severity))
		}
		if !rule.Surface.IsValid() {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q has unknown surface %q", rule.Code, rule.Surface))
		}
		if !rule.Volatility.IsValid() {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q has unknown volatility %q", rule.Code, rule.Volatility))
		}

		expectedTitleID := "health.rule." + strings.ToLower(rule.Code) + ".title"
		if rule.TitleID != "" && rule.TitleID != expectedTitleID {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q title id must be %q", rule.Code, expectedTitleID))
		}
		expectedRemediationID := "health.rule." + strings.ToLower(rule.Code) + ".remediation"
		if rule.RemediationID != "" && rule.RemediationID != expectedRemediationID {
			validationErrs = append(validationErrs, fmt.Errorf("rule %q remediation id must be %q", rule.Code, expectedRemediationID))
		}
	}

	return errors.Join(validationErrs...)
}

var builtinRegistry = NewRegistry()

func Register(rules ...Rule) {
	builtinRegistry.Register(rules...)
}

func Retire(codes ...string) {
	builtinRegistry.Retire(codes...)
}

func Builtin() *Registry {
	return builtinRegistry
}

func (s Severity) IsValid() bool {
	switch s {
	case SeverityCritical, SeverityWarning, SeverityInfo:
		return true
	default:
		return false
	}
}

func (s Surface) IsValid() bool {
	switch s {
	case SurfaceProduct, SurfaceInternal:
		return true
	default:
		return false
	}
}

func (v Volatility) IsValid() bool {
	switch v {
	case VolatilityStable, VolatilityProbe, VolatilityTopology, VolatilityThreshold, VolatilityFeed:
		return true
	default:
		return false
	}
}
