// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package providertest

import (
	"context"
	"fmt"
	"testing"

	"github.com/jonboulle/clockwork"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/authprovider"
)

func TestFakeAuthProviderContract(t *testing.T) {
	RunContractSuite(t, FakeHarness())
}

func TestFakeAuthProvider(t *testing.T) {
	clock := clockwork.NewFakeClockAt(Epoch)

	t.Run("reports provider MFA", func(t *testing.T) {
		p, err := NewFakeAuthProvider(*FakeHarness().Settings("fake").(*FakeSettings), clock)
		require.NoError(t, err)
		res, err := p.SignIn(context.Background(), FakeInput{Audience: "fake", Subject: "bob", Secret: "pw2"})
		require.NoError(t, err)
		assert.True(t, res.MFAUsed)
		assert.Equal(t, authprovider.MFAMethodProvider, res.MFAMethod)
		assert.NoError(t, res.Check(p))
	})

	t.Run("an outage fails sign-in and the connection test", func(t *testing.T) {
		outage := fmt.Errorf("%w: idp down", authprovider.ErrUnavailable)
		p, err := NewFakeAuthProvider(FakeSettings{ID: "down", Err: outage}, clock)
		require.NoError(t, err)
		res, err := p.SignIn(context.Background(), FakeInput{Audience: "down"})
		assert.ErrorIs(t, err, authprovider.ErrUnavailable)
		assert.Nil(t, res)
		assert.ErrorIs(t, p.TestConnection(context.Background()), authprovider.ErrUnavailable)
	})

	t.Run("certificates are copies", func(t *testing.T) {
		p, err := NewFakeAuthProvider(*FakeHarness().Settings("fake").(*FakeSettings), clock)
		require.NoError(t, err)
		certs, err := p.Certificates()
		require.NoError(t, err)
		certs[0].Name = ""
		again, err := p.Certificates()
		require.NoError(t, err)
		assert.Equal(t, "idp", again[0].Name)
	})

	t.Run("the harness rejects another provider type", func(t *testing.T) {
		_, err := FakeHarness().SignIn(context.Background(), other{}, FakeInput{})
		assert.Error(t, err)
	})
}

type other struct{ authprovider.Provider }
