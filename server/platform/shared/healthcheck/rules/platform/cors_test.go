// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
)

func TestCORSAnyOrigin(t *testing.T) {
	t.Parallel()

	allowCorsFrom := func(value *string) func(*model.Config) {
		return func(cfg *model.Config) {
			cfg.ServiceSettings.AllowCorsFrom = value
		}
	}

	supportPacketSanitized := func(cfg *model.Config) {
		cfg.Sanitize(nil, &model.SanitizeOptions{PartiallyRedactDataSources: true})
	}

	anyOrigin := firing("health.rule.cors_any_origin.message", nil)

	testCases := []struct {
		name     string
		snapshot *healthcheck.Snapshot
		want     want
	}{
		{"config section absent", &healthcheck.Snapshot{}, configUnknown},
		{"setting unreadable", configSnapshot(allowCorsFrom(nil)), configUnknown},
		{"redacted", configSnapshot(allowCorsFrom(new(model.FakeSetting))), configUnknown},
		{"defaults", configSnapshot(nil), resolved},
		{"empty", configSnapshot(allowCorsFrom(new(""))), resolved},
		{"whitespace only", configSnapshot(allowCorsFrom(new(" \t "))), resolved},
		{"specific origins", configSnapshot(allowCorsFrom(new("https://a.example.com https://b.example.com"))), resolved},
		{"wildcard subdomain", configSnapshot(allowCorsFrom(new("https://*.example.com"))), resolved},
		{"wildcard", configSnapshot(allowCorsFrom(new("*"))), anyOrigin},
		{"wildcard with surrounding whitespace", configSnapshot(allowCorsFrom(new("  *\t"))), anyOrigin},
		{"wildcard first in list", configSnapshot(allowCorsFrom(new("* https://example.com"))), anyOrigin},
		{"wildcard last in tab-separated list", configSnapshot(allowCorsFrom(new("https://example.com\t*"))), anyOrigin},
		{"wildcard among repeated spaces", configSnapshot(allowCorsFrom(new("https://a.example.com   *   https://b.example.com"))), anyOrigin},
		{"wildcard in support packet", configSnapshot(all(allowCorsFrom(new("*")), supportPacketSanitized)), anyOrigin},
		{"specific origins in support packet", configSnapshot(all(allowCorsFrom(new("https://example.com")), supportPacketSanitized)), resolved},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertResult(t, tc.want, corsAnyOrigin.Eval(tc.snapshot))
		})
	}
}
