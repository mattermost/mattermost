// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package policy

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

// Subject describes the identity and request a policy is evaluated against.
type Subject struct {
	Identity                  *model.WorkloadIdentity
	OwnerGroups               []string
	Method                    *model.WorkloadAuthMethod
	IssuerID                  string
	TargetKind                model.TargetKind
	Address                   string
	SkipCIDRCheck             bool
	NowMillis                 int64
	ActiveTokens              int
	StaticCredentialCreatedAt int64
}

// Decision is the outcome of the policy that decided a request.
type Decision struct {
	PolicyID    string
	PolicyName  string
	Mode        model.WorkloadPolicyMode
	Violations  []string
	Lifetime    int
	ActiveLimit int
}

// Refused reports whether the policy would refuse the request, regardless of mode.
func (d Decision) Refused() bool {
	return len(d.Violations) > 0
}

// Enforced reports whether the decision refuses the request.
func (d Decision) Enforced() bool {
	return d.Refused() && d.Mode == model.WorkloadPolicyModeEnforce
}

// ReportOnlyRefusal reports whether a report-only policy would have refused the request.
func (d Decision) ReportOnlyRefusal() bool {
	return d.Refused() && d.Mode == model.WorkloadPolicyModeReportOnly
}

// Reason is the first violation, used as the refusal reason.
func (d Decision) Reason() string {
	if len(d.Violations) == 0 {
		return ""
	}
	return d.Violations[0]
}

// Select returns the first enabled policy, in position order, whose selector matches the subject.
func Select(policies []*model.WorkloadPolicy, s Subject) *model.WorkloadPolicy {
	sorted := slices.Clone(policies)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Position < sorted[j].Position })
	for _, p := range sorted {
		if p.Mode == model.WorkloadPolicyModeOff {
			continue
		}
		if applies(p.AppliesTo, s) {
			return p
		}
	}
	return nil
}

// Evaluate checks the subject against one policy's rules and returns every violation it finds.
func Evaluate(p *model.WorkloadPolicy, s Subject) Decision {
	d := Decision{
		PolicyID:    p.ID,
		PolicyName:  p.Name,
		Mode:        p.Mode,
		Lifetime:    p.TokenRules.DefaultLifetimeSecs,
		ActiveLimit: p.TokenRules.MaxConcurrentTokens,
	}
	if len(p.AllowedMethodTypes) > 0 && s.Method != nil && !slices.Contains(p.AllowedMethodTypes, s.Method.Type) {
		d.Violations = append(d.Violations, fmt.Sprintf("Method type %s is not allowed by policy %q", s.Method.Type, p.Name))
	}
	if len(p.AllowedIssuerIDs) > 0 && s.Method != nil && s.Method.Type == model.WorkloadAuthMethodOIDCFederation && !slices.Contains(p.AllowedIssuerIDs, s.IssuerID) {
		d.Violations = append(d.Violations, fmt.Sprintf("Issuer is not allowed by policy %q", p.Name))
	}
	if len(p.AllowedTargetKinds) > 0 && s.TargetKind != "" && !slices.Contains(p.AllowedTargetKinds, s.TargetKind) {
		d.Violations = append(d.Violations, fmt.Sprintf("Target kind %s is not allowed by policy %q", s.TargetKind, p.Name))
	}
	if len(p.AllowedCIDRs) > 0 && !s.SkipCIDRCheck && !addressInAny(s.Address, p.AllowedCIDRs) {
		d.Violations = append(d.Violations, fmt.Sprintf("Network address is not in the ranges allowed by policy %q", p.Name))
	}
	if s.Method != nil && (s.Method.Type == model.WorkloadAuthMethodStaticToken ||
		s.Method.Type == model.WorkloadAuthMethodClientCredentials ||
		s.Method.Type == model.WorkloadAuthMethodWebhookSecret) {
		if p.StaticRules.ExpiryRequired && s.Method.ExpiresAt == 0 {
			d.Violations = append(d.Violations, fmt.Sprintf("Static credentials need an expiry under policy %q", p.Name))
		}
		createdAt := s.StaticCredentialCreatedAt
		if createdAt == 0 {
			createdAt = s.Method.CreatedAt
		}
		maxAge := int64(p.StaticRules.MaxAgeDays) * 24 * 60 * 60 * 1000
		if maxAge > 0 && s.NowMillis-createdAt > maxAge {
			d.Violations = append(d.Violations, fmt.Sprintf("Static credential is older than %d days under policy %q", p.StaticRules.MaxAgeDays, p.Name))
		}
	}
	if p.TokenRules.MaxConcurrentTokens > 0 && s.ActiveTokens >= p.TokenRules.MaxConcurrentTokens {
		d.Violations = append(d.Violations, fmt.Sprintf("Too many live tokens for policy %q (limit %d)", p.Name, p.TokenRules.MaxConcurrentTokens))
	}
	if p.TokenRules.ExchangeRequired && s.TargetKind != model.TargetKindBotLogin && s.TargetKind != "" {
		d.Violations = append(d.Violations, fmt.Sprintf("Policy %q requires a token exchange before this target", p.Name))
	}
	return d
}

// Lifetime returns the effective token lifetime, capped by the policy maximum.
func Lifetime(p *model.WorkloadPolicy, requested int) int {
	life := p.TokenRules.DefaultLifetimeSecs
	if requested > 0 && requested < life {
		life = requested
	}
	if p.TokenRules.MaxLifetimeSecs > 0 && life > p.TokenRules.MaxLifetimeSecs {
		life = p.TokenRules.MaxLifetimeSecs
	}
	return life
}

func applies(sel model.WorkloadPolicySelector, s Subject) bool {
	if sel.All {
		return true
	}
	if len(sel.Labels) > 0 && s.Identity != nil {
		for _, l := range s.Identity.Labels {
			if slices.Contains(sel.Labels, l) {
				return true
			}
		}
	}
	if len(sel.OwnerGroups) > 0 {
		for _, g := range s.OwnerGroups {
			if slices.Contains(sel.OwnerGroups, g) {
				return true
			}
		}
	}
	return len(sel.TargetKinds) > 0 && slices.Contains(sel.TargetKinds, s.TargetKind)
}

// AddressAllowed reports whether address falls within at least one valid CIDR range.
func AddressAllowed(address string, cidrs []string) bool {
	return addressInAny(address, cidrs)
}

func addressInAny(address string, cidrs []string) bool {
	ip := net.ParseIP(strings.TrimSpace(address))
	if ip == nil {
		return false
	}
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(strings.TrimSpace(c))
		if err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// ValidateCIDRs reports the first entry that is not a valid CIDR range.
func ValidateCIDRs(cidrs []string) error {
	for _, c := range cidrs {
		if _, _, err := net.ParseCIDR(strings.TrimSpace(c)); err != nil {
			return fmt.Errorf("invalid CIDR %q", c)
		}
	}
	return nil
}
