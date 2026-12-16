// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTruncateWorkloadSubject(t *testing.T) {
	short := "repo:mattermost/mattermost:ref:refs/heads/main"
	assert.Equal(t, short, TruncateWorkloadSubject(short))

	long := strings.Repeat("a", 80)
	got := TruncateWorkloadSubject(long)
	assert.LessOrEqual(t, len([]rune(got)), 64)
	assert.True(t, strings.HasSuffix(got, "…"))
}

func TestTargetKindValid(t *testing.T) {
	assert.True(t, TargetKindIncomingWebhook.Valid())
	assert.True(t, TargetKindBotLogin.Valid())
	assert.True(t, TargetKindPluginTrigger.Valid())
	assert.False(t, TargetKind("unknown").Valid())
	assert.False(t, TargetKind("").Valid())
}

func TestMaskTargetRef(t *testing.T) {
	assert.Equal(t, "abcd…wxyz", MaskTargetRef(TargetKindIncomingWebhook, "abcd1234567890wxyz"))
	assert.Equal(t, "••••", MaskTargetRef(TargetKindIncomingWebhook, "short"))
	assert.Equal(t, "bot1234567890", MaskTargetRef(TargetKindBotLogin, "bot1234567890"))
}

func TestFeatureFlagWorkloadIdentitiesDefault(t *testing.T) {
	var ff FeatureFlags
	ff.SetDefaults()
	assert.False(t, ff.WorkloadIdentities)
	assert.False(t, ff.IsWorkloadIdentitiesEnabled())

	ff.WorkloadIdentities = true
	assert.True(t, ff.IsWorkloadIdentitiesEnabled())
}
