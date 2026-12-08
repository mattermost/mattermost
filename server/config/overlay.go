// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package config

import (
	"reflect"
	"strings"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
)

// Overlay holds values laid over the stored config, keyed by setting path such
// as "ServiceSettings.SessionLengthWebInHours". Environment variables still
// override them, and they are never written to the backing store.
type Overlay map[string]any

func overlaySetting(cfg *model.Config, key string) (reflect.Value, error) {
	field := reflect.ValueOf(cfg).Elem()
	for name := range strings.SplitSeq(key, ".") {
		if field.Kind() == reflect.Pointer {
			if field.IsNil() {
				field.Set(reflect.New(field.Type().Elem()))
			}
			field = field.Elem()
		}
		if field.Kind() != reflect.Struct {
			return reflect.Value{}, errors.Errorf("unknown setting %q", key)
		}
		field = field.FieldByName(name)
		if !field.IsValid() {
			return reflect.Value{}, errors.Errorf("unknown setting %q", key)
		}
	}
	if field.Kind() == reflect.Pointer {
		if field.IsNil() {
			field.Set(reflect.New(field.Type().Elem()))
		}
		field = field.Elem()
	}
	return field, nil
}

// applyOverlay returns a copy of cfg with the overlay's values in it.
func applyOverlay(cfg *model.Config, overlay Overlay) (*model.Config, error) {
	applied := cfg.Clone()
	for key, value := range overlay {
		field, err := overlaySetting(applied, key)
		if err != nil {
			return nil, err
		}
		v := reflect.ValueOf(value)
		if !v.IsValid() || v.Type() != field.Type() {
			return nil, errors.Errorf("setting %q takes a %s, not %T", key, field.Type(), value)
		}
		field.Set(v)
	}
	return applied, nil
}

// removeOverlay returns a copy of cfg with the overlaid settings set back to
// their values in stored.
func removeOverlay(cfg, stored *model.Config, overlay Overlay) (*model.Config, error) {
	removed := cfg.Clone()
	stored = stored.Clone()
	for key := range overlay {
		field, err := overlaySetting(removed, key)
		if err != nil {
			return nil, err
		}
		storedField, err := overlaySetting(stored, key)
		if err != nil {
			return nil, err
		}
		field.Set(storedField)
	}
	return removed, nil
}
