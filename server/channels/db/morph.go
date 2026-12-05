// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mattermost/morph"
	"github.com/mattermost/morph/drivers"
	"github.com/mattermost/morph/sources"
)

// NewMorph creates a morph engine holding the database lock lockKey. Unlike
// morph.New, which retries forever, it fails if the lock cannot be acquired
// within lockTimeout.
func NewMorph(driver drivers.Driver, src sources.Source, lockKey string, lockTimeout time.Duration, opts ...morph.EngineOption) (*morph.Morph, error) {
	// morph keeps refreshing the lock with this context until the engine is
	// closed, so it must only be cancelled if acquisition times out.
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(lockTimeout, cancel)

	engine, err := morph.New(ctx, driver, src, append([]morph.EngineOption{morph.WithLock(lockKey)}, opts...)...)
	if timer.Stop() {
		return engine, err
	}

	if err == nil {
		// The lock was acquired just as the timer fired, so it is no longer refreshed.
		_ = engine.Close()
	} else if !errors.Is(err, context.Canceled) {
		return nil, err
	}

	return nil, fmt.Errorf("failed to acquire database migration lock %q within %s: check the preceding log lines for the underlying database error; a common cause is the database user lacking INSERT or UPDATE privileges on the %s table", lockKey, lockTimeout, drivers.MutexTableName)
}
