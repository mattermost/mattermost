// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/api4"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/healthchecktest"
)

// mmctl health check --packet on a server's Support Packet prints the findings mmctl health check
// prints for that server, with mmctl's own latest-release fetch, rendering and resolved filtering.
func (s *MmctlE2ETestSuite) TestHealthCheckPacketMatchesLiveFindings() {
	// The server and mmctl look up the latest release here instead of on GitHub.
	latestRequests := serveLatestRelease(s.T(), healthTestRelease("v99.0.0"))
	s.th = api4.SetupWithServerOptions(s.T(), []app.Option{app.LatestVersionURL(healthLatestVersionURL)})
	s.th.InitBasic(s.T())
	// After the setup, which signs its users in with their email.
	s.th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.HealthDashboard = true
		// The health check and the packet each probe SMTP and could disagree.
		cfg.EmailSettings.SendEmailNotifications = model.NewPointer(false)
		cfg.EmailSettings.RequireEmailVerification = model.NewPointer(false)
		cfg.EmailSettings.EnableSignInWithEmail = model.NewPointer(false)
		cfg.EmailSettings.EnableSignInWithUsername = model.NewPointer(false)
		cfg.ServiceSettings.EnableEmailInvitations = model.NewPointer(false)
	})
	license := model.NewTestLicenseSKU(model.LicenseShortSkuProfessional)
	// The packet's metadata needs valid IDs, and the permissions collector the migration, or the
	// packet carries a warning.txt.
	license.Id = model.NewId()
	license.Customer.Id = model.NewId()
	s.th.App.Srv().SetLicense(license)
	systemStore := s.th.App.Srv().Store().System()
	s.Require().NoError(systemStore.Save(&model.System{Name: model.MigrationKeyAdvancedPermissionsPhase2, Value: "true"}))
	t := s.T()
	t.Cleanup(func() {
		_, err := systemStore.PermanentDeleteByName(model.MigrationKeyAdvancedPermissionsPhase2)
		require.NoError(t, err)
	})
	s.Require().NoError(s.th.App.RunHealthCheck(s.th.Context))
	s.Require().Equal(int32(1), latestRequests.Load(), "the health check didn't fetch the latest release")

	packetPath := filepath.Join(s.T().TempDir(), "mm_support_packet.zip")
	cmd := newTestCmd(s.T(), SystemSupportPacketCmd)
	s.Require().NoError(cmd.Flags().Set("output-file", packetPath))
	s.Require().NoError(systemSupportPacketCmdF(s.th.SystemAdminClient, cmd, nil))
	// findings runs mmctl health check in locale, on the packet when packetPath is set.
	findings := func(includeResolved bool, packetPath, locale string) []*model.HealthFinding {
		printer.Clean()
		cmd := newTestCmd(s.T(), HealthCheckCmd)
		s.Require().NoError(cmd.Flags().Set("include-resolved", strconv.FormatBool(includeResolved)))
		s.Require().NoError(cmd.Flags().Set("locale", locale))
		if packetPath == "" {
			s.Require().NoError(healthCheckCmdF(s.th.SystemAdminClient, cmd, nil))
		} else {
			s.Require().NoError(cmd.Flags().Set("packet", packetPath))
			s.Require().NoError(healthCheckPacketCmdF(cmd, nil))
		}
		s.Require().Len(printer.GetLines(), 1)
		list, ok := printer.GetLines()[0].(*model.HealthFindingList)
		s.Require().True(ok)
		return list.Findings
	}

	titles := func(findings []model.HealthFinding) []string {
		result := make([]string, 0, len(findings))
		for _, finding := range findings {
			result = append(result, finding.Title)
		}
		return result
	}

	// The server renders the live findings in the requested locale; mmctl renders the packet's.
	for _, locale := range []string{"en", "de"} {
		for _, includeResolved := range []bool{false, true} {
			s.Run("locale="+locale+"/include-resolved="+strconv.FormatBool(includeResolved), func() {
				live := findings(includeResolved, "", locale)
				offline := findings(includeResolved, packetPath, locale)
				s.Equal([]string{healthTestT(s.T(), locale)("health.packet.disclaimer")}, printer.GetErrorLines(), "the packet was incomplete, or mmctl couldn't fetch the latest release")
				// The findings API serves product findings only; a packet is evaluated for support engineers too.
				offline = slices.DeleteFunc(offline, func(f *model.HealthFinding) bool { return f.Surface != string(healthcheck.SurfaceProduct) })

				comparableLive := comparableHealthFindings(live)
				s.Require().NotEmpty(comparableLive)
				s.Equal(comparableLive, comparableHealthFindings(offline))
				if locale != "en" {
					s.NotEqual(titles(comparableHealthFindings(findings(includeResolved, "", "en"))), titles(comparableLive), "the server didn't render the findings in %s", locale)
				}
			})
		}
	}
}

// comparableHealthFindings drops what depends on when and how often a finding was evaluated, and
// the findings of sampled rules, which can fire in one collection and not the other, and sorts by
// fingerprint.
func comparableHealthFindings(findings []*model.HealthFinding) []model.HealthFinding {
	result := make([]model.HealthFinding, 0, len(findings))
	for _, finding := range findings {
		if slices.Contains(healthchecktest.SampledCodes, finding.Code) {
			continue
		}
		f := *finding
		f.FirstSeenAt, f.LastSeenAt, f.StateSince = 0, 0, 0
		if len(f.Details) == 0 {
			f.Details = nil
		}
		result = append(result, f)
	}
	slices.SortFunc(result, func(a, b model.HealthFinding) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	return result
}
