// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	MaxAudiences      = 10
	MaxAudienceLength = 512
)

// FieldError attaches a validation error to a specific API input field.
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Message }

// AudienceRule describes the allowed token audiences and match semantics for an OIDC method.
type AudienceRule struct {
	Match  model.WorkloadAudienceMatchType
	Values []string
}

// AudienceRuleOf extracts a normalized AudienceRule from a method's OIDC config.
func AudienceRuleOf(cfg *model.WorkloadOIDCMethodConfig) AudienceRule {
	if cfg == nil {
		return AudienceRule{Match: model.WorkloadAudienceMatchExact}
	}
	match := cfg.AudienceMatch
	if match == "" {
		match = model.WorkloadAudienceMatchExact
	}
	return NormalizeAudienceRule(AudienceRule{
		Match:  match,
		Values: cfg.AllowedAudiences(),
	})
}

// NormalizeAudienceRule trims whitespace and deduplicates audience values while preserving order.
func NormalizeAudienceRule(r AudienceRule) AudienceRule {
	match := r.Match
	if match == "" {
		match = model.WorkloadAudienceMatchExact
	}
	seen := make(map[string]struct{}, len(r.Values))
	out := make([]string, 0, len(r.Values))
	for _, raw := range r.Values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return AudienceRule{Match: match, Values: out}
}

// Validate checks that the audience rule is well-formed and not overly permissive.
func (r AudienceRule) Validate() error {
	norm := NormalizeAudienceRule(r)
	if norm.Match != model.WorkloadAudienceMatchExact && norm.Match != model.WorkloadAudienceMatchPattern {
		return &FieldError{Field: "audience_match", Message: fmt.Sprintf("unsupported audience match type %q", norm.Match)}
	}
	if len(norm.Values) == 0 {
		return &FieldError{Field: "audiences", Message: "at least one audience is required"}
	}
	if len(norm.Values) > MaxAudiences {
		return &FieldError{Field: "audiences", Message: fmt.Sprintf("at most %d audiences are allowed", MaxAudiences)}
	}
	for _, v := range norm.Values {
		if len(v) > MaxAudienceLength {
			return &FieldError{Field: "audiences", Message: fmt.Sprintf("audience exceeds %d characters", MaxAudienceLength)}
		}
		for _, ch := range v {
			if unicode.IsSpace(ch) || unicode.IsControl(ch) {
				return &FieldError{Field: "audiences", Message: "audience cannot contain whitespace or control characters"}
			}
		}
		if norm.Match == model.WorkloadAudienceMatchPattern {
			if _, err := path.Match(v, ""); err != nil {
				return &FieldError{Field: "audiences", Message: fmt.Sprintf("invalid audience pattern %q: %v", v, err)}
			}
			if isWildcardOnly(v) {
				return &FieldError{Field: "audiences", Message: fmt.Sprintf("audience pattern %q cannot consist only of wildcards", v)}
			}
		}
	}
	return nil
}

// Matches reports whether any entry in tokenAud satisfies the audience rule.
func (r AudienceRule) Matches(tokenAud []string) bool {
	if len(r.Values) == 0 || len(tokenAud) == 0 {
		return false
	}
	match := r.Match
	if match == "" {
		match = model.WorkloadAudienceMatchExact
	}
	for _, aud := range tokenAud {
		for _, allowed := range r.Values {
			if match == model.WorkloadAudienceMatchPattern {
				if ok, err := path.Match(allowed, aud); err == nil && ok {
					return true
				}
			} else if aud == allowed {
				return true
			}
		}
	}
	return false
}

// SnippetAudience returns the first non-wildcard audience suitable for a caller setup snippet.
func (r AudienceRule) SnippetAudience() string {
	for _, v := range r.Values {
		if r.Match != model.WorkloadAudienceMatchPattern || !strings.ContainsAny(v, "*?[") {
			return v
		}
	}
	if len(r.Values) > 0 {
		return r.Values[0]
	}
	return "<audience>"
}

// ApplyTo populates a WorkloadOIDCMethodConfig with the normalized audience fields.
func (r AudienceRule) ApplyTo(cfg *model.WorkloadOIDCMethodConfig) {
	norm := NormalizeAudienceRule(r)
	cfg.Audiences = norm.Values
	cfg.AudienceMatch = norm.Match
	if len(norm.Values) > 0 {
		cfg.Audience = norm.Values[0]
	} else {
		cfg.Audience = ""
	}
}

func isWildcardOnly(pattern string) bool {
	stripped := strings.Trim(pattern, "*?/:.-")
	return stripped == ""
}
