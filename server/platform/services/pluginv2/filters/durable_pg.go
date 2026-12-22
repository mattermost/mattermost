// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// PGFilterPersistence persists HookFilterEntry rows in the PostgreSQL
// plugin_hook_filters table (migration 000254) so dynamic filters survive Core restarts.
type PGFilterPersistence struct {
	db *sql.DB
}

func NewPGFilterPersistence(db *sql.DB) *PGFilterPersistence {
	return &PGFilterPersistence{db: db}
}

// Save stores entry unless a newer revision is stored already.
func (p *PGFilterPersistence) Save(ctx context.Context, entry *HookFilterEntry) error {
	ids, err := json.Marshal(slices.AppendSeq([]string{}, maps.Keys(entry.DynamicIDs)))
	if err != nil {
		return err
	}
	dynamic, err := json.Marshal(entry.DynamicFilter)
	if err != nil {
		return err
	}
	static, err := json.Marshal(entry.Static)
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, `
		INSERT INTO plugin_hook_filters (plugin_id, hook_name, revision, channel_ids, dynamic_filter, static_filter,
			use_dynamic, fail_policy, suspended, privileged, is_auth_hook, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
		ON CONFLICT (plugin_id, hook_name) DO UPDATE SET
			revision       = EXCLUDED.revision,
			channel_ids    = EXCLUDED.channel_ids,
			dynamic_filter = EXCLUDED.dynamic_filter,
			static_filter  = EXCLUDED.static_filter,
			use_dynamic    = EXCLUDED.use_dynamic,
			fail_policy    = EXCLUDED.fail_policy,
			suspended      = EXCLUDED.suspended,
			privileged     = EXCLUDED.privileged,
			is_auth_hook   = EXCLUDED.is_auth_hook,
			updated_at     = now()
		WHERE plugin_hook_filters.revision <= EXCLUDED.revision`,
		entry.PluginID, entry.HookName, entry.Revision, ids, dynamic, static, entry.UseDynamic,
		string(entry.FailPolicy), entry.Suspended, entry.Privileged, entry.IsAuthHook,
	)
	return err
}

// DeleteForPlugin removes all persisted filter rows for pluginID.
func (p *PGFilterPersistence) DeleteForPlugin(ctx context.Context, pluginID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM plugin_hook_filters WHERE plugin_id = $1`, pluginID)
	return err
}

// LoadAll applies every stored entry to store; enabled tells whether an entry's plugin is enabled.
// A row it cannot read is an error, because skipping a fail-closed filter would let through what it
// should block.
func (p *PGFilterPersistence) LoadAll(ctx context.Context, store *FilterStore, enabled func(pluginID string) bool) error {
	rows, err := p.db.QueryContext(ctx, `
		SELECT plugin_id, hook_name, revision, channel_ids, dynamic_filter, static_filter,
			use_dynamic, fail_policy, suspended, privileged, is_auth_hook
		FROM plugin_hook_filters`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var e HookFilterEntry
		var idsJSON, dynamic, static []byte
		if err := rows.Scan(&e.PluginID, &e.HookName, &e.Revision, &idsJSON, &dynamic, &static,
			&e.UseDynamic, &e.FailPolicy, &e.Suspended, &e.Privileged, &e.IsAuthHook); err != nil {
			return err
		}
		var ids []string
		if err := errors.Join(json.Unmarshal(idsJSON, &ids), json.Unmarshal(dynamic, &e.DynamicFilter), json.Unmarshal(static, &e.Static)); err != nil {
			return fmt.Errorf("filters: read the stored %s filter of %s: %w", e.HookName, e.PluginID, err)
		}
		e.DynamicIDs = make(map[string]struct{}, len(ids))
		for _, id := range ids {
			e.DynamicIDs[id] = struct{}{}
		}
		e.Active = enabled(e.PluginID)
		store.ApplyReplicatedEntry(e)
	}
	return rows.Err()
}
