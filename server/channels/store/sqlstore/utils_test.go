// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"regexp"
	"testing"

	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/require"
)

func TestNeutralizeNonWordHyphens(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{"compound word kept", "t-shirt", "t-shirt"},
		{"multiple hyphens kept", "a-b-c", "a-b-c"},
		{"digits kept", "covid-19", "covid-19"},
		{"unicode letters kept", "café-au-lait", "café-au-lait"},
		{"NFD combining mark before hyphen kept", "café-au-lait", "café-au-lait"},
		{"leading hyphen neutralized", "-5", " 5"},
		{"trailing hyphen neutralized", "foo-", "foo "},
		{"standalone hyphen neutralized", "-", " "},
		{"hyphen between spaces neutralized", "a - b", "a   b"},
		{"repeated bare hyphens neutralized", "--", "  "},
		{"empty string", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, neutralizeNonWordHyphens(tc.input))
		})
	}
}

func TestExpandNumericTerms(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{"bare number", "12345", "(12345|-12345)"},
		{"wildcard number", "12345:* ", "(12345:*|-12345:*)"},
		{"several terms", "flight 12345 678", "flight (12345|-12345) (678|-678)"},
		{"number inside a quoted phrase", `"flight 12345" 678`, `"flight 12345" (678|-678)`},
		{"number after a quoted phrase", `"12345 flight" 12345`, `"12345 flight" (12345|-12345)`},
		{"single quoted number", `"12345"`, `"12345"`},
		{"hyphenated term", "flight-12345", "flight-12345"},
		{"leading symbol", "$12345", "$12345"},
		{"leading hash", "#12345", "#12345"},
		{"no digits", "flight today", "flight today"},
		{"empty string", "", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, expandNumericTerms(tc.input))
		})
	}
}

func TestChunkSlice(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	t.Run("empty slice returns nil", func(t *testing.T) {
		result := chunkSlice([]int{}, 5, defaultMaxInsertParams)
		require.Nil(t, result)
	})

	t.Run("under limit returns single chunk", func(t *testing.T) {
		items := []int{1, 2, 3}
		result := chunkSlice(items, 15, defaultMaxInsertParams) // 3*15=45 params, well under 50k
		require.Len(t, result, 1)
		require.Equal(t, items, result[0])
	})

	t.Run("exact boundary returns single chunk", func(t *testing.T) {
		n := defaultMaxInsertParams / 10 // exactly at limit with 10 cols
		items := make([]int, n)
		result := chunkSlice(items, 10, defaultMaxInsertParams)
		require.Len(t, result, 1)
		require.Len(t, result[0], n)
	})

	t.Run("over limit splits into chunks", func(t *testing.T) {
		n := defaultMaxInsertParams/10 + 1 // one over
		items := make([]int, n)
		result := chunkSlice(items, 10, defaultMaxInsertParams)
		require.Len(t, result, 2)
		require.Len(t, result[0], defaultMaxInsertParams/10)
		require.Len(t, result[1], 1)
	})

	t.Run("remainder is handled correctly", func(t *testing.T) {
		chunkSize := defaultMaxInsertParams / 15 // 3333
		n := chunkSize*2 + 100                   // two full chunks + 100 remainder
		items := make([]int, n)
		result := chunkSlice(items, 15, defaultMaxInsertParams)
		require.Len(t, result, 3)
		require.Len(t, result[0], chunkSize)
		require.Len(t, result[1], chunkSize)
		require.Len(t, result[2], 100)
	})

	t.Run("columnsPerRow > maxParams panics", func(t *testing.T) {
		require.Panics(t, func() {
			chunkSlice([]int{1}, defaultMaxInsertParams+1, defaultMaxInsertParams)
		})
	})

	t.Run("columnsPerRow <= 0 panics", func(t *testing.T) {
		require.Panics(t, func() {
			chunkSlice([]int{1}, 0, defaultMaxInsertParams)
		})
		require.Panics(t, func() {
			chunkSlice([]int{1}, -1, defaultMaxInsertParams)
		})
	})

	t.Run("maxParams <= 0 panics", func(t *testing.T) {
		require.Panics(t, func() {
			chunkSlice([]int{1}, 1, 0)
		})
	})
}

func TestMapStringsToQueryParams(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	t.Run("one item", func(t *testing.T) {
		input := []string{"apple"}

		keys, params := MapStringsToQueryParams(input, "Fruit")

		require.Len(t, params, 1, "returned incorrect params", params)
		require.Equal(t, "apple", params["Fruit0"], "returned incorrect params", params)
		require.Equal(t, "(:Fruit0)", keys, "returned incorrect query", keys)
	})

	t.Run("multiple items", func(t *testing.T) {
		input := []string{"carrot", "tomato", "potato"}

		keys, params := MapStringsToQueryParams(input, "Vegetable")

		require.Len(t, params, 3, "returned incorrect params", params)
		require.Equal(t, "carrot", params["Vegetable0"], "returned incorrect params", params)
		require.Equal(t, "tomato", params["Vegetable1"], "returned incorrect params", params)
		require.Equal(t, "potato", params["Vegetable2"], "returned incorrect params", params)
		require.Equal(t, "(:Vegetable0,:Vegetable1,:Vegetable2)", keys, "returned incorrect query", keys)
	})
}

var (
	keys   string
	params map[string]any
)

func BenchmarkMapStringsToQueryParams(b *testing.B) {
	b.Run("one item", func(b *testing.B) {
		input := []string{"apple"}
		for b.Loop() {
			keys, params = MapStringsToQueryParams(input, "Fruit")
		}
	})
	b.Run("multiple items", func(b *testing.B) {
		input := []string{"carrot", "tomato", "potato"}
		for b.Loop() {
			keys, params = MapStringsToQueryParams(input, "Vegetable")
		}
	})
}

func TestSanitizeSearchTerm(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	term := "test"
	result := sanitizeSearchTerm(term, "\\")
	require.Equal(t, result, term)

	term = "%%%"
	expected := "\\%\\%\\%"
	result = sanitizeSearchTerm(term, "\\")
	require.Equal(t, result, expected)

	term = "%\\%\\%"
	expected = "\\%\\%\\%"
	result = sanitizeSearchTerm(term, "\\")
	require.Equal(t, result, expected)

	term = "%_test_%"
	expected = "\\%\\_test\\_\\%"
	result = sanitizeSearchTerm(term, "\\")
	require.Equal(t, result, expected)

	term = "**test_%"
	expected = "test*_*%"
	result = sanitizeSearchTerm(term, "*")
	require.Equal(t, result, expected)
}

func TestTrimMentionPrefixes(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	tests := []struct {
		name  string
		terms string
		want  string
	}{
		{name: "empty", terms: "", want: ""},
		{name: "no mentions", terms: `deploy "release notes" job*`, want: `deploy "release notes" job*`},
		{name: "mention", terms: "@job", want: "job"},
		{name: "mentions among words", terms: "@job @channel review", want: "job channel review"},
		{name: "wildcard mention", terms: "@job*", want: "job*"},
		{name: "email address", terms: "foo@job.com", want: "foo@job.com"},
		{name: "quoted mention", terms: `"@job"`, want: `"@job"`},
		{name: "mention inside a quoted phrase", terms: `"hello @job" @job`, want: `"hello @job" job`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, trimMentionPrefixes(test.terms))
		})
	}
}

func TestSplitMentionSearchTerms(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	tests := []struct {
		name         string
		terms        string
		wantRest     string
		wantMentions []string
	}{
		{name: "empty", terms: "", wantRest: ""},
		{name: "no mentions", terms: `deploy "release notes" job*`, wantRest: `deploy "release notes" job*`},
		{name: "mention", terms: "@job", wantRest: "", wantMentions: []string{"@job"}},
		{name: "quoted mention", terms: `"@job"`, wantRest: "", wantMentions: []string{`"@job"`}},
		{name: "wildcard mention", terms: "@job*", wantRest: "", wantMentions: []string{"@job*"}},
		{name: "mentions among words", terms: `review "@job" now @jobs-bot`, wantRest: "review now", wantMentions: []string{`"@job"`, "@jobs-bot"}},
		{name: "mention inside a quoted phrase", terms: `"hello @job" deploy`, wantRest: `"hello @job" deploy`},
		{name: "email address", terms: "foo@job.com", wantRest: "foo@job.com"},
		{name: "lone @", terms: "@ deploy", wantRest: "@ deploy"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rest, mentions := splitMentionSearchTerms(test.terms)
			require.Equal(t, test.wantRest, rest)
			require.Equal(t, test.wantMentions, mentions)
		})
	}
}

func TestMentionTermPattern(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	tests := []struct {
		term       string
		matches    []string
		mismatches []string
	}{
		{
			term:       "@job",
			matches:    []string{"@job can you review this?", "Thanks @JOB.", "thanks @job...", "end.@job", "(@job)", "@job: done", "_@job_ please review", "__@job__", "@job_", "@job-"},
			mismatches: []string{"The job has completed", "two jobs failed", "Ask @jobs-bot", "ping @job.smith", "ping @job_x", "mail foo@job.com", "x_@job"},
		},
		{
			term:       `"@job"`,
			matches:    []string{"@job can you review this?"},
			mismatches: []string{"The job has completed"},
		},
		{
			term:       "@job.smith",
			matches:    []string{"ping @job.smith", "ping @job.smith."},
			mismatches: []string{"ping @job", "ping @jobxsmith", "ping @job.smithers"},
		},
		{
			term:       "@job*",
			matches:    []string{"ping @job", "ping @jobs-bot", "ping @job.smith", "ping @job_x"},
			mismatches: []string{"The job has completed", "mail foo@job.com"},
		},
		{
			term:       "@a+b(c)",
			matches:    []string{"ping @a+b(c)"},
			mismatches: []string{"ping @aab", "ping @a+bc"},
		},
	}
	for _, test := range tests {
		t.Run(test.term, func(t *testing.T) {
			pattern := regexp.MustCompile("(?i)" + mentionTermPattern(test.term))
			for _, message := range test.matches {
				require.True(t, pattern.MatchString(message), message)
			}
			for _, message := range test.mismatches {
				require.False(t, pattern.MatchString(message), message)
			}
		})
	}
}

func TestRemoveNonAlphaNumericUnquotedTerms(t *testing.T) {
	if enableFullyParallelTests {
		t.Parallel()
	}

	const (
		sep           = " "
		chineseHello  = "你好"
		japaneseHello = "こんにちは"
	)
	tests := []struct {
		term string
		want string
		name string
	}{
		{term: "", want: "", name: "empty"},
		{term: "h", want: "h", name: "singleChar"},
		{term: "hello", want: "hello", name: "multiChar"},
		{term: `hel*lo "**" **& hello`, want: `hel*lo "**" hello`, name: "quoted_unquoted_english"},
		{term: japaneseHello + chineseHello, want: japaneseHello + chineseHello, name: "japanese_chinese"},
		{term: japaneseHello + ` "*" ` + chineseHello, want: japaneseHello + ` "*" ` + chineseHello, name: `quoted_japanese_and_chinese`},
		{term: japaneseHello + ` "*" &&* ` + chineseHello, want: japaneseHello + ` "*" ` + chineseHello, name: "quoted_unquoted_japanese_and_chinese"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := removeNonAlphaNumericUnquotedTerms(test.term, sep)
			require.Equal(t, test.want, got)
		})
	}
}

func TestScanRowsIntoMap(t *testing.T) {
	StoreTest(t, func(t *testing.T, rctx request.CTX, ss store.Store) {
		sqlStore := ss.(*SqlStore)

		t.Run("basic mapping", func(t *testing.T) {
			// Create a test table
			_, err := sqlStore.GetMaster().Exec(`
				CREATE TEMPORARY TABLE IF NOT EXISTS MapTest (
					id VARCHAR(50) PRIMARY KEY,
					value INT
				)
			`)
			require.NoError(t, err)

			// Insert test data
			_, err = sqlStore.GetMaster().Exec(`
				INSERT INTO MapTest VALUES ('key1', 10), ('key2', 20), ('key3', 30)
			`)
			require.NoError(t, err)

			// Query the data
			rows, err := sqlStore.GetMaster().Query(`SELECT id, value FROM MapTest ORDER BY id`)
			require.NoError(t, err)
			defer rows.Close()

			// Create scanner function
			scanner := func(rows rowScanner) (string, int, error) {
				var key string
				var value int
				return key, value, rows.Scan(&key, &value)
			}

			// Call the function under test
			result, err := scanRowsIntoMap(rows, scanner, nil)

			// Assert results
			require.NoError(t, err)
			require.Len(t, result, 3)
			require.Equal(t, 10, result["key1"])
			require.Equal(t, 20, result["key2"])
			require.Equal(t, 30, result["key3"])
		})

		t.Run("with default values", func(t *testing.T) {
			// Create a test table
			_, err := sqlStore.GetMaster().Exec(`
				CREATE TEMPORARY TABLE IF NOT EXISTS MapTestDefaults (
					id VARCHAR(50) PRIMARY KEY,
					value INT
				)
			`)
			require.NoError(t, err)

			// Insert test data - only insert one key to test defaults
			_, err = sqlStore.GetMaster().Exec(`
				INSERT INTO MapTestDefaults VALUES ('key1', 10)
			`)
			require.NoError(t, err)

			// Query the data
			rows, err := sqlStore.GetMaster().Query(`SELECT id, value FROM MapTestDefaults`)
			require.NoError(t, err)
			defer rows.Close()

			// Create scanner function
			scanner := func(rows rowScanner) (string, int, error) {
				var key string
				var value int
				return key, value, rows.Scan(&key, &value)
			}

			// Define defaults
			defaults := map[string]int{
				"key1": 100, // Should be overwritten
				"key2": 200, // Should remain
				"key3": 300, // Should remain
			}

			// Call the function under test
			result, err := scanRowsIntoMap(rows, scanner, defaults)

			// Assert results
			require.NoError(t, err)
			require.Len(t, result, 3)
			require.Equal(t, 10, result["key1"])  // Should be from DB, not default
			require.Equal(t, 200, result["key2"]) // Should be from defaults
			require.Equal(t, 300, result["key3"]) // Should be from defaults
		})

		t.Run("with empty result set", func(t *testing.T) {
			// Create a test table
			_, err := sqlStore.GetMaster().Exec(`
				CREATE TEMPORARY TABLE IF NOT EXISTS MapTestEmpty (
					id VARCHAR(50) PRIMARY KEY,
					value INT
				)
			`)
			require.NoError(t, err)

			// Query the empty table
			rows, err := sqlStore.GetMaster().Query(`SELECT id, value FROM MapTestEmpty`)
			require.NoError(t, err)
			defer rows.Close()

			// Create scanner function
			scanner := func(rows rowScanner) (string, int, error) {
				var key string
				var value int
				return key, value, rows.Scan(&key, &value)
			}

			// Define defaults
			defaults := map[string]int{
				"key1": 100,
				"key2": 200,
			}

			// Call the function under test
			result, err := scanRowsIntoMap(rows, scanner, defaults)

			// Assert results
			require.NoError(t, err)
			require.Len(t, result, 2)
			require.Equal(t, 100, result["key1"]) // Should be from defaults
			require.Equal(t, 200, result["key2"]) // Should be from defaults
		})
	})
}
