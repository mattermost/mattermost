// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

type MatchResult struct {
	Matched      bool
	Reason       string
	NewPinnedIDs map[string]string // non-empty when immutable IDs were pinned on first use
}

// ValidateOIDCConfig enforces the security invariants for an OIDC federation method:
// every federated method must require a non-empty issuer, subject, and audience.
func ValidateOIDCConfig(cfg *model.WorkloadOIDCMethodConfig) error {
	if cfg == nil {
		return fmt.Errorf("oidc configuration is required")
	}
	if strings.TrimSpace(cfg.IssuerID) == "" {
		return fmt.Errorf("issuer is required")
	}
	if strings.TrimSpace(cfg.SubjectValue) == "" {
		return fmt.Errorf("subject is required")
	}
	if err := AudienceRuleOf(cfg).Validate(); err != nil {
		return err
	}
	AudienceRuleOf(cfg).ApplyTo(cfg)
	if cfg.SubjectMatch != model.WorkloadSubjectMatchExact && cfg.SubjectMatch != model.WorkloadSubjectMatchPattern {
		return fmt.Errorf("subject match must be exact or pattern")
	}
	if cfg.SubjectMatch == model.WorkloadSubjectMatchPattern {
		if _, err := path.Match(cfg.SubjectValue, ""); err != nil {
			return &FieldError{Field: "subject", Message: fmt.Sprintf("invalid subject pattern %q: %v", cfg.SubjectValue, err)}
		}
	}
	return nil
}

// MatchOIDCMethod evaluates a verified token's subject, structured claim conditions,
// and pinned immutable IDs against an OIDC method's trust rule.
func MatchOIDCMethod(cfg *model.WorkloadOIDCMethodConfig, sub string, claims map[string]any) MatchResult {
	if cfg == nil {
		return MatchResult{Matched: false, Reason: "Method has no OIDC configuration"}
	}

	if !matchSubject(cfg.SubjectMatch, cfg.SubjectValue, sub) {
		return MatchResult{Matched: false, Reason: "Subject does not match"}
	}

	for _, cond := range cfg.ClaimConditions {
		val, ok := claimAsString(claims, cond.Claim)
		if !ok {
			return MatchResult{Matched: false, Reason: fmt.Sprintf("Claim %q is missing", cond.Claim)}
		}
		if !matchClaimCondition(cond, val) {
			return MatchResult{Matched: false, Reason: fmt.Sprintf("Claim %q does not match", cond.Claim)}
		}
	}

	var newPins map[string]string
	for _, claimName := range cfg.PinClaims {
		actual, ok := claimAsString(claims, claimName)
		if !ok || actual == "" {
			continue
		}
		if pinned, exists := cfg.PinnedIDs[claimName]; exists && pinned != "" {
			if pinned != actual {
				return MatchResult{
					Matched: false,
					Reason:  fmt.Sprintf("Pinned claim %q does not match", claimName),
				}
			}
		} else {
			if newPins == nil {
				newPins = make(map[string]string)
			}
			newPins[claimName] = actual
		}
	}

	return MatchResult{Matched: true, NewPinnedIDs: newPins}
}

func matchSubject(mode model.WorkloadSubjectMatchType, expected, actual string) bool {
	if mode == model.WorkloadSubjectMatchPattern {
		ok, err := path.Match(expected, actual)
		return err == nil && ok
	}
	return expected == actual
}

// ValidateClaimConditions checks issuer- or method-level claim constraints.
func ValidateClaimConditions(conds []model.WorkloadClaimCondition) error {
	for _, c := range conds {
		if strings.TrimSpace(c.Claim) == "" {
			return fmt.Errorf("constraint claim name is required")
		}
		if len(c.Values) == 0 {
			return fmt.Errorf("constraint on %q requires at least one value", c.Claim)
		}
		switch c.Operator {
		case model.WorkloadClaimOpEquals, model.WorkloadClaimOpIn:
		case model.WorkloadClaimOpMatches:
			for _, pat := range c.Values {
				if _, err := path.Match(pat, ""); err != nil {
					return fmt.Errorf("invalid pattern %q for claim %q: %v", pat, c.Claim, err)
				}
			}
		default:
			return fmt.Errorf("unsupported constraint operator %q for claim %q", c.Operator, c.Claim)
		}
	}
	return nil
}

// MatchClaimConditions evaluates a set of claim conditions against token claims.
func MatchClaimConditions(conds []model.WorkloadClaimCondition, claims map[string]any) (bool, string) {
	for _, cond := range conds {
		val, ok := claimAsString(claims, cond.Claim)
		if !ok {
			return false, fmt.Sprintf("Claim %q is missing", cond.Claim)
		}
		if !matchClaimCondition(cond, val) {
			return false, fmt.Sprintf("Claim %q does not match issuer constraint", cond.Claim)
		}
	}
	return true, ""
}

func matchClaimCondition(cond model.WorkloadClaimCondition, actual string) bool {
	switch cond.Operator {
	case model.WorkloadClaimOpEquals:
		return len(cond.Values) == 1 && cond.Values[0] == actual
	case model.WorkloadClaimOpIn:
		return slices.Contains(cond.Values, actual)
	case model.WorkloadClaimOpMatches:
		for _, pat := range cond.Values {
			if ok, err := path.Match(pat, actual); err == nil && ok {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func claimAsString(claims map[string]any, key string) (string, bool) {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return "", false
	}
	switch v := raw.(type) {
	case string:
		return v, true
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v)), true
		}
		return fmt.Sprintf("%g", v), true
	case bool:
		return fmt.Sprintf("%t", v), true
	default:
		return fmt.Sprintf("%v", v), true
	}
}
