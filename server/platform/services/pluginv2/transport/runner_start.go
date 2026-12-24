// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

// The runner sends these to Core through LegacyBridgeGatewayService.CallLegacyAPI, with a RunnerStart
// as JSON. Core answers with a RunnerAnswer.
const (
	MethodRunnerMayActivate = "Runner.MayActivate" // asked again and again until the answer is yes
	MethodRunnerActivated   = "Runner.Activated"
	MethodRunnerFailed      = "Runner.Failed"

	// MethodRunnerMayStay is asked from time to time by an active runner. It is refused if the plugin
	// runs on the servers again, so that the runner starts over.
	MethodRunnerMayStay = "Runner.MayStay"

	// MethodRunnerStopping asks before a pod stops whether to call OnDeactivate. After a yes, no other
	// pod starts the plugin until the runner sends MethodRunnerStopped.
	MethodRunnerStopping = "Runner.Stopping"
	MethodRunnerStopped  = "Runner.Stopped"
)

// RunnerStart describes one start of a runner.
type RunnerStart struct {
	Version string   `json:"version"`
	Hooks   []string `json:"hooks"`
	Host    string   `json:"host"`
	Run     string   `json:"run"` // different after every start of the process
	Error   string   `json:"error,omitempty"`
}

// RunnerAnswer without Yes and Refused means that the runner has to wait.
type RunnerAnswer struct {
	Yes     bool   `json:"yes"`
	Refused string `json:"refused,omitempty"`
	// LimitMS is how long the activation may take. 0 means no limit.
	LimitMS int64 `json:"limit_ms,omitempty"`
}
