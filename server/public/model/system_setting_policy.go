// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import "errors"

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

var SystemSettingDefinitions = map[string]SystemSettingDefinition{}

func LookupSystemSettingDefinition(key string) (SystemSettingDefinition, bool) {
	def, ok := SystemSettingDefinitions[key]
	return def, ok
}
