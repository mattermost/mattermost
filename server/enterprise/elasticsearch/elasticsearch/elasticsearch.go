// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package elasticsearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	elastic "github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/typedapi/core/deletebyquery"
	"github.com/elastic/go-elasticsearch/v8/typedapi/core/search"
	"github.com/elastic/go-elasticsearch/v8/typedapi/core/updatebyquery"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/highlighterencoder"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/operator"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/scriptlanguage"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/sortorder"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/enterprise/elasticsearch/common"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine"
)

const elasticsearchMinVersion = 8
const elasticsearchMaxVersion = 9

var (
	purgeIndexListAllowedIndexes = []string{common.IndexBaseChannels}
)

type ElasticsearchInterfaceImpl struct {
	client      *elastic.TypedClient
	mutex       sync.RWMutex
	ready       atomic.Int32
	healthy     atomic.Int32 // 1 = reachable, 0 = unreachable (set by watcher)
	version     int
	fullVersion string
	plugins     []string

	bulkProcessor     BulkClient
	syncBulkProcessor BulkClient
	Platform          *platform.PlatformService
}

func getJSONOrErrorStr(obj any) string {
	b, err := json.Marshal(obj)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// wrapElasticsearchTemplateError preserves the original Elasticsearch error while adding the nested
// cause details that the generated client's Error method omits. Only the cause type and reason are
// included so stack traces and arbitrary metadata from the backend do not end up in the normal
// startup error.
func wrapElasticsearchTemplateError(err error) error {
	if err == nil {
		return nil
	}

	var elasticsearchErr *types.ElasticsearchError
	if !errors.As(err, &elasticsearchErr) || elasticsearchErr == nil {
		return err
	}

	causes := formatElasticsearchCauses(elasticsearchErr.ErrorCause.CausedBy)
	if causes == "" {
		return err
	}

	return fmt.Errorf("caused by: %s: %w", causes, err)
}

func formatElasticsearchCauses(cause *types.ErrorCause) string {
	causes := make([]string, 0)
	for cause != nil {
		reason := ""
		if cause.Reason != nil {
			reason = *cause.Reason
		}
		if reason == "" {
			causes = append(causes, fmt.Sprintf("[%s]", cause.Type))
		} else {
			causes = append(causes, fmt.Sprintf("[%s] %s", cause.Type, reason))
		}
		cause = cause.CausedBy
	}
	return strings.Join(causes, " -> ")
}

func (*ElasticsearchInterfaceImpl) UpdateConfig(cfg *model.Config) {
	// Not needed, it use the `Server` stored internally to get always the last version
}

func (*ElasticsearchInterfaceImpl) GetName() string {
	return "elasticsearch"
}

func (es *ElasticsearchInterfaceImpl) IsEnabled() bool {
	return *es.Platform.Config().ElasticsearchSettings.EnableIndexing
}

func (es *ElasticsearchInterfaceImpl) IsActive() bool {
	return *es.Platform.Config().ElasticsearchSettings.EnableIndexing && es.ready.Load() == 1
}

func (es *ElasticsearchInterfaceImpl) IsHealthy() bool {
	return es.healthy.Load() == 1
}

func (es *ElasticsearchInterfaceImpl) SetHealthy(healthy bool) {
	if healthy {
		es.healthy.Store(1)
	} else {
		es.healthy.Store(0)
	}
}

func (es *ElasticsearchInterfaceImpl) IsIndexingEnabled() bool {
	return *es.Platform.Config().ElasticsearchSettings.EnableIndexing
}

func (es *ElasticsearchInterfaceImpl) IsSearchEnabled() bool {
	return *es.Platform.Config().ElasticsearchSettings.EnableSearching
}

func (es *ElasticsearchInterfaceImpl) IsAutocompletionEnabled() bool {
	return *es.Platform.Config().ElasticsearchSettings.EnableAutocomplete
}

func (es *ElasticsearchInterfaceImpl) IsIndexingSync() bool {
	return *es.Platform.Config().ElasticsearchSettings.LiveIndexingBatchSize <= 1
}

// fetchServerInfo retrieves and stores the server version and plugins from the given client.
func (es *ElasticsearchInterfaceImpl) fetchServerInfo(ctx context.Context, client *elastic.TypedClient) *model.AppError {
	version, major, appErr := checkVersion(ctx, client, es.Platform.Log())
	if appErr != nil {
		return appErr
	}

	es.version = major
	es.fullVersion = version

	// Plugin information is advisory: it is used for optional analyzers and Support Packets only.
	// CAT omits nodes with no plugins, so this inventory must not be used to prove cluster-wide absence.
	resp, err := client.API.Cat.Plugins().Format("json").H("component").Do(ctx)
	if err != nil {
		es.Platform.Log().Warn("Error retrieving elasticsearch plugins", mlog.Err(err))
		return nil
	}

	es.plugins = nil
	for _, plugin := range resp {
		if plugin.Component != nil && *plugin.Component != "" {
			es.plugins = append(es.plugins, *plugin.Component)
		}
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) Start(ctx context.Context) *model.AppError {
	if license := es.Platform.License(); license == nil || !*license.Features.Elasticsearch || !*es.Platform.Config().ElasticsearchSettings.EnableIndexing {
		return nil
	}

	es.mutex.Lock()
	defer es.mutex.Unlock()

	if es.ready.Load() != 0 {
		return nil
	}

	var appErr *model.AppError
	if es.client, appErr = createTypedClient(es.Platform.Log(), es.Platform.Config(), es.Platform.FileBackend(), true); appErr != nil {
		return appErr
	}

	if appErr = es.fetchServerInfo(ctx, es.client); appErr != nil {
		return appErr
	}

	var err error
	opts := []func(*types.IndexTemplateMapping){}
	// Set up additional analyzers to use in the post index template if CJK analyzers are enabled
	if *es.Platform.Config().ElasticsearchSettings.EnableCJKAnalyzers {
		if common.HasAnalysisPlugin(es.plugins, "analysis-nori") {
			opts = append(opts, common.WithNoriAnalyzer())
		}
		if common.HasAnalysisPlugin(es.plugins, "analysis-kuromoji") {
			opts = append(opts, common.WithKuromojiAnalyzer())
		}
		if common.HasAnalysisPlugin(es.plugins, "analysis-smartcn") {
			opts = append(opts, common.WithSmartCNAnalyzer())
		}
	}

	// Set up posts index template.
	_, err = es.client.API.Indices.PutIndexTemplate(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBasePosts).
		Request(common.GetPostTemplate(es.Platform.Config(), opts...)).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.start", "ent.elasticsearch.create_template_posts_if_not_exists.template_create_failed", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(wrapElasticsearchTemplateError(err))
	}

	// Post indexes created before the mentions mappings joined the template don't
	// have them. Without them, newly indexed posts would map mentions dynamically as
	// analyzed text, which can't be changed later without a reindex, so stop here.
	_, err = es.client.API.Indices.PutMapping(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBasePosts + "*").
		AllowNoIndices(true).
		Properties(common.PostMentionsProperties()).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.start", "ent.elasticsearch.start.post_mappings_update_failed", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(wrapElasticsearchTemplateError(err))
	}

	// Set up channels index template.
	_, err = es.client.API.Indices.PutIndexTemplate(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseChannels).
		Request(common.GetChannelTemplate(es.Platform.Config())).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.start", "ent.elasticsearch.create_template_channels_if_not_exists.template_create_failed", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(wrapElasticsearchTemplateError(err))
	}

	// Set up users index template.
	_, err = es.client.API.Indices.PutIndexTemplate(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseUsers).
		Request(common.GetUserTemplate(es.Platform.Config())).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.start", "ent.elasticsearch.create_template_users_if_not_exists.template_create_failed", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(wrapElasticsearchTemplateError(err))
	}

	// Set up files index template.
	_, err = es.client.API.Indices.PutIndexTemplate(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles).
		Request(common.GetFileInfoTemplate(es.Platform.Config())).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.start", "ent.elasticsearch.create_template_file_info_if_not_exists.template_create_failed", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(wrapElasticsearchTemplateError(err))
	}

	esSettings := es.Platform.Config().ElasticsearchSettings
	if *esSettings.LiveIndexingBatchSize > 1 {
		es.bulkProcessor, err = NewBulk(
			common.BulkSettings{
				FlushBytes:    0,
				FlushInterval: common.BulkFlushInterval,
				FlushNumReqs:  *esSettings.LiveIndexingBatchSize,
			},
			es.client,
			time.Duration(*esSettings.RequestTimeoutSeconds)*time.Second,
			es.Platform.Log())

		if err != nil {
			return model.NewAppError("elasticsearch.start",
				"ent.elasticsearch.create_processor.bulk_processor_create_failed",
				nil, "",
				http.StatusInternalServerError).Wrap(err)
		}
	}

	es.syncBulkProcessor, err = NewBulk(
		common.BulkSettings{
			FlushBytes:    common.BulkFlushBytes,
			FlushInterval: 0,
			FlushNumReqs:  0,
		},
		es.client,
		time.Duration(*esSettings.RequestTimeoutSeconds)*time.Second,
		es.Platform.Log())

	if err != nil {
		if es.bulkProcessor != nil {
			if stopErr := es.bulkProcessor.Stop(); stopErr != nil && es.Platform != nil {
				es.Platform.Log().Warn("Error stopping bulk processor after synchronous processor creation failed", mlog.Err(stopErr))
			}
			es.bulkProcessor = nil
		}
		return model.NewAppError("elasticsearch.start",
			"ent.elasticsearch.create_processor.sync_bulk_processor_create_failed",
			nil, "",
			http.StatusInternalServerError).Wrap(err)
	}

	es.ready.Store(1)
	es.healthy.Store(1)

	return nil
}

// snapshotClient returns the current client reference under the read lock,
// releasing the lock before returning. This lets HealthCheck make a blocking
// network call without holding the RLock for its full duration.
//
// Why this matters: the health check can block for up to 5 seconds when the
// server is unreachable. Holding the RLock that long would block Stop() and
// Start() (which need the write lock) — exactly when fast lifecycle
// transitions matter most.
//
// Why we can't drop the mutex entirely: Stop() updates readiness and detaches
// the client under the write lock. Without synchronization, HealthCheck could
// race with that transition and observe an inconsistent readiness/client
// snapshot. Using atomic.Pointer for the client would work but would be a
// larger refactor across all methods. Copying the reference under the lock is
// the minimal, safe fix.
//
// Worst case after releasing the lock: Stop() runs and nils es.client while
// our snapshot is in-flight. The snapshot remains valid (Stop doesn't close
// the HTTP transport), so the call completes or times out normally — the
// next health check cycle will pick up the new state.
func (es *ElasticsearchInterfaceImpl) snapshotClient() (*elastic.TypedClient, bool) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return nil, false
	}
	return es.client, true
}

func (es *ElasticsearchInterfaceImpl) HealthCheck(_ request.CTX) *model.AppError {
	client, ok := es.snapshotClient()
	if !ok {
		return model.NewAppError("Elasticsearch.HealthCheck", "ent.elasticsearch.healthcheck.not_started.app_error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.Cluster.Health().Do(ctx); err != nil {
		return model.NewAppError("Elasticsearch.HealthCheck", "ent.elasticsearch.healthcheck.unreachable.app_error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusBadGateway).Wrap(err)
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) Stop() *model.AppError {
	es.mutex.Lock()
	defer es.mutex.Unlock()

	es.ready.Store(0)
	es.healthy.Store(0)

	bulkProcessor := es.bulkProcessor
	syncBulkProcessor := es.syncBulkProcessor
	es.client = nil
	es.bulkProcessor = nil
	es.syncBulkProcessor = nil

	if bulkProcessor != nil {
		if err := bulkProcessor.Stop(); err != nil && es.Platform != nil {
			es.Platform.Log().Warn("Error stopping bulk processor", mlog.Err(err))
		}
	}
	if syncBulkProcessor != nil {
		if err := syncBulkProcessor.Stop(); err != nil && es.Platform != nil {
			es.Platform.Log().Warn("Error stopping synchronous bulk processor", mlog.Err(err))
		}
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) GetVersion() int {
	return es.version
}

func (es *ElasticsearchInterfaceImpl) GetFullVersion() string {
	return es.fullVersion
}

func (es *ElasticsearchInterfaceImpl) GetPlugins() []string {
	return es.plugins
}

func (es *ElasticsearchInterfaceImpl) IndexPost(post *model.Post, teamId string, channelType string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.IndexPost", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexName := common.BuildPostIndexName(*es.Platform.Config().ElasticsearchSettings.AggregatePostsAfterDays,
		*es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBasePosts, *es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBasePosts_MONTH, time.Now(), post.CreateAt)

	searchPost, err := common.ESPostFromPost(post, teamId, channelType, es.Platform.Config().FeatureFlags.MmBlocksEnabled)
	if err != nil {
		return model.NewAppError("Elasticsearch.IndexPost", "ent.elasticsearch.index_post.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if es.bulkProcessor != nil {
		err = es.bulkProcessor.IndexOp(types.IndexOperation{
			Index_: new(indexName),
			Id_:    new(searchPost.Id),
		}, searchPost)
		if err != nil {
			return model.NewAppError("Elasticsearch.IndexPost", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Index(indexName).
			Id(post.Id).
			Document(searchPost).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.IndexPost", "ent.elasticsearch.index_post.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	metrics := es.Platform.Metrics()
	if metrics != nil {
		metrics.IncrementPostIndexCounter()
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) getPostIndexNames() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	indexes, err := es.client.API.Indices.Get("_all").Do(ctx)
	if err != nil {
		return nil, err
	}
	postIndexes := make([]string, 0)
	for name := range indexes {
		if strings.HasPrefix(name, *es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBasePosts) {
			postIndexes = append(postIndexes, name)
		}
	}
	return postIndexes, nil
}

func (es *ElasticsearchInterfaceImpl) getFieldVariants(fieldName string, query string) []string {
	variants := []string{fieldName}

	if es.Platform.Config().ElasticsearchSettings.EnableCJKAnalyzers == nil ||
		!*es.Platform.Config().ElasticsearchSettings.EnableCJKAnalyzers {
		return variants
	}

	return append(variants, common.CJKFieldVariants(fieldName, query, es.plugins)...)
}

// totalHits returns a search response's hits.total as a count and relation,
// zero and empty when the response has none.
func totalHits(total *types.TotalHits) (int64, string) {
	if total == nil {
		return 0, ""
	}
	return total.Value, total.Relation.String()
}

func (es *ElasticsearchInterfaceImpl) SearchPosts(channels model.ChannelList, searchParams []*model.SearchParams, page, perPage int) ([]string, model.PostSearchMatches, searchengine.SearchPageInfo, *model.AppError) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return []string{}, nil, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchPosts", "ent.elasticsearch.search_posts.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	if perPage <= 0 {
		return []string{}, nil, searchengine.SearchPageInfo{}, nil
	}

	var channelIds []string
	for _, channel := range channels {
		channelIds = append(channelIds, channel.Id)
	}

	var termQueries, notTermQueries, highlightQueries []types.Query
	var filters, notFilters []types.Query
	for i, params := range searchParams {
		newTerms := []string{}
		for term := range strings.SplitSeq(params.Terms, " ") {
			if searchengine.EmailRegex.MatchString(term) {
				term = `"` + term + `"`
			}
			newTerms = append(newTerms, term)
		}

		params.Terms = strings.Join(newTerms, " ")

		termOperator := operator.And
		if searchParams[0].OrTerms {
			termOperator = operator.Or
		}

		// Date, channels and FromUsers filters come in all
		// searchParams iteration, and as they are global to the
		// query, we only need to process them once
		if i == 0 {
			if len(params.InChannels) > 0 {
				filters = append(filters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": params.InChannels}},
				})
			}

			if len(params.ExcludedChannels) > 0 {
				notFilters = append(notFilters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": params.ExcludedChannels}},
				})
			}

			if len(params.FromUsers) > 0 {
				filters = append(filters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"user_id": params.FromUsers}},
				})
			}

			if len(params.ExcludedUsers) > 0 {
				notFilters = append(notFilters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"user_id": params.ExcludedUsers}},
				})
			}

			if params.OnDate != "" {
				before, after := params.GetOnDateMillis()
				filters = append(filters, types.Query{
					Range: map[string]types.RangeQuery{
						"create_at": types.NumberRangeQuery{
							Gte: new(types.Float64(before)),
							Lte: new(types.Float64(after)),
						},
					},
				})
			} else {
				if params.AfterDate != "" || params.BeforeDate != "" {
					nrQuery := types.NumberRangeQuery{}
					if params.AfterDate != "" {
						nrQuery.Gte = new(types.Float64(params.GetAfterDateMillis()))
					}

					if params.BeforeDate != "" {
						nrQuery.Lte = new(types.Float64(params.GetBeforeDateMillis()))
					}

					query := types.Query{
						Range: map[string]types.RangeQuery{
							"create_at": nrQuery,
						},
					}
					filters = append(filters, query)
				}

				if params.ExcludedAfterDate != "" || params.ExcludedBeforeDate != "" || params.ExcludedDate != "" {
					if params.ExcludedDate != "" {
						before, after := params.GetExcludedDateMillis()
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Gte: new(types.Float64(before)),
									Lte: new(types.Float64(after)),
								},
							},
						})
					}

					if params.ExcludedAfterDate != "" {
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Gte: new(types.Float64(params.GetExcludedAfterDateMillis())),
								},
							},
						})
					}

					if params.ExcludedBeforeDate != "" {
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Lte: new(types.Float64(params.GetExcludedBeforeDateMillis())),
								},
							},
						})
					}
				}
			}
		}

		if params.IsHashtag {
			if params.Terms != "" {
				query := types.Query{
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.Terms,
						Fields:          []string{"hashtags"},
						DefaultOperator: &termOperator,
					},
				}
				termQueries = append(termQueries, query)
				highlightQueries = append(highlightQueries, query)
			} else if params.ExcludedTerms != "" {
				query := types.Query{
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.ExcludedTerms,
						Fields:          []string{"hashtags"},
						DefaultOperator: &termOperator,
					},
				}
				notTermQueries = append(notTermQueries, query)
			}
		} else {
			messageElements := func(terms string) []types.Query {
				return []types.Query{
					{
						SimpleQueryString: &types.SimpleQueryStringQuery{
							Query:           terms,
							Fields:          es.getFieldVariants("message", terms),
							DefaultOperator: &termOperator,
						},
					}, {
						SimpleQueryString: &types.SimpleQueryStringQuery{
							Query:           terms,
							Fields:          es.getFieldVariants("attachments", terms),
							DefaultOperator: &termOperator,
						},
					},
				}
			}
			messageQuery := func(terms string) types.Query {
				return types.Query{Bool: &types.BoolQuery{Should: messageElements(terms)}}
			}
			textElements := func(terms string) []types.Query {
				return append(messageElements(terms), types.Query{
					Term: map[string]types.TermQuery{
						"urls": {Value: strings.ToLower(terms), CaseInsensitive: new(true)},
					},
				})
			}

			mentionTerms, terms := common.SplitMentionTerms(params.Terms)
			for _, term := range mentionTerms {
				query := common.MentionQuery(term, messageQuery)
				termQueries = append(termQueries, query)
				highlightQueries = append(highlightQueries, query)
			}

			if terms != "" {
				elements := textElements(terms)
				query := types.Query{
					Bool: &types.BoolQuery{Should: append([]types.Query(nil), elements...)},
				}

				termQueries = append(termQueries, query)

				hashtagTerms := []string{}
				for term := range strings.SplitSeq(terms, " ") {
					hashtagTerms = append(hashtagTerms, "#"+term)
				}

				hashtagQuery := types.Query{
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           strings.Join(hashtagTerms, " "),
						Fields:          []string{"hashtags"},
						DefaultOperator: &termOperator,
					},
				}
				highlightQuery := types.Query{
					Bool: &types.BoolQuery{Should: append(elements, hashtagQuery)},
				}

				highlightQueries = append(highlightQueries, highlightQuery)
			}

			excludedMentionTerms, excludedTerms := common.SplitMentionTerms(params.ExcludedTerms)
			for _, term := range excludedMentionTerms {
				notTermQueries = append(notTermQueries, common.MentionQuery(term, messageQuery))
			}

			if excludedTerms != "" {
				notTermQueries = append(notTermQueries, types.Query{Bool: &types.BoolQuery{Should: textElements(excludedTerms)}})
			}
		}
	}

	allTermsQuery := &types.BoolQuery{
		MustNot: append([]types.Query(nil), notTermQueries...),
	}
	if searchParams[0].OrTerms {
		allTermsQuery.Should = append([]types.Query(nil), termQueries...)
	} else {
		allTermsQuery.Must = append([]types.Query(nil), termQueries...)
	}

	fullHighlightsQuery := &types.BoolQuery{
		Filter:  append([]types.Query(nil), filters...),
		MustNot: append([]types.Query(nil), notFilters...),
	}

	if searchParams[0].OrTerms {
		fullHighlightsQuery.Should = append([]types.Query(nil), highlightQueries...)
	} else {
		fullHighlightsQuery.Must = append([]types.Query(nil), highlightQueries...)
	}

	// Build channel access filter, optionally including non-member public channels.
	cfg := es.Platform.Config()
	// A scoped search passes exactly the scope's channels; widening it to other
	// public channels on their teams would read past the scope.
	includePublicChannels := searchParams[0].ScopedChannels == nil &&
		model.SafeDereference(cfg.ElasticsearchSettings.EnableSearchPublicChannelsWithoutMembership) &&
		!model.SafeDereference(cfg.ComplianceSettings.Enable)

	var channelFilter types.Query
	if includePublicChannels {
		teamIdSet := make(map[string]struct{})
		for _, channel := range channels {
			if channel.TeamId != "" {
				teamIdSet[channel.TeamId] = struct{}{}
			}
		}
		var teamIds []string
		for id := range teamIdSet {
			teamIds = append(teamIds, id)
		}

		channelFilter = types.Query{
			Bool: &types.BoolQuery{
				Should: []types.Query{
					{Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": channelIds}}},
					{Bool: &types.BoolQuery{
						Filter: []types.Query{
							{Term: map[string]types.TermQuery{"channel_type": {Value: "O"}}},
							{Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"team_id": teamIds}}},
						},
					}},
				},
			},
		}
	} else {
		channelFilter = types.Query{
			Terms: &types.TermsQuery{
				TermsQuery: map[string]types.TermsQueryField{"channel_id": channelIds},
			},
		}
	}

	filters = append(filters,
		channelFilter,
		types.Query{
			Bool: &types.BoolQuery{
				Should: []types.Query{
					{
						Term: map[string]types.TermQuery{"type": {Value: "default"}},
					}, {
						Term: map[string]types.TermQuery{"type": {Value: "slack_attachment"}},
					},
				},
			},
		},
	)

	// highlighting base fields should be enough even if CJK analyzers are enabled
	highlight := &types.Highlight{
		HighlightQuery: &types.Query{
			Bool: fullHighlightsQuery,
		},
		Fields: map[string]types.HighlightField{
			"message":     {},
			"attachments": {},
			"url":         {},
			"hashtag":     {},
		},
		Encoder: &highlighterencoder.Html,
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter:  append([]types.Query(nil), filters...),
			Must:    []types.Query{{Bool: allTermsQuery}},
			MustNot: append([]types.Query(nil), notFilters...),
		},
	}

	from, size := common.SearchPageWindow(page, perPage)
	search := es.client.Search().
		Index(common.SearchIndexName(es.Platform.Config().ElasticsearchSettings, common.IndexBasePosts+"*")).
		Request(&search.Request{
			Query:     query,
			Highlight: highlight,
		}).
		Sort(types.SortOptions{SortOptions: map[string]types.FieldSort{
			"create_at": {Order: &sortorder.Desc},
		}}).
		From(from).
		Size(size)

	searchResult, err := search.Do(ctx)
	if err != nil {
		errorStr := "err=" + err.Error()
		if *es.Platform.Config().ElasticsearchSettings.Trace == "error" {
			errorStr = "Query=" + getJSONOrErrorStr(query) + ", " + errorStr
		}
		return []string{}, nil, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchPosts", "ent.elasticsearch.search_posts.search_failed", nil, errorStr, http.StatusInternalServerError)
	}

	total, relation := totalHits(searchResult.Hits.Total)
	keep, pageInfo := common.SearchPageResult(from, perPage, len(searchResult.Hits.Hits), total, relation)
	postIds := make([]string, keep)
	matches := make(model.PostSearchMatches, keep)

	for i, hit := range searchResult.Hits.Hits[:keep] {
		var post common.ESPost
		err := json.Unmarshal(hit.Source_, &post)
		if err != nil {
			return postIds, matches, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchPosts", "ent.elasticsearch.search_posts.unmarshall_post_failed", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		postIds[i] = post.Id

		matchesForPost, err := common.GetMatchesForHit(hit.Highlight)
		if err != nil {
			es.Platform.Log().Warn("Failed to parse search result highlights, returning post without highlights", mlog.String("post_id", post.Id), mlog.Err(err))
		}
		matches[post.Id] = matchesForPost
	}

	return postIds, matches, pageInfo, nil
}

func (es *ElasticsearchInterfaceImpl) DeletePost(post *model.Post) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeletePost", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	// This is racy with index aggregation, but since the posts are verified in the database when returning search
	// results, there's no risk of deleted posts getting sent back to the user in response to a search query, and even
	// then the race is very unlikely because it would only occur when someone deletes a post that's due to be
	// aggregated but hasn't been yet, which makes the time window small and the post likelihood very low.
	indexName := common.BuildPostIndexName(*es.Platform.Config().ElasticsearchSettings.AggregatePostsAfterDays,
		*es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBasePosts, *es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBasePosts_MONTH, time.Now(), post.CreateAt)

	if err := es.deletePost(indexName, post.Id); err != nil {
		return err
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) DeleteChannelPosts(rctx request.CTX, channelID string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteChannelPosts", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	postIndexes, err := es.getPostIndexNames()
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteChannelPosts", "ent.elasticsearch.delete_channel_posts.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"channel_id": {Value: channelID}},
			}},
		},
	}
	deleteQuery := es.client.DeleteByQuery(strings.Join(postIndexes, ",")).
		Request(&deletebyquery.Request{
			Query: query,
		})
	response, err := deleteQuery.Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteChannelPosts", "ent.elasticsearch.delete_channel_posts.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rctx.Logger().Info("Posts for channel deleted", mlog.String("channel_id", channelID), mlog.Int("deleted", *response.Deleted))

	return nil
}

func (es *ElasticsearchInterfaceImpl) UpdatePostsChannelTypeByChannelId(rctx request.CTX, channelID string, channelType string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.UpdatePostsChannelTypeByChannelId", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	postIndexes, err := es.getPostIndexNames()
	if err != nil {
		return model.NewAppError("Elasticsearch.UpdatePostsChannelTypeByChannelId", "ent.elasticsearch.update_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"channel_id": {Value: channelID}},
			}},
		},
	}

	scriptSource := "ctx._source.channel_type = params.channel_type"
	lang := scriptlanguage.Painless
	channelTypeJSON, jsonErr := json.Marshal(channelType)
	if jsonErr != nil {
		return model.NewAppError("Elasticsearch.UpdatePostsChannelTypeByChannelId", "ent.elasticsearch.update_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(jsonErr)
	}

	response, err := es.client.UpdateByQuery(strings.Join(postIndexes, ",")).
		Request(&updatebyquery.Request{
			Query: query,
			Script: &types.Script{
				Source: &scriptSource,
				Lang:   &lang,
				Params: map[string]json.RawMessage{
					"channel_type": channelTypeJSON,
				},
			},
		}).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.UpdatePostsChannelTypeByChannelId", "ent.elasticsearch.update_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(response.Failures) > 0 {
		rctx.Logger().Warn("UpdatePostsChannelTypeByChannelId had partial failures; consider a full bulk reindex to prevent missing posts",
			mlog.String("channel_id", channelID),
			mlog.Int("failure_count", len(response.Failures)),
			mlog.Err(fmt.Errorf("first failure: %v", response.Failures[0])))
	}
	rctx.Logger().Info("Posts channel_type updated", mlog.String("channel_id", channelID), mlog.String("channel_type", channelType), mlog.Int("updated", model.SafeDereference(response.Updated)))

	return nil
}

func (es *ElasticsearchInterfaceImpl) BackfillPostsChannelType(rctx request.CTX, channelIDs []string, channelType string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.BackfillPostsChannelType", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	postIndexes, err := es.getPostIndexNames()
	if err != nil {
		return model.NewAppError("Elasticsearch.BackfillPostsChannelType", "ent.elasticsearch.backfill_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Terms: &types.TermsQuery{
					TermsQuery: map[string]types.TermsQueryField{
						"channel_id": channelIDs,
					},
				},
			}},
		},
	}

	scriptSource := "ctx._source.channel_type = params.channel_type"
	lang := scriptlanguage.Painless
	channelTypeJSON, jsonErr := json.Marshal(channelType)
	if jsonErr != nil {
		return model.NewAppError("Elasticsearch.BackfillPostsChannelType", "ent.elasticsearch.backfill_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(jsonErr)
	}

	requestsPerSecond := "10000"
	response, err := es.client.UpdateByQuery(strings.Join(postIndexes, ",")).
		RequestsPerSecond(requestsPerSecond).
		Request(&updatebyquery.Request{
			Query: query,
			Script: &types.Script{
				Source: &scriptSource,
				Lang:   &lang,
				Params: map[string]json.RawMessage{
					"channel_type": channelTypeJSON,
				},
			},
		}).
		Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.BackfillPostsChannelType", "ent.elasticsearch.backfill_posts_channel_type.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(response.Failures) > 0 {
		rctx.Logger().Warn("BackfillPostsChannelType had partial failures; consider a full bulk reindex to prevent missing posts",
			mlog.String("channel_type", channelType),
			mlog.Int("failure_count", len(response.Failures)),
			mlog.Err(fmt.Errorf("first failure: %v", response.Failures[0])))
	}
	rctx.Logger().Info("Backfilled channel_type on posts", mlog.Int("updated", model.SafeDereference(response.Updated)), mlog.String("channel_type", channelType), mlog.Int("channel_count", len(channelIDs)))

	return nil
}

func (es *ElasticsearchInterfaceImpl) DeleteUserPosts(rctx request.CTX, userID string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteUserPosts", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	postIndexes, err := es.getPostIndexNames()
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteUserPosts", "ent.elasticsearch.delete_user_posts.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"user_id": {Value: userID}},
			}},
		},
	}

	deleteQuery := es.client.DeleteByQuery(strings.Join(postIndexes, ",")).
		Request(&deletebyquery.Request{
			Query: query,
		})

	response, err := deleteQuery.Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteUserPosts", "ent.elasticsearch.delete_user_posts.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rctx.Logger().Info("Posts for user deleted", mlog.String("user_id", userID), mlog.Int("deleted", *response.Deleted))

	return nil
}

func (es *ElasticsearchInterfaceImpl) deletePost(indexName, postID string) *model.AppError {
	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.DeleteOp(types.DeleteOperation{
			Index_: new(indexName),
			Id_:    new(postID),
		})
		if err != nil {
			return model.NewAppError("Elasticsearch.DeletePost", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()
		_, err = es.client.Delete(indexName, postID).Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.DeletePost", "ent.elasticsearch.delete_post.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return nil
}

func (es *ElasticsearchInterfaceImpl) IndexChannel(rctx request.CTX, channel *model.Channel, userIDs, teamMemberIDs []string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.IndexChannel", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexName := *es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseChannels

	searchChannel := common.ESChannelFromChannel(channel, userIDs, teamMemberIDs)

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.IndexOp(types.IndexOperation{
			Index_: new(indexName),
			Id_:    new(searchChannel.Id),
		}, searchChannel)
		if err != nil {
			return model.NewAppError("Elasticsearch.IndexChannel", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()
		_, err = es.client.Index(indexName).
			Id(searchChannel.Id).
			Document(searchChannel).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.IndexChannel", "ent.elasticsearch.index_channel.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	metrics := es.Platform.Metrics()
	if metrics != nil {
		metrics.IncrementChannelIndexCounter()
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) SyncBulkIndexChannels(rctx request.CTX, channels []*model.Channel, getUserIDsForChannel func(channel *model.Channel) ([]string, error), teamMemberIDs []string) *model.AppError {
	if len(channels) == 0 {
		return nil
	}

	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.SyncBulkIndexChannels", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexName := *es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseChannels
	metrics := es.Platform.Metrics()

	for _, channel := range channels {
		userIDs, err := getUserIDsForChannel(channel)
		if err != nil {
			return model.NewAppError("Elasticsearch.SyncBulkIndexChannels", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}

		searchChannel := common.ESChannelFromChannel(channel, userIDs, teamMemberIDs)

		err = es.syncBulkProcessor.IndexOp(types.IndexOperation{
			Index_: new(indexName),
			Id_:    new(searchChannel.Id),
		}, searchChannel)
		if err != nil {
			return model.NewAppError("Elasticsearch.SyncBulkIndexChannels", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}

		if metrics != nil {
			metrics.IncrementChannelIndexCounter()
		}
	}

	if err := es.syncBulkProcessor.Flush(); err != nil {
		return model.NewAppError("Elasticsearch.SyncBulkIndexChannels", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) SearchChannels(teamId, userID string, term string, isGuest, includeDeleted bool) ([]string, *model.AppError) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return []string{}, model.NewAppError("Elasticsearch.SearchChannels", "ent.elasticsearch.search_channels.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	boolNotPrivate := types.Query{
		Bool: &types.BoolQuery{
			MustNot: []types.Query{{
				Term: map[string]types.TermQuery{"type": {Value: model.ChannelTypePrivate}},
			}},
		},
	}

	userQ := types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"user_ids": {Value: userID}},
			}},
			Must: []types.Query{{
				Term: map[string]types.TermQuery{"type": {Value: model.ChannelTypePrivate}},
			}},
		},
	}

	query := &types.BoolQuery{}

	if teamId != "" {
		query.Filter = append(query.Filter, types.Query{Term: map[string]types.TermQuery{"team_id": {Value: teamId}}})
	} else {
		query.Filter = append(query.Filter, types.Query{Term: map[string]types.TermQuery{"team_member_ids": {Value: userID}}})
	}

	if !isGuest {
		query.Filter = append(query.Filter, types.Query{
			Bool: &types.BoolQuery{
				Should: []types.Query{
					boolNotPrivate, userQ,
				},
				Must: []types.Query{{
					Prefix: map[string]types.PrefixQuery{
						"name_suggestions": {Value: strings.ToLower(term)},
					},
				}},
				MinimumShouldMatch: 1,
			},
		})
	} else {
		query.Filter = append(query.Filter, types.Query{
			Bool: &types.BoolQuery{
				Must: []types.Query{
					boolNotPrivate, {
						Prefix: map[string]types.PrefixQuery{
							"name_suggestions": {Value: strings.ToLower(term)},
						},
					}},
			},
		})
	}

	if !includeDeleted {
		query.Filter = append(query.Filter, types.Query{
			Term: map[string]types.TermQuery{
				"delete_at": {Value: 0},
			},
		})
	}

	// Hidden channels are indexed but never returned. must_not keeps documents
	// indexed before the field existed.
	query.MustNot = append(query.MustNot, types.Query{
		Term: map[string]types.TermQuery{"hidden_from_channel_list": {Value: true}},
	})

	search := es.client.Search().
		Index(common.SearchIndexName(es.Platform.Config().ElasticsearchSettings, common.IndexBaseChannels)).
		Request(&search.Request{
			Query: &types.Query{Bool: query},
		}).
		Size(model.ChannelSearchDefaultLimit)

	searchResult, err := search.Do(ctx)

	if err != nil {
		errorStr := "err=" + err.Error()
		if *es.Platform.Config().ElasticsearchSettings.Trace == "error" {
			errorStr = "Query=" + getJSONOrErrorStr(query) + ", " + errorStr
		}
		return nil, model.NewAppError("Elasticsearch.SearchChannels", "ent.elasticsearch.search_channels.search_failed", nil, errorStr, http.StatusInternalServerError)
	}

	channelIds := []string{}
	for _, hit := range searchResult.Hits.Hits {
		var channel common.ESChannel
		err := json.Unmarshal(hit.Source_, &channel)
		if err != nil {
			return nil, model.NewAppError("Elasticsearch.SearchChannels", "ent.elasticsearch.search_channels.unmarshall_channel_failed", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		channelIds = append(channelIds, channel.Id)
	}

	return channelIds, nil
}

func (es *ElasticsearchInterfaceImpl) DeleteChannel(channel *model.Channel) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteChannel", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.DeleteOp(types.DeleteOperation{
			Index_: new(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseChannels),
			Id_:    new(channel.Id),
		})
		if err != nil {
			return model.NewAppError("Elasticsearch.IndexPost", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Delete(*es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBaseChannels, channel.Id).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteChannel", "ent.elasticsearch.delete_channel.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) IndexUser(rctx request.CTX, user *model.User, teamsIds, channelsIds []string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.IndexUser", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexName := *es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseUsers

	searchUser := common.ESUserFromUserAndTeams(user, teamsIds, channelsIds)

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.IndexOp(types.IndexOperation{
			Index_: new(indexName),
			Id_:    new(searchUser.Id),
		}, searchUser)
		if err != nil {
			return model.NewAppError("Elasticsearch.IndexPost", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Index(indexName).
			Id(searchUser.Id).
			Document(searchUser).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.IndexUser", "ent.elasticsearch.index_user.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	metrics := es.Platform.Metrics()
	if metrics != nil {
		metrics.IncrementUserIndexCounter()
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) autocompleteUsers(contextCategory string, categoryIds []string, term string, options *model.UserSearchOptions) ([]common.ESUser, *model.AppError) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return nil, model.NewAppError("Elasticsearch.autocompleteUsers", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.BoolQuery{}

	if term != "" {
		var suggestionField string
		if options.AllowFullNames {
			suggestionField = "suggestions_with_fullname"
		} else {
			suggestionField = "suggestions_without_fullname"
		}
		query.Must = append(query.Must, types.Query{
			Prefix: map[string]types.PrefixQuery{
				suggestionField: {Value: strings.ToLower(term)},
			},
		})
	}

	if len(categoryIds) > 0 {
		var iCategoryIds []string
		for _, id := range categoryIds {
			if id != "" {
				iCategoryIds = append(iCategoryIds, id)
			}
		}
		if len(iCategoryIds) > 0 {
			query.Filter = append(query.Filter, types.Query{
				Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{contextCategory: iCategoryIds}},
			})
		}
	}

	if !options.AllowInactive {
		query.Filter = append(query.Filter, types.Query{
			Bool: &types.BoolQuery{
				Should: []types.Query{
					{
						Range: map[string]types.RangeQuery{
							"delete_at": types.DateRangeQuery{
								Lte: new("0"),
							},
						},
					}, {
						Bool: &types.BoolQuery{
							MustNot: []types.Query{{
								Exists: &types.ExistsQuery{Field: "delete_at"},
							}},
						},
					},
				},
			},
		})
	}

	if options.Role != "" {
		query.Filter = append(query.Filter, types.Query{
			Term: map[string]types.TermQuery{
				"roles": {Value: options.Role},
			},
		})
	}

	search := es.client.Search().
		Index(common.SearchIndexName(es.Platform.Config().ElasticsearchSettings, common.IndexBaseUsers)).
		Request(&search.Request{
			Query: &types.Query{Bool: query},
		}).
		Size(options.Limit)

	searchResults, err := search.Do(ctx)

	if err != nil {
		errorStr := "err=" + err.Error()
		if *es.Platform.Config().ElasticsearchSettings.Trace == "error" {
			errorStr = "Query=" + getJSONOrErrorStr(query) + ", " + errorStr
		}
		return nil, model.NewAppError("Elasticsearch.autocompleteUsers", "ent.elasticsearch.search_users.search_failed", nil, errorStr, http.StatusInternalServerError)
	}

	users := []common.ESUser{}
	for _, hit := range searchResults.Hits.Hits {
		var user common.ESUser
		err := json.Unmarshal(hit.Source_, &user)
		if err != nil {
			return nil, model.NewAppError("Elasticsearch.autocompleteUsers", "ent.elasticsearch.search_users.unmarshall_user_failed", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		users = append(users, user)
	}

	return users, nil
}

func (es *ElasticsearchInterfaceImpl) autocompleteUsersInChannel(channelId, term string, options *model.UserSearchOptions) ([]common.ESUser, *model.AppError) {
	return es.autocompleteUsers("channel_id", []string{channelId}, term, options)
}

func (es *ElasticsearchInterfaceImpl) autocompleteUsersInChannels(channelIds []string, term string, options *model.UserSearchOptions) ([]common.ESUser, *model.AppError) {
	return es.autocompleteUsers("channel_id", channelIds, term, options)
}

func (es *ElasticsearchInterfaceImpl) autocompleteUsersInTeam(teamId, term string, options *model.UserSearchOptions) ([]common.ESUser, *model.AppError) {
	return es.autocompleteUsers("team_id", []string{teamId}, term, options)
}

func (es *ElasticsearchInterfaceImpl) autocompleteUsersNotInChannel(teamId, channelId string, restrictedToChannels []string, term string, options *model.UserSearchOptions) ([]common.ESUser, *model.AppError) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return nil, model.NewAppError("Elasticsearch.autocompleteUsersNotInChannel", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	filterMust := []types.Query{{Term: map[string]types.TermQuery{
		"team_id": {Value: teamId},
	}}}
	if len(restrictedToChannels) > 0 {
		filterMust = append(filterMust, types.Query{
			Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": restrictedToChannels}},
		})
	}

	query := &types.BoolQuery{
		Filter: []types.Query{{
			Bool: &types.BoolQuery{
				Must: filterMust,
			},
		}},
		MustNot: []types.Query{{
			Term: map[string]types.TermQuery{
				"channel_id": {Value: channelId},
			},
		}},
	}

	if term != "" {
		var suggestionField string
		if options.AllowFullNames {
			suggestionField = "suggestions_with_fullname"
		} else {
			suggestionField = "suggestions_without_fullname"
		}
		query.Must = append(query.Must, types.Query{
			Prefix: map[string]types.PrefixQuery{
				suggestionField: {Value: strings.ToLower(term)},
			},
		})
	}

	if !options.AllowInactive {
		notExistField := types.Query{
			Bool: &types.BoolQuery{
				MustNot: []types.Query{{
					Exists: &types.ExistsQuery{Field: "delete_at"},
				}},
			},
		}
		deleteRangeQuery := types.Query{
			Range: map[string]types.RangeQuery{
				"delete_at": types.DateRangeQuery{
					Lte: new("0"),
				},
			},
		}
		inactiveQuery := types.Query{
			Bool: &types.BoolQuery{
				Should: []types.Query{deleteRangeQuery, notExistField},
			},
		}
		query.Filter = append(query.Filter, inactiveQuery)
	}

	if options.Role != "" {
		query.Filter = append(query.Filter, types.Query{
			Term: map[string]types.TermQuery{
				"roles": {Value: options.Role},
			},
		})
	}

	search := es.client.Search().
		Index(common.SearchIndexName(es.Platform.Config().ElasticsearchSettings, common.IndexBaseUsers)).
		Request(&search.Request{
			Query: &types.Query{Bool: query},
		}).
		Size(options.Limit)

	searchResults, err := search.Do(ctx)
	if err != nil {
		errorStr := "err=" + err.Error()
		if *es.Platform.Config().ElasticsearchSettings.Trace == "error" {
			errorStr = "Query=" + getJSONOrErrorStr(query) + ", " + errorStr
		}
		return nil, model.NewAppError("Elasticsearch.autocompleteUsersNotInChannel", "ent.elasticsearch.search_users.search_failed", nil, errorStr, http.StatusInternalServerError)
	}

	users := []common.ESUser{}
	for _, hit := range searchResults.Hits.Hits {
		var user common.ESUser
		err := json.Unmarshal(hit.Source_, &user)
		if err != nil {
			return nil, model.NewAppError("Elasticsearch.autocompleteUsersNotInChannel", "ent.elasticsearch.search_users.unmarshall_user_failed", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		users = append(users, user)
	}

	return users, nil
}

func (es *ElasticsearchInterfaceImpl) SearchUsersInChannel(teamId, channelId string, restrictedToChannels []string, term string, options *model.UserSearchOptions) ([]string, []string, *model.AppError) {
	if restrictedToChannels != nil && len(restrictedToChannels) == 0 {
		return []string{}, []string{}, nil
	}

	uchan, err := es.autocompleteUsersInChannel(channelId, term, options)
	if err != nil {
		return nil, nil, err
	}

	var nuchan []common.ESUser
	nuchan, err = es.autocompleteUsersNotInChannel(teamId, channelId, restrictedToChannels, term, options)
	if err != nil {
		return nil, nil, err
	}

	uchanIds := []string{}
	for _, user := range uchan {
		uchanIds = append(uchanIds, user.Id)
	}
	nuchanIds := []string{}
	for _, user := range nuchan {
		nuchanIds = append(nuchanIds, user.Id)
	}

	return uchanIds, nuchanIds, nil
}

func (es *ElasticsearchInterfaceImpl) SearchUsersInTeam(teamId string, restrictedToChannels []string, term string, options *model.UserSearchOptions) ([]string, *model.AppError) {
	if restrictedToChannels != nil && len(restrictedToChannels) == 0 {
		return []string{}, nil
	}

	var users []common.ESUser
	var err *model.AppError
	if restrictedToChannels == nil {
		users, err = es.autocompleteUsersInTeam(teamId, term, options)
	} else {
		users, err = es.autocompleteUsersInChannels(restrictedToChannels, term, options)
	}
	if err != nil {
		return nil, err
	}

	usersIds := []string{}
	if len(users) >= options.Limit {
		users = users[:options.Limit]
	}

	for _, user := range users {
		usersIds = append(usersIds, user.Id)
	}

	return usersIds, nil
}

func (es *ElasticsearchInterfaceImpl) DeleteUser(user *model.User) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteUser", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.DeleteOp(types.DeleteOperation{
			Index_: new(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseUsers),
			Id_:    new(user.Id),
		})
		if err != nil {
			return model.NewAppError("Elasticsearch.DeleteUser", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Delete(*es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBaseUsers, user.Id).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteUser", "ent.elasticsearch.delete_user.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) TestConfig(rctx request.CTX, cfg *model.Config) *model.AppError {
	if license := es.Platform.License(); license == nil || !*license.Features.Elasticsearch {
		return model.NewAppError("Elasticsearch.TestConfig", "ent.elasticsearch.test_config.license.error", nil, "", http.StatusNotImplemented)
	}

	if !*cfg.ElasticsearchSettings.EnableIndexing {
		return model.NewAppError("Elasticsearch.TestConfig", "ent.elasticsearch.test_config.indexing_disabled.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusNotImplemented)
	}

	client, appErr := createTypedClient(rctx.Logger(), cfg, es.Platform.FileBackend(), true)
	if appErr != nil {
		return appErr
	}

	defer func() { _ = client.Close(context.Background()) }()

	// TestConfig only checks the connection: it must not change the running
	// engine, since cfg may be an unsaved candidate config. Starting an engine
	// that became reachable after server start is the search engine watcher's job.
	if _, _, appErr = checkVersion(rctx.Context(), client, rctx.Logger()); appErr != nil {
		return appErr
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) PurgeIndexes(rctx request.CTX) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if license := es.Platform.License(); license == nil || !*license.Features.Elasticsearch {
		return model.NewAppError("Elasticsearch.PurgeIndexes", "ent.elasticsearch.test_config.license.error", nil, "", http.StatusNotImplemented)
	}

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.PurgeIndexes", "ent.elasticsearch.generic.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexPrefix := *es.Platform.Config().ElasticsearchSettings.IndexPrefix
	var indexesToDelete strings.Builder
	indexesToDelete.WriteString(indexPrefix + "*")

	if ignorePurgeIndexes := *es.Platform.Config().ElasticsearchSettings.IgnoredPurgeIndexes; ignorePurgeIndexes != "" {
		// we are checking if provided indexes exist. If an index doesn't exist,
		// elasticsearch returns an error while trying to purge it even we intend to
		// ignore it.
		for ignorePurgeIndex := range strings.SplitSeq(ignorePurgeIndexes, ",") {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
			defer cancel()

			_, err := es.client.Indices.Get(ignorePurgeIndex).Do(ctx)
			if err != nil {
				rctx.Logger().Warn("Elasticsearch index get error", mlog.String("index", ignorePurgeIndex), mlog.Err(err))
				continue
			}
			indexesToDelete.WriteString(",-" + strings.TrimSpace(ignorePurgeIndex))
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	_, err := es.client.Indices.Delete(indexesToDelete.String()).Do(ctx)
	if err != nil {
		rctx.Logger().Error("Elastic Search PurgeIndexes Error", mlog.Err(err))
		return model.NewAppError("Elasticsearch.PurgeIndexes", "ent.elasticsearch.purge_index.delete_failed", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

// PurgeIndexList purges a list of specified indexes.
// For now it only allows purging the channels index as thats all that's needed,
// but the code is written in generic fashion to allow it to purge any index.
// It needs more logic around post indexes as their name isn't the same, but rather follow a pattern
// containing the date as well.
func (es *ElasticsearchInterfaceImpl) PurgeIndexList(rctx request.CTX, indexes []string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if license := es.Platform.License(); license == nil || !*license.Features.Elasticsearch {
		return model.NewAppError("Elasticsearch.PurgeIndexList", "ent.elasticsearch.test_config.license.error", nil, "", http.StatusNotImplemented)
	}

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.PurgeIndexList", "ent.elasticsearch.generic.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexPrefix := *es.Platform.Config().ElasticsearchSettings.IndexPrefix
	indexToDeleteMap := map[string]bool{}
	for _, index := range indexes {
		isKnownIndex := slices.Contains(purgeIndexListAllowedIndexes, index)

		if !isKnownIndex {
			return model.NewAppError("Elasticsearch.PurgeIndexList", "ent.elasticsearch.purge_indexes.unknown_index", map[string]any{"unknown_index": index}, "", http.StatusBadRequest)
		}

		indexToDeleteMap[indexPrefix+index] = true
	}

	if ign := *es.Platform.Config().ElasticsearchSettings.IgnoredPurgeIndexes; ign != "" {
		// make sure we're not purging any index configured to be ignored
		for ix := range strings.SplitSeq(ign, ",") {
			delete(indexToDeleteMap, ix)
		}
	}

	indexToDelete := []string{}
	for key := range indexToDeleteMap {
		indexToDelete = append(indexToDelete, key)
	}

	if len(indexToDelete) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()
		_, err := es.client.Indices.Delete(strings.Join(indexToDelete, ",")).Do(ctx)
		if err != nil {
			elasticErr, ok := err.(*types.ElasticsearchError)
			if !ok || elasticErr.Status != http.StatusNotFound {
				rctx.Logger().Error("Elastic Search PurgeIndex Error", mlog.Err(err))
				return model.NewAppError("Elasticsearch.PurgeIndexList", "ent.elasticsearch.purge_index.delete_failed", nil, "", http.StatusInternalServerError).Wrap(err)
			}
		}
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) RefreshIndexes(rctx request.CTX) *model.AppError {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()
	_, err := es.client.Indices.Refresh().Do(ctx)
	if err != nil {
		rctx.Logger().Error("Elastic Search RefreshIndexes Error", mlog.Err(err))
		return model.NewAppError("Elasticsearch.RefreshIndexes", "ent.elasticsearch.refresh_indexes.refresh_failed", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return nil
}

func (es *ElasticsearchInterfaceImpl) DataRetentionDeleteIndexes(rctx request.CTX, cutoff time.Time) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if license := es.Platform.License(); license == nil || !*license.Features.Elasticsearch {
		return model.NewAppError("Elasticsearch.DataRetentionDeleteIndexes", "ent.elasticsearch.test_config.license.error", nil, "", http.StatusNotImplemented)
	}

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DataRetentionDeleteIndexes", "ent.elasticsearch.generic.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx := context.Background()
	dateFormat := *es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBasePosts + "_2006_01_02"
	postIndexesResult, err := es.client.Indices.Get(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBasePosts + "_*").Do(ctx)
	if err != nil {
		return model.NewAppError("ElasticSearch.DataRetentionDeleteIndexes", "ent.elasticsearch.data_retention_delete_indexes.get_indexes.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}
	for index := range postIndexesResult {
		if indexDate, err := time.Parse(dateFormat, index); err != nil {
			rctx.Logger().Warn("Failed to parse date from posts index. Ignoring index.", mlog.String("index", index))
		} else {
			if indexDate.Before(cutoff) || indexDate.Equal(cutoff) {
				if _, err := es.client.Indices.Delete(index).Do(ctx); err != nil {
					return model.NewAppError("ElasticSearch.DataRetentionDeleteIndexes", "ent.elasticsearch.data_retention_delete_indexes.delete_index.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
				}
			}
		}
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) IndexFile(file *model.FileInfo, channelId string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.IndexFile", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	indexName := *es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles

	searchFile := common.ESFileFromFileInfo(file, channelId)

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.IndexOp(types.IndexOperation{
			Index_: new(indexName),
			Id_:    new(searchFile.Id),
		}, searchFile)
		if err != nil {
			return model.NewAppError("Elasticsearch.IndexFile", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Index(indexName).
			Id(file.Id).
			Document(searchFile).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.IndexFile", "ent.elasticsearch.index_file.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if metrics := es.Platform.Metrics(); metrics != nil {
		metrics.IncrementFileIndexCounter()
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) SearchFiles(channels model.ChannelList, searchParams []*model.SearchParams, page, perPage int) ([]string, searchengine.SearchPageInfo, *model.AppError) {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return []string{}, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchPosts", "ent.elasticsearch.search_files.disabled", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	if perPage <= 0 {
		return []string{}, searchengine.SearchPageInfo{}, nil
	}

	var channelIds []string
	for _, channel := range channels {
		channelIds = append(channelIds, channel.Id)
	}

	var termQueries, notTermQueries []types.Query
	var filters, notFilters []types.Query
	for i, params := range searchParams {
		// File search has no mentions, so @job matches files the way job does.
		params.Terms = common.TrimMentionPrefixes(params.Terms)
		params.ExcludedTerms = common.TrimMentionPrefixes(params.ExcludedTerms)

		newTerms := []string{}
		for term := range strings.SplitSeq(params.Terms, " ") {
			if searchengine.EmailRegex.MatchString(term) {
				term = `"` + term + `"`
			}
			newTerms = append(newTerms, term)
		}

		params.Terms = strings.Join(newTerms, " ")

		termOperator := operator.And
		if searchParams[0].OrTerms {
			termOperator = operator.Or
		}

		// Date, channels and FromUsers filters come in all
		// searchParams iteration, and as they are global to the
		// query, we only need to process them once
		if i == 0 {
			if len(params.InChannels) > 0 {
				filters = append(filters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": params.InChannels}},
				})
			}

			if len(params.ExcludedChannels) > 0 {
				notFilters = append(notFilters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"channel_id": params.ExcludedChannels}},
				})
			}

			if len(params.FromUsers) > 0 {
				filters = append(filters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"creator_id": params.FromUsers}},
				})
			}

			if len(params.ExcludedUsers) > 0 {
				notFilters = append(notFilters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"creator_id": params.ExcludedUsers}},
				})
			}

			if len(params.Extensions) > 0 {
				filters = append(filters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"extension": params.Extensions}},
				})
			}

			if len(params.ExcludedExtensions) > 0 {
				notFilters = append(notFilters, types.Query{
					Terms: &types.TermsQuery{TermsQuery: map[string]types.TermsQueryField{"extension": params.ExcludedExtensions}},
				})
			}

			if params.OnDate != "" {
				before, after := params.GetOnDateMillis()
				filters = append(filters, types.Query{
					Range: map[string]types.RangeQuery{
						"create_at": types.NumberRangeQuery{
							Gte: new(types.Float64(before)),
							Lte: new(types.Float64(after)),
						},
					},
				})
			} else {
				if params.AfterDate != "" || params.BeforeDate != "" {
					nrQuery := types.NumberRangeQuery{}
					if params.AfterDate != "" {
						nrQuery.Gte = new(types.Float64(params.GetAfterDateMillis()))
					}

					if params.BeforeDate != "" {
						nrQuery.Lte = new(types.Float64(params.GetBeforeDateMillis()))
					}
					query := types.Query{
						Range: map[string]types.RangeQuery{
							"create_at": nrQuery,
						},
					}
					filters = append(filters, query)
				}

				if params.ExcludedAfterDate != "" || params.ExcludedBeforeDate != "" || params.ExcludedDate != "" {
					if params.ExcludedDate != "" {
						before, after := params.GetExcludedDateMillis()
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Gte: new(types.Float64(before)),
									Lte: new(types.Float64(after)),
								},
							},
						})
					}

					if params.ExcludedAfterDate != "" {
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Gte: new(types.Float64(params.GetExcludedAfterDateMillis())),
								},
							},
						})
					}

					if params.ExcludedBeforeDate != "" {
						notFilters = append(notFilters, types.Query{
							Range: map[string]types.RangeQuery{
								"create_at": types.NumberRangeQuery{
									Lte: new(types.Float64(params.GetExcludedBeforeDateMillis())),
								},
							},
						})
					}
				}
			}
		}

		if params.Terms != "" {
			elements := []types.Query{
				{
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.Terms,
						Fields:          []string{"content"},
						DefaultOperator: &termOperator,
					},
				}, {
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.Terms,
						Fields:          []string{"name"},
						DefaultOperator: &termOperator,
					},
				},
			}
			query := types.Query{
				Bool: &types.BoolQuery{Should: append([]types.Query(nil), elements...)},
			}
			termQueries = append(termQueries, query)
		}

		if params.ExcludedTerms != "" {
			elements := []types.Query{
				{
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.ExcludedTerms,
						Fields:          []string{"content"},
						DefaultOperator: &termOperator,
					},
				}, {
					SimpleQueryString: &types.SimpleQueryStringQuery{
						Query:           params.ExcludedTerms,
						Fields:          []string{"name"},
						DefaultOperator: &termOperator,
					},
				},
			}
			query := types.Query{
				Bool: &types.BoolQuery{Should: append([]types.Query(nil), elements...)},
			}
			notTermQueries = append(notTermQueries, query)
		}
	}

	allTermsQuery := &types.BoolQuery{
		MustNot: append([]types.Query(nil), notTermQueries...),
	}
	if searchParams[0].OrTerms {
		allTermsQuery.Should = append([]types.Query(nil), termQueries...)
	} else {
		allTermsQuery.Must = append([]types.Query(nil), termQueries...)
	}

	filters = append(filters,
		types.Query{
			Terms: &types.TermsQuery{
				TermsQuery: map[string]types.TermsQueryField{"channel_id": channelIds},
			},
		},
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter:  append([]types.Query(nil), filters...),
			Must:    []types.Query{{Bool: allTermsQuery}},
			MustNot: append([]types.Query(nil), notFilters...),
		},
	}

	from, size := common.SearchPageWindow(page, perPage)
	search := es.client.Search().
		Index(common.SearchIndexName(es.Platform.Config().ElasticsearchSettings, common.IndexBaseFiles)).
		Request(&search.Request{
			Query: query,
		}).
		Sort(types.SortOptions{SortOptions: map[string]types.FieldSort{
			"create_at": {Order: &sortorder.Desc},
		}}).
		From(from).
		Size(size)

	searchResult, err := search.Do(ctx)
	if err != nil {
		errorStr := "err=" + err.Error()
		if *es.Platform.Config().ElasticsearchSettings.Trace == "error" {
			errorStr = "Query=" + getJSONOrErrorStr(query) + ", " + errorStr
		}
		return []string{}, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchFiles", "ent.elasticsearch.search_files.search_failed", nil, errorStr, http.StatusInternalServerError)
	}

	total, relation := totalHits(searchResult.Hits.Total)
	keep, pageInfo := common.SearchPageResult(from, perPage, len(searchResult.Hits.Hits), total, relation)
	fileIds := make([]string, keep)

	for i, hit := range searchResult.Hits.Hits[:keep] {
		var file common.ESFile
		if err := json.Unmarshal(hit.Source_, &file); err != nil {
			return fileIds, searchengine.SearchPageInfo{}, model.NewAppError("Elasticsearch.SearchFiles", "ent.elasticsearch.search_files.unmarshall_file_failed", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		fileIds[i] = file.Id
	}

	return fileIds, pageInfo, nil
}

func (es *ElasticsearchInterfaceImpl) DeleteFile(fileID string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteFile", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	var err error
	if es.bulkProcessor != nil {
		err = es.bulkProcessor.DeleteOp(types.DeleteOperation{
			Index_: new(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles),
			Id_:    new(fileID),
		})
		if err != nil {
			return model.NewAppError("Elasticsearch.DeleteFile", model.NoTranslation, nil, "", http.StatusInternalServerError).Wrap(err)
		}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
		defer cancel()

		_, err = es.client.Delete(*es.Platform.Config().ElasticsearchSettings.IndexPrefix+common.IndexBaseFiles, fileID).
			Do(ctx)
	}
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteFile", "ent.elasticsearch.delete_file.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return nil
}

func (es *ElasticsearchInterfaceImpl) DeleteUserFiles(rctx request.CTX, userID string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteFilesBatch", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"creator_id": {Value: userID}},
			}},
		},
	}

	deleteQuery := es.client.DeleteByQuery(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles).
		Request(&deletebyquery.Request{
			Query: query,
		})
	response, err := deleteQuery.Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteUserFiles", "ent.elasticsearch.delete_user_files.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rctx.Logger().Info("User files deleted", mlog.String("user_id", userID), mlog.Int("deleted", *response.Deleted))

	return nil
}

func (es *ElasticsearchInterfaceImpl) DeletePostFiles(rctx request.CTX, postID string) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteFilesBatch", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Term: map[string]types.TermQuery{"post_id": {Value: postID}},
			}},
		},
	}
	deleteQuery := es.client.DeleteByQuery(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles).
		Request(&deletebyquery.Request{
			Query: query,
		})
	response, err := deleteQuery.Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.DeletePostFiles", "ent.elasticsearch.delete_post_files.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rctx.Logger().Info("Post files deleted", mlog.String("post_id", postID), mlog.Int("deleted", *response.Deleted))

	return nil
}

func (es *ElasticsearchInterfaceImpl) DeleteFilesBatch(rctx request.CTX, endTime, limit int64) *model.AppError {
	es.mutex.RLock()
	defer es.mutex.RUnlock()

	if es.ready.Load() == 0 {
		return model.NewAppError("Elasticsearch.DeleteFilesBatch", "ent.elasticsearch.not_started.error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*es.Platform.Config().ElasticsearchSettings.RequestTimeoutSeconds)*time.Second)
	defer cancel()

	query := &types.Query{
		Bool: &types.BoolQuery{
			Filter: []types.Query{{
				Range: map[string]types.RangeQuery{
					"create_at": types.NumberRangeQuery{
						Lte: new(types.Float64(endTime)),
					},
				},
			}},
		},
	}

	deleteQuery := es.client.DeleteByQuery(*es.Platform.Config().ElasticsearchSettings.IndexPrefix + common.IndexBaseFiles).
		Request(&deletebyquery.Request{
			Query: query,
		}).
		// Note that max_docs is slightly different than size.
		// Size will just limit the number of elements returned, which is not
		// what we want. We want to limit the number of elements to be deleted.
		MaxDocs(limit)
	response, err := deleteQuery.Do(ctx)
	if err != nil {
		return model.NewAppError("Elasticsearch.DeleteUserPosts", "ent.elasticsearch.delete_user_posts.error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	rctx.Logger().Info("Files batch deleted", mlog.Int("end_time", endTime), mlog.Int("limit", limit), mlog.Int("deleted", *response.Deleted))

	return nil
}

// checkVersion returns the version of the connected Elasticsearch server. An
// unsupported version is logged but not treated as fatal, allowing the server to
// start regardless.
func checkVersion(ctx context.Context, client *elastic.TypedClient, logger mlog.LoggerIFace) (string, int, *model.AppError) {
	resp, err := client.API.Core.Info().Do(ctx)
	if err != nil {
		return "", 0, model.NewAppError("Elasticsearch.checkVersion", "ent.elasticsearch.start.get_server_version.app_error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(err)
	}

	major, _, _, esErr := common.GetVersionComponents(resp.Version.Int)
	if esErr != nil {
		return "", 0, model.NewAppError("Elasticsearch.checkVersion", "ent.elasticsearch.start.parse_server_version.app_error", map[string]any{"Backend": model.ElasticsearchSettingsESBackend}, "", http.StatusInternalServerError).Wrap(esErr)
	}

	if major < elasticsearchMinVersion || major > elasticsearchMaxVersion {
		logger.Error("Unsupported Elasticsearch version. Running an unsupported version may lead to unexpected behaviour.",
			mlog.String("version", resp.Version.Int),
			mlog.Int("min_version", elasticsearchMinVersion),
			mlog.Int("max_version", elasticsearchMaxVersion),
		)
	}

	return resp.Version.Int, major, nil
}
