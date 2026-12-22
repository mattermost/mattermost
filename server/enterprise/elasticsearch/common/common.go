// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
)

const (
	MaxLineLength = 10000

	URLRegexpRE       = `(\b|^)(?:https?:\/\/)?[a-zA-Z0-9-.]+\.[a-z]+(\s|\)?[a-zA-Z0-9\-._~:/?#\[\]@!$&'\(\)*\+,;=]*)(\b|$)`
	URLMarkdownLinkRE = `(\[[^\]]+\]\([a-zA-Z0-9\-._~:/?#\[\]@!$&'\(\)*\+,;=]+\))`
	EmailRE           = `^[^\s"]+@[^\s"]+$`

	IndexBasePosts       = "posts"
	IndexBasePosts_MONTH = IndexBasePosts + "month"
	IndexBaseChannels    = "channels"
	IndexBaseUsers       = "users"
	IndexBaseFiles       = "files"

	// At the moment, this number is hardcoded. If needed, we can expose
	// this to the config.
	BulkFlushInterval = 5 * time.Second

	// Size of the largest request to be done, in bytes
	BulkFlushBytes = 10 * 1024 * 1024 // 10 MiB
)

type BulkSettings struct {
	FlushBytes    int
	FlushInterval time.Duration
	FlushNumReqs  int
}

var (
	urlRe          = regexp.MustCompile(URLRegexpRE)
	markdownLinkRe = regexp.MustCompile(URLMarkdownLinkRE)
)

// analysisPluginPrefixes lists the prefixes a managed service can prepend to the component name of
// an analysis plugin. AWS OpenSearch Service reports a plugin installed through associate-package
// as "opensearch-analysis-nori", while the plugins it bundles keep their unprefixed names.
var analysisPluginPrefixes = []string{"", "opensearch-"}

// HasAnalysisPlugin reports whether the named analysis plugin is present in the plugin list
// reported by the cluster, accepting both the bundled and the prefixed component names.
func HasAnalysisPlugin(plugins []string, name string) bool {
	for _, prefix := range analysisPluginPrefixes {
		if slices.Contains(plugins, prefix+name) {
			return true
		}
	}
	return false
}

// CJKFieldVariants returns the CJK analyzer sub-fields of fieldName that suit the scripts used in
// query. smartcn splits Hangul and kana into single characters, so a query containing them would
// match any post containing each character anywhere; it is only searched for Han-only queries.
func CJKFieldVariants(fieldName string, query string, plugins []string) []string {
	var hasHangul, hasKana, hasHan bool
	for _, r := range query {
		switch {
		case unicode.Is(unicode.Hangul, r):
			hasHangul = true
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			hasKana = true
		case unicode.Is(unicode.Han, r):
			hasHan = true
		}
	}

	var variants []string
	if hasHangul && HasAnalysisPlugin(plugins, "analysis-nori") {
		variants = append(variants, fieldName+".nori")
	}
	if (hasKana || (hasHan && !hasHangul)) && HasAnalysisPlugin(plugins, "analysis-kuromoji") {
		variants = append(variants, fieldName+".kuromoji")
	}
	if hasHan && !hasHangul && !hasKana && HasAnalysisPlugin(plugins, "analysis-smartcn") {
		variants = append(variants, fieldName+".smartcn")
	}

	return variants
}

type ESPost struct {
	Id          string   `json:"id"`
	TeamId      string   `json:"team_id"`
	ChannelId   string   `json:"channel_id"`
	UserId      string   `json:"user_id"`
	CreateAt    int64    `json:"create_at"`
	Message     string   `json:"message"`
	Type        string   `json:"type"`
	Hashtags    []string `json:"hashtags"`
	Attachments string   `json:"attachments"`
	URLs        []string `json:"urls"`
	ChannelType string   `json:"channel_type"`
	Mentions    []string `json:"mentions,omitempty"`
	// MentionsIndexed tells @-mention search that Mentions is populated, so it
	// doesn't fall back to matching the message text.
	MentionsIndexed bool `json:"mentions_indexed"`
}

type ESFile struct {
	Id        string `json:"id"`
	CreatorId string `json:"creator_id"`
	ChannelId string `json:"channel_id"`
	PostId    string `json:"post_id"`
	CreateAt  int64  `json:"create_at"`
	Content   string `json:"content"`
	Extension string `json:"extension"`
	Name      string `json:"name"`
}

type ESChannel struct {
	Id                    string            `json:"id"`
	Type                  model.ChannelType `json:"type"`
	DeleteAt              int64             `json:"delete_at"`
	UserIDs               []string          `json:"user_ids"`
	TeamId                string            `json:"team_id"`
	TeamMemberIDs         []string          `json:"team_member_ids"`
	NameSuggest           []string          `json:"name_suggestions"`
	HiddenFromChannelList bool              `json:"hidden_from_channel_list"`
}

type ESUser struct {
	Id                         string   `json:"id"`
	SuggestionsWithFullname    []string `json:"suggestions_with_fullname"`
	SuggestionsWithoutFullname []string `json:"suggestions_without_fullname"`
	DeleteAt                   int64    `json:"delete_at"`
	Roles                      []string `json:"roles"`
	TeamsIds                   []string `json:"team_id"`
	ChannelsIds                []string `json:"channel_id"`
}

func ESPostFromPost(post *model.Post, teamId string, channelType string, mmBlocksEnabled bool) (*ESPost, error) {
	p := &model.PostForIndexing{
		TeamId:      teamId,
		ChannelType: channelType,
	}
	err := post.ShallowCopy(&p.Post)
	if err != nil {
		return nil, err
	}
	return ESPostFromPostForIndexing(p, mmBlocksEnabled), nil
}

func ESPostFromPostForIndexing(post *model.PostForIndexing, mmBlocksEnabled bool) *ESPost {
	searchPost := ESPost{
		Id:          post.Id,
		TeamId:      post.TeamId,
		ChannelId:   post.ChannelId,
		UserId:      post.UserId,
		CreateAt:    post.CreateAt,
		Message:     post.Message,
		Type:        post.Type,
		Hashtags:    strings.Fields(post.Hashtags),
		ChannelType: post.ChannelType,
	}

	// Message stays in its own field; everything else searchable (attachments, mm_blocks, Block Kit blocks,
	// Adaptive cards) comes from model.Post.AllStrings (attachment Fallback is omitted), omitting the leading message segment when it is
	// the same bytes as post.Message so it is not duplicated in the ES "attachments" text field.
	allStrings := post.AllStrings(model.AllStringsOptions{OmitInteractiveBlocks: !mmBlocksEnabled})
	allStringsButMessage := allStrings
	if len(allStringsButMessage) > 0 && strings.TrimSpace(post.Message) != "" && allStringsButMessage[0] == post.Message {
		allStringsButMessage = allStringsButMessage[1:]
	}
	searchPost.Attachments = strings.Join(allStringsButMessage, " ")

	var urlAccum []string
	for _, s := range allStrings {
		urlAccum = append(urlAccum, extractURLsFromMessage(s)...)
	}
	if len(urlAccum) > 0 {
		searchPost.URLs = model.RemoveDuplicateStringsNonSort(urlAccum)
	}

	searchPost.Mentions = ExtractMentions(allStrings)
	searchPost.MentionsIndexed = true

	searchPost.Type = cmp.Or(searchPost.Type, "default")

	return &searchPost
}

func extractURLsFromMessage(message string) []string {
	message = markdownLinkRe.ReplaceAllString(message, "")
	urls := urlRe.FindAllString(message, -1)

	filteredURLs := make([]string, 0)
	for _, u := range urls {
		u = strings.TrimSpace(u)
		urlToCheck := u
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			urlToCheck = "http://" + u
		}
		parsedURL, err := url.Parse(urlToCheck)
		if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
			continue
		}
		filteredURLs = append(filteredURLs, u)
	}

	return filteredURLs
}

func splitFilenameWords(name string) string {
	result := name
	result = strings.ReplaceAll(result, "-", " ")
	result = strings.ReplaceAll(result, ".", " ")
	return result
}

func ESFileFromFileInfo(file *model.FileInfo, channelId string) *ESFile {
	return &ESFile{
		Id:        file.Id,
		CreatorId: file.CreatorId,
		ChannelId: channelId,
		PostId:    file.PostId,
		CreateAt:  file.CreateAt,
		Content:   file.Content,
		Extension: file.Extension,
		Name:      file.Name + " " + splitFilenameWords(file.Name),
	}
}

func ESFileFromFileForIndexing(file *model.FileForIndexing) *ESFile {
	return &ESFile{
		Id:        file.Id,
		CreatorId: file.CreatorId,
		ChannelId: file.ChannelId,
		PostId:    file.PostId,
		CreateAt:  file.CreateAt,
		Content:   file.Content,
		Extension: file.Extension,
		Name:      file.Name + " " + splitFilenameWords(file.Name),
	}
}

func ESChannelFromChannel(channel *model.Channel, userIDs, teamMemberIDs []string) *ESChannel {
	displayNameInputs := searchengine.GetSuggestionInputsSplitBy(channel.DisplayName, " ")
	nameInputs := searchengine.GetSuggestionInputsSplitByMultiple(channel.Name, []string{"-", "_"})

	return &ESChannel{
		Id:                    channel.Id,
		Type:                  channel.Type,
		DeleteAt:              channel.DeleteAt,
		UserIDs:               userIDs,
		TeamId:                channel.TeamId,
		TeamMemberIDs:         teamMemberIDs,
		NameSuggest:           append(displayNameInputs, nameInputs...),
		HiddenFromChannelList: channel.HiddenFromChannelList,
	}
}

func ESUserFromUserAndTeams(user *model.User, teamsIds, channelsIds []string) *ESUser {
	usernameSuggestions := searchengine.GetSuggestionInputsSplitByMultiple(user.Username, []string{".", "-", "_"})

	fullnameStrings := []string{}
	if user.FirstName != "" {
		fullnameStrings = append(fullnameStrings, user.FirstName)
	}
	if user.LastName != "" {
		fullnameStrings = append(fullnameStrings, user.LastName)
	}

	fullnameSuggestions := []string{}
	if len(fullnameStrings) > 0 {
		fullname := strings.Join(fullnameStrings, " ")
		fullnameSuggestions = searchengine.GetSuggestionInputsSplitBy(fullname, " ")
	}

	nicknameSuggestions := []string{}
	if user.Nickname != "" {
		nicknameSuggestions = searchengine.GetSuggestionInputsSplitBy(user.Nickname, " ")
	}

	usernameAndNicknameSuggestions := append(usernameSuggestions, nicknameSuggestions...)

	return &ESUser{
		Id:                         user.Id,
		SuggestionsWithFullname:    append(usernameAndNicknameSuggestions, fullnameSuggestions...),
		SuggestionsWithoutFullname: usernameAndNicknameSuggestions,
		DeleteAt:                   user.DeleteAt,
		Roles:                      user.GetRoles(),
		TeamsIds:                   teamsIds,
		ChannelsIds:                channelsIds,
	}
}

func ESUserFromUserForIndexing(userForIndexing *model.UserForIndexing) *ESUser {
	user := &model.User{
		Id:        userForIndexing.Id,
		Username:  userForIndexing.Username,
		Nickname:  userForIndexing.Nickname,
		FirstName: userForIndexing.FirstName,
		Roles:     userForIndexing.Roles,
		LastName:  userForIndexing.LastName,
		CreateAt:  userForIndexing.CreateAt,
		DeleteAt:  userForIndexing.DeleteAt,
	}

	return ESUserFromUserAndTeams(user, userForIndexing.TeamsIds, userForIndexing.ChannelsIds)
}

// MaxResultWindow is the default index.max_result_window of Elasticsearch and
// OpenSearch: a search may not read past from+size = 10000 hits. Mattermost does
// not change the setting on the indexes it creates.
const MaxResultWindow = 10000

// SearchPageWindow returns the offset and size of a search request for the
// given page. It asks for one hit more than perPage so that SearchPageHits can
// tell whether a later page has results without a second request. Near the end
// of MaxResultWindow the size shrinks to what the window allows, which leaves no
// room for the extra hit, so the page reports no next page. A page that starts
// past the window gets a request the engine rejects, as it always has. A
// non-positive perPage asks for no hits.
func SearchPageWindow(page, perPage int) (from, size int) {
	if perPage <= 0 {
		return 0, 0
	}
	page = max(page, 0)
	if page > (MaxResultWindow-1)/perPage {
		return MaxResultWindow, perPage
	}
	from = page * perPage
	return from, min(perPage+1, MaxResultWindow-from)
}

// SearchPageHits takes the number of hits a SearchPageWindow request returned
// and says how many of them belong to the page, and whether a later page has
// more.
func SearchPageHits(hits, perPage int) (keep int, hasNext bool) {
	if perPage <= 0 || hits <= 0 {
		return 0, false
	}
	return min(hits, perPage), hits > perPage
}

// SearchPageTruncated reports whether a page fetched with SearchPageWindow at
// offset from leaves matches that no page can reach. That is the case when the
// page reaches MaxResultWindow, so no later page can be requested, and the
// response's hits.total (total, relation) says more matches exist than the
// from+hits read so far. Without track_total_hits the engines count exactly up to
// MaxResultWindow and report relation "gte" past it, so no extra request is needed.
func SearchPageTruncated(from, perPage, hits int, total int64, relation string) bool {
	if perPage <= 0 || from < MaxResultWindow-perPage {
		return false
	}
	return relation == "gte" || int64(from+hits) < total
}

// SearchPageResult describes the page a SearchPageWindow request at offset from
// returned: how many of its hits belong to the page, per SearchPageHits, and what
// lies past it, per SearchPageHits and SearchPageTruncated.
func SearchPageResult(from, perPage, hits int, total int64, relation string) (keep int, pageInfo searchengine.SearchPageInfo) {
	keep, pageInfo.HasNext = SearchPageHits(hits, perPage)
	pageInfo.Truncated = SearchPageTruncated(from, perPage, hits, total, relation)
	return keep, pageInfo
}

// SearchIndexName returns the index pattern to search for a given index name.
func SearchIndexName(settings model.ElasticsearchSettings, name string) string {
	if *settings.GlobalSearchPrefix == "" {
		return *settings.IndexPrefix + name
	}

	// GlobalSearchPrefix is a prefix of IndexPrefix itself. This is verified in the config.
	// Therefore, we use * to search across all indices with the common search prefix.
	return *settings.GlobalSearchPrefix + "*" + name
}

func BuildPostIndexName(aggregateAfterDays int, unaggregatedBase string, aggregatedBase string, now time.Time, createAt int64) string {
	postTime := time.Unix(createAt/1000, 0)
	aggregateCutoffTime := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -aggregateAfterDays+1)

	if postTime.Before(aggregateCutoffTime) {
		return fmt.Sprintf("%v_%d_%02d", aggregatedBase, postTime.Year(), postTime.Month())
	}

	return fmt.Sprintf("%v_%d_%02d_%02d", unaggregatedBase, postTime.Year(), postTime.Month(), postTime.Day())
}

// BulkRequestTimeoutFloor is the minimum timeout applied to a _bulk request,
// whatever the configured request timeout is.
const BulkRequestTimeoutFloor = 120 * time.Second

// BulkRequestTimeout returns the bulk timeout for the configured seconds.
func BulkRequestTimeout(seconds int) time.Duration {
	return max(time.Duration(seconds)*time.Second, BulkRequestTimeoutFloor)
}

func NumIndexWorkers() int {
	const maxCPU = 4
	if runtime.NumCPU() > maxCPU {
		return maxCPU
	}
	return runtime.NumCPU()
}

// maxCertFileSizeBytes is an internal constant
// used to limit file size of ClientCert, ClientKey and CA.
const maxCertFileSizeBytes = 1_000_000 // 1MB

func ReadFileSafely(fb filestore.FileBackend, path string) ([]byte, error) {
	rd, err := fb.Reader(path)
	if err != nil {
		return nil, err
	}
	defer rd.Close()

	type resp struct {
		buf []byte
		err error
	}
	ch := make(chan resp)

	go func() {
		buf, err := io.ReadAll(io.LimitReader(rd, maxCertFileSizeBytes))
		ch <- resp{buf, err}
	}()

	select {
	case got := <-ch:
		return got.buf, got.err
	case <-time.After(10 * time.Second): // Adding a timeout for the file read.
		return nil, fmt.Errorf("timed out while reading file: %s", path)
	}
}

// stripInvalidXMLChars removes characters outside the XML 1.0 Char production
// (e.g. terminal escape codes), which encoding/xml rejects. Invalid UTF-8 is
// replaced with U+FFFD.
func stripInvalidXMLChars(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t', r == '\n', r == '\r',
			r >= 0x20 && r <= 0xD7FF,
			r >= 0xE000 && r <= 0xFFFD,
			r >= 0x10000 && r <= 0x10FFFF:
			return r
		}
		return -1
	}, s)
}

func GetMatchesForHit(highlights map[string][]string) ([]string, error) {
	matchMap := make(map[string]bool)

	parseMatches := func(snippets []string) error {
		// Highlighted matches are returned as an array of snippets of the post where
		// each snippet has the highlighted text surrounded by html <em> tags
		for _, snippet := range snippets {
			decoder := xml.NewDecoder(strings.NewReader(stripInvalidXMLChars(snippet)))
			inMatch := false

			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				} else if err != nil {
					return err
				}

				switch typed := token.(type) {
				case xml.StartElement:
					if typed.Name.Local == "em" {
						inMatch = true
					}
				case xml.EndElement:
					if typed.Name.Local == "em" {
						inMatch = false
					}
				case xml.CharData:
					if inMatch && len(typed) != 0 {
						match := string(typed)
						match = strings.Trim(match, "_*~")

						matchMap[match] = true
					}
				}
			}
		}

		return nil
	}

	if err := parseMatches(highlights["message"]); err != nil {
		return nil, err
	}
	if err := parseMatches(highlights["attachments"]); err != nil {
		return nil, err
	}
	if err := parseMatches(highlights["urls"]); err != nil {
		return nil, err
	}
	if err := parseMatches(highlights["hashtags"]); err != nil {
		return nil, err
	}

	var matches []string
	for match := range matchMap {
		matches = append(matches, match)
	}

	return matches, nil
}
