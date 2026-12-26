// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"cmp"
	"slices"
	"strings"
)

type FileInfoList struct {
	Order          []string             `json:"order"`
	FileInfos      map[string]*FileInfo `json:"file_infos"`
	NextFileInfoId string               `json:"next_file_info_id"`
	PrevFileInfoId string               `json:"prev_file_info_id"`
	// Deprecated: the server no longer filters inaccessible files, so this is always zero.
	FirstInaccessibleFileTime int64 `json:"first_inaccessible_file_time"`
	// HasNext tells a search client whether a later page has more results. It is
	// nil when unknown, including on every endpoint other than file search.
	HasNext *bool `json:"has_next,omitempty"`
	// Truncated is set by file search when more files matched than paging can
	// reach: database search stops at its row limit, Elasticsearch and OpenSearch
	// at the cluster's result window. Older matches can't be fetched on any page.
	Truncated bool `json:"truncated,omitempty"`
	// unpaged marks a search result that holds every match the search can reach
	// rather than one page; the server filters it, then cuts the page itself.
	// Unexported, so no encoder carries it and plugins can't set it.
	unpaged bool
}

// MarkUnpaged records that the list holds every search match rather than one page.
func (o *FileInfoList) MarkUnpaged() { o.unpaged = true }

// IsUnpaged reports whether MarkUnpaged was called on the list.
func (o *FileInfoList) IsUnpaged() bool { return o.unpaged }

func NewFileInfoList() *FileInfoList {
	return &FileInfoList{
		Order:          make([]string, 0),
		FileInfos:      make(map[string]*FileInfo),
		NextFileInfoId: "",
		PrevFileInfoId: "",
	}
}

func (o *FileInfoList) ToSlice() []*FileInfo {
	var fileInfos []*FileInfo
	for _, id := range o.Order {
		fileInfos = append(fileInfos, o.FileInfos[id])
	}
	return fileInfos
}

func (o *FileInfoList) MakeNonNil() {
	if o.Order == nil {
		o.Order = make([]string, 0)
	}

	if o.FileInfos == nil {
		o.FileInfos = make(map[string]*FileInfo)
	}
}

func (o *FileInfoList) AddOrder(id string) {
	if o.Order == nil {
		o.Order = make([]string, 0, 128)
	}

	o.Order = append(o.Order, id)
}

func (o *FileInfoList) AddFileInfo(fileInfo *FileInfo) {
	if o.FileInfos == nil {
		o.FileInfos = make(map[string]*FileInfo)
	}

	o.FileInfos[fileInfo.Id] = fileInfo
}

func (o *FileInfoList) UniqueOrder() {
	keys := make(map[string]bool)
	order := []string{}
	for _, fileInfoId := range o.Order {
		if _, value := keys[fileInfoId]; !value {
			keys[fileInfoId] = true
			order = append(order, fileInfoId)
		}
	}

	o.Order = order
}

func (o *FileInfoList) Extend(other *FileInfoList) {
	for fileInfoId := range other.FileInfos {
		o.AddFileInfo(other.FileInfos[fileInfoId])
	}

	for _, fileInfoId := range other.Order {
		o.AddOrder(fileInfoId)
	}

	o.UniqueOrder()
}

// SortByCreateAt orders newest first, breaking CreateAt ties by Id, descending.
func (o *FileInfoList) SortByCreateAt() {
	slices.SortFunc(o.Order, func(a, b string) int {
		return cmp.Or(
			cmp.Compare(o.FileInfos[b].CreateAt, o.FileInfos[a].CreateAt),
			strings.Compare(b, a),
		)
	})
}

func (o *FileInfoList) Etag() string {
	id := "0"
	var t int64

	for _, v := range o.FileInfos {
		if v.UpdateAt > t {
			t = v.UpdateAt
			id = v.Id
		} else if v.UpdateAt == t && v.Id > id {
			t = v.UpdateAt
			id = v.Id
		}
	}

	orderId := ""
	if len(o.Order) > 0 {
		orderId = o.Order[0]
	}

	return Etag(orderId, id, t)
}
