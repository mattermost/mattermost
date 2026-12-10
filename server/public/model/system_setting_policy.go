// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
)

type SystemSettingValueType string

const (
	SystemSettingValueTypeBool   SystemSettingValueType = "bool"
	SystemSettingValueTypeString SystemSettingValueType = "string"
	SystemSettingValueTypeNumber SystemSettingValueType = "number"
	SystemSettingValueTypeSelect SystemSettingValueType = "select"
)

// SystemSettingDefinition describes a ClientConfig key that system_setting policies can override.
type SystemSettingDefinition struct {
	Key            string                 `json:"key"`
	ValueType      SystemSettingValueType `json:"value_type"`
	AllowedOptions []string               `json:"allowed_options,omitempty"`
}

func (d SystemSettingDefinition) ValidateValue(val any) bool {
	switch d.ValueType {
	case SystemSettingValueTypeBool:
		_, ok := val.(bool)
		return ok
	case SystemSettingValueTypeNumber:
		switch n := val.(type) {
		case int, int8, int16, int32, int64, uint, uint8, uint16, uint32:
			return true
		case uint64:
			return n <= math.MaxInt64
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
				return false
			}
			const maxFloatInt64 = float64(1 << 63)
			return n >= -maxFloatInt64 && n < maxFloatInt64
		case json.Number:
			_, err := strconv.ParseInt(string(n), 10, 64)
			return err == nil
		default:
			return false
		}
	case SystemSettingValueTypeSelect:
		s, ok := val.(string)
		return ok && slices.Contains(d.AllowedOptions, s)
	case SystemSettingValueTypeString:
		_, ok := val.(string)
		return ok
	default:
		return false
	}
}

var systemSettingDefinitions = map[string]SystemSettingDefinition{}

func LookupSystemSettingDefinition(key string) (SystemSettingDefinition, bool) {
	def, ok := systemSettingDefinitions[key]
	return def, ok
}
