// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package registry

import (
	"slices"
	"strings"
)

// StaticFilter defines static hot-path predicates evaluated in Core before making
// a remote hook RPC (used by Mode 2 runner pilots and ANDed with dynamic sets in Mode 4).
type StaticFilter struct {
	ChannelIDs      []string `yaml:"channel_ids,omitempty" json:"channel_ids,omitempty"`
	TeamIDs         []string `yaml:"team_ids,omitempty" json:"team_ids,omitempty"`
	ChannelTypes    []string `yaml:"channel_types,omitempty" json:"channel_types,omitempty"`
	PostTypes       []string `yaml:"post_types,omitempty" json:"post_types,omitempty"`
	MessageContains []string `yaml:"message_contains,omitempty" json:"message_contains,omitempty"`
}

// FilterInput carries the hot-path attributes checked against a StaticFilter.
type FilterInput struct {
	ChannelID   string
	TeamID      string
	ChannelType string
	PostType    string
	Message     string
}

// IsEmpty reports whether no predicates are configured (matches everything).
func (f StaticFilter) IsEmpty() bool {
	return len(f.ChannelIDs) == 0 &&
		len(f.TeamIDs) == 0 &&
		len(f.ChannelTypes) == 0 &&
		len(f.PostTypes) == 0 &&
		len(f.MessageContains) == 0
}

// Matches evaluates all configured predicates with logical AND across fields and
// logical OR within each slice. Non-matching inputs skip the remote RPC completely.
func (f StaticFilter) Matches(in FilterInput) bool {
	if len(f.ChannelIDs) > 0 && !slices.Contains(f.ChannelIDs, in.ChannelID) {
		return false
	}
	if len(f.TeamIDs) > 0 && !slices.Contains(f.TeamIDs, in.TeamID) {
		return false
	}
	if len(f.ChannelTypes) > 0 && !slices.Contains(f.ChannelTypes, in.ChannelType) {
		return false
	}
	if len(f.PostTypes) > 0 && !slices.Contains(f.PostTypes, in.PostType) {
		return false
	}
	if len(f.MessageContains) > 0 {
		msgLower := strings.ToLower(in.Message)
		matched := false
		for _, needle := range f.MessageContains {
			if needle != "" && strings.Contains(msgLower, strings.ToLower(needle)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
