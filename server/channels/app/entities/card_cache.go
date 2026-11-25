// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package entities

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	maxCacheTTLSeconds = 24 * 60 * 60
	defaultCacheTTL    = 30 * time.Minute
)

func normalizeCache(mode string, ttlSeconds int) (string, time.Duration, error) {
	switch mode {
	case "", model.EntityCacheNone:
		return model.EntityCacheNone, 0, nil
	case model.EntityCacheShared, model.EntityCacheUser:
	default:
		return "", 0, fmt.Errorf("cache is not allowed")
	}
	if ttlSeconds < 0 || ttlSeconds > maxCacheTTLSeconds {
		return "", 0, fmt.Errorf("cache ttl is not allowed")
	}
	ttl := cmp.Or(time.Duration(ttlSeconds)*time.Second, defaultCacheTTL)
	return mode, ttl, nil
}

// CardCacheKey is the storage key for a provider card. The boolean is false
// when the provider asked not to cache, or when a per-user card has no reader.
func CardCacheKey(providerID, mode, typeID, value, userID, postID string, createAt int64) (string, bool) {
	return CardCacheKeyWithRevision(providerID, mode, typeID, value, userID, postID, createAt, "")
}

// CardCacheKeyWithRevision adds postRev to the key so an edit to the post or its
// files makes earlier cached cards unreachable.
func CardCacheKeyWithRevision(providerID, mode, typeID, value, userID, postID string, createAt int64, postRev string) (string, bool) {
	revision := ProviderGeneration()
	switch mode {
	case model.EntityCacheShared:
		return cacheDigest(revision, providerID, typeID, value, postID, fmt.Sprint(createAt), postRev), true
	case model.EntityCacheUser:
		if userID == "" {
			return "", false
		}
		return cacheDigest(revision, providerID, typeID, value, userID, postID, fmt.Sprint(createAt), postRev), true
	default:
		return "", false
	}
}

func cacheDigest(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		fmt.Fprintf(h, "%s\n", part)
	}
	return hex.EncodeToString(h.Sum(nil))
}
