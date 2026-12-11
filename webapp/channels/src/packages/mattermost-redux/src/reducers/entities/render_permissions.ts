// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION, ACCESS_CONTROL_SYSTEM_RESOURCE_ID} from '@mattermost/types/access_control';
import type {RenderPermissionsState, RenderPermissionEntry} from '@mattermost/types/render_permissions';

import {RenderPermissionTypes, UserTypes} from 'mattermost-redux/action_types';
import type {MMReduxAction} from 'mattermost-redux/action_types';

// Matches the server's AccessControlPolicyTypeChannel.
const CHANNEL_RESOURCE_TYPE = 'channel';

type ByResource = RenderPermissionsState['byResource'];
type InvalidatedAtByResource = RenderPermissionsState['invalidatedAtByResource'];

export function invalidatedAt(state = 0, action: MMReduxAction): number {
    switch (action.type) {
    case RenderPermissionTypes.CLEAR_RENDER_DECISIONS:
        return (action.data?.generation as number) ?? state;
    default:
        return state;
    }
}

// Dropped wholesale on a cache-wide invalidation, whose stamp already supersedes every entry here.
export function invalidatedAtByResource(state: InvalidatedAtByResource = {}, action: MMReduxAction): InvalidatedAtByResource {
    switch (action.type) {
    case RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL: {
        const {channelId, generation} = action.data as {channelId: string; generation: number};
        return {
            ...state,
            [CHANNEL_RESOURCE_TYPE]: {
                ...state[CHANNEL_RESOURCE_TYPE],
                [channelId]: generation,
            },
        };
    }
    case RenderPermissionTypes.INVALIDATE_DM_GM_CONTEXT_DECISIONS: {
        const {resourceIds, generation} = action.data as {resourceIds: string[]; generation: number};
        const contextIds = resourceIds.filter((id) => id !== ACCESS_CONTROL_SYSTEM_RESOURCE_ID);
        if (contextIds.length === 0) {
            return state;
        }
        const stamps = {...state[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION]};
        for (const id of contextIds) {
            stamps[id] = generation;
        }
        return {...state, [ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION]: stamps};
    }
    case RenderPermissionTypes.CLEAR_RENDER_DECISIONS:
    case UserTypes.LOGOUT_SUCCESS:
        return {};
    default:
        return state;
    }
}

// The one key that can't be reduced in isolation: applying a completion depends on the stamps.
export function byResource(
    state: ByResource = {},
    action: MMReduxAction,
    nextInvalidatedAt: number,
    nextInvalidatedAtByResource: InvalidatedAtByResource,
): ByResource {
    switch (action.type) {
    case RenderPermissionTypes.RECEIVED_RENDER_DECISIONS: {
        const {resourceType, resourceId, actions, generation} = action.data as {
            resourceType: string;
            resourceId: string;
            actions: Record<string, {allowed: boolean; evaluated: boolean; reason?: string}>;
            generation: number;
        };

        // A fetch in flight when an invalidation landed predates it and must not repopulate the
        // cache; the per-entry check below can't catch that, since the entry is gone. Scoped stamp
        // consulted too, so invalidating one channel doesn't discard another's in-flight fetch.
        const invalidated = Math.max(
            nextInvalidatedAt,
            nextInvalidatedAtByResource[resourceType]?.[resourceId] ?? 0,
        );
        if (generation <= invalidated) {
            return state;
        }

        // The session's decisions are refetched whenever an input changes, so the decisions for
        // particular conversations or people cached beside them, if older, are stale by then:
        // drop them, and whoever shows one asks again.
        const sessionRefresh = resourceType === ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION && resourceId === ACCESS_CONTROL_SYSTEM_RESOURCE_ID;
        const currentForType = state[resourceType];
        const existingForType = (sessionRefresh && currentForType ? withoutOlderContextDecisions(currentForType, generation) : currentForType) ?? {};
        const existingForResource = existingForType[resourceId] ?? {};

        const nextForResource: {[action: string]: RenderPermissionEntry} = {...existingForResource};
        let changed = false;
        for (const [actionName, decision] of Object.entries(actions)) {
            const prev = nextForResource[actionName];

            if (prev && prev.generation > generation) {
                continue;
            }
            nextForResource[actionName] = {
                ...decision,
                generation,
            };
            changed = true;
        }

        if (!changed && (!currentForType || existingForType === currentForType)) {
            return state;
        }

        return {
            ...state,
            [resourceType]: {
                ...existingForType,
                [resourceId]: nextForResource,
            },
        };
    }
    case RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL: {
        const channelId = action.data.channelId as string;
        const channels = state[CHANNEL_RESOURCE_TYPE];
        if (!channels || !channels[channelId]) {
            return state;
        }

        const nextChannels = {...channels};
        Reflect.deleteProperty(nextChannels, channelId);
        return {
            ...state,
            [CHANNEL_RESOURCE_TYPE]: nextChannels,
        };
    }
    case RenderPermissionTypes.INVALIDATE_DM_GM_CONTEXT_DECISIONS: {
        const resourceIds = (action.data.resourceIds as string[]).filter((id) => id !== ACCESS_CONTROL_SYSTEM_RESOURCE_ID);
        const permissions = state[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION];
        if (!permissions || !resourceIds.some((id) => permissions[id])) {
            return state;
        }

        const nextPermissions = {...permissions};
        for (const id of resourceIds) {
            Reflect.deleteProperty(nextPermissions, id);
        }
        return {
            ...state,
            [ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION]: nextPermissions,
        };
    }
    case RenderPermissionTypes.CLEAR_RENDER_DECISIONS: {
        // The session's DM/GM decisions are kept until their refetch lands. Dropping them would
        // briefly re-enable Write and Start, and make a Read denial look like a regain.
        const sessionDecisions = state[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION];
        if (action.data?.includeSessionDecisions || !sessionDecisions) {
            return {};
        }

        return {[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION]: sessionDecisions};
    }
    case UserTypes.LOGOUT_SUCCESS:
        return {};
    default:
        return state;
    }
}

// Keeps the session's own decisions, and those for particular conversations or people that are
// newer than generation, such as a denial a request recorded since.
function withoutOlderContextDecisions(forType: ByResource[string], generation: number): ByResource[string] {
    let pruned = false;
    const kept: ByResource[string] = {};
    for (const [id, decisions] of Object.entries(forType)) {
        if (id === ACCESS_CONTROL_SYSTEM_RESOURCE_ID || Object.values(decisions).some((decision) => decision.generation > generation)) {
            kept[id] = decisions;
        } else {
            pruned = true;
        }
    }
    return pruned ? kept : forType;
}

// Composed by hand rather than with combineReducers, which gives a child no access to its
// siblings. Mirrors how posts.ts threads state.posts into postsInChannel.
export default function renderPermissions(state: Partial<RenderPermissionsState> = {}, action: MMReduxAction): RenderPermissionsState {
    const nextInvalidatedAt = invalidatedAt(state.invalidatedAt, action);
    const nextInvalidatedAtByResource = invalidatedAtByResource(state.invalidatedAtByResource, action);

    const nextState = {
        byResource: byResource(state.byResource, action, nextInvalidatedAt, nextInvalidatedAtByResource),
        invalidatedAt: nextInvalidatedAt,
        invalidatedAtByResource: nextInvalidatedAtByResource,
    };

    if (state.byResource === nextState.byResource &&
        state.invalidatedAt === nextState.invalidatedAt &&
        state.invalidatedAtByResource === nextState.invalidatedAtByResource) {
        // None of the children changed, so don't let the parent object change either.
        return state as RenderPermissionsState;
    }

    return nextState;
}
