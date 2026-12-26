// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"github.com/mattermost/mattermost/server/public/model"
)

// Database search doesn't page: the store returns every match up to its cap, marked
// unpaged, and the app filters that whole list once, then cuts the page from what
// is left. The search engines page in the store instead, and the app tops up a page
// the filters shortened (see SearchPostsForUser).

// searchPageBounds returns the half-open range [start, end) of a list of total items
// that page covers, and whether items remain after it. Bad page or perPage values
// give an empty range.
func searchPageBounds(total, page, perPage int) (start, end int, hasNext bool) {
	if total <= 0 || page < 0 || perPage <= 0 || page > total/perPage {
		return 0, 0, false
	}
	// page <= total/perPage, so start <= total and cannot overflow.
	start = page * perPage
	end = start + min(perPage, total-start)
	return start, end, end < total
}

// pageByOrder cuts page out of order and keeps only the entries of items it names.
func pageByOrder[T any](order []string, items map[string]T, page, perPage int) (pageOrder []string, pageItems map[string]T, hasNext bool) {
	start, end, hasNext := searchPageBounds(len(order), page, perPage)
	pageOrder = order[start:end]
	pageItems = make(map[string]T, len(pageOrder))
	for _, id := range pageOrder {
		pageItems[id] = items[id]
	}
	return pageOrder, pageItems, hasNext
}

// pageFilteredPostSearchResults cuts page out of an unpaged search result that has
// already been through every filter, and sets HasNext from what remains after it.
func pageFilteredPostSearchResults(results *model.PostSearchResults, page, perPage int) {
	order, posts, hasNext := pageByOrder(results.Order, results.Posts, page, perPage)
	for id := range results.BurnOnReadPosts {
		if _, ok := posts[id]; !ok {
			delete(results.BurnOnReadPosts, id)
		}
	}
	results.Order = order
	results.Posts = posts
	results.HasNext = model.NewPointer(hasNext)
	if hasNext {
		// The post history limit cut the oldest matches, which only the last page
		// reaches.
		results.FirstInaccessiblePostTime = 0
	}
	pruneSearchMatches(results)
}

// pageFilteredFileSearchResults is pageFilteredPostSearchResults for files.
func pageFilteredFileSearchResults(results *model.FileInfoList, page, perPage int) {
	order, fileInfos, hasNext := pageByOrder(results.Order, results.FileInfos, page, perPage)
	results.Order = order
	results.FileInfos = fileInfos
	results.HasNext = model.NewPointer(hasNext)
}
