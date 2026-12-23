// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"

	"github.com/avct/uasurfer"

	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

// RequestAttributes returns the span attributes that describe the request and the client that sent it.
func RequestAttributes(r *http.Request) []tracing.Attribute {
	attributes := []tracing.Attribute{
		tracing.HTTPMethod(r.Method),
		tracing.OriginClient(string(utils.GetOriginClient(r))),
	}
	// The size is -1 if the client didn't announce it.
	if r.ContentLength >= 0 {
		attributes = append(attributes, tracing.RequestSize(r.ContentLength))
	}

	userAgent := r.UserAgent()
	ua := uasurfer.Parse(userAgent)
	if name := getBrowserName(ua, userAgent); name != browserNames[uasurfer.BrowserUnknown] {
		attributes = append(attributes, tracing.ClientName(name), tracing.ClientVersion(getBrowserVersion(ua, userAgent)))
	}
	if os := getOSName(ua, userAgent); os != "" {
		attributes = append(attributes, tracing.ClientOS(os))
	}
	return attributes
}
