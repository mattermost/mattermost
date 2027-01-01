// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
    ACCESS_CONTROL_ACTION_DM_GM_START,
    ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS,
    ACCESS_CONTROL_DM_GM_ACTIONS,
    ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION,
    ACCESS_CONTROL_SYSTEM_RESOURCE_ID,
} from '@mattermost/types/access_control';
import type {ActionSearchContext, RenderDecisionIdentifier, RenderPermissionEntry} from '@mattermost/types/render_permissions';
import type {GlobalState} from '@mattermost/types/store';

import {isPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';

// getRenderDecision returns the cached render-time decision for a single
// resource/action, or undefined if none has been fetched yet.
export function getRenderDecision(state: GlobalState, identifier: RenderDecisionIdentifier): RenderPermissionEntry | undefined {
    const {resourceType, resourceId, action} = identifier;
    return state.entities.renderPermissions?.byResource?.[resourceType]?.[resourceId]?.[action];
}

// Where a decision about particular people is cached: under the permission resource type, keyed by
// the conversation or by the people, beside the session's own decisions under the system id.
export function dmGmContextResourceId(context: ActionSearchContext): string {
    if (context.channel_id) {
        return context.channel_id;
    }
    return 'users:' + [...(context.other_user_ids ?? [])].sort().join(',');
}

function getDmGmDecision(state: GlobalState, resourceId: string, action: string): RenderPermissionEntry | undefined {
    return state.entities.renderPermissions?.byResource?.[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION]?.[resourceId]?.[action];
}

// An unknown decision counts as allowed. Reads the cache directly, like isChannelActionDenied,
// because the Write check runs inside haveIChannelPermission. With a context, a denial for those
// people counts too; the session's decision allows when it depends on them.
function isDmGmActionDenied(state: GlobalState, action: string, context?: ActionSearchContext): boolean {
    if (!isPermissionPoliciesEnabled(state)) {
        return false;
    }

    const decision = getDmGmDecision(state, ACCESS_CONTROL_SYSTEM_RESOURCE_ID, action);
    if (decision?.evaluated && !decision.allowed) {
        return true;
    }
    if (!context || !decision?.depends_on_other_users) {
        return false;
    }

    const withPeople = getDmGmDecision(state, dmGmContextResourceId(context), action);
    return Boolean(withPeople?.evaluated && !withPeople.allowed);
}

// Whether the session's decision for action depends on whom it is taken with, and the decision for
// context hasn't been fetched yet.
export function needsDmGmDecisionWith(state: GlobalState, action: string, context: ActionSearchContext): boolean {
    if (!isPermissionPoliciesEnabled(state) || !getDmGmDecision(state, ACCESS_CONTROL_SYSTEM_RESOURCE_ID, action)?.depends_on_other_users) {
        return false;
    }
    return !getDmGmDecision(state, dmGmContextResourceId(context), action);
}

export function isDmGmStartDenied(state: GlobalState): boolean {
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_START);
}

// Whether a rule about these people, rather than the session alone, refuses starting a
// conversation with them, or reading one, which canStartDmGm requires too.
export function isDmGmStartDeniedForUsers(state: GlobalState, userIds: string[]): boolean {
    if (isDmGmStartDenied(state) || isDmGmReadDenied(state)) {
        return false;
    }
    const context = {other_user_ids: userIds};
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_START, context) || isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, context);
}

export function isDmGmReadDenied(state: GlobalState): boolean {
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS);
}

// Whether the user can't read a conversation with these people: the session's decision, or a
// rule about them.
export function isDmGmReadDeniedWith(state: GlobalState, userIds: string[]): boolean {
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, {other_user_ids: userIds});
}

// Whether the user can't write in a conversation with these people, such as one not started yet:
// the session's decision, or a rule about them.
export function isDmGmWriteDeniedWith(state: GlobalState, userIds: string[]): boolean {
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS, {other_user_ids: userIds});
}

// Without channelId, the session's decision alone: a conversation's members can deny it further.
export function isDmGmWriteDenied(state: GlobalState, channelId?: string): boolean {
    return isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS, channelId ? {channel_id: channelId} : undefined);
}

// The server doesn't require Read to start a conversation, but starting one the user can't
// read would only make it vanish, so the client offers it only when both are allowed. With
// userIds, a rule about those people must allow both too.
export function canStartDmGm(state: GlobalState, userIds?: string[]): boolean {
    const context = userIds ? {other_user_ids: userIds} : undefined;
    if (isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, context)) {
        return false;
    }
    return !isDmGmActionDenied(state, ACCESS_CONTROL_ACTION_DM_GM_START, context);
}

export function canReadDmGm(state: GlobalState): boolean {
    return !isDmGmReadDenied(state);
}

export function canWriteDmGm(state: GlobalState, channelId?: string): boolean {
    return !isDmGmWriteDenied(state, channelId);
}

export function hasDeniedSessionDecision(state: GlobalState): boolean {
    return ACCESS_CONTROL_DM_GM_ACTIONS.some((action) => isDmGmActionDenied(state, action));
}

// Whether decisions for particular conversations or people are cached beside the session's own.
// A session refetch drops them, so whoever shows one asks again.
export function hasDmGmContextDecisions(state: GlobalState): boolean {
    const forType = state.entities.renderPermissions?.byResource?.[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION];
    return Boolean(forType && Object.keys(forType).some((id) => id !== ACCESS_CONTROL_SYSTEM_RESOURCE_ID));
}
