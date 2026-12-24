// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {RenderDecisionIdentifier, RenderPermissionEntry} from '@mattermost/types/render_permissions';
import type {GlobalState} from '@mattermost/types/store';

// getRenderDecision returns the cached render-time decision for a single
// resource/action, or undefined if none has been fetched yet.
export function getRenderDecision(state: GlobalState, identifier: RenderDecisionIdentifier): RenderPermissionEntry | undefined {
    const {resourceType, resourceId, action} = identifier;
    return state.entities.renderPermissions?.byResource?.[resourceType]?.[resourceId]?.[action];
}

const ADMIN_ACTIONS_RESOURCE_TYPE = 'permission';
const ADMIN_ACTIONS_RESOURCE_ID = '';

export function getDelegatedAdminActionDecisions(state: GlobalState): Record<string, RenderPermissionEntry> | undefined {
    return state.entities.renderPermissions?.byResource?.[ADMIN_ACTIONS_RESOURCE_TYPE]?.[ADMIN_ACTIONS_RESOURCE_ID];
}

export function areDelegatedAdminActionsLoaded(state: GlobalState): boolean {
    return getDelegatedAdminActionDecisions(state) !== undefined;
}

export function hasAnyDelegatedAdminAction(state: GlobalState): boolean {
    const decisions = getDelegatedAdminActionDecisions(state);
    if (!decisions) {
        return false;
    }
    return Object.values(decisions).some((entry) => entry.allowed);
}
