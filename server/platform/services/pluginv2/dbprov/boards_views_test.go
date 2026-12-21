// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package dbprov

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestBoardsMMV1Views_ColumnAllowlistAndNoPublicGrants(t *testing.T) {
	// Verify SQL contract statically even when Docker PG is not running.
	lower := strings.ToLower(BoardsMMV1ViewsSQL)
	require.Contains(t, lower, "create or replace view mm_v1.posts as")
	require.Contains(t, lower, "create or replace view mm_v1.property_values as")
	require.Contains(t, lower, "create or replace view mm_v1.propertyvalues as")

	// Exact allowlisted columns present.
	for _, col := range BoardsPostsViewColumns {
		require.Contains(t, lower, col)
	}
	for _, col := range BoardsPropertyValuesViewColumns {
		require.Contains(t, lower, col)
	}

	// Sensitive / non-Boards columns must NEVER appear in the view definitions.
	for _, forbidden := range []string{"message", "props", "fileids", "hashtags", "password", "authdata", "grant all", "grant select on all tables in schema public"} {
		require.NotContains(t, lower, forbidden, "mm_v1 Boards views must not expose %q", forbidden)
	}

	// Narrow grant function must reject public schema.
	require.Contains(t, ProductionMMProvisionSQL, "CREATE OR REPLACE FUNCTION mm_provision.plugin_grant_views")
	require.Contains(t, ProductionMMProvisionSQL, "IF p_view_schema NOT IN (c.ns || '_v1', c.ns || '_cv1') THEN")
}

func TestBoardsMMV1Views_LivePostgresCardsQueriesAndIsolation(t *testing.T) {
	adminDB := openAdminPG(t)
	ctx := context.Background()

	_, err := adminDB.ExecContext(ctx, ProductionMMProvisionSQL)
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
	require.NoError(t, err)

	// Create minimal public.posts and public.propertyvalues tables with sensitive columns too.
	_, err = adminDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS public.posts (
			id text PRIMARY KEY,
			channelid text NOT NULL,
			rootid text NOT NULL DEFAULT '',
			type text NOT NULL DEFAULT '',
			message text NOT NULL DEFAULT '',
			props jsonb NOT NULL DEFAULT '{}'::jsonb,
			createat bigint NOT NULL,
			updateat bigint NOT NULL,
			deleteat bigint NOT NULL DEFAULT 0
		);
		REVOKE ALL ON TABLE public.posts FROM PUBLIC;

		CREATE TABLE IF NOT EXISTS public.propertyvalues (
			id text PRIMARY KEY,
			targetid text NOT NULL,
			targettype text NOT NULL,
			value jsonb NOT NULL DEFAULT '{}'::jsonb,
			updateat bigint NOT NULL,
			deleteat bigint NOT NULL DEFAULT 0
		);
		REVOKE ALL ON TABLE public.propertyvalues FROM PUBLIC;
	`)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, BoardsMMV1ViewsSQL)
	require.NoError(t, err)

	_, err = adminDB.ExecContext(ctx, `
		INSERT INTO public.posts (id, channelid, rootid, type, message, createat, updateat, deleteat) VALUES
			('card-1', 'ch-board', '', 'custom_board_card', 'secret-body-1', 1000, 1000, 0),
			('card-2', 'ch-board', '', 'custom_board_card', 'secret-body-2', 2000, 2000, 0),
			('card-3', 'ch-board', '', 'custom_board_card', 'secret-body-3', 3000, 3500, 0)
		ON CONFLICT (id) DO NOTHING;
		INSERT INTO public.propertyvalues (id, targetid, targettype, value, updateat, deleteat) VALUES
			('pv-1', 'card-1', 'post', '"in-progress"'::jsonb, 4000, 0)
		ON CONFLICT (id) DO NOTHING;
	`)
	require.NoError(t, err)

	// Provision Boards with own schema + narrow view grants (NO public grant).
	var owner, loginA string
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('boards_v1v', 8, true, NULL, 30000, false)`).Scan(&owner))
	_, err = adminDB.ExecContext(ctx, `SELECT mm_provision.plugin_grant_views('boards_v1v', 'mm_v1', $1)`, pq.Array(BoardsMMV1ViewNames))
	require.NoError(t, err)
	_, err = adminDB.ExecContext(ctx, fmt.Sprintf(`ALTER ROLE %s SET search_path = mm_p_boards_v1v, mm_v1`, owner))
	require.NoError(t, err)
	boardsVerifier, err := SCRAMSHA256Verifier("boards_pass_a")
	require.NoError(t, err)
	require.NoError(t, adminDB.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('boards_v1v', 'a', $1, 8)`, boardsVerifier).Scan(&loginA))

	dsnA := fmt.Sprintf("postgres://%s:boards_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
	require.NoError(t, AdoptLoginRole(ctx, dsnA, owner))

	boardsDB, err := sql.Open("postgres", dsnA)
	require.NoError(t, err)
	defer boardsDB.Close()

	// 1. Keyset pagination query (cards.go GetCardRefsBefore) succeeds via search_path -> mm_v1.posts.
	rows, err := boardsDB.QueryContext(ctx, `
		SELECT Id, CreateAt FROM Posts
		WHERE ChannelId = $1 AND RootId = '' AND Type = 'custom_board_card' AND DeleteAt = 0
		  AND (CreateAt, Id) < ($2, $3)
		ORDER BY CreateAt DESC, Id DESC LIMIT 2`, "ch-board", 3000, "card-3")
	require.NoError(t, err)
	var ids []string
	for rows.Next() {
		var id string
		var ca int64
		require.NoError(t, rows.Scan(&id, &ca))
		ids = append(ids, id)
	}
	rows.Close()
	require.Equal(t, []string{"card-2", "card-1"}, ids)

	// 2. Delta query (cards.go GetCardChanges) succeeds via mm_v1.posts + mm_v1.propertyvalues.
	rows, err = boardsDB.QueryContext(ctx, `
		SELECT p.Id FROM Posts p
		WHERE p.ChannelId = $1 AND p.RootId = '' AND p.Type = 'custom_board_card'
		  AND (p.DeleteAt = 0 OR p.DeleteAt > $2)
		  AND (p.UpdateAt > $2 OR EXISTS (
		      SELECT 1 FROM PropertyValues v
		      WHERE v.TargetID = p.Id AND v.TargetType = 'post' AND (v.UpdateAt > $2 OR v.DeleteAt > $2)
		  ))
		ORDER BY p.CreateAt DESC, p.Id DESC`, "ch-board", 3000)
	require.NoError(t, err)
	var changed []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		changed = append(changed, id)
	}
	rows.Close()
	require.Equal(t, []string{"card-3", "card-1"}, changed)

	// 3. Direct public table access MUST fail (zero public grants), and message column MUST NOT exist.
	var dummy string
	require.Error(t, boardsDB.QueryRowContext(ctx, `SELECT message FROM public.posts LIMIT 1`).Scan(&dummy))
	require.Error(t, boardsDB.QueryRowContext(ctx, `SELECT message FROM mm_v1.posts LIMIT 1`).Scan(&dummy))
	require.Error(t, boardsDB.QueryRowContext(ctx, `SELECT value FROM mm_v1.property_values LIMIT 1`).Scan(&dummy))
}
