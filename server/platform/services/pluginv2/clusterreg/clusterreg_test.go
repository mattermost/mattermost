// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package clusterreg

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPluginCommandsRegistryCollisionsAndForceDisable(t *testing.T) {
	reg := NewPluginCommandsRegistry([]string{"help", "join"})

	// Built-in collision rejected.
	err := reg.Register(CommandSpec{PluginID: "com.plugin.a", Trigger: "/help"})
	require.ErrorIs(t, err, ErrBuiltinCommandCollision)

	// Valid registration + single-target lookup.
	require.NoError(t, reg.Register(CommandSpec{PluginID: "com.plugin.a", Trigger: "jira", TeamID: "t1"}))
	spec, ok := reg.Resolve("t1", "/jira")
	require.True(t, ok)
	require.Equal(t, "com.plugin.a", spec.PluginID)

	// Cross-plugin collision rejected.
	err = reg.Register(CommandSpec{PluginID: "com.plugin.b", Trigger: "jira", TeamID: "t1"})
	require.ErrorIs(t, err, ErrCommandCollision)

	// Non-owner unregister rejected.
	err = reg.Unregister("com.plugin.b", "t1", "jira")
	require.ErrorIs(t, err, ErrCommandNotOwned)

	// Force-disable clears all commands for the plugin even without pod cooperation.
	require.Equal(t, 1, reg.ClearForPlugin("com.plugin.a"))
	_, ok = reg.Resolve("t1", "jira")
	require.False(t, ok)
}

func TestEntityLookupLexicalOrderAndOpenFallthrough(t *testing.T) {
	reg := NewEntityLookupRegistry(50 * time.Millisecond)

	var order []string
	// Registered out of lexical order; must execute a -> b -> c.
	reg.Register("com.plugin.c", func(_ context.Context, ref string) (*EntityCard, error) {
		order = append(order, "c")
		return &EntityCard{Title: "resolved-by-c", URL: ref}, nil
	})
	reg.Register("com.plugin.a", func(ctx context.Context, _ string) (*EntityCard, error) {
		order = append(order, "a")
		// Simulate hung plugin exceeding timeout -> must fall through open.
		<-ctx.Done()
		return nil, ctx.Err()
	})
	reg.Register("com.plugin.b", func(_ context.Context, _ string) (*EntityCard, error) {
		order = append(order, "b")
		return nil, errors.New("transient error")
	})

	card := reg.Lookup(context.Background(), "https://github.com/mattermost/mattermost/issues/1")
	require.NotNil(t, card)
	require.Equal(t, "com.plugin.c", card.PluginID)
	require.Equal(t, "resolved-by-c", card.Title)
	require.Equal(t, []string{"a", "b", "c"}, order)
}
