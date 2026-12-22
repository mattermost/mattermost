// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package opensearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opensearch-project/opensearch-go/v4"
	"github.com/opensearch-project/opensearch-go/v4/opensearchapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/api4"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore/mocks"
)

type OpensearchInterfaceTestSuite struct {
	common.CommonTestSuite

	th          *api4.TestHelper
	client      *opensearchapi.Client
	ctx         context.Context
	fileBackend filestore.FileBackend
}

func TestOpensearchInterfaceTestSuite(t *testing.T) {
	testSuite := &OpensearchInterfaceTestSuite{
		CommonTestSuite: common.CommonTestSuite{},
	}
	suite.Run(t, testSuite)
}

func TestStartTemplateFailureDoesNotCreateBulkProcessors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			_, _ = fmt.Fprint(w, `{"version":{"number":"2.11.0"}}`)
		case r.URL.Path == "/_cat/plugins":
			// Plugin inventory is optional and must not prevent the real template check.
			w.WriteHeader(http.StatusInternalServerError)
		case strings.HasPrefix(r.URL.Path, "/_index_template/") && strings.HasSuffix(r.URL.Path, "posts"):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"error":{"type":"illegal_argument_exception","reason":"failed to parse template","caused_by":{"type":"illegal_argument_exception","reason":"Custom Analyzer [mm_lowercaser] failed to find tokenizer under name [icu_tokenizer]"}},"status":400}`)
		case strings.HasPrefix(r.URL.Path, "/_index_template/"):
			_, _ = fmt.Fprint(w, `{"acknowledged":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", server.URL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterprise(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = server.URL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
		*cfg.ElasticsearchSettings.LiveIndexingBatchSize = 2
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	impl := &OpensearchInterfaceImpl{Platform: th.Server.Platform()}
	appErr := impl.Start(context.Background())
	require.NotNil(t, appErr)
	require.Contains(t, appErr.Error(), "icu_tokenizer")
	require.Contains(t, appErr.Error(), "Verify that the required analysis-icu plugin is installed on every opensearch node")
	require.Equal(t, int32(0), impl.ready.Load())
	require.Nil(t, impl.bulkProcessor)
	require.Nil(t, impl.syncBulkProcessor)

	require.Nil(t, impl.Stop())
}

func TestStartWithoutPluginInventoryUsesTemplateValidation(t *testing.T) {
	templateRequested := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			_, _ = fmt.Fprint(w, `{"version":{"number":"2.11.0"}}`)
		case r.URL.Path == "/_cat/plugins":
			_, _ = fmt.Fprint(w, `[]`)
		case strings.HasPrefix(r.URL.Path, "/_index_template/"):
			templateRequested <- strings.TrimPrefix(r.URL.Path, "/_index_template/")
			_, _ = fmt.Fprint(w, `{"acknowledged":true}`)
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/_mapping"):
			_, _ = fmt.Fprint(w, `{"acknowledged":true}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", server.URL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterprise(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = server.URL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	impl := &OpensearchInterfaceImpl{Platform: th.Server.Platform()}
	defer func() { require.Nil(t, impl.Stop()) }()
	appErr := impl.Start(context.Background())
	require.Nil(t, appErr)
	require.Equal(t, int32(1), impl.ready.Load())
	require.Len(t, templateRequested, 4)
	requestedTemplates := make([]string, 0, 4)
	for range 4 {
		requestedTemplates = append(requestedTemplates, <-templateRequested)
	}
	require.ElementsMatch(t, []string{common.IndexBasePosts, common.IndexBaseChannels, common.IndexBaseUsers, common.IndexBaseFiles}, requestedTemplates)
}

func TestSearchPostsReturnsHitsWithUnparseableHighlights(t *testing.T) {
	goodPostID, badPostID := model.NewId(), model.NewId()
	searchResponse := fmt.Sprintf(`{"took":1,"timed_out":false,"hits":{"total":{"value":2,"relation":"eq"},"max_score":1,"hits":[
		{"_index":"posts","_id":%[1]q,"_score":1,"_source":{"id":%[1]q},"highlight":{"message":["<em>deployment</em> done"]}},
		{"_index":"posts","_id":%[2]q,"_score":1,"_source":{"id":%[2]q},"highlight":{"message":["<em>deployment</b> broken"]}}
	]}}`, goodPostID, badPostID)

	cluster := pluginsHandler(t, &common.ClusterRecorder{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_search") {
			_, _ = fmt.Fprint(w, searchResponse)
			return
		}
		cluster(w, r)
	}))
	defer server.Close()
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", server.URL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterprise(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = server.URL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
		*cfg.ElasticsearchSettings.EnableSearching = true
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	impl := &OpensearchInterfaceImpl{Platform: th.Server.Platform()}
	defer func() { require.Nil(t, impl.Stop()) }()
	require.Nil(t, impl.Start(context.Background()))

	channels := model.ChannelList{{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}}
	ids, matches, _, appErr := impl.SearchPosts(channels, model.ParseSearchParams("deployment", 0), 0, 20)
	require.Nil(t, appErr)
	require.Equal(t, []string{goodPostID, badPostID}, ids)
	require.Equal(t, []string{"deployment"}, matches[goodPostID])
	require.Empty(t, matches[badPostID])

	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Failed to parse search result highlights, returning post without highlights")
}

func TestSearchPagesReportHasNext(t *testing.T) {
	ids := []string{model.NewId(), model.NewId(), model.NewId()}
	searchResponse := func(n int) string {
		hits := make([]string, n)
		for i := range n {
			hits[i] = fmt.Sprintf(`{"_index":"x","_id":%[1]q,"_score":1,"_source":{"id":%[1]q},"highlight":{"message":["<em>deployment</em>"]}}`, ids[i])
		}
		return fmt.Sprintf(`{"took":1,"timed_out":false,"_shards":{"total":1,"successful":1,"skipped":0,"failed":0},"hits":{"total":{"value":%d,"relation":"eq"},"max_score":1,"hits":[%s]}}`, n, strings.Join(hits, ","))
	}

	var hitCount atomic.Int32
	// The window is recorded as "from/size" from the query string or, where a
	// client sends it there, the request body.
	var lastWindow atomic.Value
	cluster := pluginsHandler(t, &common.ClusterRecorder{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_search") {
			window := struct {
				From *int `json:"from"`
				Size *int `json:"size"`
			}{}
			if body, err := io.ReadAll(r.Body); err == nil && len(body) > 0 {
				_ = json.Unmarshal(body, &window)
			}
			from, size := r.URL.Query().Get("from"), r.URL.Query().Get("size")
			if window.From != nil {
				from = fmt.Sprint(*window.From)
			}
			if window.Size != nil {
				size = fmt.Sprint(*window.Size)
			}
			lastWindow.Store(from + "/" + size)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Elastic-Product", "Elasticsearch")
			_, _ = fmt.Fprint(w, searchResponse(int(hitCount.Load())))
			return
		}
		cluster(w, r)
	}))
	defer server.Close()
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", server.URL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_model.ElasticsearchSettingsOSBackend", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterprise(t)
	th.App.Srv().SetLicense(model.NewTestLicense())
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = server.URL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
		*cfg.ElasticsearchSettings.EnableSearching = true
	})

	impl := &OpensearchInterfaceImpl{Platform: th.Server.Platform()}
	defer func() { require.Nil(t, impl.Stop()) }()
	require.Nil(t, impl.Start(context.Background()))

	channels := model.ChannelList{{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}}
	requireWindow := func(t *testing.T) {
		t.Helper()
		// The offset stays page*perPage; one hit past the page is fetched to detect a next page.
		assert.Equal(t, "2/3", lastWindow.Load())
	}

	t.Run("posts, more than a page", func(t *testing.T) {
		hitCount.Store(3)
		postIDs, matches, hasNext, appErr := impl.SearchPosts(channels, model.ParseSearchParams("deployment", 0), 1, 2)
		require.Nil(t, appErr)
		requireWindow(t)
		assert.Equal(t, ids[:2], postIDs)
		assert.True(t, hasNext)
		assert.Len(t, matches, 2)
		assert.NotContains(t, matches, ids[2])
	})

	t.Run("posts, last page", func(t *testing.T) {
		hitCount.Store(2)
		postIDs, _, hasNext, appErr := impl.SearchPosts(channels, model.ParseSearchParams("deployment", 0), 1, 2)
		require.Nil(t, appErr)
		assert.Equal(t, ids[:2], postIDs)
		assert.False(t, hasNext)
	})

	t.Run("files, more than a page", func(t *testing.T) {
		hitCount.Store(3)
		fileIDs, hasNext, appErr := impl.SearchFiles(channels, model.ParseSearchParams("deployment", 0), 1, 2)
		require.Nil(t, appErr)
		requireWindow(t)
		assert.Equal(t, ids[:2], fileIDs)
		assert.True(t, hasNext)
	})

	t.Run("files, last page", func(t *testing.T) {
		hitCount.Store(1)
		fileIDs, hasNext, appErr := impl.SearchFiles(channels, model.ParseSearchParams("deployment", 0), 1, 2)
		require.Nil(t, appErr)
		assert.Equal(t, ids[:1], fileIDs)
		assert.False(t, hasNext)
	})

	// A cluster that answers with hits anyway must not make a non-positive perPage
	// panic or report a next page.
	for _, perPage := range []int{0, -1} {
		t.Run(fmt.Sprintf("perPage %d returns nothing", perPage), func(t *testing.T) {
			hitCount.Store(3)
			postIDs, matches, hasNext, appErr := impl.SearchPosts(channels, model.ParseSearchParams("deployment", 0), 1, perPage)
			require.Nil(t, appErr)
			assert.Empty(t, postIDs)
			assert.Empty(t, matches)
			assert.False(t, hasNext)

			fileIDs, hasNext, appErr := impl.SearchFiles(channels, model.ParseSearchParams("deployment", 0), 1, perPage)
			require.Nil(t, appErr)
			assert.Empty(t, fileIDs)
			assert.False(t, hasNext)
		})
	}

	t.Run("the extra hit is not requested past the result window", func(t *testing.T) {
		hitCount.Store(2)
		postIDs, _, hasNext, appErr := impl.SearchPosts(channels, model.ParseSearchParams("deployment", 0), 499, 20)
		require.Nil(t, appErr)
		assert.Equal(t, "9980/20", lastWindow.Load())
		assert.Equal(t, ids[:2], postIDs)
		assert.False(t, hasNext)

		_, hasNext, appErr = impl.SearchFiles(channels, model.ParseSearchParams("deployment", 0), 499, 20)
		require.Nil(t, appErr)
		assert.Equal(t, "9980/20", lastWindow.Load())
		assert.False(t, hasNext)
	})
}

// pluginsHandler serves the endpoints Start and SearchPosts need, reporting one node per given list
// of plugin names and recording the posts template and search request bodies.
func pluginsHandler(t *testing.T, recorder *common.ClusterRecorder, nodePlugins ...[]string) http.HandlerFunc {
	info := infoHandler("2.11.0")
	catPlugins := common.CatPluginsResponse(nodePlugins...)

	readBody := func(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
		body, err := io.ReadAll(r.Body)
		if !assert.NoError(t, err) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return nil, false
		}
		return body, true
	}

	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			info(w, r)
		case r.URL.Path == "/_cat/plugins":
			_, _ = fmt.Fprint(w, catPlugins)
		case strings.HasPrefix(r.URL.Path, "/_index_template/"):
			body, ok := readBody(w, r)
			if !ok {
				return
			}
			if strings.HasSuffix(r.URL.Path, common.IndexBasePosts) {
				recorder.RecordPostsTemplate(body)
			}
			_, _ = fmt.Fprint(w, `{"acknowledged":true}`)
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/_mapping"):
			_, _ = fmt.Fprint(w, `{"acknowledged":true}`)
		case strings.HasSuffix(r.URL.Path, "/_search"):
			body, ok := readBody(w, r)
			if !ok {
				return
			}
			recorder.RecordSearch(body)
			_, _ = fmt.Fprint(w, `{"took":1,"timed_out":false,"hits":{"total":{"value":0,"relation":"eq"},"max_score":0,"hits":[]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func setupCJKCluster(t *testing.T, recorder *common.ClusterRecorder, nodePlugins ...[]string) (*api4.TestHelper, *OpensearchInterfaceImpl) {
	server := httptest.NewServer(pluginsHandler(t, recorder, nodePlugins...))
	t.Cleanup(server.Close)

	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", server.URL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterprise(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = server.URL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
		*cfg.ElasticsearchSettings.EnableSearching = true
		*cfg.ElasticsearchSettings.EnableCJKAnalyzers = true
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	impl := &OpensearchInterfaceImpl{Platform: th.Server.Platform()}
	t.Cleanup(func() { require.Nil(t, impl.Stop()) })

	return th, impl
}

// TestCJKAnalyzersWithPrefixedPluginNames covers a cluster that reports analysis plugins under the
// prefixed component name a managed service assigns to plugins it does not bundle. AWS OpenSearch
// Service reports the Korean analyzer installed through associate-package as
// "opensearch-analysis-nori" while its bundled analyzers keep their unprefixed names.
func TestCJKAnalyzersWithPrefixedPluginNames(t *testing.T) {
	namings := []struct {
		Name    string
		Plugins []string
	}{
		{"only nori prefixed", []string{"analysis-icu", "opensearch-analysis-nori", "analysis-kuromoji", "analysis-smartcn"}},
		{"every analysis plugin prefixed", []string{"opensearch-analysis-icu", "opensearch-analysis-nori", "opensearch-analysis-kuromoji", "opensearch-analysis-smartcn"}},
	}

	for _, naming := range namings {
		t.Run(naming.Name, func(t *testing.T) {
			recorder := &common.ClusterRecorder{}
			th, impl := setupCJKCluster(t, recorder, naming.Plugins)
			require.Nil(t, impl.Start(context.Background()))

			expectedSubFields := map[string]string{
				"nori":     "mm_nori",
				"kuromoji": "mm_kuromoji",
				"smartcn":  "mm_smartcn",
			}

			t.Run("the posts index template maps every CJK sub-field", func(t *testing.T) {
				template := recorder.PostsTemplate()
				require.NotEmpty(t, template, "no posts index template was created")

				require.Equal(t, expectedSubFields, common.TemplatePropertyFields(t, template, "message"))
				require.Equal(t, expectedSubFields, common.TemplatePropertyFields(t, template, "attachments"))
				require.Subset(t, common.TemplateAnalyzers(t, template), []string{"mm_nori", "mm_kuromoji", "mm_smartcn"})
			})

			channels := model.ChannelList{{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}}

			searchBody := func(t *testing.T, terms string) []byte {
				t.Helper()

				recorder.ResetSearches()
				_, _, _, appErr := impl.SearchPosts(channels, model.ParseSearchParams(terms, 0), 0, 20)
				require.Nil(t, appErr)

				bodies := recorder.SearchBodies()
				require.Len(t, bodies, 1)

				return bodies[0]
			}

			searchFields := func(t *testing.T, terms string) [][]string {
				t.Helper()

				return common.SimpleQueryStringFields(t, searchBody(t, terms))
			}

			t.Run("a Korean query only searches the nori sub-field", func(t *testing.T) {
				require.ElementsMatch(t, [][]string{
					{"message", "message.nori"},
					{"attachments", "attachments.nori"},
				}, common.DistinctTextFieldLists(searchFields(t, "버거")))
			})

			t.Run("a Japanese query only searches the kuromoji sub-field", func(t *testing.T) {
				require.ElementsMatch(t, [][]string{
					{"message", "message.kuromoji"},
					{"attachments", "attachments.kuromoji"},
				}, common.DistinctTextFieldLists(searchFields(t, "食べる")))
			})

			t.Run("a Chinese query searches the kuromoji and smartcn sub-fields", func(t *testing.T) {
				require.ElementsMatch(t, [][]string{
					{"message", "message.kuromoji", "message.smartcn"},
					{"attachments", "attachments.kuromoji", "attachments.smartcn"},
				}, common.DistinctTextFieldLists(searchFields(t, "电脑")))
			})

			t.Run("excluded terms pick their sub-fields from their own script", func(t *testing.T) {
				byQuery := common.SimpleQueryStringFieldsByQuery(t, searchBody(t, "电脑 -버거"))

				require.ElementsMatch(t, [][]string{
					{"message", "message.kuromoji", "message.smartcn"},
					{"attachments", "attachments.kuromoji", "attachments.smartcn"},
				}, common.DistinctTextFieldLists(byQuery["电脑"]))
				require.ElementsMatch(t, [][]string{
					{"message", "message.nori"},
					{"attachments", "attachments.nori"},
				}, common.DistinctTextFieldLists(byQuery["버거"]))
			})

			t.Run("a non-CJK query only searches the base fields", func(t *testing.T) {
				common.RequireOnlyBaseFields(t, searchFields(t, "search"))
			})

			t.Run("a CJK query only searches the base fields when CJK analyzers are disabled", func(t *testing.T) {
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ElasticsearchSettings.EnableCJKAnalyzers = false
				})
				defer th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ElasticsearchSettings.EnableCJKAnalyzers = true
				})

				common.RequireOnlyBaseFields(t, searchFields(t, "검색"))
			})
		})
	}
}

// TestCJKAnalyzersWithoutAnyCJKPlugin covers a cluster that reports no CJK analyzer plugin: the
// posts index template gets no CJK sub-fields and CJK queries search only the base fields.
func TestCJKAnalyzersWithoutAnyCJKPlugin(t *testing.T) {
	recorder := &common.ClusterRecorder{}
	_, impl := setupCJKCluster(t, recorder, []string{"analysis-icu"})
	require.Nil(t, impl.Start(context.Background()))

	template := recorder.PostsTemplate()
	require.NotEmpty(t, template, "no posts index template was created")
	require.Empty(t, common.TemplatePropertyFields(t, template, "message"))

	channels := model.ChannelList{{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}}
	_, _, _, appErr := impl.SearchPosts(channels, model.ParseSearchParams("검색", 0), 0, 20)
	require.Nil(t, appErr)

	bodies := recorder.SearchBodies()
	require.Len(t, bodies, 1)
	common.RequireOnlyBaseFields(t, common.SimpleQueryStringFields(t, bodies[0]))
}

func (s *OpensearchInterfaceTestSuite) SetupSuite() {
	if os.Getenv("IS_CI") == "true" {
		os.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", "http://opensearch:9201")
		os.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", "opensearch")
	}

	s.th = api4.SetupEnterprise(s.T()).InitBasic(s.T())
	s.CommonTestSuite.TH = s.th
	s.CommonTestSuite.GetDocumentFn = func(index, documentID string) (bool, json.RawMessage, error) {
		resp, err := s.client.Document.Get(s.ctx, opensearchapi.DocumentGetReq{
			Index:      index,
			DocumentID: documentID,
		})
		if resp == nil {
			return false, nil, err
		}
		return resp.Found, resp.Source, err
	}
	s.CommonTestSuite.RefreshIndexFn = func() error {
		_, err := s.client.Indices.Refresh(context.Background(), nil)
		return err
	}
	s.CommonTestSuite.CreateIndexFn = func(index string) error {
		_, err := s.client.Indices.Create(s.ctx, opensearchapi.IndicesCreateReq{
			Index: index,
		})
		return err
	}
	s.CommonTestSuite.CreateIndexWithBodyFn = func(index, body string) error {
		_, err := s.client.Indices.Create(s.ctx, opensearchapi.IndicesCreateReq{
			Index: index,
			Body:  strings.NewReader(body),
		})
		return err
	}
	s.CommonTestSuite.IndexDocumentFn = func(index, documentID, body string) error {
		_, err := s.client.Index(s.ctx, opensearchapi.IndexReq{
			Index:      index,
			DocumentID: documentID,
			Body:       strings.NewReader(body),
		})
		return err
	}
	s.CommonTestSuite.DeleteIndexTemplateFn = func(name string) error {
		_, err := s.client.IndexTemplate.Delete(s.ctx, opensearchapi.IndexTemplateDeleteReq{IndexTemplate: name})
		return err
	}
	s.CommonTestSuite.GetMappingFn = func(index string) (json.RawMessage, error) {
		res, err := s.client.Indices.Mapping.Get(s.ctx, &opensearchapi.MappingGetReq{Indices: []string{index}})
		if err != nil {
			return nil, err
		}
		return res.GetIndices()[index].Mappings, nil
	}
	s.CommonTestSuite.GetIndexFn = func(indexPattern string) ([]string, error) {
		res, err := s.client.Indices.Get(s.ctx, opensearchapi.IndicesGetReq{
			Indices: []string{indexPattern},
		})
		if err != nil {
			return nil, err
		}
		var names []string
		for name := range *res.IndicesGetRespData {
			names = append(names, name)
		}
		return names, nil
	}

	// Set up the state for the tests.
	s.th.App.UpdateConfig(func(cfg *model.Config) {
		if os.Getenv("IS_CI") == "true" {
			*cfg.ElasticsearchSettings.ConnectionURL = "http://opensearch:9201"
		} else {
			*cfg.ElasticsearchSettings.ConnectionURL = "http://localhost:9201"
		}
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = true
		*cfg.ElasticsearchSettings.EnableSearching = true
		*cfg.ElasticsearchSettings.EnableAutocomplete = true
		*cfg.ElasticsearchSettings.LiveIndexingBatchSize = 1
		*cfg.SqlSettings.DisableDatabaseSearch = true
	})
	s.th.App.Srv().SetLicense(model.NewTestLicense())

	if s.fileBackend == nil {
		s.fileBackend = &mocks.FileBackend{}
	}

	// Initialise other stuff for the test.
	s.client = createTestClient(s.T(), s.th.Context, s.th.App.Config(), s.th.App.FileBackend())
	s.ctx = context.Background()

	// Register search engine
	s.th.App.SearchEngine().RegisterElasticsearchEngine(&OpensearchInterfaceImpl{Platform: s.th.Server.Platform()})
}

func (s *OpensearchInterfaceTestSuite) TearDownSuite() {
	if os.Getenv("IS_CI") == "true" {
		os.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", "http://elasticsearch:9201")
		os.Unsetenv("MM_ELASTICSEARCHSETTINGS_BACKEND")
	}
}

func (s *OpensearchInterfaceTestSuite) SetupTest() {
	if strings.Contains(s.T().Name(), "CJK") {
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ElasticsearchSettings.EnableCJKAnalyzers = true
		})
	} else {
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ElasticsearchSettings.EnableCJKAnalyzers = false
		})
	}

	s.CommonTestSuite.ESImpl = s.th.App.SearchEngine().ElasticsearchEngine

	if s.CommonTestSuite.ESImpl.IsActive() {
		appErr := s.CommonTestSuite.ESImpl.Stop()
		s.Require().Nil(appErr)
	}

	s.Require().Nil(s.CommonTestSuite.ESImpl.Start(context.Background()))

	s.Nil(s.CommonTestSuite.ESImpl.PurgeIndexes(s.th.Context))
	s.NoError(s.RefreshIndexFn())
}

func (s *OpensearchInterfaceTestSuite) newBulk(client *opensearchapi.Client) *Bulk {
	return NewBulk(
		common.BulkSettings{
			FlushBytes:    0,
			FlushInterval: 0,
			FlushNumReqs:  0,
		},
		client,
		time.Second,
		s.th.Server.Platform().Log())
}

func (s *OpensearchInterfaceTestSuite) TestStopReleasesBothBulkProcessors() {
	impl := s.CommonTestSuite.ESImpl.(*OpensearchInterfaceImpl)
	impl.bulkProcessor = s.newBulk(s.client)
	impl.syncBulkProcessor = s.newBulk(s.client)
	impl.ready.Store(1)
	impl.healthy.Store(1)

	s.Require().Nil(impl.Stop())
	s.Require().Nil(impl.bulkProcessor)
	s.Require().Nil(impl.syncBulkProcessor)
	s.Require().Nil(impl.client)
	s.Require().Equal(int32(0), impl.ready.Load())
	s.Require().Equal(int32(0), impl.healthy.Load())

	// Stop is idempotent after all resources have been detached.
	s.Require().Nil(impl.Stop())
}

type failingRoundTripper struct {
	calls atomic.Int32
}

func (t *failingRoundTripper) RoundTrip(_ *http.Request) (*http.Response, error) {
	t.calls.Add(1)
	return nil, errors.New("bulk request failed")
}

func (s *OpensearchInterfaceTestSuite) TestStopAttemptsBothBulkProcessorsAfterError() {
	transport := &failingRoundTripper{}
	client, err := opensearchapi.NewClient(opensearchapi.Config{
		Client: opensearch.Config{
			Addresses:    []string{"http://localhost:9201"},
			DisableRetry: true,
			Transport:    transport,
		},
	})
	s.Require().NoError(err)

	impl := s.CommonTestSuite.ESImpl.(*OpensearchInterfaceImpl)
	impl.client = client
	impl.bulkProcessor = s.newBulk(client)
	impl.bulkProcessor.pendingRequests = 1
	impl.syncBulkProcessor = s.newBulk(client)
	impl.syncBulkProcessor.pendingRequests = 1
	impl.ready.Store(1)
	impl.healthy.Store(1)

	s.Require().Nil(impl.Stop())
	s.Require().Equal(int32(2), transport.calls.Load())
	s.Require().Nil(impl.bulkProcessor)
	s.Require().Nil(impl.syncBulkProcessor)
}

func (s *OpensearchInterfaceTestSuite) TestStopCleansPartiallyInitializedEngine() {
	impl := s.CommonTestSuite.ESImpl.(*OpensearchInterfaceImpl)
	impl.client = s.client
	impl.bulkProcessor = s.newBulk(s.client)
	impl.syncBulkProcessor = s.newBulk(s.client)
	impl.ready.Store(0)
	impl.healthy.Store(1)

	s.Require().Nil(impl.Stop())
	s.Require().Nil(impl.bulkProcessor)
	s.Require().Nil(impl.syncBulkProcessor)
	s.Require().Nil(impl.client)
	s.Require().Equal(int32(0), impl.ready.Load())
	s.Require().Equal(int32(0), impl.healthy.Load())
}

func (s *OpensearchInterfaceTestSuite) TestSyncBulkIndexChannels() {
	s.Run("Should index multiple channels successfully", func() {
		// Create test channels
		channel1 := &model.Channel{
			TeamId:      s.th.BasicTeam.Id,
			Type:        model.ChannelTypeOpen,
			Name:        "test-channel-1",
			DisplayName: "Test Channel 1",
		}
		channel1.PreSave()

		channel2 := &model.Channel{
			TeamId:      s.th.BasicTeam.Id,
			Type:        model.ChannelTypePrivate,
			Name:        "test-channel-2",
			DisplayName: "Test Channel 2",
		}
		channel2.PreSave()

		channels := []*model.Channel{channel1, channel2}

		// Mock getUserIDsForChannel function
		getUserIDsForChannel := func(channel *model.Channel) ([]string, error) {
			return []string{s.th.BasicUser.Id, s.th.BasicUser2.Id}, nil
		}

		teamMemberIDs := []string{s.th.BasicUser.Id, s.th.BasicUser2.Id}

		// Test the bulk indexing
		appErr := s.CommonTestSuite.ESImpl.SyncBulkIndexChannels(s.th.Context, channels, getUserIDsForChannel, teamMemberIDs)
		s.Require().Nil(appErr)

		// Refresh the index to ensure data is searchable
		s.Require().NoError(s.CommonTestSuite.RefreshIndexFn())

		// Verify both channels are indexed
		found, _, err := s.CommonTestSuite.GetDocumentFn("channels", channel1.Id)
		s.Require().NoError(err)
		s.Require().True(found)

		found, _, err = s.CommonTestSuite.GetDocumentFn("channels", channel2.Id)
		s.Require().NoError(err)
		s.Require().True(found)
	})

	s.Run("Should handle empty channels list", func() {
		getUserIDsForChannel := func(channel *model.Channel) ([]string, error) {
			return []string{}, nil
		}

		appErr := s.CommonTestSuite.ESImpl.SyncBulkIndexChannels(s.th.Context, []*model.Channel{}, getUserIDsForChannel, []string{})
		s.Require().Nil(appErr)
	})

	s.Run("Should handle getUserIDsForChannel error", func() {
		channel := &model.Channel{
			TeamId:      s.th.BasicTeam.Id,
			Type:        model.ChannelTypeOpen,
			Name:        "test-channel-error",
			DisplayName: "Test Channel Error",
		}
		channel.PreSave()

		getUserIDsForChannel := func(channel *model.Channel) ([]string, error) {
			return nil, model.NewAppError("TestError", "test.error", nil, "", 500)
		}

		appErr := s.CommonTestSuite.ESImpl.SyncBulkIndexChannels(s.th.Context, []*model.Channel{channel}, getUserIDsForChannel, []string{})
		s.Require().NotNil(appErr)
		s.Require().Contains(appErr.Error(), "test.error")
	})
}

// TestNoIndexesGracefulHandling verifies that write and search operations
// return nil/empty (not an error) when no indexes exist yet. This covers the
// state before any reindex has run: the index templates are present but the
// actual indexes have never been created.
func (s *OpensearchInterfaceTestSuite) TestNoIndexesGracefulHandling() {
	// SetupTest already calls PurgeIndexes, so there are no indexes at this point.
	impl := s.CommonTestSuite.ESImpl
	rctx := s.th.Context

	s.Run("BackfillPostsChannelType", func() {
		appErr := impl.BackfillPostsChannelType(rctx, []string{"channel1", "channel2"}, "O")
		s.Nil(appErr)
	})

	s.Run("DeleteChannelPosts", func() {
		appErr := impl.DeleteChannelPosts(rctx, s.th.BasicChannel.Id)
		s.Nil(appErr)
	})

	s.Run("DeleteUserPosts", func() {
		appErr := impl.DeleteUserPosts(rctx, s.th.BasicUser.Id)
		s.Nil(appErr)
	})

	s.Run("UpdatePostsChannelTypeByChannelId", func() {
		appErr := impl.UpdatePostsChannelTypeByChannelId(rctx, s.th.BasicChannel.Id, "O")
		s.Nil(appErr)
	})

	s.Run("SearchFiles", func() {
		channels := model.ChannelList{s.th.BasicChannel}
		params := model.ParseSearchParams("test", 0)
		fileIDs, _, appErr := impl.SearchFiles(channels, params, 0, 20)
		s.Nil(appErr)
		s.Empty(fileIDs)
	})

	s.Run("DeletePostFiles", func() {
		appErr := impl.DeletePostFiles(rctx, s.th.BasicPost.Id)
		s.Nil(appErr)
	})

	s.Run("DeleteUserFiles", func() {
		appErr := impl.DeleteUserFiles(rctx, s.th.BasicUser.Id)
		s.Nil(appErr)
	})

	s.Run("DeleteFilesBatch", func() {
		appErr := impl.DeleteFilesBatch(rctx, model.GetMillis(), 1000)
		s.Nil(appErr)
	})
}

func (s *OpensearchInterfaceTestSuite) TestTemplateCreationClientError() {
	s.Run("Should handle error with CausedBy information from opensearch", func() {
		// Invalid template request that will trigger an error with caused_by
		invalidTemplateBody := map[string]any{
			"index_patterns": []string{"test-invalid-*"},
			"template": map[string]any{
				"settings": map[string]any{
					"analysis": map[string]any{
						"analyzer": map[string]any{
							"my_analyzer": map[string]any{
								"type":      "custom",
								"tokenizer": "nonexistent_tokenizer",
							},
						},
					},
				},
			},
		}

		templateBytes, err := json.Marshal(invalidTemplateBody)
		s.Require().NoError(err)

		_, err = s.client.IndexTemplate.Create(s.ctx, opensearchapi.IndexTemplateCreateReq{
			IndexTemplate: "test-invalid-template",
			Body:          bytes.NewReader(templateBytes),
		})

		var osErr *opensearch.StructError
		s.Require().ErrorAs(err, &osErr)

		s.Require().NotNil(osErr.Err.CausedBy, "Expected CausedBy to be present")
		s.Require().NotEmpty(osErr.Err.CausedBy.Type)
		s.Require().NotEmpty(osErr.Err.CausedBy.Reason)

		// clean up after test
		_, _ = s.client.IndexTemplate.Delete(s.ctx, opensearchapi.IndexTemplateDeleteReq{
			IndexTemplate: "test-invalid-template",
		})
	})
}

// TestTestConfigLeavesEngineStateUnchanged checks that TestConfig only probes the cluster: it must
// not start a stopped engine, nor change what a running engine reports when given a candidate
// config that points at another cluster.
func TestTestConfigLeavesEngineStateUnchanged(t *testing.T) {
	th, impl := setupCJKCluster(t, &common.ClusterRecorder{}, []string{"analysis-nori"})

	require.Nil(t, impl.TestConfig(th.Context, th.App.Config()))
	require.False(t, impl.IsActive())
	require.Nil(t, impl.client)
	require.Nil(t, impl.syncBulkProcessor)
	require.Zero(t, impl.GetVersion())
	require.Empty(t, impl.GetFullVersion())
	require.Empty(t, impl.GetPlugins())

	require.Nil(t, impl.Start(context.Background()))
	client := impl.client

	otherCluster := httptest.NewServer(infoHandler("3.0.0"))
	t.Cleanup(otherCluster.Close)
	candidate := th.App.Config().Clone()
	*candidate.ElasticsearchSettings.ConnectionURL = otherCluster.URL

	require.Nil(t, impl.TestConfig(th.Context, candidate))
	require.True(t, impl.IsActive())
	require.Same(t, client, impl.client)
	require.Equal(t, 2, impl.GetVersion())
	require.Equal(t, "2.11.0", impl.GetFullVersion())
	require.Equal(t, []string{"analysis-nori"}, impl.GetPlugins())
}

// lifecycleCluster serves a fake cluster for the watcher lifecycle tests. While
// down is set it fails every request with a status the client doesn't retry,
// and counts the failed version requests so a test can tell Start() failed.
func lifecycleCluster(t *testing.T, down *atomic.Bool, failedVersionRequests *atomic.Int32) *httptest.Server {
	cluster := pluginsHandler(t, &common.ClusterRecorder{}, []string{"analysis-icu"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			if r.Method == http.MethodGet && r.URL.Path == "/" {
				failedVersionRequests.Add(1)
			}
			return
		}
		if r.URL.Path == "/_cluster/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"cluster_name":"test","status":"green"}`)
			return
		}
		cluster(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

// setupWatchedEngine registers a fresh engine with the platform and starts the
// search engine watcher on it, so tests go through the real Start() path.
func setupWatchedEngine(t *testing.T, serverURL string, enableIndexing bool) (*api4.TestHelper, *OpensearchInterfaceImpl) {
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", serverURL)
	t.Setenv("MM_ELASTICSEARCHSETTINGS_BACKEND", model.ElasticsearchSettingsOSBackend)

	th := api4.SetupEnterpriseWithServerOptions(t, nil)
	ps := th.Server.Platform()
	ps.StopSearchEngine()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.ConnectionURL = serverURL
		*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsOSBackend
		*cfg.ElasticsearchSettings.EnableIndexing = enableIndexing
		*cfg.ElasticsearchSettings.LiveIndexingBatchSize = 1
	})
	th.App.Srv().SetLicense(model.NewTestLicense())

	impl := &OpensearchInterfaceImpl{Platform: ps}
	th.App.SearchEngine().RegisterElasticsearchEngine(impl)
	configListenerID, licenseListenerID := ps.StartSearchEngine()
	t.Cleanup(func() {
		ps.StopSearchEngine()
		ps.RemoveConfigListener(configListenerID)
		ps.RemoveLicenseListener(licenseListenerID)
	})

	return th, impl
}

func hasSyncBulkProcessor(engine *OpensearchInterfaceImpl) bool {
	engine.mutex.RLock()
	defer engine.mutex.RUnlock()
	return engine.syncBulkProcessor != nil
}

// TestTestConfigThenSavingConfigStartsEngine follows TestConfig, then saving the
// tested config, through the watcher to a full Start().
func TestTestConfigThenSavingConfigStartsEngine(t *testing.T) {
	var down atomic.Bool
	var failedVersionRequests atomic.Int32
	server := lifecycleCluster(t, &down, &failedVersionRequests)
	th, impl := setupWatchedEngine(t, server.URL, false)
	require.False(t, impl.IsActive())

	submittedConfig := th.App.Config().Clone()
	*submittedConfig.ElasticsearchSettings.EnableIndexing = true
	require.Nil(t, impl.TestConfig(th.Context, submittedConfig))
	require.False(t, impl.IsActive())
	require.Nil(t, impl.client)
	require.False(t, hasSyncBulkProcessor(impl))

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ElasticsearchSettings.EnableIndexing = true
	})

	require.Eventually(t, func() bool {
		return impl.IsActive() && hasSyncBulkProcessor(impl)
	}, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, "2.11.0", impl.GetFullVersion())
	require.Equal(t, []string{"analysis-icu"}, impl.GetPlugins())
}

// TestTestElasticsearchStartsEngineWithoutWaitingForBackoff covers a saved
// cluster that comes back while the watcher waits out its retry backoff: a
// successful connection test starts the engine through the watcher right away.
func TestTestElasticsearchStartsEngineWithoutWaitingForBackoff(t *testing.T) {
	var down atomic.Bool
	var failedVersionRequests atomic.Int32
	down.Store(true)
	server := lifecycleCluster(t, &down, &failedVersionRequests)
	th, impl := setupWatchedEngine(t, server.URL, true)

	// Wait for the watcher's first Start() to fail; it then backs off for 15s.
	require.Eventually(t, func() bool {
		return failedVersionRequests.Load() >= 1
	}, 5*time.Second, 10*time.Millisecond)
	require.Never(t, impl.IsActive, 200*time.Millisecond, 10*time.Millisecond)

	down.Store(false)
	require.Nil(t, th.App.TestElasticsearch(th.Context, th.App.Config().Clone()))

	require.Eventually(t, func() bool {
		return impl.IsActive() && hasSyncBulkProcessor(impl)
	}, 5*time.Second, 10*time.Millisecond)
}
