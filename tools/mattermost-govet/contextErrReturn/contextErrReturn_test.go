// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contextErrReturn

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAll(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer,
		"github.com/mattermost/mattermost/server/v8/channels/web",
		"github.com/mattermost/mattermost/server/v8/channels/api4",
	)
}
