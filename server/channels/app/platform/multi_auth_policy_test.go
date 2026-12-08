// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// Not parallel: it sets the flag through the environment, as an operator does.
func TestMultiAuthPolicyLatch(t *testing.T) {
	t.Run("off by default", func(t *testing.T) {
		th := Setup(t)
		th.Service.LatchMultiAuthPolicy()
		assert.False(t, th.Service.MultiAuthPolicyEnabled())
		assert.Equal(t, "false", th.Service.ClientConfig()["FeatureFlagMultiAuthPolicy"])
	})

	t.Run("read once at start", func(t *testing.T) {
		th := Setup(t)
		t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
		require.NoError(t, th.Service.configStore.Load())
		th.Service.LatchMultiAuthPolicy()
		require.True(t, th.Service.MultiAuthPolicyEnabled())
		assert.Equal(t, "true", th.Service.ClientConfig()["FeatureFlagMultiAuthPolicy"])

		t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "false")
		require.NoError(t, th.Service.configStore.Load())
		require.False(t, th.Service.Config().FeatureFlags.MultiAuthPolicy)
		assert.True(t, th.Service.MultiAuthPolicyEnabled(), "a running server keeps the value it started with")
		assert.Equal(t, "true", th.Service.ClientConfig()["FeatureFlagMultiAuthPolicy"], "clients see what the server runs with")
	})

	t.Run("tests can switch it", func(t *testing.T) {
		th := Setup(t)
		th.Service.SetMultiAuthPolicyEnabled(true)
		assert.True(t, th.Service.MultiAuthPolicyEnabled())
		assert.Equal(t, "true", th.Service.ClientConfig()["FeatureFlagMultiAuthPolicy"])
	})
}

func TestCheckPeerMultiAuthPolicy(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	for name, tc := range map[string]struct {
		local bool
		peer  string
		want  bool
	}{
		"both off":          {local: false, peer: "off", want: true},
		"both on":           {local: true, peer: "on", want: true},
		"peer on, this off": {local: false, peer: "on", want: false},
		"peer off, this on": {local: true, peer: "off", want: false},
		"older peer":        {local: true, peer: "", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			th.Service.SetMultiAuthPolicyEnabled(tc.local)
			assert.Equal(t, tc.want, th.Service.CheckPeerMultiAuthPolicy("node-2", tc.peer))
		})
	}
}

func TestMultiAuthPolicyNodeValue(t *testing.T) {
	assert.Equal(t, "on", model.MultiAuthPolicyNodeValue(true))
	assert.Equal(t, "off", model.MultiAuthPolicyNodeValue(false))
}
