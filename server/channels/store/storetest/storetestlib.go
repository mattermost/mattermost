// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"github.com/mattermost/mattermost/server/public/model"
)

func MakeEmail() string {
	return model.NewTestEmail()
}
