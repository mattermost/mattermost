// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/password/hashers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createPost(userId string, channelId string, message string) *model.Post {
	post := &model.Post{
		Message:       message,
		ChannelId:     channelId,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        userId,
		CreateAt:      1000000,
	}
	post.PreSave()

	return post
}

func createChannel(teamId, name, displayName string, channelType model.ChannelType) *model.Channel {
	channel := &model.Channel{
		TeamId:      teamId,
		Type:        channelType,
		Name:        name,
		DisplayName: displayName,
	}
	channel.PreSave()

	return channel
}

func createUser(username, nickname, firstName, lastName string) *model.User {
	user := &model.User{
		Username:  username,
		Password:  username,
		Nickname:  nickname,
		FirstName: firstName,
		LastName:  lastName,
	}
	if err := user.PreSave(hashers.GetLatestHasher()); err != nil {
		return nil
	}

	return user
}

func createFile(creatorID, channelID, postID, content, name, extension string) *model.FileInfo {
	file := &model.FileInfo{
		CreatorId: creatorID,
		ChannelId: channelID,
		PostId:    postID,
		Content:   content,
		Name:      name,
		Extension: extension,
	}
	file.PreSave()

	return file
}

// ClusterRecorder records the request bodies a fake search cluster receives. Its methods are safe
// to call from a test server handler.
type ClusterRecorder struct {
	mut           sync.Mutex
	postsTemplate []byte
	searchBodies  [][]byte
}

func (r *ClusterRecorder) RecordPostsTemplate(body []byte) {
	r.mut.Lock()
	defer r.mut.Unlock()

	r.postsTemplate = body
}

func (r *ClusterRecorder) RecordSearch(body []byte) {
	r.mut.Lock()
	defer r.mut.Unlock()

	r.searchBodies = append(r.searchBodies, body)
}

func (r *ClusterRecorder) PostsTemplate() []byte {
	r.mut.Lock()
	defer r.mut.Unlock()

	return r.postsTemplate
}

func (r *ClusterRecorder) SearchBodies() [][]byte {
	r.mut.Lock()
	defer r.mut.Unlock()

	return slices.Clone(r.searchBodies)
}

func (r *ClusterRecorder) ResetSearches() {
	r.mut.Lock()
	defer r.mut.Unlock()

	r.searchBodies = nil
}

// BulkDeleteRecorder is a pass-through proxy to a search cluster that records
// the document IDs of every delete operation sent in a _bulk request.
type BulkDeleteRecorder struct {
	URL string

	mut        sync.Mutex
	deletedIDs []string
}

func NewBulkDeleteRecorder(t *testing.T, target string) *BulkDeleteRecorder {
	t.Helper()

	targetURL, err := url.Parse(target)
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(targetURL)

	r := &BulkDeleteRecorder{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasSuffix(req.URL.Path, "/_bulk") {
			body, readErr := io.ReadAll(req.Body)
			if readErr != nil {
				http.Error(w, readErr.Error(), http.StatusBadRequest)
				return
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			r.recordDeletes(body)
		}
		proxy.ServeHTTP(w, req)
	}))
	t.Cleanup(ts.Close)
	r.URL = ts.URL

	return r
}

func (r *BulkDeleteRecorder) recordDeletes(bulkBody []byte) {
	r.mut.Lock()
	defer r.mut.Unlock()

	for line := range bytes.SplitSeq(bulkBody, []byte("\n")) {
		var action struct {
			Delete *struct {
				ID string `json:"_id"`
			} `json:"delete"`
		}
		if json.Unmarshal(line, &action) == nil && action.Delete != nil {
			r.deletedIDs = append(r.deletedIDs, action.Delete.ID)
		}
	}
}

func (r *BulkDeleteRecorder) DeletedIDs() []string {
	r.mut.Lock()
	defer r.mut.Unlock()

	return slices.Clone(r.deletedIDs)
}

// CatPluginsResponse builds a response for the CAT plugins API. As in a real CAT plugins response,
// nodes with no plugins have no rows.
func CatPluginsResponse(nodePlugins ...[]string) string {
	plugins := make([]string, 0)
	for i, pluginNames := range nodePlugins {
		for _, name := range pluginNames {
			plugins = append(plugins, fmt.Sprintf(`{"id":%q,"component":%q}`, fmt.Sprintf("node-%d", i+1), name))
		}
	}

	return fmt.Sprintf("[%s]", strings.Join(plugins, ","))
}

type indexTemplateRequest struct {
	Template struct {
		Settings struct {
			Analysis struct {
				Analyzer map[string]json.RawMessage `json:"analyzer"`
			} `json:"analysis"`
		} `json:"settings"`
		Mappings struct {
			Properties map[string]struct {
				Fields map[string]struct {
					Analyzer string `json:"analyzer"`
				} `json:"fields"`
			} `json:"properties"`
		} `json:"mappings"`
	} `json:"template"`
}

func parseIndexTemplate(t *testing.T, body []byte) indexTemplateRequest {
	t.Helper()

	var request indexTemplateRequest
	require.NoError(t, json.Unmarshal(body, &request))

	return request
}

// TemplatePropertyFields returns the sub-fields of the named property mapped to their analyzer, as
// declared by an index template request body.
func TemplatePropertyFields(t *testing.T, body []byte, property string) map[string]string {
	t.Helper()

	fields := map[string]string{}
	for name, field := range parseIndexTemplate(t, body).Template.Mappings.Properties[property].Fields {
		fields[name] = field.Analyzer
	}

	return fields
}

// TemplateAnalyzers returns the names of the analyzers declared by an index template request body.
func TemplateAnalyzers(t *testing.T, body []byte) []string {
	t.Helper()

	declared := parseIndexTemplate(t, body).Template.Settings.Analysis.Analyzer
	analyzers := make([]string, 0, len(declared))
	for name := range declared {
		analyzers = append(analyzers, name)
	}

	return analyzers
}

// SimpleQueryStringFields collects the field list of every simple_query_string clause in a search
// request body. The clauses are collected in an unspecified order.
func SimpleQueryStringFields(t *testing.T, body []byte) [][]string {
	t.Helper()

	var collected [][]string
	for _, lists := range SimpleQueryStringFieldsByQuery(t, body) {
		collected = append(collected, lists...)
	}

	return collected
}

// SimpleQueryStringFieldsByQuery collects the field list of every simple_query_string clause in a
// search request body, grouped by the query string of the clause.
func SimpleQueryStringFieldsByQuery(t *testing.T, body []byte) map[string][][]string {
	t.Helper()

	var doc any
	require.NoError(t, json.Unmarshal(body, &doc))

	collected := map[string][][]string{}
	var walk func(node any)
	walk = func(node any) {
		switch typed := node.(type) {
		case map[string]any:
			if clause, ok := typed["simple_query_string"].(map[string]any); ok {
				query, ok := clause["query"].(string)
				require.True(t, ok, "simple_query_string clause without query: %v", clause)
				rawFields, ok := clause["fields"].([]any)
				require.True(t, ok, "simple_query_string clause without fields: %v", clause)
				fields := make([]string, 0, len(rawFields))
				for _, rawField := range rawFields {
					field, ok := rawField.(string)
					require.True(t, ok, "non-string field name: %v", rawField)
					fields = append(fields, field)
				}
				collected[query] = append(collected[query], fields)
			}
			for _, value := range typed {
				walk(value)
			}
		case []any:
			for _, value := range typed {
				walk(value)
			}
		}
	}
	walk(doc)

	return collected
}

// DistinctTextFieldLists returns the distinct field lists of the message and attachments
// simple_query_string clauses, which appear in both the search and the highlight query.
func DistinctTextFieldLists(fields [][]string) [][]string {
	var distinct [][]string
	for _, fieldList := range fields {
		if fieldList[0] != "message" && fieldList[0] != "attachments" {
			continue
		}
		if !slices.ContainsFunc(distinct, func(seen []string) bool { return slices.Equal(seen, fieldList) }) {
			distinct = append(distinct, fieldList)
		}
	}

	return distinct
}

// RequireOnlyBaseFields asserts that the given search field lists cover the base message and
// attachments fields and target no analyzer sub-field such as message.nori.
func RequireOnlyBaseFields(t *testing.T, fields [][]string) {
	t.Helper()

	require.Contains(t, fields, []string{"message"})
	require.Contains(t, fields, []string{"attachments"})
	for _, fieldList := range fields {
		for _, field := range fieldList {
			require.NotContains(t, field, ".", "unexpected analyzer sub-field in %v", fieldList)
		}
	}
}

func CheckMatchesEqual(t *testing.T, expected model.PostSearchMatches, actual map[string][]string) {
	a := assert.New(t)

	a.Len(actual, len(expected), "Received matches for a different number of posts")

	for postId, expectedMatches := range expected {
		a.ElementsMatch(expectedMatches, actual[postId], fmt.Sprintf("%v: expected %v, got %v", postId, expectedMatches, actual[postId]))
	}
}
