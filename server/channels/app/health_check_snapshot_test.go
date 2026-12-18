// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/healthchecktest"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/packet"
	"github.com/mattermost/mattermost/server/v8/platform/shared/releases"
)

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotStandaloneLeaderDiagnostics(t *testing.T) {
	th := Setup(t, LatestVersionURL(latestVersionServer(t).URL))

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, buildErr)
	require.NotNil(t, snapshot)

	nodes := snapshot.Nodes()
	require.Len(t, nodes, 1)
	require.True(t, nodes[0].IsLeader)
	require.Nil(t, nodes[0].ClusterInfo)
	require.NotNil(t, nodes[0].Diagnostics)
	require.NotNil(t, nodes[0].Diagnostics.Diagnostics)
	for _, section := range model.AllNodeSections() {
		assert.True(t, nodes[0].Has(section), "section %q", section)
	}

	hostname, err := os.Hostname()
	require.NoError(t, err)
	assert.Equal(t, hostname, nodes[0].Hostname)
}

// threeNodeCluster reports this node as id-2 of three. The other two do not reply; deadline
// records the deadline of the context the collection was given.
type threeNodeCluster struct {
	captureClusterMock
	deadline time.Time
}

func (c *threeNodeCluster) CollectHealthDiagnostics(rctx request.CTX) map[string]*model.NodeDiagnostics {
	c.deadline, _ = rctx.Context().Deadline()
	return nil
}

func (c *threeNodeCluster) GetClusterId() string { return "id-2" }

func (c *threeNodeCluster) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return []*model.ClusterInfo{
		{Id: "id-1", Hostname: "node-1"},
		{Id: "id-2", Hostname: "node-2"},
		{Id: "id-3", Hostname: "node-3"},
	}, nil
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotMarksNodesThatDidNotReply(t *testing.T) {
	cluster := &threeNodeCluster{}
	th := SetupWithClusterMock(t, cluster, LatestVersionURL(latestVersionServer(t).URL))

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	start := time.Now()
	snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, buildErr)
	require.NotNil(t, snapshot)

	// The collection is bounded even though th.Context has no deadline.
	assert.WithinRange(t, cluster.deadline, start.Add(healthCollectTimeout), time.Now().Add(healthCollectTimeout))

	nodes := snapshot.Nodes()
	require.Len(t, nodes, 3)

	assert.Nil(t, nodes[0].Diagnostics)
	assert.ErrorIs(t, nodes[0].CollectErr, healthcheck.ErrNodeNoReply)

	require.NotNil(t, nodes[1].Diagnostics)
	require.NotNil(t, nodes[1].Diagnostics.Diagnostics.Cluster.NumberOfNodes)
	assert.Equal(t, 3, *nodes[1].Diagnostics.Diagnostics.Cluster.NumberOfNodes)
	assert.NoError(t, nodes[1].CollectErr)

	assert.Nil(t, nodes[2].Diagnostics)
	assert.ErrorIs(t, nodes[2].CollectErr, healthcheck.ErrNodeNoReply)

	// No node reports itself as leader, so the local node stands in.
	leader, ok := snapshot.Leader()
	require.True(t, ok)
	assert.Equal(t, "id-2", leader.ClusterInfo.Id)
}

// replyingCluster is threeNodeCluster with the other two nodes replying with replies.
type replyingCluster struct {
	threeNodeCluster
	replies map[string]*model.NodeDiagnostics
}

func (c *replyingCluster) CollectHealthDiagnostics(request.CTX) map[string]*model.NodeDiagnostics {
	return c.replies
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotFlagsAPluginMissingOnAnotherNode(t *testing.T) {
	cluster := &replyingCluster{}
	th := SetupWithClusterMock(t, cluster, LatestVersionURL(latestVersionServer(t).URL))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ClusterSettings.Enable = model.NewPointer(true)
		cfg.ClusterSettings.ClusterName = model.NewPointer("production")
	})
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicense("cluster")))
	t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	bundle, err := os.Open(filepath.Join(server.GetPackagePath(), "tests", "testplugin.tar.gz"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, bundle.Close()) })
	manifest, appErr := th.App.InstallPlugin(bundle, true)
	require.Nil(t, appErr)
	require.Nil(t, th.App.EnablePlugin(manifest.Id))

	local, err := th.App.Srv().Platform().GetSupportPacketDiagnostics(th.Context)
	require.NoError(t, err)
	require.Contains(t, local.Plugins, model.NodePlugin{ID: manifest.Id, Version: manifest.Version, State: model.PluginStateRunning})
	withoutPlugins := *local
	withoutPlugins.Plugins = []model.NodePlugin{}
	cluster.replies = map[string]*model.NodeDiagnostics{"id-1": local, "id-3": &withoutPlugins}

	snapshot, err := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, err)

	engine := healthcheck.NewEngine(healthcheck.EngineOpts{Registry: healthcheck.Builtin(), Now: time.Now})
	drift := map[string]healthcheck.Result{}
	for _, evaluation := range engine.Evaluate(snapshot) {
		if evaluation.Code == "CLUSTER_PLUGIN_DRIFT" {
			drift[evaluation.Result.Scope] = evaluation.Result
		}
	}

	require.Len(t, drift, 4)
	assert.Equal(t, healthcheck.StateFiring, drift[""].State)
	assert.Equal(t, manifest.Id+" (node-3)", drift[""].Details["missing"])
	assert.Equal(t, healthcheck.StateFiring, drift["node-3"].State)
	assert.Equal(t, manifest.Id, drift["node-3"].Details["missing"])
	assert.Equal(t, healthcheck.StateResolved, drift["node-1"].State)
	assert.Equal(t, healthcheck.StateResolved, drift["node-2"].State)
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotSectionFailureIsolationWithPartialStats(t *testing.T) {
	th := Setup(t, LatestVersionURL(latestVersionServer(t).URL))

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	storeMock := mocks.Store{}
	channelStore := &mocks.ChannelStore{}
	channelStore.On("AnalyticsTypeCount", "", model.ChannelTypeOpen).Return(int64(2), nil)
	channelStore.On("AnalyticsTypeCount", "", model.ChannelTypePrivate).Return(int64(0), errors.New("private query failed"))

	originalStore := th.App.Srv().Store()
	t.Cleanup(func() {
		th.App.Srv().SetStore(originalStore)
	})

	storeMock.On("User").Return(originalStore.User())
	storeMock.On("Post").Return(originalStore.Post())
	storeMock.On("Channel").Return(channelStore)
	storeMock.On("Team").Return(originalStore.Team())
	storeMock.On("Command").Return(originalStore.Command())
	storeMock.On("Webhook").Return(originalStore.Webhook())
	storeMock.On("Job").Return(originalStore.Job())
	storeMock.On("GetDBSchemaVersion").Return(originalStore.GetDBSchemaVersion())
	storeMock.On("GetDbVersion", false).Return(originalStore.GetDbVersion(false))
	storeMock.On("TotalMasterDbConnections").Return(originalStore.TotalMasterDbConnections())
	storeMock.On("TotalReadDbConnections").Return(originalStore.TotalReadDbConnections())
	storeMock.On("TotalSearchDbConnections").Return(originalStore.TotalSearchDbConnections())
	storeMock.On("GetDiagnostics", mock.Anything).Return(originalStore.GetDiagnostics(th.Context))
	storeMock.On("ClearCaches")
	storeMock.On("Close").Return(nil)

	th.App.Srv().SetStore(&storeMock)

	snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, buildErr)
	require.NotNil(t, snapshot)

	ok, sectionErr := snapshot.SectionErr(model.SectionStats)
	require.True(t, ok)
	require.ErrorContains(t, sectionErr, "failed to get channel count")

	require.NotNil(t, snapshot.Stats)
	assert.Nil(t, snapshot.Stats.Channels)
	assert.NotNil(t, snapshot.Stats.Posts)

	require.NotNil(t, snapshot.Config)
	require.NotNil(t, snapshot.Jobs)
	require.NotNil(t, snapshot.Plugins)
	ok, sectionErr = snapshot.SectionErr(model.SectionConfig)
	require.True(t, ok)
	require.NoError(t, sectionErr)
	ok, sectionErr = snapshot.SectionErr(model.SectionJobs)
	require.True(t, ok)
	require.NoError(t, sectionErr)
	ok, sectionErr = snapshot.SectionErr(model.SectionPlugins)
	require.True(t, ok)
	require.NoError(t, sectionErr)
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotJobSummary(t *testing.T) {
	th := Setup(t, LatestVersionURL(latestVersionServer(t).URL))

	license := model.NewTestLicense()
	require.True(t, th.App.Srv().SetLicense(license))
	t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	now := model.GetMillis()
	failed := &model.Job{Id: model.NewId(), Type: model.JobTypeDataRetention, CreateAt: now, LastActivityAt: now, Status: model.JobStatusError, Data: model.StringMap{"error": "driver: bad connection"}}
	_, err = th.App.Srv().Store().Job().Save(failed)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, deleteErr := th.App.Srv().Store().Job().Delete(failed.Id)
		require.NoError(t, deleteErr)
	})

	jobFailed := func(t *testing.T, snapshot *healthcheck.Snapshot) healthcheck.Result {
		t.Helper()

		engine := healthcheck.NewEngine(healthcheck.EngineOpts{Registry: healthcheck.Builtin(), Now: time.Now})
		for _, evaluation := range engine.Evaluate(snapshot) {
			if evaluation.Code == "JOB_FAILED" && evaluation.Result.Subject == model.JobTypeDataRetention {
				return evaluation.Result
			}
		}
		require.FailNow(t, "JOB_FAILED was not evaluated for data retention")
		return healthcheck.Result{}
	}

	t.Run("the summary is read through JobSummaryFor", func(t *testing.T) {
		snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context)
		require.NoError(t, buildErr)

		summary, ok := snapshot.JobSummaryFor(model.JobTypeDataRetention)
		require.True(t, ok)
		require.NotNil(t, summary)
		assert.Equal(t, failed.Id, summary.LastRunID)
		assert.Equal(t, "driver: bad connection", summary.LastRunError)
		assert.Equal(t, int64(1), summary.RunsFailed)

		summary, ok = snapshot.JobSummaryFor(model.NewId())
		assert.True(t, ok)
		assert.Nil(t, summary, "a type that never ran has no summary")
	})

	t.Run("a failed summary query does not hide the job lists from the job rules", func(t *testing.T) {
		stubJobSummary(t, th, nil, errors.New("job summary query failed"))

		snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context)
		require.NoError(t, buildErr)

		ok, sectionErr := snapshot.SectionErr(model.SectionJobSummary)
		require.True(t, ok)
		require.ErrorContains(t, sectionErr, "job summary query failed")
		_, ok = snapshot.JobSummaryFor(model.JobTypeDataRetention)
		assert.False(t, ok)

		assert.True(t, snapshot.Has(model.SectionJobs))
		result := jobFailed(t, snapshot)
		assert.Equal(t, healthcheck.StateFiring, result.State)
		assert.Equal(t, failed.Id, result.Details["job_id"])
	})
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotLatestVersionTimeout(t *testing.T) {
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(stalled.Close)
	th := Setup(t, LatestVersionURL(stalled.URL))

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(th.Context.Context(), 150*time.Millisecond)
	t.Cleanup(cancel)

	start := time.Now()
	snapshot, buildErr := th.App.BuildHealthSnapshot(th.Context.WithContext(ctx))
	elapsed := time.Since(start)

	require.NoError(t, buildErr)
	require.NotNil(t, snapshot)
	assert.Less(t, elapsed, 2*time.Second)
	assert.Empty(t, snapshot.Version.Latest)

	ok, sectionErr := snapshot.SectionErr(model.SectionVersion)
	require.True(t, ok)
	require.Error(t, sectionErr)
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotLatestVersionDropsTagPrefix(t *testing.T) {
	body, err := json.Marshal(&model.GithubReleaseInfo{Id: 1, TagName: "v11.11.1", Name: "v11.11.1", Url: "https://github.com/mattermost/mattermost/releases/tag/v11.11.1"})
	require.NoError(t, err)
	release := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, writeErr := w.Write(body)
		assert.NoError(t, writeErr)
	}))
	t.Cleanup(release.Close)
	th := Setup(t, LatestVersionURL(release.URL))

	err = th.App.clearLatestVersionCache()
	require.NoError(t, err)

	snapshot, err := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, err)
	assert.Equal(t, "11.11.1", snapshot.Version.Latest)
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestBuildHealthSnapshotSkipsLatestVersionWithSecurityAlertsOff(t *testing.T) {
	var requests atomic.Int32
	release := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	t.Cleanup(release.Close)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.ServiceSettings.EnableSecurityFixAlert = model.NewPointer(false)
	}, LatestVersionURL(release.URL))

	err := th.App.clearLatestVersionCache()
	require.NoError(t, err)

	snapshot, err := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, err)
	assert.Zero(t, requests.Load())
	assert.Empty(t, snapshot.Version.Latest)

	ok, sectionErr := snapshot.SectionErr(model.SectionVersion)
	require.True(t, ok)
	assert.NoError(t, sectionErr)

	// The version rules read the setting from the snapshot to report why Latest is empty.
	enabled, ok := snapshot.ConfigBool(func(cfg *model.Config) *bool { return cfg.ServiceSettings.EnableSecurityFixAlert })
	require.True(t, ok)
	assert.False(t, enabled)
}

// Not parallel: it clears the latest-version cache that TestGetLatestVersion also uses.
func TestHealthSnapshotLiveOfflineParity(t *testing.T) {
	th := Setup(t, LatestVersionURL(latestVersionServer(t).URL)).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.SiteURL = model.NewPointer("http://chat.example.com")
		cfg.EmailSettings.SendPushNotifications = model.NewPointer(true)
		cfg.EmailSettings.PushNotificationServer = model.NewPointer("http://push.example.com")
		// The live and packet collections each probe SMTP and could disagree.
		cfg.EmailSettings.SendEmailNotifications = model.NewPointer(false)
		cfg.EmailSettings.EnableSignInWithEmail = model.NewPointer(false)
		cfg.EmailSettings.EnableSignInWithUsername = model.NewPointer(false)
		cfg.SqlSettings.QueryTimeout = model.NewPointer(60)
		cfg.ComplianceSettings.Enable = model.NewPointer(true)
		cfg.ComplianceSettings.Directory = model.NewPointer("")
		cfg.MetricsSettings.Enable = model.NewPointer(true)
	})
	// Without it the permissions collector fails and the packet carries a warning.txt.
	err := th.App.Srv().Store().System().Save(&model.System{Name: model.MigrationKeyAdvancedPermissionsPhase2, Value: "true"})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, deleteErr := th.App.Srv().Store().System().PermanentDeleteByName(model.MigrationKeyAdvancedPermissionsPhase2)
		require.NoError(t, deleteErr)
	})

	license := model.NewTestLicense()
	license.Id = model.NewId()
	license.Customer.Id = model.NewId()
	// Half a day past a whole day count keeps both snapshots, taken moments apart, on the same count.
	license.ExpiresAt = time.Now().Add(10*24*time.Hour + 12*time.Hour).UnixMilli()
	license.IsTrial = true
	license.IsSeatCountEnforced = true
	license.ExtraUsers = model.NewPointer(5)
	license.Features.Users = model.NewPointer(1_000_000)
	require.True(t, th.App.Srv().SetLicense(license))
	t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

	// Half an hour off the hour boundary, so the reported idle hours match although the packet is generated later.
	stale := time.Now().Add(-30*time.Hour - 30*time.Minute).UnixMilli()
	for _, job := range []*model.Job{
		{Id: model.NewId(), Type: model.JobTypeDataRetention, CreateAt: stale - 1000, LastActivityAt: stale - 1000, Status: model.JobStatusError, Data: model.StringMap{"error": "driver: bad connection"}},
		{Id: model.NewId(), Type: model.JobTypeDataRetention, CreateAt: stale, StartAt: stale, LastActivityAt: stale, Status: model.JobStatusInProgress},
	} {
		_, err = th.App.Srv().Store().Job().Save(job)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, deleteErr := th.App.Srv().Store().Job().Delete(job.Id)
			require.NoError(t, deleteErr)
		})
	}

	err = th.App.clearLatestVersionCache()
	require.NoError(t, err)

	live, err := th.App.BuildHealthSnapshot(th.Context)
	require.NoError(t, err)

	// What mmctl fills in, since packets don't record the latest release.
	latestRelease, err := releases.FetchLatest(th.Context.Context(), th.App.Srv().LatestVersionURL())
	require.NoError(t, err)

	var noCPUProfile time.Duration
	files := th.App.GenerateSupportPacket(th.Context, &model.SupportPacketOptions{CPUProfileDuration: &noCPUProfile})
	readPacket := func(t *testing.T, files []model.FileData) *packet.Packet {
		t.Helper()

		var zipped bytes.Buffer
		require.NoError(t, th.App.WriteZipFile(&zipped, files))
		p, readErr := packet.Read(bytes.NewReader(zipped.Bytes()), int64(zipped.Len()))
		require.NoError(t, readErr)
		assert.Empty(t, p.Warnings)
		p.Snapshot.Version.Latest = releases.Version(latestRelease)
		return p
	}
	offline := readPacket(t, files)
	require.NotEmpty(t, live.Version.Latest)

	evaluatedAt := time.Now()
	engine := healthcheck.NewEngine(healthcheck.EngineOpts{
		Registry: healthcheck.Builtin(),
		Now:      func() time.Time { return evaluatedAt },
	})
	evaluate := func(t *testing.T, snapshot *healthcheck.Snapshot) []healthcheck.Evaluation {
		t.Helper()

		evaluations := engine.Evaluate(snapshot)
		for i := range evaluations {
			switch evaluations[i].Code {
			case "NODE_FD_EXHAUSTION", "FILESTORE_DISK_LOW", "FILESTORE_DISK_FULL":
				// The test server always has these measurements, so both sides must report one.
				require.NotNil(t, evaluations[i].Result.Value, evaluations[i].Code)
			}
			if slices.Contains(healthchecktest.SampledCodes, evaluations[i].Code) {
				evaluations[i].Result.Value = nil
				evaluations[i].Result.Details = nil
			}
		}
		return evaluations
	}
	liveEvaluations := evaluate(t, live)

	require.NotEmpty(t, liveEvaluations)
	assert.Equal(t, liveEvaluations, evaluate(t, offline.Snapshot))

	states := map[string]healthcheck.State{}
	for _, evaluation := range liveEvaluations {
		// Job rules report one subject per job type; any firing subject makes the code firing.
		if states[evaluation.Code] != healthcheck.StateFiring {
			states[evaluation.Code] = evaluation.Result.State
		}
		if evaluation.Code == "LICENSE_EXPIRING" {
			assert.Equal(t, "health.rule.license_expiring.message.trial", evaluation.Result.MessageID)
		}
	}
	for code, want := range map[string]healthcheck.State{
		"COMPLIANCE_NO_DIR":     healthcheck.StateFiring,
		"DB_QUERY_TIMEOUT_HIGH": healthcheck.StateFiring,
		"JOB_FAILED":            healthcheck.StateFiring,
		"JOB_STUCK":             healthcheck.StateFiring,
		"PUSH_BAD_SCHEME":       healthcheck.StateFiring,
		"PUSH_ID_ONLY":          healthcheck.StateFiring,
		"SITE_URL_HTTP":         healthcheck.StateFiring,
		"LICENSE_EXPIRED":       healthcheck.StateResolved,
		"LICENSE_EXPIRING":      healthcheck.StateFiring,
		"SEATS_OVER_DEPLOYED":   healthcheck.StateResolved,
		"SEATS_LIMIT_REACHED":   healthcheck.StateResolved,
		"SEATS_NEAR_CAPACITY":   healthcheck.StateResolved,
	} {
		assert.Equal(t, want, states[code], code)
	}

	t.Run("a packet without the license expiry differs only in the codes that need it", func(t *testing.T) {
		olderFiles := slices.Clone(files)
		stripped := false
		for i, file := range olderFiles {
			if file.Filename == model.SupportPacketDiagnosticsFileName {
				expiresAt := []byte("  expires_at: " + time.UnixMilli(license.ExpiresAt).Format(time.RFC3339Nano) + "\n")
				require.Contains(t, string(file.Body), string(expiresAt))
				olderFiles[i].Body = bytes.Replace(file.Body, expiresAt, nil, 1)
				stripped = true
			}
		}
		require.True(t, stripped)

		needsExpiry := []string{"LICENSE_EXPIRED", "LICENSE_EXPIRING", "SEATS_LIMIT_REACHED"}
		older := readPacket(t, olderFiles)
		olderEvaluations := evaluate(t, older.Snapshot)
		require.Len(t, olderEvaluations, len(liveEvaluations))
		for i, evaluation := range olderEvaluations {
			if slices.Contains(needsExpiry, evaluation.Code) {
				assert.Equal(t, healthcheck.StateUnknown, evaluation.Result.State, evaluation.Code)
				assert.Equal(t, healthcheck.ReasonLicenseUnavailable, evaluation.Result.MessageID, evaluation.Code)
			} else {
				assert.Equal(t, liveEvaluations[i], evaluation, evaluation.Code)
			}
		}
	})
}

func latestVersionServer(t *testing.T) *httptest.Server {
	t.Helper()

	release := &model.GithubReleaseInfo{
		Id:          1,
		TagName:     "v11.0.0",
		Name:        "v11.0.0",
		CreatedAt:   "2022-01-13T14:19:44Z",
		PublishedAt: "2022-01-14T13:45:09Z",
		Body:        "Mattermost Platform Release",
		Url:         "https://github.com/mattermost/mattermost-server/releases/tag/v11.0.0",
	}

	body, err := json.Marshal(release)
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, writeErr := w.Write(body)
		assert.NoError(t, writeErr)
	}))
	t.Cleanup(server.Close)

	return server
}
