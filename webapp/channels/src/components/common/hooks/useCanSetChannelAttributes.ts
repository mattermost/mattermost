// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback} from 'react';
import {useSelector} from 'react-redux';

import type {PropertyField} from '@mattermost/types/properties';

import {Permissions} from 'mattermost-redux/constants';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentUserId, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';
import {isPropertyFieldSourceManaged} from 'mattermost-redux/utils/property_utils';

import type {GlobalState} from 'types/store';

/**
 * Whether the current user's permission_values tier lets them write an
 * attribute's value on a channel, ignoring whether the field is source-managed.
 * For an existing channel the server's required-attribute check judges the tier
 * alone, so a synced field the tier allows still counts as one the person could
 * fill.
 */
export function useMeetsChannelAttributeWriteTier(channelId: string) {
    const channel = useSelector((state: GlobalState) => getChannel(state, channelId));
    const isSystemAdmin = useSelector(isCurrentUserSystemAdmin);
    const currentUserId = useSelector(getCurrentUserId);

    const canManageChannelRoles = useSelector((state: GlobalState) => (
        channel ? haveIChannelPermission(state, channel.team_id, channelId, Permissions.MANAGE_CHANNEL_ROLES) : false
    ));

    const canReadChannel = useSelector((state: GlobalState) => (
        channel ? haveIChannelPermission(state, channel.team_id, channelId, Permissions.READ_CHANNEL) : false
    ));

    return useCallback((field: PropertyField): boolean => {
        if (!channel) {
            return false;
        }

        // Empty means the server applies its default, which for a channel is admin.
        switch (field.permission_values ?? '') {
        case 'none':
            return false;
        case 'sysadmin':
            return isSystemAdmin;
        case 'admin':
        case '':
            return isSystemAdmin || canManageChannelRoles;
        case 'creator':
            return isSystemAdmin || canManageChannelRoles || channel.creator_id === currentUserId;
        case 'member':
            return isSystemAdmin || canReadChannel;
        case 'everyone':
            return true;
        default:
            return false;
        }
    }, [channel, isSystemAdmin, currentUserId, canManageChannelRoles, canReadChannel]);
}

/**
 * Whether the current user may set an attribute's value on a channel. Mirrors the
 * server's source-managed gate and permission_values tier rather than replacing
 * them — the server stays authoritative; this only decides whether to offer an
 * affordance that would fail.
 *
 * Who may write, not what: a field's locks and bounds depend on the value and
 * the write, so callers ask allowedOptions for them.
 */
export default function useCanSetChannelAttributes(channelId: string) {
    const meetsTier = useMeetsChannelAttributeWriteTier(channelId);

    // The integration that owns these values writes them itself, so the server
    // refuses every session write before permission_values is reached.
    return useCallback((field: PropertyField): boolean => !isPropertyFieldSourceManaged(field) && meetsTier(field), [meetsTier]);
}
