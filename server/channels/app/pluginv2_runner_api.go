// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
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

// keepPluginV2Settings keeps a plugin that was built before Plugin v2 from turning it off when it saves
// the configuration. This also affects plugins in Mode 1.
func keepPluginV2Settings(config, current *model.PluginSettings) {
	config.EnablePluginV2 = cmp.Or(config.EnablePluginV2, current.EnablePluginV2)
	config.EnablePluginV2Mode3 = cmp.Or(config.EnablePluginV2Mode3, current.EnablePluginV2Mode3)
	config.AllowPrivilegedPlugins = cmp.Or(config.AllowPrivilegedPlugins, current.AllowPrivilegedPlugins)
	config.PluginV2GatewayListenAddress = cmp.Or(config.PluginV2GatewayListenAddress, current.PluginV2GatewayListenAddress)
	config.PluginV2GatewayTLSDir = cmp.Or(config.PluginV2GatewayTLSDir, current.PluginV2GatewayTLSDir)
	config.PluginV2RegistryPath = cmp.Or(config.PluginV2RegistryPath, current.PluginV2RegistryPath)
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
