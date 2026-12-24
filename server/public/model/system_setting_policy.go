// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"errors"
	"maps"
	"strconv"
	"sync/atomic"
	"testing"
)

const (
	ClientConfigKeyMobileEnableBiometrics     = "MobileEnableBiometrics"
	ClientConfigKeyMobilePreventScreenCapture = "MobilePreventScreenCapture"
)

// SystemSettingDefinition describes a ClientConfig key that system_setting policies can override.
type SystemSettingDefinition struct {
	Validate func(val any) error
	Format   func(val any) string
}

func (d SystemSettingDefinition) ValidateValue(val any) error {
	if d.Validate == nil || val == nil {
		return errors.New("invalid system setting value")
	}
	return d.Validate(val)
}

func (d SystemSettingDefinition) FormatClientValue(val any) (string, error) {
	if d.Format == nil {
		return "", errors.New("invalid system setting value")
	}
	if err := d.ValidateValue(val); err != nil {
		return "", err
	}
	return d.Format(val), nil
}

var booleanSystemSettingDefinition = SystemSettingDefinition{
	Validate: func(val any) error {
		if _, ok := val.(bool); !ok {
			return errors.New("expected boolean value")
		}
		return nil
	},
	Format: func(val any) string {
		return strconv.FormatBool(val.(bool))
	},
}

var systemSettingDefinitions = map[string]SystemSettingDefinition{
	ClientConfigKeyMobileEnableBiometrics:     booleanSystemSettingDefinition,
	ClientConfigKeyMobilePreventScreenCapture: booleanSystemSettingDefinition,
}

var systemSettingDefinitionsOverride atomic.Pointer[map[string]SystemSettingDefinition]

func LookupSystemSettingDefinition(key string) (SystemSettingDefinition, bool) {
	defs := systemSettingDefinitions
	if override := systemSettingDefinitionsOverride.Load(); override != nil {
		defs = *override
	}
	def, ok := defs[key]
	return def, ok
}

func SetSystemSettingDefinitionsForTesting(tb testing.TB, defs map[string]SystemSettingDefinition) {
	tb.Helper()
	cloned := maps.Clone(defs)
	if cloned == nil {
		cloned = map[string]SystemSettingDefinition{}
	}
	prev := systemSettingDefinitionsOverride.Swap(&cloned)
	tb.Cleanup(func() {
		systemSettingDefinitionsOverride.Store(prev)
	})
}
