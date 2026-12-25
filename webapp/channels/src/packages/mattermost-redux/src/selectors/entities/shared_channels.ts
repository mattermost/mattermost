// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {RemoteClusterInfo} from '@mattermost/types/shared_channels';
import type {GlobalState} from '@mattermost/types/store';

const emptyRemoteNames: string[] = [];

// Cached per remotes array because many sidebar channels call this with different channel IDs,
// which would thrash createSelector's single-entry cache.
const remoteNamesCache = new WeakMap<RemoteClusterInfo[], string[]>();

export function getRemoteNamesForChannel(state: GlobalState, channelId: string): string[] {
    const remotes = state.entities?.sharedChannels?.remotes?.[channelId];
    if (!remotes || remotes.length === 0) {
        return emptyRemoteNames;
    }

    let remoteNames = remoteNamesCache.get(remotes);
    if (!remoteNames) {
        remoteNames = remotes.map((remote: RemoteClusterInfo) => remote.display_name);
        remoteNamesCache.set(remotes, remoteNames);
    }
    return remoteNames;
}

export function getRemotesForChannel(state: GlobalState, channelId: string): RemoteClusterInfo[] | undefined {
    return state.entities?.sharedChannels?.remotes?.[channelId];
}

export function getRemoteClusterInfo(state: GlobalState, remoteId: string): RemoteClusterInfo | null {
    return state.entities?.sharedChannels?.remotesByRemoteId?.[remoteId] || null;
}

export function getRemoteDisplayName(state: GlobalState, remoteId: string): string | null {
    const remote = getRemoteClusterInfo(state, remoteId);
    return remote?.display_name || null;
}
