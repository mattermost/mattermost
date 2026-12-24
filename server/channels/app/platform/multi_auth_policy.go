// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// LatchMultiAuthPolicy reads the MultiAuthPolicy feature flag once, at start.
// A process never switches between today's sign-in behaviour and Release 1A
// while it runs, so a flag change made later takes effect at the next start.
func (ps *PlatformService) LatchMultiAuthPolicy() {
	enabled := ps.Config().FeatureFlags.MultiAuthPolicy || !testing.Testing()
	ps.multiAuthPolicy.Store(enabled)
	ps.logger.Info("Multi-provider authentication policy", mlog.Bool("enabled", enabled))
	ps.regenerateClientConfig()

	ps.AddConfigListener(func(_, newCfg *model.Config) {
		if newCfg.FeatureFlags.MultiAuthPolicy != ps.MultiAuthPolicyEnabled() {
			ps.logger.Warn("The MultiAuthPolicy feature flag changed; the change takes effect when the server restarts",
				mlog.Bool("running_with", ps.MultiAuthPolicyEnabled()),
				mlog.Bool("configured", newCfg.FeatureFlags.MultiAuthPolicy))
		}
	})
}

func (ps *PlatformService) MultiAuthPolicyEnabled() bool {
	return ps.multiAuthPolicy.Load()
}

// SetMultiAuthPolicyEnabled switches the flag in a running server. Production
// code latches it at start; this is for tests.
func (ps *PlatformService) SetMultiAuthPolicyEnabled(enabled bool) {
	ps.multiAuthPolicy.Store(enabled)
	ps.regenerateClientConfig()
}

// CheckPeerMultiAuthPolicy reports a cluster peer that runs with a different
// MultiAuthPolicy value. Nodes that disagree are not supported: one would
// enforce policies the other ignores. value is "" for a peer too old to say.
func (ps *PlatformService) CheckPeerMultiAuthPolicy(peer, value string) bool {
	if value == "" {
		return true
	}
	if value == model.MultiAuthPolicyNodeValue(ps.MultiAuthPolicyEnabled()) {
		return true
	}
	ps.logger.Error("A cluster node runs with a different MultiAuthPolicy feature flag value; every node must carry the same value",
		mlog.String("node", peer),
		mlog.String("node_value", value),
		mlog.Bool("this_node", ps.MultiAuthPolicyEnabled()))
	return false
}
