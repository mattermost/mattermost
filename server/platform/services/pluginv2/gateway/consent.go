// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrConsentRequired         = errors.New("pluginv2/gateway: admin Critical consent required for Mode 2 legacy-full plugin")
	ErrSharedDBConsentRequired = errors.New("pluginv2/gateway: explicit admin consent required for legacySharedDBOptIn")
)

// ConsentRecord records admin approval for a Mode 2 plugin's Critical permissions.
type ConsentRecord struct {
	PluginID            string
	ApprovedByUserID    string
	ApprovedAt          time.Time
	LegacyFullApproved  bool
	LegacySharedDBOptIn bool
}

// ConsentStore tracks Mode 2 Critical consent approvals.
// Phase B implements the minimal Critical consent gate for Mode 2 legacy-full;
// Phase C expands this to full granular scope grants.
type ConsentStore interface {
	Approve(rec ConsentRecord) error
	Revoke(pluginID string) error
	Check(pluginID string, needsSharedDB bool) error
}

// MemoryConsentStore is a thread-safe in-memory ConsentStore.
type MemoryConsentStore struct {
	mu      sync.RWMutex
	records map[string]ConsentRecord
}

func NewMemoryConsentStore() *MemoryConsentStore {
	return &MemoryConsentStore{
		records: make(map[string]ConsentRecord),
	}
}

func (s *MemoryConsentStore) Approve(rec ConsentRecord) error {
	if rec.PluginID == "" {
		return errors.New("pluginv2/gateway: plugin_id is required")
	}
	if rec.ApprovedAt.IsZero() {
		rec.ApprovedAt = time.Now().UTC()
	}
	s.mu.Lock()
	s.records[rec.PluginID] = rec
	s.mu.Unlock()
	return nil
}

func (s *MemoryConsentStore) Revoke(pluginID string) error {
	s.mu.Lock()
	delete(s.records, pluginID)
	s.mu.Unlock()
	return nil
}

func (s *MemoryConsentStore) Check(pluginID string, needsSharedDB bool) error {
	s.mu.RLock()
	rec, ok := s.records[pluginID]
	s.mu.RUnlock()

	if !ok || !rec.LegacyFullApproved {
		return ErrConsentRequired
	}
	if needsSharedDB && !rec.LegacySharedDBOptIn {
		return ErrSharedDBConsentRequired
	}
	return nil
}
