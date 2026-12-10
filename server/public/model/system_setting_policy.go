// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"bytes"
	"encoding/json"
	"errors"
)

// SystemSettingDefinition binds a ClientConfig key to its backing Config field.
type SystemSettingDefinition struct {
	apply func(cfg *Config, raw json.RawMessage) error
}

func newSystemSettingDefinition[T any](field func(cfg *Config) *T) SystemSettingDefinition {
	return SystemSettingDefinition{
		apply: func(cfg *Config, raw json.RawMessage) error {
			var v T
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			*field(cfg) = v
			return nil
		},
	}
}

func (d SystemSettingDefinition) ValidateValue(val any) error {
	if d.apply == nil || val == nil {
		return errors.New("invalid system setting value")
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	if bytes.Equal(raw, []byte("null")) {
		return errors.New("system setting value cannot be null")
	}
	var cfg Config
	cfg.SetDefaults()
	if err := d.apply(&cfg, raw); err != nil {
		return err
	}
	if appErr := cfg.IsValid(); appErr != nil {
		return appErr
	}
	return nil
}

var systemSettingDefinitions = map[string]SystemSettingDefinition{}

func LookupSystemSettingDefinition(key string) (SystemSettingDefinition, bool) {
	def, ok := systemSettingDefinitions[key]
	return def, ok
}
