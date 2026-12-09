// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package healthcheck

import (
	"cmp"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

var (
	ReasonRulePanicked           = TranslationId("health.reason.rule_panicked")
	ReasonConfigUnavailable      = TranslationId("health.reason.config_unavailable")
	ReasonStatsUnavailable       = TranslationId("health.reason.stats_unavailable")
	ReasonJobsUnavailable        = TranslationId("health.reason.jobs_unavailable")
	ReasonPluginsUnavailable     = TranslationId("health.reason.plugins_unavailable")
	ReasonLicenseUnavailable     = TranslationId("health.reason.license_unavailable")
	ReasonDiagnosticsUnavailable = TranslationId("health.reason.diagnostics_unavailable")
	ReasonDiagnosticsFailed      = TranslationId("health.reason.diagnostics_failed")
	ReasonCollectedAtUnknown     = TranslationId("health.reason.collected_at_unknown")
)

// Evaluation names its rule by Code rather than copying the rule's metadata, which would be a second, staleable source of severity/area/surface.
type Evaluation struct {
	Code        string
	Result      Result
	Fingerprint string
	EvaluatedAt time.Time
}

type EngineOpts struct {
	Registry *Registry
	Logger   mlog.LoggerIFace
	// Now is injectable so tests get a fixed clock; defaults to time.Now.
	Now func() time.Time
}

type Engine struct {
	registry *Registry
	logger   mlog.LoggerIFace
	now      func() time.Time
}

func NewEngine(opts EngineOpts) *Engine {
	registry := opts.Registry
	if registry == nil {
		registry = Builtin()
	}

	now := opts.Now
	if now == nil {
		now = time.Now
	}

	return &Engine{
		registry: registry,
		logger:   opts.Logger,
		now:      now,
	}
}

func (e *Engine) Evaluate(s *Snapshot) []Evaluation {
	if e == nil || e.registry == nil {
		return nil
	}

	evaluatedAt := e.now()
	evaluations := []Evaluation{}
	for _, rule := range e.registry.Rules() {
		evaluations = append(evaluations, e.evaluateRule(s, rule, evaluatedAt)...)
	}

	return evaluations
}

func (e *Engine) EvaluateRule(s *Snapshot, code string) ([]Evaluation, error) {
	if e == nil || e.registry == nil {
		return nil, fmt.Errorf("rule %q not found", code)
	}

	rule, ok := e.registry.Get(code)
	if !ok {
		return nil, fmt.Errorf("rule %q not found", code)
	}

	return e.evaluateRule(s, rule, e.now()), nil
}

func (e *Engine) evaluateRule(s *Snapshot, rule Rule, evaluatedAt time.Time) []Evaluation {
	if !rule.AppliesTo(s.IsCloud()) {
		return nil
	}

	evaluations := []Evaluation{}

	if rule.Eval != nil {
		results := e.callSafely(rule.Code, func() []Result {
			return rule.Eval(s)
		})
		results = stampSubject(results, rule.Subject)
		evaluations = append(evaluations, toEvaluations(rule.Code, results, evaluatedAt)...)
	}

	if rule.EvalNode != nil {
		for _, node := range s.Nodes() {
			if node == nil {
				continue
			}

			results := e.callSafely(rule.Code, func() []Result {
				return rule.EvalNode(s, node)
			})
			results = stampScope(results, node.Hostname)
			results = stampSubject(results, rule.Subject)
			evaluations = append(evaluations, toEvaluations(rule.Code, results, evaluatedAt)...)
		}
	}

	return evaluations
}

// callSafely contains a single rule's panic so one bad rule can't abort the whole evaluation; it degrades to an Unknown result.
func (e *Engine) callSafely(code string, eval func() []Result) (results []Result) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if e.logger != nil {
				e.logger.Error("health check rule panicked", mlog.String("rule_code", code), mlog.Any("panic", recovered))
			}
			results = []Result{Unknown(ReasonRulePanicked)}
		}
	}()

	return eval()
}

// stampScope overwrites Scope for node-scoped rules; a per-node result's scope is always the node hostname, not whatever the predicate set.
func stampScope(results []Result, hostname string) []Result {
	for i := range results {
		results[i].Scope = hostname
	}

	return results
}

func stampSubject(results []Result, ruleSubject string) []Result {
	for i := range results {
		results[i].Subject = cmp.Or(results[i].Subject, ruleSubject)
	}

	return results
}

func toEvaluations(code string, results []Result, evaluatedAt time.Time) []Evaluation {
	evaluations := make([]Evaluation, 0, len(results))
	for _, result := range results {
		evaluations = append(evaluations, Evaluation{
			Code:        code,
			Result:      result,
			Fingerprint: Fingerprint(code, result.Subject, result.Scope),
			EvaluatedAt: evaluatedAt,
		})
	}

	return evaluations
}
