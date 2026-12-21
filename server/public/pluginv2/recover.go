// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func recoverHookPanic(method string, metrics *SDKMetrics, errOut *error) {
	if r := recover(); r != nil {
		metrics.ObservePanic(method)
		*errOut = status.Errorf(codes.Internal, "plugin panic in %s: %v", method, r)
	}
}
