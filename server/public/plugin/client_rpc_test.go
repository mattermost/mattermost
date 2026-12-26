// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/rpc"
	"testing"

	pkgerrors "github.com/pkg/errors"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// TestReceiveSharedChannelAttachmentSyncMsgReturns_GobRoundTrip pins the fix
// for the gob-encoding bug in apiRPCServer.ReceiveSharedChannelAttachmentSyncMsg.
// The hook may return errors wrapped with fmt.Errorf("...%w", err), producing
// values of the unexported type *fmt.wrapError that gob refuses to encode.
// The RPC server must run the error through encodableError before assigning
// it to the returns struct. Without that, the RPC connection breaks and
// every subsequent plugin to server call returns zero values.
func TestReceiveSharedChannelAttachmentSyncMsgReturns_GobRoundTrip(t *testing.T) {
	wrapped := fmt.Errorf("attachment sync failed: %w", errors.New("upstream boom"))

	t.Run("raw wrapped error fails to gob-encode (reproduces the bug)", func(t *testing.T) {
		returns := Z_ReceiveSharedChannelAttachmentSyncMsgReturns{B: wrapped}

		var buf bytes.Buffer
		err := gob.NewEncoder(&buf).Encode(&returns)
		require.Error(t, err, "raw *fmt.wrapError must not be gob-encodable; if this assertion ever fails the bug guarded by encodableError no longer exists")
		require.Contains(t, err.Error(), "fmt.wrapError")
	})

	t.Run("encodableError-wrapped error round-trips through gob", func(t *testing.T) {
		returns := Z_ReceiveSharedChannelAttachmentSyncMsgReturns{B: encodableError(wrapped)}

		var buf bytes.Buffer
		require.NoError(t, gob.NewEncoder(&buf).Encode(&returns))

		var decoded Z_ReceiveSharedChannelAttachmentSyncMsgReturns
		require.NoError(t, gob.NewDecoder(&buf).Decode(&decoded))
		require.Error(t, decoded.B)
		require.Equal(t, wrapped.Error(), decoded.B.Error())
	})
}

// TestKVListWithOptionsRPCErrors pins the AppError status codes that
// pluginapi's ListKeys relies on to decide whether to fall back to KVList.
func TestKVListWithOptionsRPCErrors(t *testing.T) {
	t.Run("server without the method returns StatusNotImplemented", func(t *testing.T) {
		serverConnection, clientConnection := net.Pipe()
		server := rpc.NewServer()
		require.NoError(t, server.RegisterName("Plugin", &legacyRPCServer{}))
		go server.ServeConn(serverConnection)

		client := rpc.NewClient(clientConnection)
		defer client.Close()

		keys, appErr := (&apiRPCClient{client: client}).KVListWithOptions(0, 10, model.PluginKVListOptions{Prefix: "p_"})
		require.Nil(t, keys)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
	})

	t.Run("other RPC failures return StatusInternalServerError", func(t *testing.T) {
		_, clientConnection := net.Pipe()
		client := rpc.NewClient(clientConnection)
		require.NoError(t, client.Close())

		keys, appErr := (&apiRPCClient{client: client}).KVListWithOptions(0, 10, model.PluginKVListOptions{Prefix: "p_"})
		require.Nil(t, keys)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})
}

type stubEvaluateAccessControlEvaluationsAPI struct {
	API
	fn func(req *model.AccessEvaluationsRequest) (*model.AccessEvaluationsResponse, *model.AppError)
}

func (s *stubEvaluateAccessControlEvaluationsAPI) EvaluateAccessControlEvaluations(req *model.AccessEvaluationsRequest) (*model.AccessEvaluationsResponse, *model.AppError) {
	return s.fn(req)
}

func TestEvaluateAccessControlEvaluationsRPC(t *testing.T) {
	newClient := func(t *testing.T, receiver any) *apiRPCClient {
		t.Helper()
		serverConn, clientConn := net.Pipe()
		server := rpc.NewServer()
		require.NoError(t, server.RegisterName("Plugin", receiver))
		go server.ServeConn(serverConn)
		client := rpc.NewClient(clientConn)
		t.Cleanup(func() {
			_ = client.Close()
			_ = serverConn.Close()
		})
		return &apiRPCClient{client: client}
	}

	req := &model.AccessEvaluationsRequest{
		Subject:  model.AccessSubject{Type: model.AccessSubjectTypeUser, ID: "user1"},
		Resource: &model.AccessResource{Type: "com.example.p:agent", ID: "res1"},
		Action:   &model.AccessAction{Name: "read"},
		Evaluations: []model.AccessEvaluationItem{
			{},
			{Action: &model.AccessAction{Name: "write"}},
			{Action: &model.AccessAction{Name: "manage"}},
			{Action: &model.AccessAction{Name: "share"}},
		},
	}

	t.Run("request and ordered decisions round-trip over RPC", func(t *testing.T) {
		var got *model.AccessEvaluationsRequest
		c := newClient(t, &apiRPCServer{impl: &stubEvaluateAccessControlEvaluationsAPI{
			fn: func(r *model.AccessEvaluationsRequest) (*model.AccessEvaluationsResponse, *model.AppError) {
				got = r
				return &model.AccessEvaluationsResponse{Evaluations: []model.AccessDecision{
					{Decision: true},
					{Decision: false},
					model.NewNoPolicyAccessDecision(),
					model.NewErrorAccessDecision(errors.New("unavailable")),
				}}, nil
			},
		}})

		resp, appErr := c.EvaluateAccessControlEvaluations(req)
		require.Nil(t, appErr)
		require.Equal(t, req, got)
		require.Len(t, resp.Evaluations, 4)
		require.True(t, resp.Evaluations[0].Decision)
		require.False(t, resp.Evaluations[0].IsNoPolicy())
		require.False(t, resp.Evaluations[1].Decision)
		require.True(t, resp.Evaluations[2].IsNoPolicy())
		require.True(t, resp.Evaluations[3].IsError())
		require.Equal(t, "unavailable", resp.Evaluations[3].Context[model.AccessDecisionContextKeyError])
	})

	t.Run("AppError round-trips over RPC", func(t *testing.T) {
		c := newClient(t, &apiRPCServer{impl: &stubEvaluateAccessControlEvaluationsAPI{
			fn: func(_ *model.AccessEvaluationsRequest) (*model.AccessEvaluationsResponse, *model.AppError) {
				return nil, model.NewAppError("EvaluateAccessControlEvaluations", "test.err", nil, "boom", http.StatusBadRequest)
			},
		}})

		resp, appErr := c.EvaluateAccessControlEvaluations(req)
		require.Nil(t, resp)
		require.NotNil(t, appErr)
		require.Equal(t, "test.err", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("server without method returns nil response and nil error", func(t *testing.T) {
		c := newClient(t, &legacyRPCServer{})

		resp, appErr := c.EvaluateAccessControlEvaluations(req)
		require.Nil(t, resp)
		require.Nil(t, appErr)
	})
}

type channelActionRPCImpl struct {
	API
	allow        bool
	gotSessionID string
	gotChannelID string
	gotAction    string
}

func (c *channelActionRPCImpl) HasPermissionToChannelAction(sessionID, channelID, action string) bool {
	c.gotSessionID = sessionID
	c.gotChannelID = channelID
	c.gotAction = action
	return c.allow
}

func TestHasPermissionToChannelActionRPC(t *testing.T) {
	t.Run("returns server decision and forwards arguments over RPC", func(t *testing.T) {
		for _, allow := range []bool{true, false} {
			serverConnection, clientConnection := net.Pipe()
			impl := &channelActionRPCImpl{allow: allow}
			server := rpc.NewServer()
			require.NoError(t, server.RegisterName("Plugin", &apiRPCServer{impl: impl}))
			go server.ServeConn(serverConnection)

			client := rpc.NewClient(clientConnection)
			defer client.Close()

			sessionID := model.NewId()
			channelID := model.NewId()
			action := model.AccessControlPolicyActionUploadFileAttachment
			got := (&apiRPCClient{client: client}).HasPermissionToChannelAction(sessionID, channelID, action)
			require.Equal(t, allow, got)
			require.Equal(t, sessionID, impl.gotSessionID)
			require.Equal(t, channelID, impl.gotChannelID)
			require.Equal(t, action, impl.gotAction)
		}
	})

	t.Run("fails closed when server does not implement method", func(t *testing.T) {
		serverConnection, clientConnection := net.Pipe()
		server := rpc.NewServer()
		require.NoError(t, server.RegisterName("Plugin", &legacyRPCServer{}))
		go server.ServeConn(serverConnection)

		client := rpc.NewClient(clientConnection)
		defer client.Close()

		got := (&apiRPCClient{client: client}).HasPermissionToChannelAction(model.NewId(), model.NewId(), model.AccessControlPolicyActionUploadFileAttachment)
		require.False(t, got)
	})

	t.Run("fails closed on RPC transport error", func(t *testing.T) {
		_, clientConnection := net.Pipe()
		client := rpc.NewClient(clientConnection)
		require.NoError(t, client.Close())

		got := (&apiRPCClient{client: client}).HasPermissionToChannelAction(model.NewId(), model.NewId(), model.AccessControlPolicyActionUploadFileAttachment)
		require.False(t, got)
	})
}

type recordingLogAPI struct {
	API
	msg           string
	keyValuePairs []any
}

func (r *recordingLogAPI) LogError(msg string, keyValuePairs ...any) {
	r.msg = msg
	r.keyValuePairs = keyValuePairs
}

func TestLogErrorRPC(t *testing.T) {
	logError := func(t *testing.T, keyValuePairs ...any) []any {
		t.Helper()
		impl := &recordingLogAPI{}
		serverConn, clientConn := net.Pipe()
		server := rpc.NewServer()
		require.NoError(t, server.RegisterName("Plugin", &apiRPCServer{impl: impl}))
		go server.ServeConn(serverConn)
		client := rpc.NewClient(clientConn)
		t.Cleanup(func() {
			_ = client.Close()
			_ = serverConn.Close()
		})

		(&apiRPCClient{client: client}).LogError("message", keyValuePairs...)

		require.Equal(t, "message", impl.msg)
		return impl.keyValuePairs
	}

	t.Run("wrapped pkg/errors error logs its message and origin, not a stack", func(t *testing.T) {
		origin, root := newRootError()
		err := pkgerrors.Wrap(pkgerrors.Wrap(root, "mid"), "top")

		got := logError(t, "err", err)

		require.Equal(t, []any{"err", "top: mid: root", "err_origin", origin}, got)
	})

	t.Run("error as the only argument logs its message without a stack", func(t *testing.T) {
		got := logError(t, pkgerrors.Wrap(mustRootError(), "top"))

		require.Equal(t, []any{"top: root"}, got)
	})
}
