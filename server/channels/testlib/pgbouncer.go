// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package testlib

import (
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// PgBouncerDataSource points dataSource at the PgBouncer in TEST_PGBOUNCER_ADDR (host:port),
// and skips the test when that is not set.
func PgBouncerDataSource(t *testing.T, dataSource string, binaryParameters bool) string {
	t.Helper()

	addr := os.Getenv("TEST_PGBOUNCER_ADDR")
	if addr == "" {
		t.Skip("TEST_PGBOUNCER_ADDR is not set")
	}

	u, err := url.Parse(dataSource)
	require.NoError(t, err)
	u.Host = addr
	query := u.Query()
	query.Set("binary_parameters", map[bool]string{true: "yes", false: "no"}[binaryParameters])
	u.RawQuery = query.Encode()
	return u.String()
}
