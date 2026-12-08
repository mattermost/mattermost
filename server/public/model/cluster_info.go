// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

type ClusterInfo struct {
	Id            string `json:"id"`
	Version       string `json:"version"`
	SchemaVersion string `json:"schema_version"`
	ConfigHash    string `json:"config_hash"`
	IPAddress     string `json:"ipaddress"`
	Hostname      string `json:"hostname"`
	// MultiAuthPolicy is "on" or "off", or empty for a node too old to report it.
	MultiAuthPolicy string `json:"multi_auth_policy,omitempty"`
}

func MultiAuthPolicyNodeValue(enabled bool) string {
	if enabled {
		return "on"
	}
	return "off"
}
