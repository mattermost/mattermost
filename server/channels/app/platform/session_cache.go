// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

// sessionCache wraps the session cache with a secondary index from user ID
// to the tokens cached for that user, so that clearing one user's sessions
// is a lookup plus RemoveMulti instead of a scan that decodes every cached
// session.
//
// The index is a superset of what the cache holds: tokens the cache has
// evicted or expired stay in it until their user is cleared or the index is
// pruned. That is safe because removing a missing key is a no-op.
//
// All writes to the underlying cache must go through this type, or
// clearUser will miss them.
type sessionCache struct {
	cache cache.Cache

	// mut serializes add, clearUser and purge, so a session added while its
	// user is being cleared is either removed or still indexed afterwards.
	// Re-adding a token that is already indexed only needs the read lock:
	// GetSession re-caches the session on every request, and those adds must
	// not contend with each other. Reads (get) do not take it.
	mut     sync.RWMutex
	byUser  map[string]map[string]struct{}
	indexed int
	// maxIndexed is the size at which the index is first pruned of tokens
	// no longer in the cache.
	maxIndexed int
	// pruneAt is the index size that triggers the next prune. After a prune
	// it is at least twice the remaining size, so a cache holding more live
	// tokens than maxIndexed does not trigger a prune on every new token.
	pruneAt int
}

func newSessionCache(c cache.Cache, maxIndexed int) *sessionCache {
	return &sessionCache{
		cache:      c,
		byUser:     make(map[string]map[string]struct{}),
		maxIndexed: maxIndexed,
		pruneAt:    maxIndexed,
	}
}

func (sc *sessionCache) add(session *model.Session, ttl time.Duration) error {
	// Fast path: the token is already indexed. Holding the read lock keeps
	// clearUser, purge and pruneLocked out until the write lands, so the
	// token stays indexed for as long as it is cached.
	sc.mut.RLock()
	if _, ok := sc.byUser[session.UserId][session.Token]; ok {
		err := sc.cache.SetWithExpiry(session.Token, session, ttl)
		sc.mut.RUnlock()
		return err
	}
	sc.mut.RUnlock()

	sc.mut.Lock()
	defer sc.mut.Unlock()

	if err := sc.cache.SetWithExpiry(session.Token, session, ttl); err != nil {
		return err
	}

	tokens, ok := sc.byUser[session.UserId]
	if !ok {
		tokens = make(map[string]struct{})
		sc.byUser[session.UserId] = tokens
	}
	if _, ok := tokens[session.Token]; !ok {
		tokens[session.Token] = struct{}{}
		sc.indexed++
	}

	if sc.indexed > sc.pruneAt {
		sc.pruneLocked()
	}
	return nil
}

func (sc *sessionCache) get(token string, session *model.Session) error {
	return sc.cache.Get(token, session)
}

// clearUser removes every cached session of userID and returns how many
// tokens were indexed for the user. That count can include tokens the cache
// had already evicted.
func (sc *sessionCache) clearUser(userID string) (int, error) {
	sc.mut.Lock()
	defer sc.mut.Unlock()

	tokens, ok := sc.byUser[userID]
	if !ok {
		return 0, nil
	}

	keys := slices.Collect(maps.Keys(tokens))
	if err := sc.cache.RemoveMulti(keys); err != nil {
		return 0, err
	}

	delete(sc.byUser, userID)
	sc.indexed -= len(keys)
	return len(keys), nil
}

func (sc *sessionCache) purge() error {
	sc.mut.Lock()
	defer sc.mut.Unlock()

	sc.byUser = make(map[string]map[string]struct{})
	sc.indexed = 0
	sc.pruneAt = sc.maxIndexed
	return sc.cache.Purge()
}

// pruneLocked drops index entries whose token is no longer a key in the
// cache. Scan returns keys without decoding values, so this is one pass over
// the key space. Because pruneAt is then at least twice the remaining index
// size, the cost of a prune is spread over at least as many adds as there
// are live tokens.
func (sc *sessionCache) pruneLocked() {
	defer func() {
		sc.pruneAt = max(sc.maxIndexed, 2*sc.indexed)
	}()

	live, err := sc.liveTokens()
	if err != nil {
		// Keep the index as it is: an oversized index is only a memory cost,
		// while a pruned one that misses a live token would leave a stale
		// session cached.
		return
	}

	for userID, tokens := range sc.byUser {
		for token := range tokens {
			if _, ok := live[token]; !ok {
				delete(tokens, token)
				sc.indexed--
			}
		}
		if len(tokens) == 0 {
			delete(sc.byUser, userID)
		}
	}
}

// liveTokens returns the set of tokens currently cached.
func (sc *sessionCache) liveTokens() (map[string]struct{}, error) {
	live := make(map[string]struct{})
	err := sc.cache.Scan(func(keys []string) error {
		for _, k := range keys {
			live[k] = struct{}{}
		}
		return nil
	})
	return live, err
}
