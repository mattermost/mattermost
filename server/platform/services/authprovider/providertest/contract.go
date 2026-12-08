// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package providertest is the contract every sign-in provider type must pass.
// It runs without a network, against recorded provider answers that the
// type's harness supplies.
package providertest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jonboulle/clockwork"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/authprovider"
)

// Epoch is the fake clock's start, so recorded tokens and certificates can
// be made valid for it.
var Epoch = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)

// Harness adapts one provider type to the contract.
type Harness struct {
	// Settings returns valid settings for an instance with this ID. Each
	// call returns a fresh value.
	Settings func(id string) any
	// Mutate changes settings in place, as a careless caller might after
	// building an instance.
	Mutate func(settings any)
	// New builds an instance from its settings and the clock.
	New func(settings any, clock clockwork.Clock) (authprovider.Provider, error)
	// SignIn runs one sign-in through the type's own flow.
	SignIn func(ctx context.Context, p authprovider.Provider, input any) (*authprovider.Result, error)
	// ValidInput is a recorded answer that signs a person in to p.
	ValidInput func(p authprovider.Provider) any
	// InvalidInputs are recorded answers p must refuse: bad credentials,
	// bad signatures, expired assertions, and the like.
	InvalidInputs func(p authprovider.Provider) map[string]any
}

// RunContractSuite checks the invariants every provider type shares.
func RunContractSuite(t *testing.T, h Harness) {
	t.Helper()

	newProvider := func(t *testing.T, id string, clock clockwork.Clock) authprovider.Provider {
		t.Helper()
		p, err := h.New(h.Settings(id), clock)
		require.NoError(t, err)
		require.NotNil(t, p)
		return p
	}

	t.Run("ID hygiene", func(t *testing.T) {
		p := newProvider(t, "contract_a", clockwork.NewFakeClockAt(Epoch))
		assert.Equal(t, "contract_a", p.ID())
		assert.True(t, authprovider.ValidID(p.ID()))
		assert.NotEmpty(t, p.Type())
		assert.NoError(t, p.Validate())
	})

	t.Run("settings that fail the check build no instance", func(t *testing.T) {
		p, err := h.New(h.Settings("Not A Valid ID"), clockwork.NewFakeClockAt(Epoch))
		assert.Error(t, err)
		assert.Nil(t, p)
	})

	t.Run("normalized result", func(t *testing.T) {
		clock := clockwork.NewFakeClockAt(Epoch)
		p := newProvider(t, "contract_a", clock)
		clock.Advance(time.Minute)
		res, err := h.SignIn(context.Background(), p, h.ValidInput(p))
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.NoError(t, res.Check(p))
		assert.True(t, res.SignedInAt.Equal(clock.Now()), "the sign-in time comes from the clock")
	})

	t.Run("fails closed", func(t *testing.T) {
		p := newProvider(t, "contract_a", clockwork.NewFakeClockAt(Epoch))
		for name, input := range h.InvalidInputs(p) {
			t.Run(name, func(t *testing.T) {
				res, err := h.SignIn(context.Background(), p, input)
				assert.Error(t, err)
				assert.Nil(t, res, "a refused sign-in returns no result")
			})
		}

		t.Run("canceled context", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			res, err := h.SignIn(ctx, p, h.ValidInput(p))
			assert.Error(t, err)
			assert.Nil(t, res)
		})
	})

	t.Run("settings are not shared after building", func(t *testing.T) {
		settings := h.Settings("contract_a")
		p, err := h.New(settings, clockwork.NewFakeClockAt(Epoch))
		require.NoError(t, err)
		h.Mutate(settings)
		assert.Equal(t, "contract_a", p.ID())
		res, err := h.SignIn(context.Background(), p, h.ValidInput(p))
		require.NoError(t, err)
		assert.NoError(t, res.Check(p))
	})

	t.Run("instances of one type share no state", func(t *testing.T) {
		clock := clockwork.NewFakeClockAt(Epoch)
		a := newProvider(t, "contract_a", clock)
		b := newProvider(t, "contract_b", clock)

		res, err := h.SignIn(context.Background(), b, h.ValidInput(a))
		assert.Error(t, err, "an answer for one instance is refused by another")
		assert.Nil(t, res)

		var wg sync.WaitGroup
		for range 8 {
			for _, p := range []authprovider.Provider{a, b} {
				wg.Go(func() {
					res, err := h.SignIn(context.Background(), p, h.ValidInput(p))
					if assert.NoError(t, err) {
						assert.Equal(t, p.ID(), res.ProviderID)
					}
				})
			}
		}
		wg.Wait()
	})

	t.Run("connection test and certificates", func(t *testing.T) {
		p := newProvider(t, "contract_a", clockwork.NewFakeClockAt(Epoch))
		assert.NoError(t, p.TestConnection(context.Background()))

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		assert.Error(t, p.TestConnection(ctx))

		certs, err := p.Certificates()
		require.NoError(t, err)
		for _, c := range certs {
			assert.NotEmpty(t, c.Name)
			assert.False(t, c.NotAfter.IsZero(), "certificate %s has no expiry", c.Name)
		}
	})
}
