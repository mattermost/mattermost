// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cutover

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebappAssetStore_PublicAssetsActivationRollbackAndSecurity(t *testing.T) {
	store := NewWebappAssetStore()
	pluginID := "zoom"

	v1Hash := store.UploadWebappBundle(pluginID, []byte("console.log('zoom-v1');"))
	require.NoError(t, store.UploadPublicAssets(pluginID, v1Hash, map[string][]byte{
		"app-bar-icon.png":  []byte("png-v1"),
		"nested/styles.css": []byte("body{color:blue}"),
	}))
	require.NoError(t, store.ActivateBundle(pluginID, v1Hash))

	handler := store.PublicAssetHandler()

	// Serve active v1 public assets.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plugins/zoom/public/app-bar-icon.png", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "png-v1", rec.Body.String())
	assert.Equal(t, `"`+v1Hash+`"`, rec.Header().Get("ETag"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "image/png")

	recCSS := httptest.NewRecorder()
	handler.ServeHTTP(recCSS, httptest.NewRequest(http.MethodGet, "/plugins/zoom/public/nested/styles.css", nil))
	require.Equal(t, http.StatusOK, recCSS.Code)
	assert.Equal(t, "body{color:blue}", recCSS.Body.String())
	assert.Contains(t, recCSS.Header().Get("Content-Type"), "text/css")

	// Upload v2 and verify atomic flip + rollback.
	v2Hash := store.UploadWebappBundle(pluginID, []byte("console.log('zoom-v2');"))
	require.NoError(t, store.UploadPublicAssets(pluginID, v2Hash, map[string][]byte{
		"app-bar-icon.png": []byte("png-v2"),
	}))
	require.NoError(t, store.ActivateBundle(pluginID, v2Hash))

	recV2 := httptest.NewRecorder()
	handler.ServeHTTP(recV2, httptest.NewRequest(http.MethodGet, "/plugins/zoom/public/app-bar-icon.png", nil))
	require.Equal(t, http.StatusOK, recV2.Code)
	assert.Equal(t, "png-v2", recV2.Body.String())

	rolled, ok := store.RollbackBundle(pluginID)
	require.True(t, ok)
	require.Equal(t, v1Hash, rolled)

	recBack := httptest.NewRecorder()
	handler.ServeHTTP(recBack, httptest.NewRequest(http.MethodGet, "/plugins/zoom/public/app-bar-icon.png", nil))
	require.Equal(t, http.StatusOK, recBack.Code)
	assert.Equal(t, "png-v1", recBack.Body.String())

	// Path traversal and invalid paths rejected.
	require.Error(t, store.UploadPublicAssets(pluginID, v1Hash, map[string][]byte{"../secret": []byte("x")}))
	recTrav := httptest.NewRecorder()
	handler.ServeHTTP(recTrav, httptest.NewRequest(http.MethodGet, "/plugins/zoom/public/../secret", nil))
	assert.Equal(t, http.StatusNotFound, recTrav.Code)

	// Non-GET/HEAD rejected with 405.
	recPost := httptest.NewRecorder()
	handler.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/plugins/zoom/public/app-bar-icon.png", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, recPost.Code)
}
