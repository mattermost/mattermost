// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGatewayClient_HTTPAndErrorHandling(t *testing.T) {
	var seenRPC, seenToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenRPC = r.URL.Path[len(GatewayV2RPCPathPrefix):]
		seenToken = r.Header.Get(ActorTokenHeader)
		switch seenRPC {
		case "CreatePost":
			var req CreatePostRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			require.Equal(t, "custom_zoom", req.Type)
			require.Equal(t, "root-1", req.RootID)
			require.Equal(t, []string{"f1"}, req.FileIDs)
			_ = json.NewEncoder(w).Encode(&Post{ID: "p-1", ChannelID: req.ChannelID, Type: req.Type, RootID: req.RootID, FileIDs: req.FileIDs})
		case "DeletePost":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "scope denied"})
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		}
	}))
	defer srv.Close()

	cli := NewHTTPGatewayClient(srv.URL, srv.Client())
	p, err := cli.CreatePost(context.Background(), "actor-tok-1", &CreatePostRequest{
		ChannelID: "ch-1",
		Message:   "hello",
		Type:      "custom_zoom",
		RootID:    "root-1",
		FileIDs:   []string{"f1"},
	})
	require.NoError(t, err)
	require.Equal(t, "CreatePost", seenRPC)
	require.Equal(t, "actor-tok-1", seenToken)
	require.Equal(t, "p-1", p.ID)

	err = cli.DeletePost(context.Background(), "", "p-1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "403")
	require.Contains(t, err.Error(), "scope denied")
}
