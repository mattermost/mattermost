// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type want struct {
	state     healthcheck.State
	messageID string
	details   map[string]string
	value     *float64
}

var (
	resolved      = want{state: healthcheck.StateResolved}
	configUnknown = want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonConfigUnavailable}
	statsUnknown  = want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonStatsUnavailable}
	diagUnknown   = want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonDiagnosticsUnavailable}
)

// diagError is the unknown result of a rule whose section recorded err.
func diagError(err string) want {
	return want{state: healthcheck.StateUnknown, messageID: healthcheck.ReasonDiagnosticsFailed, details: map[string]string{"error": err}}
}

func firing(messageID string, details map[string]string) want {
	return want{state: healthcheck.StateFiring, messageID: messageID, details: details}
}

func (w want) withValue(v float64) want {
	w.value = &v
	return w
}

// defaultConfig returns a config with server defaults, changed by mutate.
func defaultConfig(mutate func(*model.Config)) *model.SupportPacketConfig {
	cfg := &model.Config{}
	cfg.SetDefaults()
	if mutate != nil {
		mutate(cfg)
	}
	return &model.SupportPacketConfig{Config: cfg}
}

func all(mutations ...func(*model.Config)) func(*model.Config) {
	return func(cfg *model.Config) {
		for _, mutate := range mutations {
			mutate(cfg)
		}
	}
}

// configSnapshot returns a snapshot over nodes whose config section holds defaultConfig(mutate).
func configSnapshot(mutate func(*model.Config), nodes ...*healthcheck.NodeSnapshot) *healthcheck.Snapshot {
	s := healthcheck.NewSnapshot(nodes)
	s.Config = defaultConfig(mutate)
	s.Sections = map[model.WorkspaceSection]error{model.SectionConfig: nil}
	return s
}

func withUsers(s *healthcheck.Snapshot, users int64) *healthcheck.Snapshot {
	s.Stats = &model.SupportPacketStats{RegisteredUsers: new(users)}
	s.Sections[model.SectionStats] = nil
	return s
}

// diagNode returns a node with every section collected and healthy Linux diagnostics, changed by mutate.
func diagNode(hostname string, leader bool, mutate func(*model.SupportPacketDiagnostics)) *healthcheck.NodeSnapshot {
	diag := &model.SupportPacketDiagnostics{}
	diag.Server.OS = "linux"
	diag.Server.OpenFileDescriptors = new(int64(120))
	diag.Server.MaxFileDescriptors = new(int64(65536))
	diag.FileStore.Status = model.StatusOk
	if mutate != nil {
		mutate(diag)
	}

	errs := model.SectionErrors{}
	for _, section := range model.AllNodeSections() {
		errs[section] = nil
	}

	return &healthcheck.NodeSnapshot{
		Hostname:    hostname,
		IsLeader:    leader,
		Diagnostics: &model.NodeDiagnostics{Diagnostics: diag, Errors: errs},
	}
}

func leaderNode(mutate func(*model.SupportPacketDiagnostics)) *healthcheck.NodeSnapshot {
	return diagNode("mm.example.com", true, mutate)
}

func assertResult(t *testing.T, expected want, results []healthcheck.Result, msgAndArgs ...any) {
	t.Helper()

	require.Len(t, results, 1, msgAndArgs...)
	assert.Equal(t, expected.state, results[0].State, msgAndArgs...)
	assert.Equal(t, expected.messageID, results[0].MessageID, msgAndArgs...)
	assert.Equal(t, expected.details, results[0].Details, msgAndArgs...)
	assert.Equal(t, expected.value, results[0].Value, msgAndArgs...)
}

func assertRules(t *testing.T, rules []healthcheck.Rule, s *healthcheck.Snapshot, wants map[string]want) {
	t.Helper()

	for _, rule := range rules {
		expected, ok := wants[rule.Code]
		require.True(t, ok, "no expectation for %s", rule.Code)
		assertResult(t, expected, rule.Eval(s), rule.Code)
	}
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		rule           healthcheck.Rule
		code           string
		severity       healthcheck.Severity
		surface        healthcheck.Surface
		volatility     healthcheck.Volatility
		subject        string
		appliesToCloud bool
		nodeScoped     bool
	}{
		{rateLimitOffLarge, "RATELIMIT_OFF_LARGE", healthcheck.SeverityInfo, healthcheck.SurfaceInternal, healthcheck.VolatilityThreshold, "RateLimitSettings.Enable", false, false},
		{rateLimitStoreSmall, "RATELIMIT_STORE_SMALL", healthcheck.SeverityInfo, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "RateLimitSettings.MemoryStoreSize", false, false},
		{developerModeOn, "DEVELOPER_MODE_ON", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "ServiceSettings.EnableDeveloper", false, false},
		{testingModeOn, "TESTING_MODE_ON", healthcheck.SeverityCritical, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "ServiceSettings.EnableTesting", false, false},
		{filestoreLocalInCluster, "FILESTORE_LOCAL_IN_CLUSTER", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "FileSettings.Directory", false, false},
		{filestoreS3NoBucket, "FILESTORE_S3_NO_BUCKET", healthcheck.SeverityCritical, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "FileSettings.AmazonS3Bucket", false, false},
		{filestoreS3SSLOff, "FILESTORE_S3_SSL_OFF", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "FileSettings.AmazonS3SSL", false, false},
		{filestoreDiskLow, "FILESTORE_DISK_LOW", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, filestoreDiskSpaceSubject, false, true},
		{filestoreDiskFull, "FILESTORE_DISK_FULL", healthcheck.SeverityCritical, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, filestoreDiskSpaceSubject, false, true},
		{filestoreUnreachable, "FILESTORE_UNREACHABLE", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityProbe, "FileSettings.DriverName", false, false},
		{logDebugProd, "LOG_DEBUG_PROD", healthcheck.SeverityInfo, healthcheck.SurfaceInternal, healthcheck.VolatilityStable, "LogSettings.FileLevel", false, false},
		{logFileOff, "LOG_FILE_OFF", healthcheck.SeverityInfo, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "LogSettings.EnableFile", false, false},
		{metricsOff, "METRICS_OFF", healthcheck.SeverityInfo, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "MetricsSettings.Enable", false, false},
		{pluginsOff, "PLUGINS_OFF", healthcheck.SeverityInfo, healthcheck.SurfaceInternal, healthcheck.VolatilityStable, "PluginSettings.Enable", false, false},
		{pluginHealthOff, "PLUGIN_HEALTH_OFF", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "PluginSettings.EnableHealthCheck", false, false},
		{pluginNotRunning, "PLUGIN_NOT_RUNNING", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityProbe, "PluginSettings.PluginStates", true, false},
		{envUnsupportedOS, "ENV_UNSUPPORTED_OS", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "Server.OS", false, true},
		{envOSSupportEnding, "ENV_OS_SUPPORT_ENDING", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "Server.OS", false, true},
		{bindPrivilegedPort, "BIND_PRIVILEGED_PORT", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "ServiceSettings.ListenAddress", false, false},
		{corsAnyOrigin, "CORS_ANY_ORIGIN", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "ServiceSettings.AllowCorsFrom", false, false},
		{tlsVerifyOutgoingOff, "TLS_VERIFY_OUTGOING_OFF", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "ServiceSettings.EnableInsecureOutgoingConnections", false, false},
		{nodeFDExhaustion, "NODE_FD_EXHAUSTION", healthcheck.SeverityCritical, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.FileDescriptors", false, true},
		{processRunsAsRoot, "PROCESS_RUNS_AS_ROOT", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "Server.RunningAsRoot", false, true},
		{nodeContainerMemoryPressure, "NODE_CONTAINER_MEMORY_PRESSURE", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.ContainerMemory", false, true},
		{nodeContainerOOMKills, "NODE_CONTAINER_OOM_KILLS", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.ContainerOOMKills", false, true},
		{nodeHostMemoryLow, "NODE_HOST_MEMORY_LOW", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.HostMemory", false, true},
		{nodeGoMemoryLimitAboveContainer, "NODE_GO_MEMORY_LIMIT_ABOVE_CONTAINER", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "Server.GoMemoryLimit", false, true},
		{nodeCPUThrottled, "NODE_CPU_THROTTLED", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.ContainerCPUThrottling", false, true},
		{nodeGOMAXPROCSAboveCPULimit, "NODE_GOMAXPROCS_ABOVE_CPU_LIMIT", healthcheck.SeverityWarning, healthcheck.SurfaceProduct, healthcheck.VolatilityStable, "Server.GoMaxProcs", false, true},
		{nodeHostLoadHigh, "NODE_HOST_LOAD_HIGH", healthcheck.SeverityInfo, healthcheck.SurfaceProduct, healthcheck.VolatilityThreshold, "Server.LoadAverage15m", false, true},
	}

	registry := healthcheck.Builtin()
	for _, tc := range testCases {
		t.Run(tc.code, func(t *testing.T) {
			t.Parallel()

			registered, ok := registry.Get(tc.code)
			require.True(t, ok)

			for _, rule := range []healthcheck.Rule{tc.rule, registered} {
				assert.Equal(t, tc.code, rule.Code)
				assert.Equal(t, model.AreaPlatform, rule.Area)
				assert.Equal(t, tc.surface, rule.Surface)
				assert.Equal(t, tc.severity, rule.Severity)
				assert.Equal(t, tc.volatility, rule.Volatility)
				assert.Equal(t, tc.subject, rule.Subject)
				assert.Equal(t, tc.appliesToCloud, rule.AppliesToCloud)
				assert.Equal(t, tc.nodeScoped, rule.EvalNode != nil)
				assert.Equal(t, !tc.nodeScoped, rule.Eval != nil)
			}
		})
	}
}
