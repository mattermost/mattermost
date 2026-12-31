// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// The search index keeps its own copy of the session attribute cache, so a write that skips the
// hook leaves search admitting on attributes the cache no longer holds.
func TestSessionAttributeCacheWritesReachSearchIndex(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)

	writes := map[string]bool{"Purge": true, "Remove": true, "doStandardAddToCache": true, "doInvalidateCacheCluster": true, "doClearCacheCluster": true}
	fset := token.NewFileSet()
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			writesCache, hooked := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if inner, ok := sel.X.(*ast.SelectorExpr); ok && inner.Sel.Name == "searchIndex" {
					hooked = true
				}
				if !writes[sel.Sel.Name] {
					return true
				}
				targets := append([]ast.Expr{sel.X}, call.Args...)
				for _, target := range targets {
					if s, ok := target.(*ast.SelectorExpr); ok && s.Sel.Name == "sessionAttributeCache" {
						writesCache = true
					}
				}
				return true
			})
			if writesCache {
				checked++
				require.Truef(t, hooked, "%s writes sessionAttributeCache without telling the search index", fset.Position(fn.Pos()))
			}
		}
	}
	require.GreaterOrEqual(t, checked, 5, "the scan should find every known write site")
}

type sessionRecorder struct {
	mut     sync.Mutex
	set     []string
	removed []string
	purged  int
	users   []string
}

func (r *sessionRecorder) ObserveSessionAttributes(sessionID string, _ map[string]any, _ int64) {
	r.mut.Lock()
	defer r.mut.Unlock()
	r.set = append(r.set, sessionID)
}
func (r *sessionRecorder) ObserveSessionRemoved(sessionID string) {
	r.mut.Lock()
	defer r.mut.Unlock()
	r.removed = append(r.removed, sessionID)
}
func (r *sessionRecorder) ObserveAllSessionAttributesRemoved() {
	r.mut.Lock()
	defer r.mut.Unlock()
	r.purged++
}
func (r *sessionRecorder) ObserveUserSessionsChanged(string) {}
func (r *sessionRecorder) ObserveAllUserSessionsChanged()    {}
func (r *sessionRecorder) ObserveAttributeSchemaChanged()    {}
func (r *sessionRecorder) ObserveAttributesChanged(objectType string, targetIDs []string) {
	r.mut.Lock()
	defer r.mut.Unlock()
	if objectType == model.PropertyFieldObjectTypeUser {
		r.users = append(r.users, targetIDs...)
	}
}

// A new user, or a change to a user's natives, reaches the index through the profile cache
// invalidation, here and on peers, so a search sees them before the next pull.
func TestUserProfileInvalidationReachesSearchIndex(t *testing.T) {
	cachedStore, err := NewLocalCacheLayer(getMockStore(t), nil, nil, getMockCacheProvider(), mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)

	recorder := &sessionRecorder{}
	cachedStore.SetSearchIndexObserver(recorder)

	cachedStore.User().InvalidateProfileCacheForUser("u1")
	cachedStore.user.handleClusterInvalidateScheme(&model.ClusterMessage{Data: []byte("u2")})
	cachedStore.user.handleClusterInvalidateScheme(&model.ClusterMessage{Data: clearCacheMessageData})

	require.Equal(t, []string{"u1", "u2"}, recorder.users)
}

func TestSessionAttributeHooks(t *testing.T) {
	cachedStore, err := NewLocalCacheLayer(getMockStore(t), nil, nil, getMockCacheProvider(), mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)

	recorder := &sessionRecorder{}
	cachedStore.SetSearchIndexObserver(recorder)

	require.NoError(t, cachedStore.SessionAttribute().Refresh("s1", map[string]any{"a": "b"}, 5))
	require.NoError(t, cachedStore.SessionAttribute().Invalidate("s1"))
	require.NoError(t, cachedStore.SessionAttribute().Clear())

	require.Equal(t, []string{"s1"}, recorder.set)
	require.Equal(t, []string{"s1"}, recorder.removed)
	require.Equal(t, 1, recorder.purged)

	cachedStore.SetSearchIndexObserver(nil)
	require.NoError(t, cachedStore.SessionAttribute().Clear())
	require.Equal(t, 1, recorder.purged, "a detached observer is not called")
}
