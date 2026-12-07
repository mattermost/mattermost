// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useLayoutEffect, useMemo, useRef, useSyncExternalStore} from 'react';
import {useDispatch, useSelector, useStore} from 'react-redux';
import {useHistory} from 'react-router-dom';

import type {Channel} from '@mattermost/types/channels';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

import {removeGlobalItem, setGlobalItem} from 'actions/storage';
import {
    areChannelSidebarSubItemsEqual,
    getChannelSidebarSubItemAncestorKeys,
    makeGetChannelSidebarSubItems,
} from 'selectors/channel_sidebar_sub_items';
import type {ResolvedChannelSidebarSubItem} from 'selectors/channel_sidebar_sub_items';
import {getGlobalItem} from 'selectors/storage';

import {StoragePrefixes} from 'utils/constants';

import type {GlobalState} from 'types/store';

export function getChannelSidebarSubItemLink(teamName: string, channelName: string, subpath: string) {
    return `/${teamName}/channels/${channelName}/${subpath}`;
}

export function getChannelSidebarSubItemsId(channelId: string) {
    return `sidebarSubItems_${channelId}`;
}

export function getChannelSidebarSubItemChildrenId(channelId: string, itemKey: string) {
    return `${getChannelSidebarSubItemsId(channelId)}_${encodeURIComponent(itemKey)}`;
}

export function getChannelSidebarSubItemExpandedKey(userId: string, teamId: string, channelId: string, itemKey: string) {
    return `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEM_EXPANDED}${userId}_${teamId}_${channelId}_${itemKey}`;
}

/**
 * Returns the key of the item whose link is the longest prefix of the pathname, so that
 * `views/a` is not shadowed by a sibling `views/a/b` when the latter is the one being viewed.
 */
export function getActiveChannelSidebarSubItemKey(
    items: ResolvedChannelSidebarSubItem[],
    pathname: string,
    teamName: string,
    channelName: string,
): string | undefined {
    let activeKey: string | undefined;
    let activeLength = -1;
    for (const item of items) {
        const link = getChannelSidebarSubItemLink(teamName, channelName, item.subpath);
        if ((pathname === link || pathname.startsWith(link + '/')) && link.length > activeLength) {
            activeKey = item.key;
            activeLength = link.length;
        }
    }
    return activeKey;
}

export type ChannelSidebarSubItemsState = {
    items: ResolvedChannelSidebarSubItem[];
    activeKey?: string;

    isExpanded: boolean;
    controlsId: string;
    toggle: () => void;
};

const NO_PATHNAME = '';
const noop = () => {};

// Reads the pathname only while enabled, so rows without sub-items don't re-render on navigation.
function usePathname(enabled: boolean): string {
    const history = useHistory();
    const subscribe = useCallback((onChange: () => void) => (enabled ? history.listen(onChange) : noop), [enabled, history]);
    return useSyncExternalStore(subscribe, () => (enabled ? history.location.pathname : NO_PATHNAME));
}

export function useChannelSidebarSubItems(channel: Channel | undefined, teamName: string | undefined): ChannelSidebarSubItemsState {
    const dispatch = useDispatch();
    const store = useStore<GlobalState>();
    const getSubItems = useMemo(() => makeGetChannelSidebarSubItems(), []);
    const items = useSelector((state: GlobalState) => getSubItems(state, channel), areChannelSidebarSubItemsEqual);
    const pathname = usePathname(items.length > 0);
    const userId = useSelector(getCurrentUserId);
    const teamId = useSelector(getCurrentTeamId);

    const channelId = channel?.id ?? '';
    const channelName = channel?.name ?? '';
    const storageKey = `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEMS_EXPANDED}${userId}_${teamId}_${channelId}`;
    const storedExpanded = useSelector((state: GlobalState) => getGlobalItem<boolean>(state, storageKey, false));

    const activeKey = useMemo(() => {
        if (!items.length || !teamName) {
            return undefined;
        }
        return getActiveChannelSidebarSubItemKey(items, pathname, teamName, channelName);
    }, [items, pathname, teamName, channelName]);

    const ancestorKeys = useMemo(() => {
        return activeKey ? getChannelSidebarSubItemAncestorKeys(items, activeKey) : [];
    }, [items, activeKey]);
    const ancestorKeysId = JSON.stringify(ancestorKeys);

    const isExpanded = items.length > 0 && storedExpanded;

    // Read through a ref so the effect below only reacts to activeKey transitions: collapsing while an
    // item stays active must not re-expand until the user navigates to a (different) sub-item.
    const storedExpandedRef = useRef(storedExpanded);
    const ancestorKeysRef = useRef(ancestorKeys);
    const expandedForRef = useRef<{storageKey?: string; activeKey?: string; ancestorKeys: string[]}>({ancestorKeys: []});

    useLayoutEffect(() => {
        storedExpandedRef.current = storedExpanded;
        ancestorKeysRef.current = ancestorKeys;
    });

    useEffect(() => {
        if (activeKey && !storedExpandedRef.current) {
            dispatch(setGlobalItem(storageKey, true));
        }
    }, [activeKey, storageKey, dispatch]);

    // When the active item stays the same but is re-parented, only newly added ancestors are expanded so
    // that ancestors the user collapsed are not reopened.
    useEffect(() => {
        const previous = expandedForRef.current;
        const currentAncestorKeys = ancestorKeysRef.current;
        expandedForRef.current = {storageKey, activeKey, ancestorKeys: currentAncestorKeys};
        if (!activeKey) {
            return;
        }
        const knownAncestorKeys = previous.storageKey === storageKey && previous.activeKey === activeKey ? previous.ancestorKeys : [];
        const state = store.getState();
        for (const ancestorKey of currentAncestorKeys) {
            if (knownAncestorKeys.includes(ancestorKey)) {
                continue;
            }
            const ancestorStorageKey = getChannelSidebarSubItemExpandedKey(userId, teamId, channelId, ancestorKey);
            if (!getGlobalItem<boolean>(state, ancestorStorageKey, false)) {
                dispatch(setGlobalItem(ancestorStorageKey, true));
            }
        }
    }, [activeKey, ancestorKeysId, storageKey, userId, teamId, channelId, dispatch, store]);

    const toggle = useCallback(() => {
        dispatch(storedExpanded ? removeGlobalItem(storageKey) : setGlobalItem(storageKey, true));
    }, [dispatch, storageKey, storedExpanded]);

    return {
        items,
        activeKey,
        isExpanded,
        controlsId: getChannelSidebarSubItemsId(channelId),
        toggle,
    };
}
