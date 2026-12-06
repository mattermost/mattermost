// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"maps"
	"strings"

	"github.com/mattermost/mattermost/server/public/shared/i18n"
)

// HealthFinding is one persisted health-rule outcome.
type HealthFinding struct {
	// Fingerprint is the finding's stable identity; Code/Subject/Scope are stored
	// alongside it so the hash never has to be reversed to query or debug.
	Fingerprint string `json:"fingerprint"`
	Code        string `json:"code"`
	// Subject is what the finding is about — the config key or target, never its value.
	Subject string `json:"subject"`
	// Scope is the hostname a node-scoped finding belongs to, "" for a cluster-global one.
	Scope string `json:"scope"`

	Severity string     `json:"severity"`
	State    string     `json:"state"`
	Area     HealthArea `json:"area"`
	// Surface is an access boundary controlling which consumers may see this
	// finding (product UI vs. CLI/support packet), not a display field.
	Surface string `json:"surface"`

	// MessageID is a translation id resolved at read time, never stored prose — evaluation
	// has no locale and one row is read by admins in several.
	MessageID string `json:"message_id"`

	// Details is render context and doubles as the interpolation params for MessageID.
	Details map[string]string `json:"details,omitempty"`

	// Title, Remediation, Message, DocsURL and ConsolePath are filled only at the API/mmctl
	// boundary, the text from the request locale; they are always empty in a store result.
	// Remediation, DocsURL and ConsolePath fix the problem the rule detects, so they are set
	// only for a firing finding.
	Title       string `json:"title,omitempty"`
	Remediation string `json:"remediation,omitempty"`
	Message     string `json:"message,omitempty"`
	DocsURL     string `json:"docs_url,omitempty"`
	ConsolePath string `json:"console_path,omitempty"`
	// ResolvedReason says why a resolved finding was resolved when its check did not pass,
	// such as HealthFindingResolvedReasonNodeLeft. It is stored in Details and moved here by
	// Render, so clients never see it among the details.
	ResolvedReason string `json:"resolved_reason,omitempty"`

	FirstSeenAt int64 `json:"first_seen_at"`
	LastSeenAt  int64 `json:"last_seen_at"`
	// StateSince is when the finding entered its current State; it backs the "stuck since"
	// trend and must not move on a same-state cycle.
	StateSince int64 `json:"state_since"`

	// ConsecutiveHits is an internal debounce counter; never serialized or shown.
	ConsecutiveHits int `json:"-"`

	MutedAt int64  `json:"muted_at,omitempty"`
	MutedBy string `json:"muted_by,omitempty"`
}

const (
	// HealthFindingDetailResolvedReason records why a finding was resolved when it was not
	// because its check passed.
	HealthFindingDetailResolvedReason = "resolved_reason"
	// HealthFindingResolvedReasonNodeLeft marks a node-scoped finding whose node is no longer
	// part of the deployment, so its check no longer runs.
	HealthFindingResolvedReasonNodeLeft = "node_left"
)

func (f *HealthFinding) IsMuted() bool {
	return f != nil && f.MutedAt > 0
}

// IsNodeLeft reports whether the finding was resolved because its node left the deployment,
// for a stored finding and for one Render returned.
func (f *HealthFinding) IsNodeLeft() bool {
	if f == nil || f.State != "resolved" {
		return false
	}
	return f.ResolvedReason == HealthFindingResolvedReasonNodeLeft ||
		f.Details[HealthFindingDetailResolvedReason] == HealthFindingResolvedReasonNodeLeft
}

// PreSave normalizes mute state before persistence. Mute is owned by Mute/Unmute,
// which set MutedAt and MutedBy together, so an unmuted finding must clear MutedBy
// to match Unmute's canonical state and keep every store's upsert guard equivalent.
func (f *HealthFinding) PreSave() {
	if f.MutedAt == 0 {
		f.MutedBy = ""
	}
}

func (f *HealthFinding) Render(t i18n.TranslateFunc, text RuleText) *HealthFinding {
	if f == nil {
		return nil
	}

	args := make(map[string]any, len(f.Details))
	for key, value := range f.Details {
		args[key] = findingValueReplacer.Replace(value)
	}

	rendered := *f
	rendered.Title = translateFindingText(t, text.TitleID, args)
	rendered.Message = translateFindingText(t, f.MessageID, args)
	if f.State == "firing" {
		rendered.Remediation = translateFindingText(t, text.RemediationID, args)
		rendered.DocsURL = text.DocsURL
		rendered.ConsolePath = text.ConsolePath
	}
	if reason, ok := f.Details[HealthFindingDetailResolvedReason]; ok {
		rendered.ResolvedReason = reason
		// The copy shares Details with f, which must not change.
		rendered.Details = maps.Clone(f.Details)
		delete(rendered.Details, HealthFindingDetailResolvedReason)
	}

	return &rendered
}

// findingValueReplacer keeps an interpolated value from opening, closing or breaking a code span,
// which finding text marks with a pair of backticks on one line.
var findingValueReplacer = strings.NewReplacer("`", "'", "\r\n", " ", "\n", " ", "\r", " ")

func translateFindingText(t i18n.TranslateFunc, id string, args map[string]any) string {
	if id == "" {
		return ""
	}

	if t == nil {
		return id
	}

	if len(args) == 0 {
		return t(id)
	}

	return t(id, args)
}

// MutedFilter selects which findings a List returns by mute state. The three
// states are mutually exclusive, so the zero value is a valid default rather
// than an unset flag needing validation.
type MutedFilter string

const (
	// MutedExcluded returns only unmuted findings; it is the zero-value default.
	MutedExcluded MutedFilter = ""
	// MutedIncluded returns both muted and unmuted findings.
	MutedIncluded MutedFilter = "included"
	// MutedOnly returns only muted findings.
	MutedOnly MutedFilter = "only"
)

func (m MutedFilter) IsValid() bool {
	switch m {
	case MutedExcluded, MutedIncluded, MutedOnly:
		return true
	default:
		return false
	}
}

type HealthFindingFilter struct {
	Surfaces []string    `json:"surfaces,omitempty"`
	Muted    MutedFilter `json:"muted,omitempty"`
}

// Matches reports whether f passes the filter.
func (m MutedFilter) Matches(f *HealthFinding) bool {
	switch m {
	case MutedIncluded:
		return true
	case MutedOnly:
		return f.IsMuted()
	default:
		return !f.IsMuted()
	}
}

// HealthFindingList is the findings API response.
type HealthFindingList struct {
	// EvaluatedAt is when the server last evaluated its health rules, taken across every stored
	// finding whatever the filter; 0 means nothing has been evaluated yet or no check has fired yet.
	EvaluatedAt int64            `json:"evaluated_at"`
	Findings    []*HealthFinding `json:"findings"`
}
