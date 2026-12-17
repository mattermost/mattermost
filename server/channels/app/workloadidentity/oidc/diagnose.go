// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package oidc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
)

const (
	CheckPass = "pass"
	CheckFail = "fail"
	CheckSkip = "skip"
)

// Check is one step of a dry-run trust evaluation.
type Check struct {
	Key      string   `json:"key,omitempty"`
	Name     string   `json:"name"`
	Result   string   `json:"result"`
	Detail   string   `json:"detail"`
	Expected []string `json:"expected,omitempty"`
	Actual   []string `json:"actual,omitempty"`
}

// Diagnose runs every trust step against a token with a single exact audience.
func (v *Verifier) Diagnose(ctx context.Context, rawToken string, issuer *model.WorkloadIssuer, audience string, cfg *model.WorkloadOIDCMethodConfig) []Check {
	return v.DiagnoseWithAudienceRule(ctx, rawToken, issuer, trust.AudienceRule{
		Match:  model.WorkloadAudienceMatchExact,
		Values: []string{audience},
	}, cfg)
}

// DiagnoseWithAudienceRule runs every trust step independently against a token without storing anything or consuming its replay claim.
func (v *Verifier) DiagnoseWithAudienceRule(ctx context.Context, rawToken string, issuer *model.WorkloadIssuer, audRule trust.AudienceRule, cfg *model.WorkloadOIDCMethodConfig) []Check {
	normAud := trust.NormalizeAudienceRule(audRule)
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(rawToken, claims); err != nil {
		return []Check{{Key: "format", Name: "Token format", Result: CheckFail, Detail: "Not a JWT: " + err.Error()}}
	}
	now := v.nowFunc()
	checks := []Check{{Key: "format", Name: "Token format", Result: CheckPass, Detail: "Parsed as a JWT"}}

	iss, _ := claims.GetIssuer()
	if iss == issuer.IssuerURL {
		checks = append(checks, Check{Key: "issuer", Name: "Issuer", Result: CheckPass, Detail: iss})
	} else {
		checks = append(checks, Check{
			Key:      "issuer",
			Name:     "Issuer",
			Result:   CheckFail,
			Detail:   "Token issuer does not match",
			Expected: []string{issuer.IssuerURL},
			Actual:   nonEmptySlice(iss),
		})
	}

	alg, _ := jwtAlg(rawToken)
	allowedAlgs := effectiveAllowedAlgs(issuer.AllowedAlgs)
	if isAllowedAlg(alg, allowedAlgs) {
		checks = append(checks, Check{Key: "alg", Name: "Signing algorithm", Result: CheckPass, Detail: alg})
	} else {
		checks = append(checks, Check{
			Key:      "alg",
			Name:     "Signing algorithm",
			Result:   CheckFail,
			Detail:   fmt.Sprintf("%q is not allowed", alg),
			Expected: allowedAlgs,
			Actual:   nonEmptySlice(alg),
		})
	}

	aud, _ := claims.GetAudience()
	checks = append(checks, checkAudience(normAud, aud))

	exp, err := claims.GetExpirationTime()
	iat, _ := claims.GetIssuedAt()
	switch {
	case err != nil || exp == nil:
		checks = append(checks, Check{Key: "expiry", Name: "Expiry", Result: CheckFail, Detail: "Token has no expiry"})
	case now.After(exp.Time.Add(v.clockSkew)):
		checks = append(checks, Check{Key: "expiry", Name: "Expiry", Result: CheckFail, Detail: "Token expired at " + exp.Time.UTC().Format(time.RFC3339)})
	case v.maxTokenLifetime > 0 && ((iat != nil && exp.Time.Sub(iat.Time) > v.maxTokenLifetime) || (iat == nil && exp.Time.Sub(now) > v.maxTokenLifetime+v.clockSkew)):
		checks = append(checks, Check{Key: "expiry", Name: "Expiry", Result: CheckFail, Detail: fmt.Sprintf("Token lifetime exceeds maximum allowed (%s)", v.maxTokenLifetime)})
	default:
		checks = append(checks, Check{Key: "expiry", Name: "Expiry", Result: CheckPass, Detail: "Valid until " + exp.Time.UTC().Format(time.RFC3339)})
	}

	// Verify cryptographic signature independently of claims so an expired or wrong-audience token still reports signature status.
	kf, kfErr := v.keySource.GetKeyfunc(ctx, issuer)
	if kfErr != nil {
		checks = append(checks, Check{Key: "signature", Name: "Signature and key", Result: CheckFail, Detail: kfErr.Error()})
	} else {
		sigParser := jwt.NewParser(
			jwt.WithValidMethods(allowedAlgs),
			jwt.WithoutClaimsValidation(),
		)
		if _, sigErr := sigParser.ParseWithClaims(rawToken, jwt.MapClaims{}, kf); sigErr != nil {
			checks = append(checks, Check{Key: "signature", Name: "Signature and key", Result: CheckFail, Detail: classifyJWTError(sigErr).Error()})
		} else {
			checks = append(checks, Check{Key: "signature", Name: "Signature and key", Result: CheckPass, Detail: "Verified against the issuer's published keys"})
		}
	}

	sub, _ := claims.GetSubject()
	if len(issuer.Constraints) > 0 {
		if ok, reason := trust.MatchClaimConditions(issuer.Constraints, claims); ok {
			checks = append(checks, Check{Key: "issuer_constraints", Name: "Issuer constraints", Result: CheckPass, Detail: "Satisfies all issuer constraints"})
		} else {
			checks = append(checks, Check{Key: "issuer_constraints", Name: "Issuer constraints", Result: CheckFail, Detail: reason})
		}
	}
	checks = append(checks, checkSubjectAndClaims(cfg, sub, claims))

	// Authoritative check: if every individual check passed, confirm VerifyWithAudienceRule agrees.
	if ChecksPassed(checks) {
		if _, verr := v.VerifyWithAudienceRule(ctx, rawToken, issuer, normAud); verr != nil {
			checks = append(checks, Check{Key: "verify", Name: "Full verification", Result: CheckFail, Detail: verr.Error()})
		}
	}
	return checks
}

// DiagnoseClaims evaluates audience, subject, and claim conditions against sample claims without requiring a signed JWT.
func DiagnoseClaims(cfg *model.WorkloadOIDCMethodConfig, audRule trust.AudienceRule, claims map[string]any) []Check {
	normAud := trust.NormalizeAudienceRule(audRule)
	aud := extractClaimStrings(claims["aud"])
	sub, _ := claims["sub"].(string)
	return []Check{
		checkAudience(normAud, aud),
		checkSubjectAndClaims(cfg, strings.TrimSpace(sub), claims),
	}
}

func checkAudience(normAud trust.AudienceRule, tokenAud []string) Check {
	if normAud.Matches(tokenAud) {
		return Check{
			Key:    "audience",
			Name:   "Audience",
			Result: CheckPass,
			Detail: strings.Join(tokenAud, ", "),
		}
	}
	return Check{
		Key:      "audience",
		Name:     "Audience",
		Result:   CheckFail,
		Detail:   "Token audience is not allowed",
		Expected: normAud.Values,
		Actual:   tokenAud,
	}
}

func checkSubjectAndClaims(cfg *model.WorkloadOIDCMethodConfig, sub string, claims map[string]any) Check {
	if cfg == nil {
		return Check{Key: "subject", Name: "Subject and claims", Result: CheckSkip, Detail: "No method configured yet"}
	}
	match := trust.MatchOIDCMethod(cfg, sub, claims)
	if match.Matched {
		return Check{Key: "subject", Name: "Subject and claims", Result: CheckPass, Detail: "Matches " + cfg.SubjectValue}
	}
	return Check{
		Key:      "subject",
		Name:     "Subject and claims",
		Result:   CheckFail,
		Detail:   match.Reason,
		Expected: nonEmptySlice(cfg.SubjectValue),
		Actual:   nonEmptySlice(sub),
	}
}

func extractClaimStrings(raw any) []string {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		return []string{s}
	case []string:
		var out []string
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		var out []string
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}

func nonEmptySlice(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []string{s}
}

// ChecksPassed reports whether every check passed.
func ChecksPassed(checks []Check) bool {
	for _, c := range checks {
		if c.Result != CheckPass {
			return false
		}
	}
	return true
}

func jwtAlg(rawToken string) (string, error) {
	tok, _, err := jwt.NewParser().ParseUnverified(rawToken, jwt.MapClaims{})
	if err != nil {
		return "", err
	}
	alg, _ := tok.Header["alg"].(string)
	return alg, nil
}
