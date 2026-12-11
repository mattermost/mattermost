// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestActionSearchRequestContextIsValid(t *testing.T) {
	permission := Resource{Type: AccessControlPolicyTypePermission}
	ids := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = NewId()
		}
		return out
	}

	for name, tc := range map[string]struct {
		resource Resource
		context  *ActionSearchContext
		valid    bool
	}{
		"no context":             {permission, nil, true},
		"other users":            {permission, &ActionSearchContext{OtherUserIDs: ids(2)}, true},
		"the most other users":   {permission, &ActionSearchContext{OtherUserIDs: ids(AccessRequestMaxOtherUsers)}, true},
		"a conversation":         {permission, &ActionSearchContext{ChannelID: NewId()}, true},
		"empty context":          {permission, &ActionSearchContext{}, false},
		"users and conversation": {permission, &ActionSearchContext{OtherUserIDs: ids(1), ChannelID: NewId()}, false},
		"too many other users":   {permission, &ActionSearchContext{OtherUserIDs: ids(AccessRequestMaxOtherUsers + 1)}, false},
		"malformed user id":      {permission, &ActionSearchContext{OtherUserIDs: []string{"nope"}}, false},
		"malformed conversation": {permission, &ActionSearchContext{ChannelID: "nope"}, false},
		"context on a channel":   {Resource{Type: AccessControlPolicyTypeChannel, ID: NewId()}, &ActionSearchContext{OtherUserIDs: ids(1)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			err := (&ActionSearchRequest{Resource: tc.resource, Context: tc.context}).IsValid()
			if tc.valid {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			require.Equal(t, "model.access_control_decision.is_valid.context.app_error", err.Id)
		})
	}
}
