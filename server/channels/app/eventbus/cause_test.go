// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestCauseCodec(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0)}
	newCodec := func(key string) *hmacCauseCodec {
		codec, err := newHMACCauseCodec(func() []byte { return []byte(key) }, clock.Now)
		require.NoError(t, err)
		return codec
	}
	codec := newCodec("key")
	claims := causeClaims{
		Kind: causeKindDelivery, ID: "id", TraceID: "trace", Hop: 3, PluginID: subscriberID, OriginUserID: "user", OriginBy: publisherID,
		ExpiresAt: clock.Now().Add(time.Hour).UnixMilli(), Path: []string{"a/b", "c>d/e"},
	}

	t.Run("round trips", func(t *testing.T) {
		cause, err := codec.mint(claims)
		require.NoError(t, err)
		got, err := codec.parse(cause)
		require.NoError(t, err)
		assert.Equal(t, claims, got)
	})

	t.Run("tokens name their version and key", func(t *testing.T) {
		cause, err := codec.mint(claims)
		require.NoError(t, err)
		parts := strings.Split(string(cause), ".")
		require.Len(t, parts, 4)
		assert.Equal(t, "v1", parts[0])
		assert.Equal(t, keyID([]byte("key")), parts[1])
		assert.NotEqual(t, keyID([]byte("other")), parts[1])

		parts[0] = "v2"
		_, err = codec.parse(model.EventCause(strings.Join(parts, ".")))
		require.ErrorIs(t, err, model.ErrEventCauseInvalid, "an unknown version is refused")
	})

	t.Run("a token signed on another node with the same key verifies", func(t *testing.T) {
		cause, err := newCodec("key").mint(claims)
		require.NoError(t, err)
		_, err = codec.parse(cause)
		require.NoError(t, err)
	})

	t.Run("a token signed with another key is refused", func(t *testing.T) {
		cause, err := newCodec("other").mint(claims)
		require.NoError(t, err)
		_, err = codec.parse(cause)
		require.ErrorIs(t, err, model.ErrEventCauseInvalid)
		assert.Contains(t, err.Error(), "another key")
	})

	t.Run("a tampered token is refused", func(t *testing.T) {
		forgedClaims := claims
		forgedClaims.Hop = 0
		forged, err := codec.mint(forgedClaims)
		require.NoError(t, err)
		cause, err := codec.mint(claims)
		require.NoError(t, err)
		forgedParts := strings.Split(string(forged), ".")
		parts := strings.Split(string(cause), ".")
		forgedParts[3] = parts[3]
		_, err = codec.parse(model.EventCause(strings.Join(forgedParts, ".")))
		require.ErrorIs(t, err, model.ErrEventCauseInvalid)
	})

	t.Run("an expired token is refused", func(t *testing.T) {
		cause, err := codec.mint(claims)
		require.NoError(t, err)
		clock.advance(2 * time.Hour)
		defer clock.advance(-2 * time.Hour)
		_, err = codec.parse(cause)
		require.ErrorIs(t, err, model.ErrEventCauseExpired)
		assert.Contains(t, err.Error(), "a/b -> c>d/e")
	})

	t.Run("garbage is refused", func(t *testing.T) {
		for _, garbage := range []model.EventCause{"garbage", ".", "a.b", "e30.e30", "v1...", "v1." + model.EventCause(keyID([]byte("key"))) + ".e30.e30"} {
			_, err := codec.parse(garbage)
			require.ErrorIs(t, err, model.ErrEventCauseInvalid, string(garbage))
		}
	})

	t.Run("nothing is minted or verified without a key", func(t *testing.T) {
		keyless := newCodec("")
		_, err := keyless.mint(claims)
		require.ErrorIs(t, err, model.ErrEventCauseKeyUnavailable)
		_, err = keyless.parse("x.y")
		require.ErrorIs(t, err, model.ErrEventCauseKeyUnavailable)
	})
}
