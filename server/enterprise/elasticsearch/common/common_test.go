// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine"
)

func TestElasticsearchBuildPostIndexName(t *testing.T) {
	now := time.Date(2017, 8, 14, 15, 16, 17, 123, time.Local)

	sixDaysAgo := time.Date(2017, 8, 9, 12, 11, 10, 987, time.Local)
	sevenDaysAgo := time.Date(2017, 8, 8, 11, 10, 9, 876, time.Local)
	eightDaysAgo := time.Date(2017, 8, 7, 6, 5, 4, 321, time.Local)

	sixMillis := sixDaysAgo.UnixNano() / int64(time.Millisecond)
	sevenMillis := sevenDaysAgo.UnixNano() / int64(time.Millisecond)
	eightMillis := eightDaysAgo.UnixNano() / int64(time.Millisecond)

	aggregationCutoff := 7 // Aggregate monthly after 7 days.

	sixName := BuildPostIndexName(aggregationCutoff, IndexBasePosts, IndexBasePosts_MONTH, now, sixMillis)
	sevenName := BuildPostIndexName(aggregationCutoff, IndexBasePosts, IndexBasePosts_MONTH, now, sevenMillis)
	eightName := BuildPostIndexName(aggregationCutoff, IndexBasePosts, IndexBasePosts_MONTH, now, eightMillis)

	assert.Equal(t, sixName, "posts_2017_08_09")
	assert.Equal(t, sevenName, "posts_2017_08_08")
	assert.Equal(t, eightName, "postsmonth_2017_08")
}

func TestHasAnalysisPlugin(t *testing.T) {
	installed := []string{"analysis-icu", "analysis-kuromoji", "opensearch-analysis-nori"}

	testCases := []struct {
		Name     string
		Plugins  []string
		Lookup   string
		Expected bool
	}{
		{"bundled name", installed, "analysis-kuromoji", true},
		{"opensearch prefixed name", installed, "analysis-nori", true},
		{"not installed", installed, "analysis-stempel", false},
		{"no plugins reported", nil, "analysis-nori", false},
		{"unrelated prefix is not accepted", []string{"vendor-analysis-nori"}, "analysis-nori", false},
		{"elasticsearch prefix is not accepted", []string{"elasticsearch-analysis-nori"}, "analysis-nori", false},
		{"a longer name is not a match", []string{"analysis-noris"}, "analysis-nori", false},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, HasAnalysisPlugin(tc.Plugins, tc.Lookup))
		})
	}
}

func TestCJKFieldVariants(t *testing.T) {
	allPlugins := []string{"analysis-icu", "opensearch-analysis-nori", "analysis-kuromoji", "analysis-smartcn"}

	testCases := []struct {
		Name     string
		Query    string
		Plugins  []string
		Expected []string
	}{
		{"Hangul only searches nori", "버거", allPlugins, []string{"message.nori"}},
		{"Hangul compatibility jamo searches nori", "ㅋㅋ", allPlugins, []string{"message.nori"}},
		{"Hangul with Hanja searches nori", "韓國 한국", allPlugins, []string{"message.nori"}},
		{"Hiragana searches kuromoji", "すし", allPlugins, []string{"message.kuromoji"}},
		{"Katakana searches kuromoji", "ラーメン", allPlugins, []string{"message.kuromoji"}},
		{"Han with kana searches kuromoji", "食べる", allPlugins, []string{"message.kuromoji"}},
		{"Han only searches kuromoji and smartcn", "电脑", allPlugins, []string{"message.kuromoji", "message.smartcn"}},
		{"Han with Latin searches kuromoji and smartcn", "API接口", allPlugins, []string{"message.kuromoji", "message.smartcn"}},
		{"Hangul with kana searches nori and kuromoji", "버거 すし", allPlugins, []string{"message.nori", "message.kuromoji"}},
		{"non-CJK searches no sub-field", "search", allPlugins, nil},
		{"Hangul without nori searches no sub-field", "버거", []string{"analysis-kuromoji", "analysis-smartcn"}, nil},
		{"Han only without smartcn searches kuromoji", "电脑", []string{"analysis-nori", "analysis-kuromoji"}, []string{"message.kuromoji"}},
		{"no plugins reported", "电脑", nil, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			assert.Equal(t, tc.Expected, CJKFieldVariants("message", tc.Query, tc.Plugins))
		})
	}
}

func TestESPostFromPostForIndexing(t *testing.T) {
	t.Run("any form with text only", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId:         model.NewId(),
			ParentCreateAt: nil,
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "message",
				Type:      "",
				Hashtags:  "",
				Props: map[string]any{
					model.PostPropsAttachments: []any{
						map[string]any{
							"text": "text 1",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Equal(t, post.Id, espost.Id)
		assert.Equal(t, post.TeamId, espost.TeamId)
		assert.Equal(t, post.ChannelId, espost.ChannelId)
		assert.Equal(t, post.UserId, espost.UserId)
		assert.Equal(t, post.CreateAt, espost.CreateAt)
		assert.Equal(t, post.Message, espost.Message)
		assert.Equal(t, "default", espost.Type)
		assert.Empty(t, espost.Hashtags)
		assert.Equal(t, "text 1", espost.Attachments)
		assert.Empty(t, espost.Mentions)
		assert.True(t, espost.MentionsIndexed)
	})

	t.Run("indexes mentions from the message and attachments", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "@Job can you review this?",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{Text: "ask @jobs-bot, not the job runner"},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Equal(t, []string{"job", "jobs-bot"}, espost.Mentions)
		assert.True(t, espost.MentionsIndexed)
	})

	t.Run("MessageAttachment form with text only", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId:         model.NewId(),
			ParentCreateAt: nil,
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "message",
				Type:      "slack_attachment",
				Hashtags:  "#buh #boh",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "text 2",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Equal(t, post.Id, espost.Id)
		assert.Equal(t, post.TeamId, espost.TeamId)
		assert.Equal(t, post.ChannelId, espost.ChannelId)
		assert.Equal(t, post.UserId, espost.UserId)
		assert.Equal(t, post.CreateAt, espost.CreateAt)
		assert.Equal(t, post.Message, espost.Message)
		assert.Equal(t, "slack_attachment", espost.Type)
		assert.Len(t, espost.Hashtags, 2)
		assert.Equal(t, "text 2", espost.Attachments)
	})

	t.Run("any form indexes title, pretext, and fields", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []any{
						map[string]any{
							"title":    "Build Failed",
							"pretext":  "CI notification",
							"fallback": "Build Failed on main",
							"text":     "Details here",
							"fields": []any{
								map[string]any{
									"title": "Branch",
									"value": "main",
								},
								map[string]any{
									"title": "Status",
									"value": "failed",
								},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "Details here")
		assert.Contains(t, espost.Attachments, "Build Failed")
		assert.Contains(t, espost.Attachments, "CI notification")
		assert.NotContains(t, espost.Attachments, "Build Failed on main")
		assert.Contains(t, espost.Attachments, "Branch")
		assert.Contains(t, espost.Attachments, "main")
		assert.Contains(t, espost.Attachments, "Status")
		assert.Contains(t, espost.Attachments, "failed")
	})

	t.Run("MessageAttachment form indexes title, pretext, and fields", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Title:    "Build Failed",
							Pretext:  "CI notification",
							Fallback: "Build Failed on main",
							Text:     "Details here",
							Fields: []*model.MessageAttachmentField{
								{Title: "Branch", Value: "main"},
								{Title: "Status", Value: "failed"},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "Details here")
		assert.Contains(t, espost.Attachments, "Build Failed")
		assert.Contains(t, espost.Attachments, "CI notification")
		assert.NotContains(t, espost.Attachments, "Build Failed on main")
		assert.Contains(t, espost.Attachments, "Branch")
		assert.Contains(t, espost.Attachments, "main")
		assert.Contains(t, espost.Attachments, "Status")
		assert.Contains(t, espost.Attachments, "failed")
	})

	t.Run("empty fields are excluded", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Title: "Only Title",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Equal(t, "Only Title", espost.Attachments)
	})

	t.Run("nil fields and attachments are handled", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						nil,
						{
							Text: "valid",
							Fields: []*model.MessageAttachmentField{
								nil,
								{Title: "field title", Value: "field value"},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "valid")
		assert.Contains(t, espost.Attachments, "field title")
		assert.Contains(t, espost.Attachments, "field value")
	})

	t.Run("non-string field values are indexed", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []any{
						map[string]any{
							"text": "metrics",
							"fields": []any{
								map[string]any{
									"title": "Count",
									"value": 42,
								},
								map[string]any{
									"title": "Rate",
									"value": 99.5,
								},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "metrics")
		assert.Contains(t, espost.Attachments, "Count")
		assert.Contains(t, espost.Attachments, "42")
		assert.Contains(t, espost.Attachments, "Rate")
		assert.Contains(t, espost.Attachments, "99.5")
	})

	t.Run("non-string field values in MessageAttachment form are indexed", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "metrics",
							Fields: []*model.MessageAttachmentField{
								{Title: "Count", Value: 42},
								{Title: "Rate", Value: 99.5},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "metrics")
		assert.Contains(t, espost.Attachments, "Count")
		assert.Contains(t, espost.Attachments, "42")
		assert.Contains(t, espost.Attachments, "Rate")
		assert.Contains(t, espost.Attachments, "99.5")
	})

	t.Run("any form indexes footer and author_name", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []any{
						map[string]any{
							"text":        "body text",
							"footer":      "Opportunity #OPP-000035341 • United States",
							"author_name": "Salesforce",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "body text")
		assert.Contains(t, espost.Attachments, "Opportunity #OPP-000035341 • United States")
		assert.Contains(t, espost.Attachments, "Salesforce")
	})

	t.Run("MessageAttachment form indexes footer and author_name", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text:       "body text",
							Footer:     "Opportunity #OPP-000035341 • United States",
							AuthorName: "Salesforce",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "body text")
		assert.Contains(t, espost.Attachments, "Opportunity #OPP-000035341 • United States")
		assert.Contains(t, espost.Attachments, "Salesforce")
	})

	t.Run("interactive mm_blocks blocks and cards are indexed in attachments field", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "root",
				Type:      model.PostTypeDefault,
				Props: map[string]any{
					model.PostPropsMmBlocks: []any{
						map[string]any{"type": "text", "text": "mm-line"},
					},
					model.PostPropsBlockKitBlocks: []any{
						map[string]any{
							"type": "section",
							"text": map[string]any{
								"type": "mrkdwn",
								"text": "block kit-line",
							},
						},
					},
					model.PostPropsAdaptiveCards: []any{
						map[string]any{
							"type": "AdaptiveCard",
							"body": []any{
								map[string]any{"type": "TextBlock", "text": "card-line"},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Equal(t, "root", espost.Message)
		assert.Contains(t, espost.Attachments, "mm-line")
		assert.Contains(t, espost.Attachments, "block kit-line")
		assert.Contains(t, espost.Attachments, "card-line")
	})

	t.Run("interactive content omitted from attachments when mmBlocksEnabled is false", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "root",
				Type:      model.PostTypeDefault,
				Props: map[string]any{
					model.PostPropsMmBlocks: []any{
						map[string]any{"type": "text", "text": "mm-line"},
					},
					model.PostPropsBlockKitBlocks: []any{
						map[string]any{
							"type": "section",
							"text": map[string]any{
								"type": "mrkdwn",
								"text": "block kit-line",
							},
						},
					},
					model.PostPropsAdaptiveCards: []any{
						map[string]any{
							"type": "AdaptiveCard",
							"body": []any{
								map[string]any{"type": "TextBlock", "text": "card-line"},
							},
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, false)

		assert.Equal(t, "root", espost.Message)
		assert.NotContains(t, espost.Attachments, "mm-line")
		assert.NotContains(t, espost.Attachments, "block kit-line")
		assert.NotContains(t, espost.Attachments, "card-line")
	})

	t.Run("multiple attachments are combined", func(t *testing.T) {
		post := model.PostForIndexing{
			TeamId: model.NewId(),
			Post: model.Post{
				Id:        model.NewId(),
				ChannelId: model.NewId(),
				UserId:    model.NewId(),
				CreateAt:  model.GetMillis(),
				Message:   "",
				Type:      "slack_attachment",
				Props: map[string]any{
					model.PostPropsAttachments: []any{
						map[string]any{
							"title": "First",
							"text":  "one",
						},
						map[string]any{
							"title": "Second",
							"text":  "two",
						},
					},
				},
			},
		}

		espost := ESPostFromPostForIndexing(&post, true)

		assert.Contains(t, espost.Attachments, "First")
		assert.Contains(t, espost.Attachments, "one")
		assert.Contains(t, espost.Attachments, "Second")
		assert.Contains(t, espost.Attachments, "two")
	})
}

// TestESPostFromPost_CreatePostJSONRoundTrip simulates the exact flow that happens
// in production: App.CreatePost converts []*MessageAttachment to []any via JSON
// marshal/unmarshal (Post.Attachments in post.go), then the search layer calls
// ESPostFromPost which does ShallowCopy → ESPostFromPostForIndexing.
func TestESPostFromPost_CreatePostJSONRoundTrip(t *testing.T) {
	// Step 1: Start with typed MessageAttachment (as a plugin/webhook would create)
	original := &model.Post{
		Id:        model.NewId(),
		ChannelId: model.NewId(),
		UserId:    model.NewId(),
		CreateAt:  model.GetMillis(),
		Message:   "#closedwon #renewal",
		Type:      "slack_attachment",
	}
	original.AddProp(model.PostPropsAttachments, []*model.MessageAttachment{
		{
			Title:      "Account: Acme Corp / Widget Industries, LLC",
			Text:       "Renewal ARR: $49,140.00",
			Pretext:    "#closedwon #renewal",
			Footer:     "Opportunity #OPP-000035341 • United States",
			AuthorName: "CRM Bot",
			Fields: []*model.MessageAttachmentField{
				{Title: "Sales Rep", Value: "Jane Smith"},
				{Title: "Account Manager", Value: "John Doe"},
				{Title: "Opportunity", Value: "Acme Corp / Widget Industries, LLC - Enterprise - 350 Seats - '26 Renewal"},
				{Title: "Seats", Value: 350.0},
			},
		},
	})

	// Step 2: Simulate CreatePost JSON round-trip (post.go:305-315)
	if attachments, ok := original.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment); ok {
		jsonAttachments, err := json.Marshal(attachments)
		require.NoError(t, err)
		attachmentsInterface := []any{}
		err = json.Unmarshal(jsonAttachments, &attachmentsInterface)
		require.NoError(t, err)
		original.AddProp(model.PostPropsAttachments, attachmentsInterface)
	} else {
		require.Fail(t, "expected []*MessageAttachment type assertion to succeed")
	}

	// Step 3: Simulate ESPostFromPost (what the search layer calls)
	teamId := model.NewId()
	esPost, err := ESPostFromPost(original, teamId, "O", true)
	require.NoError(t, err)

	// Step 4: Verify all attachment fields are indexed
	assert.Contains(t, esPost.Attachments, "Account: Acme Corp / Widget Industries, LLC", "title should be indexed")
	assert.Contains(t, esPost.Attachments, "Renewal ARR: $49,140.00", "text should be indexed")
	assert.Contains(t, esPost.Attachments, "#closedwon #renewal", "pretext should be indexed")

	// Field titles and values
	assert.Contains(t, esPost.Attachments, "Sales Rep", "field title should be indexed")
	assert.Contains(t, esPost.Attachments, "Jane Smith", "field value should be indexed")
	assert.Contains(t, esPost.Attachments, "Account Manager", "field title should be indexed")
	assert.Contains(t, esPost.Attachments, "John Doe", "field value should be indexed")
	assert.Contains(t, esPost.Attachments, "Opportunity", "field title should be indexed")
	assert.Contains(t, esPost.Attachments, "Acme Corp / Widget Industries, LLC - Enterprise - 350 Seats - '26 Renewal", "field value should be indexed")
	assert.Contains(t, esPost.Attachments, "350", "numeric field value should be indexed")

	// Footer and AuthorName
	assert.Contains(t, esPost.Attachments, "Opportunity #OPP-000035341 • United States", "footer should be indexed")
	assert.Contains(t, esPost.Attachments, "CRM Bot", "author_name should be indexed")

	t.Logf("Attachments field content: %s", esPost.Attachments)
}

// TestESPostFromPost_APIJSONUnmarshal simulates a post created via the REST API
// where Props are deserialized from JSON (attachments arrive as []any directly).
func TestESPostFromPost_APIJSONUnmarshal(t *testing.T) {
	// Simulate what happens when a bot POSTs JSON to /api/v4/posts
	postJSON := `{
		"channel_id": "` + model.NewId() + `",
		"message": "",
		"props": {
			"attachments": [{
				"title": "Account: Acme Corp",
				"text": "Renewal ARR: $49,140.00",
				"footer": "Opportunity #OPP-000035341",
				"author_name": "CRM Bot",
				"fields": [
					{"title": "Sales Rep", "value": "Jane Smith"},
					{"title": "Seats", "value": 350}
				]
			}]
		}
	}`

	var post model.Post
	err := json.Unmarshal([]byte(postJSON), &post)
	require.NoError(t, err)
	post.Id = model.NewId()
	post.UserId = model.NewId()
	post.CreateAt = model.GetMillis()

	// The CreatePost conversion at post.go:305-315 would NOT trigger here
	// because the type is already []any, not []*MessageAttachment
	_, typeOk := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	assert.False(t, typeOk, "API-created post should have []any, not []*MessageAttachment")

	esPost, err := ESPostFromPost(&post, model.NewId(), "O", true)
	require.NoError(t, err)

	assert.Contains(t, esPost.Attachments, "Account: Acme Corp", "title should be indexed")
	assert.Contains(t, esPost.Attachments, "Renewal ARR: $49,140.00", "text should be indexed")
	assert.Contains(t, esPost.Attachments, "Sales Rep", "field title should be indexed")
	assert.Contains(t, esPost.Attachments, "Jane Smith", "field value should be indexed")
	assert.Contains(t, esPost.Attachments, "350", "numeric field value should be indexed")
	assert.Contains(t, esPost.Attachments, "Opportunity #OPP-000035341", "footer should be indexed")
	assert.Contains(t, esPost.Attachments, "CRM Bot", "author_name should be indexed")

	t.Logf("Attachments field content: %s", esPost.Attachments)
}

func TestGetMatchesForHit(t *testing.T) {
	snippets := map[string][]string{
		"message": {
			"<em>Apples</em> and oranges and <em>apple</em> and orange",
			"Johnny <em>Appleseed</em>",
			"That doesn't <em>apply</em> to me, and it doesn't <em>apply</em> to you.",
		},
		"hashtags": {
			"This is an <em>#hashtag</em>",
		},
	}
	expected := []string{
		"Apples",
		"apple",
		"Appleseed",
		"apply",
		"#hashtag",
	}

	actual, err := GetMatchesForHit(snippets)
	require.NoError(t, err)
	require.ElementsMatch(t, expected, actual)

	t.Run("characters that are illegal in XML are ignored", func(t *testing.T) {
		actual, err := GetMatchesForHit(map[string][]string{
			"message": {
				"build <em>deployment</em> \x1b[31mFAILED\x1b[0m",
				"<em>dep\x00loy</em> and <em>release</em>\ufffe",
				"invalid utf-8 \xff before <em>rollback</em>",
				"<em>café</em> and <em>日本語</em> and <em>🚀</em>",
			},
		})
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"deployment", "deploy", "release", "rollback", "café", "日本語", "🚀"}, actual)
	})
}

func TestBulkRequestTimeout(t *testing.T) {
	tests := []struct {
		name    string
		seconds int
		want    time.Duration
	}{
		{"below floor is raised", 30, 120 * time.Second},
		{"at floor is kept", 120, 120 * time.Second},
		{"above floor is kept", 300, 300 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, BulkRequestTimeout(tc.seconds))
		})
	}
}

func TestSearchPageWindow(t *testing.T) {
	for _, tc := range []struct {
		name               string
		page, perPage      int
		wantFrom, wantSize int
	}{
		{"first page", 0, 20, 0, 21},
		{"later page keeps the offset, one extra hit", 3, 20, 60, 21},
		{"last page that fits the extra hit", 498, 20, 9960, 21},
		{"extra hit would pass the window", 499, 20, 9980, 20},
		{"page partly past the window", 166, 60, 9960, 40},
		{"page starting at the window", 500, 20, 10000, 20},
		{"page far past the window does not overflow", math.MaxInt / 2, 20, MaxResultWindow, 20},
		{"negative page is the first page", -1, 20, 0, 21},
		{"zero perPage asks for nothing", 3, 0, 0, 0},
		{"negative perPage asks for nothing", 3, -1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, size := SearchPageWindow(tc.page, tc.perPage)
			assert.Equal(t, tc.wantFrom, from)
			assert.Equal(t, tc.wantSize, size)
		})
	}
}

func TestSearchPageHits(t *testing.T) {
	for _, tc := range []struct {
		name          string
		hits, perPage int
		wantKeep      int
		wantHasNext   bool
	}{
		{"no hits", 0, 20, 0, false},
		{"short page", 5, 20, 5, false},
		{"exactly a page", 20, 20, 20, false},
		{"one past the page", 21, 20, 20, true},
		{"zero perPage", 1, 0, 0, false},
		{"negative perPage", 0, -1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keep, hasNext := SearchPageHits(tc.hits, tc.perPage)
			assert.Equal(t, tc.wantKeep, keep)
			assert.Equal(t, tc.wantHasNext, hasNext)
		})
	}
}

func TestSearchPageTruncated(t *testing.T) {
	for _, tc := range []struct {
		name          string
		from, perPage int
		hits          int
		total         int64
		relation      string
		wantTruncated bool
	}{
		{"before the window, many matches", 60, 20, 21, MaxResultWindow, "gte", false},
		{"last page that fits the extra hit", 9960, 20, 21, MaxResultWindow, "gte", false},
		{"window edge, total is a lower bound", 9980, 20, 20, MaxResultWindow, "gte", true},
		{"window edge, exact total past the page", 9980, 20, 20, 10050, "eq", true},
		{"window edge, exact total reached", 9980, 20, 20, MaxResultWindow, "eq", false},
		{"window edge, short last page", 9980, 20, 7, 9987, "eq", false},
		{"page partly past the window, more matches", 9960, 60, 40, MaxResultWindow, "gte", true},
		{"page partly past the window, all read", 9960, 60, 30, 9990, "eq", false},
		{"no total in the response", 9980, 20, 20, 0, "", false},
		{"zero perPage", 9980, 0, 0, MaxResultWindow, "gte", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantTruncated, SearchPageTruncated(tc.from, tc.perPage, tc.hits, tc.total, tc.relation))
		})
	}
}

func TestSearchPageResult(t *testing.T) {
	keep, pageInfo := SearchPageResult(0, 20, 21, 21, "eq")
	assert.Equal(t, 20, keep)
	assert.Equal(t, searchengine.SearchPageInfo{HasNext: true}, pageInfo)

	keep, pageInfo = SearchPageResult(9980, 20, 20, MaxResultWindow, "gte")
	assert.Equal(t, 20, keep)
	assert.Equal(t, searchengine.SearchPageInfo{Truncated: true}, pageInfo)
}
