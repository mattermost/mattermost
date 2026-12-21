// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build !linux

package sdk

import "net"

func verifyUnixPeerCred(_ net.Conn, _ int, _ int32) error {
	return nil
}
