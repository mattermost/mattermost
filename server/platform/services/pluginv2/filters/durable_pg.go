// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
)

// PGFilterPersistence persists HookFilterEntry rows in the PostgreSQL
// plugin_hook_filters table (migration 000254) so dynamic filters survive Core restarts.
type PGFilterPersistence struct {
	db *sql.DB
}

func NewPGFilterPersistence(db *sql.DB) *PGFilterPersistence {
	return &PGFilterPersistence{db: db}
}

// Save upserts a single HookFilterEntry into plugin_hook_filters.
func (p *PGFilterPersistence) Save(ctx context.Context, entry *HookFilterEntry) error {
	if p == nil || p.db == nil || entry == nil {
		return nil
	}
	ids := make([]string, 0, len(entry.DynamicIDs))
	for id := range entry.DynamicIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = p.db.ExecContext(ctx, `
		INSERT INTO plugin_hook_filters (plugin_id, hook_name, revision, channel_ids, fail_policy, active, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		ON CONFLICT (plugin_id, hook_name) DO UPDATE SET
			revision    = EXCLUDED.revision,
			channel_ids = EXCLUDED.channel_ids,
			fail_policy = EXCLUDED.fail_policy,
			active      = EXCLUDED.active,
			updated_at  = now()`,
		entry.PluginID, entry.HookName, entry.Revision, idsJSON, string(entry.FailPolicy), entry.Active,
	)
	return err
}

// DeleteForPlugin removes all persisted filter rows for pluginID.
func (p *PGFilterPersistence) DeleteForPlugin(ctx context.Context, pluginID string) error {
	if p == nil || p.db == nil {
		return nil
	}
	_, err := p.db.ExecContext(ctx, `DELETE FROM plugin_hook_filters WHERE plugin_id = $1`, pluginID)
	return err
}

// LoadAll reads all persisted rows from plugin_hook_filters and applies them into store.
func (p *PGFilterPersistence) LoadAll(ctx context.Context, store *FilterStore) (int, error) {
	if p == nil || p.db == nil || store == nil {
		return 0, nil
	}
	rows, err := p.db.QueryContext(ctx, `
		SELECT plugin_id, hook_name, revision, channel_ids, fail_policy, active
		FROM plugin_hook_filters`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			pluginID, hookName, failPolicy string
			revision                       int64
			idsJSON                        []byte
			active                         bool
		)
		if err := rows.Scan(&pluginID, &hookName, &revision, &idsJSON, &failPolicy, &active); err != nil {
			return count, err
		}
		var ids []string
		_ = json.Unmarshal(idsJSON, &ids)
		idSet := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			idSet[id] = struct{}{}
		}
		store.ApplyReplicatedEntry(HookFilterEntry{
			PluginID:   pluginID,
			HookName:   hookName,
			Revision:   revision,
			Active:     active,
			UseDynamic: true,
			DynamicIDs: idSet,
			FailPolicy: FailPolicy(failPolicy),
		})
		count++
	}
	return count, rows.Err()
}
