// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestAudienceRuleMatches(t *testing.T) {
	exact := AudienceRule{
		Match:  model.WorkloadAudienceMatchExact,
		Values: []string{"https://mm.example.com", "api://mattermost"},
	}
	require.True(t, exact.Matches([]string{"https://mm.example.com"}))
	require.True(t, exact.Matches([]string{"other", "api://mattermost"}))
	require.False(t, exact.Matches([]string{"https://mm.example.com/extra"}))
	require.False(t, exact.Matches(nil))

	pattern := AudienceRule{
		Match:  model.WorkloadAudienceMatchPattern,
		Values: []string{"api://mattermost-*", "https://mm.example.com/*"},
	}
	require.True(t, pattern.Matches([]string{"api://mattermost-prod"}))
	require.True(t, pattern.Matches([]string{"https://mm.example.com/team-a"}))
	require.False(t, pattern.Matches([]string{"https://mm.example.com/team-a/sub"}))
	require.False(t, pattern.Matches([]string{"api://other"}))
}

func TestAudienceRuleValidate(t *testing.T) {
	require.NoError(t, AudienceRule{Match: model.WorkloadAudienceMatchExact, Values: []string{"https://mm.example.com"}}.Validate())
	require.NoError(t, AudienceRule{Match: model.WorkloadAudienceMatchPattern, Values: []string{"api://mm-*"}}.Validate())

	require.Error(t, AudienceRule{Match: model.WorkloadAudienceMatchExact, Values: nil}.Validate())
	require.Error(t, AudienceRule{Match: model.WorkloadAudienceMatchPattern, Values: []string{"*"}}.Validate())
	require.Error(t, AudienceRule{Match: model.WorkloadAudienceMatchPattern, Values: []string{"**"}}.Validate())
	require.Error(t, AudienceRule{Match: model.WorkloadAudienceMatchPattern, Values: []string{"api://[unclosed"}}.Validate())
	require.Error(t, AudienceRule{Match: model.WorkloadAudienceMatchExact, Values: []string{"has space"}}.Validate())
}

func TestAudienceRuleOfLegacyConfig(t *testing.T) {
	cfg := &model.WorkloadOIDCMethodConfig{Audience: "https://legacy.example.com"}
	rule := AudienceRuleOf(cfg)
	require.Equal(t, model.WorkloadAudienceMatchExact, rule.Match)
	require.Equal(t, []string{"https://legacy.example.com"}, rule.Values)
	require.True(t, rule.Matches([]string{"https://legacy.example.com"}))
}
