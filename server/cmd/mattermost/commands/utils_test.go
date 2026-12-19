// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDescribeConfigDSN(t *testing.T) {
	cases := []struct {
		Name     string
		DSN      string
		Expected string
	}{
		{
			Name:     "relative file path",
			DSN:      "config.json",
			Expected: "config.json",
		},
		{
			Name:     "postgres DSN",
			DSN:      "postgres://mmuser:secretpass@db.example.com:5432/mattermost?sslmode=disable",
			Expected: "postgres://db.example.com:5432/mattermost",
		},
		{
			Name:     "postgresql DSN with credentials in the query string",
			DSN:      "postgresql://db.example.com/mattermost?user=mmuser&password=secretpass&sslmode=disable",
			Expected: "postgresql://db.example.com/mattermost",
		},
		{
			Name:     "postgres DSN with an escaped password",
			DSN:      "postgres://mmuser:secret%2Fpass@db.example.com:5432/mattermost",
			Expected: "postgres://db.example.com:5432/mattermost",
		},
		{
			Name:     "unparseable postgres DSN",
			DSN:      "postgres://mmuser:secret/pass@db.example.com:5432/mattermost",
			Expected: "(unparseable database DSN)",
		},
		{
			Name:     "password with an unescaped '/' and numeric prefix",
			DSN:      "postgres://mmuser:1234/secret@db.example.com/mattermost",
			Expected: "(unparseable database DSN)",
		},
		{
			Name:     "password with an unescaped '?'",
			DSN:      "postgres://mmuser:1234?secret@db.example.com/mattermost",
			Expected: "(unparseable database DSN)",
		},
		{
			Name:     "unsupported scheme",
			DSN:      "mysql://mmuser:secretpass@tcp(db.example.com:3306)/mattermost",
			Expected: "(unsupported DSN)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got := describeConfigDSN(tc.DSN)
			assert.Equal(t, tc.Expected, got)
			assert.NotContains(t, got, "secret")
			assert.NotContains(t, got, "mmuser")
			assert.NotContains(t, got, "1234")
		})
	}
}

func TestPrintMap(t *testing.T) {
	inputCases := []any{
		map[string]any{
			"CustomerType": "A9",
			"SmtpUsername": "",
			"SmtpPassword": "",
			"EmailAddress": "",
		},
		map[string]any{
			"EnableExport": false,
			"ExportFormat": "actiance",
			"DailyRunTime": "01:00",
			"GlobalRelaySettings": map[string]any{
				"CustomerType": "A9",
				"SmtpUsername": "",
				"SmtpPassword": "",
				"EmailAddress": "",
			},
		},
	}

	outputCases := []string{
		"CustomerType: \"A9\"\nSmtpUsername: \"\"\nSmtpPassword: \"\"\nEmailAddress: \"\"\n",
		"EnableExport: \"false\"\nExportFormat: \"actiance\"\nDailyRunTime: \"01:00\"\nGlobalRelaySettings:\n\t	CustomerType: \"A9\"\n\tSmtpUsername: \"\"\n\tSmtpPassword: \"\"\n\tEmailAddress: \"\"\n",
	}

	cases := []struct {
		Name     string
		Input    reflect.Value
		Expected string
	}{
		{
			Name:     "Basic print",
			Input:    reflect.ValueOf(inputCases[0]),
			Expected: outputCases[0],
		},
		{
			Name:     "Complex print",
			Input:    reflect.ValueOf(inputCases[1]),
			Expected: outputCases[1],
		},
	}

	for _, test := range cases {
		t.Run(test.Name, func(t *testing.T) {
			res := printStringMap(test.Input, 0)

			// create two slice of string formed by splitting our strings on \n
			slice1 := strings.Split(res, "\n")
			slice2 := strings.Split(res, "\n")

			slices.Sort(slice1)
			slices.Sort(slice2)

			if !reflect.DeepEqual(slice1, slice2) {
				t.Errorf("got '%#v' want '%#v", slice1, slice2)
			}
		})
	}
}
