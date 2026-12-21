// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	MaxUDSSocketPathBytes = 107      // Linux sockaddr_un.sun_path is 108 bytes incl. NUL.
	maxGRPCMsgSize        = 64 << 20 // 64 MiB
)

func mapGRPCError(err error) error {
	if err == nil {
		return nil
	}
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.DeadlineExceeded:
		return fmt.Errorf("%w: %s", context.DeadlineExceeded, st.Message())
	case codes.Canceled:
		return fmt.Errorf("%w: %s", context.Canceled, st.Message())
	default:
		return err
	}
}

// SocketPathForPlugin returns a deterministic UDS path for the plugin. When a path under
// baseDir would exceed MaxUDSSocketPathBytes (deep tarball unpack directories), it returns
// a hashed name under os.TempDir instead.
func SocketPathForPlugin(baseDir, dnsSlug string) string {
	candidate := filepath.Join(baseDir, fmt.Sprintf("p-%s.sock", dnsSlug))
	if len(candidate) <= MaxUDSSocketPathBytes {
		return candidate
	}
	h := sha256.Sum256([]byte(baseDir + ":" + dnsSlug))
	return filepath.Join(os.TempDir(), "mm-"+hex.EncodeToString(h[:8])+".sock")
}

func normalizeGRPCTarget(endpoint string) string {
	ep := strings.TrimSpace(endpoint)
	for _, prefix := range []string{"https://", "http://", "grpcs://", "grpc://"} {
		if strings.HasPrefix(strings.ToLower(ep), prefix) {
			ep = ep[len(prefix):]
			break
		}
	}
	return strings.TrimRight(ep, "/")
}

func makeProtoActorToken(tok string) *pb.ActorToken {
	if tok == "" {
		return nil
	}
	return &pb.ActorToken{Token: tok}
}
