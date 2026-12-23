// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"reflect"

	"github.com/mattermost/mattermost/server/public/model"
)

// runnerAPI is the API of a v1 plugin that runs in the runner.
type runnerAPI struct {
	*PluginAPI
}

// keepUnsentSettings fills in the settings that are missing in a configuration from a plugin. The
// encoding between Core and the plugin drops false, 0 and "", and a plugin built for an older server
// does not know every setting. So such a plugin cannot set a value to false, 0 or "", except in the
// settings of plugins.
func keepUnsentSettings(config, current *model.Config) {
	fillZero(reflect.ValueOf(config).Elem(), reflect.ValueOf(current.Clone()).Elem())
}

func fillZero(dst, src reflect.Value) {
	switch dst.Kind() {
	case reflect.Struct:
		for i := range dst.NumField() {
			if dst.Type().Field(i).IsExported() {
				fillZero(dst.Field(i), src.Field(i))
			}
		}
	case reflect.Map:
		if dst.IsNil() {
			dst.Set(src)
			return
		}
		for _, key := range src.MapKeys() {
			if !dst.MapIndex(key).IsValid() {
				dst.SetMapIndex(key, src.MapIndex(key))
			}
		}
	case reflect.Slice:
		if dst.Len() == 0 {
			dst.Set(src)
		}
	default:
		if dst.IsZero() {
			dst.Set(src)
		}
	}
}
