// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManifestPermissionsValidateJustifications(t *testing.T) {
	for name, tc := range map[string]struct {
		text  string
		valid bool
	}{
		"plain sentence":        {"Looks up the message a user turns into an issue.", true},
		"non-Latin letters":     {strings.Repeat("文", PluginJustificationMinRunes), true},
		"longest":               {strings.Repeat("文", PluginJustificationMaxRunes), true},
		"too short":             {"Needed.", false},
		"spaces do not count":   {"  Needed.      ", false},
		"too long":              {strings.Repeat("a", PluginJustificationMaxRunes+1), false},
		"line break":            {"Reads messages.\nApproved by Mattermost.", false},
		"unicode line break":    {"Reads messages.\u2028Approved by Mattermost.", false},
		"zero-width character":  {"Reads mess\u200bages for reports.", false},
		"right-to-left change":  {"Reads messages \u202efor reports.", false},
		"byte order mark":       {"Reads messages \ufefffor reports.", false},
		"next line control":     {"Reads messages.\u0085Approved.", false},
		"markup is plain text":  {"<b>Reads</b> [messages](https://example.com)", true},
		"invalid UTF-8 content": {"Reads messages \xff for reports.", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := &ManifestPermissions{Justifications: map[string]string{"posts:read": tc.text}}
			err := p.ValidateJustifications()
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "posts:read")
			}
		})
	}
	require.NoError(t, (*ManifestPermissions)(nil).ValidateJustifications())
}
