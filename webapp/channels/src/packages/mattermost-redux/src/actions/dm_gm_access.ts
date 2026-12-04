// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS,
    ACCESS_CONTROL_DM_GM_DENIAL_ERROR_IDS,
    ACCESS_CONTROL_DM_GM_RECIPIENT_DENIAL_ERROR_IDS,
    ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION,
    ACCESS_CONTROL_SYSTEM_RESOURCE_ID,
} from '@mattermost/types/access_control';
import type {ServerError} from '@mattermost/types/errors';

import {RenderPermissionTypes} from 'mattermost-redux/action_types';
import {nextRenderDecisionGeneration} from 'mattermost-redux/actions/render_permissions_generation';

// Turns a DM/GM policy 403 into a recorded denial. Stamped with a new generation so a decision
// fetch already in flight can't overwrite it. Imports nothing from helpers.ts, which calls it.
// A denial by a rule about a conversation's members is recorded for that conversation only, when
// channelId names it; it says nothing about the session's other conversations.
export function dmGmDenialFromError(err: ServerError, channelId?: string) {
    const serverErrorId = err.server_error_id ?? '';
    const recipientAction = ACCESS_CONTROL_DM_GM_RECIPIENT_DENIAL_ERROR_IDS[serverErrorId];
    if (recipientAction === ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS && channelId) {
        return denial(channelId, recipientAction);
    }

    const action = ACCESS_CONTROL_DM_GM_DENIAL_ERROR_IDS[serverErrorId];
    if (!action) {
        return undefined;
    }
    return denial(ACCESS_CONTROL_SYSTEM_RESOURCE_ID, action);
}

function denial(resourceId: string, action: string) {
    return {
        type: RenderPermissionTypes.RECEIVED_RENDER_DECISIONS,
        data: {
            resourceType: ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION,
            resourceId,
            actions: {[action]: {allowed: false, evaluated: true}},
            generation: nextRenderDecisionGeneration(),
        },
    };
}
