// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdktest

import (
	"context"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/mattermost/mattermost/server/public/pluginv2/contract"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

var (
	rpcScopeOnce sync.Once
	rpcScopeMap  map[string]string
)

func requiredScopeForMethod(fullMethod string) string {
	rpcScopeOnce.Do(func() {
		rpcScopeMap = make(map[string]string)
		svc := pb.File_gateway_proto.Services().ByName("CoreGatewayService")
		if svc == nil {
			return
		}
		methods := svc.Methods()
		for i := range methods.Len() {
			m := methods.Get(i)
			if v, ok := proto.GetExtension(m.Options(), pb.E_RequiredScope).(string); ok && v != "" {
				rpcScopeMap[string(m.Name())] = v
			}
		}
	})
	idx := strings.LastIndex(fullMethod, "/")
	if idx < 0 || idx+1 >= len(fullMethod) {
		return ""
	}
	return rpcScopeMap[fullMethod[idx+1:]]
}

// SetDeclaredScopes enables scope enforcement on FakeGateway so any CoreGatewayService RPC
// whose proto required_scope is absent from scopes is rejected with codes.PermissionDenied.
// The KV RPCs need no declared scope.
func (fg *FakeGateway) SetDeclaredScopes(scopes []string) {
	fg.mu.Lock()
	defer fg.mu.Unlock()
	fg.enforceScopes = true
	fg.declaredScopes = make(map[string]struct{}, len(scopes))
	for _, sc := range scopes {
		fg.declaredScopes[sc] = struct{}{}
	}
}

func (fg *FakeGateway) checkDeclaredScope(fullMethod string) error {
	fg.mu.RLock()
	enforce := fg.enforceScopes
	declared := fg.declaredScopes
	fg.mu.RUnlock()
	if !enforce {
		return nil
	}
	reqScope := requiredScopeForMethod(fullMethod)
	if reqScope == "" || reqScope == contract.ScopeKVOwn {
		return nil
	}
	if _, ok := declared[reqScope]; !ok {
		return status.Errorf(codes.PermissionDenied, "sdktest: undeclared required scope %q for %s", reqScope, fullMethod)
	}
	return nil
}

func (fg *FakeGateway) unaryScopeInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if err := fg.checkDeclaredScope(info.FullMethod); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

func (fg *FakeGateway) streamScopeInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if err := fg.checkDeclaredScope(info.FullMethod); err != nil {
		return err
	}
	return handler(srv, ss)
}
