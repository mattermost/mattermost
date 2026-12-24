// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// SetAccessControlSearchIndexObserver attaches the access control search index to the session
// attribute cache, the session caches and attribute writes; nil detaches it.
func (ps *PlatformService) SetAccessControlSearchIndexObserver(o einterfaces.AccessControlSearchIndexObserver) {
	if o == nil {
		ps.searchIndexObserver.Store(nil)
	} else {
		ps.searchIndexObserver.Store(&o)
	}
	if hooked, ok := ps.Store.(interface {
		SetSearchIndexObserver(einterfaces.AccessControlSearchIndexObserver)
	}); ok {
		hooked.SetSearchIndexObserver(o)
	}
}

// AccessControlSearchIndexObserver returns the attached search index, or nil.
func (ps *PlatformService) AccessControlSearchIndexObserver() einterfaces.AccessControlSearchIndexObserver {
	if o := ps.searchIndexObserver.Load(); o != nil {
		return *o
	}
	return nil
}
