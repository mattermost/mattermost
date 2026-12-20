// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package netpol

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPhaseD_NetworkPolicyTier0VsSQLAndRestrictedPodSecurity(t *testing.T) {
	// Wave 1 Tier 0 plugin (github): :5432 and :6379 MUST both be blocked; Core PG/Valkey excluded via ipBlock.except.
	ghPol, err := GenerateNetworkPolicy(PolicySpec{
		PluginSlug:          "com-mattermost-github",
		Namespace:           "mattermost",
		DatabaseTier:        "none",
		CorePostgresCIDR:    "10.10.0.10/32",
		CoreValkeyCIDR:      "10.10.0.20/32",
		PluginDBEndpoint:    "10.10.0.10/32", // Must be ignored for Tier 0!
		AllowExternalCIDRs:  []string{"0.0.0.0/0"},
		BlockPrivateDefault: false, // Even when false, Core PG and Core Valkey MUST stay in ipBlock.except!
	})
	require.NoError(t, err)

	hasPort := func(pol *GeneratedPolicy, port int) bool {
		for _, e := range pol.Egress {
			for _, p := range e.Ports {
				if p.Port == port {
					return true
				}
			}
		}
		return false
	}
	require.False(t, hasPort(ghPol, 5432), "Tier 0 plugin must NOT have :5432 egress")
	require.False(t, hasPort(ghPol, 6379), "v2.0 plugin must NEVER have :6379 Valkey egress")
	require.True(t, hasPort(ghPol, 8444), "plugin must have Core Gateway :8444 egress")

	// Verify Core Postgres & Valkey CIDRs are explicitly in ipBlock.except.
	var extRule *EgressRule
	for i := range ghPol.Egress {
		if ghPol.Egress[i].Name == "external-https-0" {
			extRule = &ghPol.Egress[i]
		}
	}
	require.NotNil(t, extRule)
	require.Contains(t, extRule.IPBlock.Except, "10.10.0.10/32")
	require.Contains(t, extRule.IPBlock.Except, "10.10.0.20/32")

	// Wave 2 SQL plugin (weave, own_tables): :5432 allowed ONLY to plugin DB endpoint, :6379 still blocked.
	weavePol, err := GenerateNetworkPolicy(PolicySpec{
		PluginSlug:       "com-mattermost-weave",
		Namespace:        "mattermost",
		DatabaseTier:     "own_tables",
		CorePostgresCIDR: "10.10.0.10/32",
		CoreValkeyCIDR:   "10.10.0.20/32",
		PluginDBEndpoint: "10.10.0.10/32",
	})
	require.NoError(t, err)
	require.True(t, hasPort(weavePol, 5432))
	require.False(t, hasPort(weavePol, 6379))

	// Validator rejects forbidden rules.
	badValkey := *weavePol
	badValkey.Egress = append(append([]EgressRule(nil), weavePol.Egress...), EgressRule{
		Name: "illegal-valkey", Ports: []PortRule{{Protocol: "TCP", Port: 6379}},
	})
	require.ErrorIs(t, ValidateNetworkPolicy(&badValkey), ErrValkeyEgressForbidden)

	badAllPorts := *weavePol
	badAllPorts.Egress = append(append([]EgressRule(nil), weavePol.Egress...), EgressRule{Name: "all-ports"})
	require.ErrorIs(t, ValidateNetworkPolicy(&badAllPorts), ErrAllPortsEgressForbidden)

	// Restricted PodSecurity validation.
	require.NoError(t, ValidatePodSecurity(PodSecuritySpec{
		RunAsNonRoot:             true,
		ReadOnlyRootFilesystem:   true,
		AllowPrivilegeEscalation: false,
		DropCapabilities:         []string{"ALL"},
		SeccompProfile:           "RuntimeDefault",
	}))
	require.ErrorIs(t, ValidatePodSecurity(PodSecuritySpec{RunAsNonRoot: false}), ErrPodSecurityViolation)
}
