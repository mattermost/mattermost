// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import "errors"

// SystemSettingDefinition describes a ClientConfig key that system_setting policies can override.
type SystemSettingDefinition struct {
	Validate func(val any) error
}

func (d SystemSettingDefinition) ValidateValue(val any) error {
	if d.Validate == nil || val == nil {
		return errors.New("invalid system setting value")
	}
	return d.Validate(val)
}

var systemSettingDefinitions = map[string]SystemSettingDefinition{}

func LookupSystemSettingDefinition(key string) (SystemSettingDefinition, bool) {
	def, ok := systemSettingDefinitions[key]
	return def, ok
}
