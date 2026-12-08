// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cleanup_sign_in_events

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSchedulerFollowsTheFlag(t *testing.T) {
	enabled := false
	scheduler := MakeScheduler(nil, func() bool { return enabled })
	assert.False(t, scheduler.Enabled(&model.Config{}), "rows are kept while the flag is off")
	enabled = true
	assert.True(t, scheduler.Enabled(&model.Config{}))
}
