// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useMemo, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import type {Channel, ChannelMemberRestriction, ChannelMembership} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import type {ActionResult} from 'mattermost-redux/types/actions';
import * as UserUtils from 'mattermost-redux/utils/user_utils';

import ChannelRoleMenu from 'components/channel_role_menu';
import type {ChannelRoleMenuItem} from 'components/channel_role_menu';
import {
    elevatedAccessHints,
    getChannelRole,
    getMembershipUpdate,
    getRoleOptions,
    roleHints,
    roleLabels,
    roleMenuMessages,
    unavailableReasons,
} from 'components/channel_role_menu/channel_roles';
import type {ChannelRole, ElevatedAccess} from 'components/channel_role_menu/channel_roles';
import LeaveChannelModal from 'components/leave_channel_modal';

import {Constants, ModalIdentifiers} from 'utils/constants';

import type {ModalData} from 'types/actions';
import type {MMAction} from 'types/store';

import './channel_members_dropdown.scss';

export interface Props {
    channel: Channel;
    user: UserProfile;
    currentUserId: string;
    channelMember: ChannelMembership;
    canChangeMemberRoles: boolean;
    canRemoveMember: boolean;
    readOnlyMembersEnabled?: boolean;

    /** Set when the member's team or system admin permissions override a Commenter or Read-only restriction. */
    elevatedAccess?: ElevatedAccess;
    actions: {
        getChannelStats: (channelId: string) => void;
        updateChannelMemberSchemeRoles: (channelId: string, userId: string, isSchemeUser: boolean, isSchemeAdmin: boolean, schemeRestriction?: ChannelMemberRestriction) => Promise<ActionResult>;
        removeChannelMember: (channelId: string, userId: string) => Promise<ActionResult>;
        getChannelMember: (channelId: string, userId: string) => void;
        openModal: <P>(modalData: ModalData<P>) => MMAction;
    };
}

export default function ChannelMembersDropdown({
    channel,
    user,
    currentUserId,
    channelMember,
    canChangeMemberRoles,
    canRemoveMember,
    readOnlyMembersEnabled,
    elevatedAccess,
    actions,
}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const [removing, setRemoving] = useState(false);

    const isGuest = UserUtils.isGuest(user.roles);
    const currentRole = getChannelRole(channelMember, isGuest);
    const isDefaultChannel = channel.name === Constants.DEFAULT_CHANNEL;
    const isDMOrGM = channel.type === Constants.DM_CHANNEL || channel.type === Constants.GM_CHANNEL;
    const isSelf = user.id === currentUserId;

    const items: ChannelRoleMenuItem[] = useMemo(() => {
        const defaultRestriction = isGuest ? channel.default_guest_restriction : channel.default_user_restriction;
        const options = getRoleOptions({
            isGuest,
            currentRole,
            defaultRestriction,
            restrictionsEnabled: Boolean(readOnlyMembersEnabled) && !isDMOrGM,
        });

        return options.map((option) => {
            let hint;
            if (option.unavailable) {
                const reasons = isGuest ? unavailableReasons.guests : unavailableReasons.members;
                hint = formatMessage(reasons[option.role as 'commenter' | 'read_only']);
            } else if (elevatedAccess && (option.role === 'commenter' || option.role === 'read_only')) {
                hint = formatMessage(elevatedAccessHints[elevatedAccess]);
            } else {
                hint = formatMessage(roleHints[option.role]);
            }

            return {...option, hint};
        });
    }, [isGuest, currentRole, channel.default_guest_restriction, channel.default_user_restriction, readOnlyMembersEnabled, isDMOrGM, elevatedAccess, formatMessage]);

    if (user.remote_id) {
        return null;
    }

    const canRemoveUserFromChannel = canRemoveMember && (!channel.group_constrained || user.is_bot) && (!isDefaultChannel || isGuest);
    const canChangeRole = canChangeMemberRoles && items.length > 1;

    const handleRemoveFromChannel = async (): Promise<string | undefined> => {
        if (removing) {
            return undefined;
        }

        if (isSelf) {
            setRemoving(true);
            dispatch(actions.openModal({
                modalId: ModalIdentifiers.LEAVE_PRIVATE_CHANNEL_MODAL,
                dialogType: LeaveChannelModal,
                dialogProps: {
                    channel,
                    callback: () => {
                        actions.getChannelStats(channel.id);
                        setRemoving(false);
                    },
                },
            }));
            return undefined;
        }

        setRemoving(true);
        const {error} = await actions.removeChannelMember(channel.id, user.id);
        setRemoving(false);
        if (error) {
            return error.message;
        }

        actions.getChannelStats(channel.id);
        return undefined;
    };

    const handleSelectRole = async (role: ChannelRole): Promise<string | undefined> => {
        const {schemeUser, schemeAdmin, restriction} = getMembershipUpdate(role, channelMember);
        const {error} = await actions.updateChannelMemberSchemeRoles(channel.id, user.id, schemeUser, schemeAdmin, restriction);
        if (error) {
            return error.message;
        }

        actions.getChannelStats(channel.id);
        actions.getChannelMember(channel.id, user.id);
        return undefined;
    };

    const removeLabel = isSelf ? (
        <FormattedMessage
            id='channel_members_dropdown.leave_channel'
            defaultMessage='Leave channel'
            description='Menu option in the role menu of the current user in the members panel that opens the leave channel confirmation.'
        />
    ) : (
        <FormattedMessage
            id='channel_members_dropdown.remove_from_channel'
            defaultMessage='Remove from channel'
            description='Menu option in the role menu of a member in the members panel that removes them from the channel.'
        />
    );
    const removeTestId = isSelf ? 'leaveChannel' : 'removeFromChannel';

    if (canChangeRole) {
        return (
            <ChannelRoleMenu
                id={`channelMemberRole-${user.id}`}
                value={currentRole}
                items={items}
                triggerAriaLabel={formatMessage(roleMenuMessages.triggerAriaLabel, {name: user.username, role: formatMessage(roleLabels[currentRole])})}
                menuAriaLabel={formatMessage(roleMenuMessages.menuAriaLabel, {name: user.username})}
                onSelect={handleSelectRole}
                remove={canRemoveUserFromChannel ? {label: removeLabel, testId: removeTestId, onSelect: handleRemoveFromChannel} : undefined}
            />
        );
    }

    if (isDefaultChannel && !canRemoveUserFromChannel) {
        return null;
    }

    return (
        <div className='ChannelMembersDropdown__plain'>
            <span>
                <FormattedMessage {...roleLabels[currentRole]}/>
            </span>
            {canRemoveUserFromChannel && (
                <ChannelRoleMenu
                    id={`channelMemberActions-${user.id}`}
                    variant='actions'
                    triggerAriaLabel={formatMessage({
                        id: 'channel_members_dropdown.actions_aria_label',
                        defaultMessage: 'Actions for {name}',
                        description: 'Accessible name of the button that opens the actions menu of a channel member who has no role menu. {name} is the member\'s username.',
                    }, {name: user.username})}
                    menuAriaLabel={formatMessage({
                        id: 'channel_members_dropdown.actions_menu_aria_label',
                        defaultMessage: 'Member actions',
                        description: 'Accessible name of the actions menu of a channel member who has no role menu.',
                    })}
                    remove={{label: removeLabel, testId: removeTestId, onSelect: handleRemoveFromChannel}}
                />
            )}
        </div>
    );
}
