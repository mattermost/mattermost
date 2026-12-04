// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {lazy, useCallback} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {AccountPlusOutlineIcon, ChevronDownIcon, LinkVariantIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import type {Channel} from '@mattermost/types/channels';

import Permissions from 'mattermost-redux/constants/permissions';
import {getMyChannelMember} from 'mattermost-redux/selectors/entities/channels';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getTeam} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUser} from 'mattermost-redux/selectors/entities/users';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import {openModal} from 'actions/views/modals';

import {makeAsyncComponent} from 'components/async_load';
import MenuItemArchiveChannel from 'components/channel_header_menu/menu_items/archive_channel';
import MenuItemChannelSettings from 'components/channel_header_menu/menu_items/channel_settings_menu';
import MenuItemLeaveChannel from 'components/channel_header_menu/menu_items/leave_channel';
import MenuItemUnarchiveChannel from 'components/channel_header_menu/menu_items/unarchive_channel';
import ChannelInviteModal from 'components/channel_invite_modal';
import {useChannelManagementAccess} from 'components/common/hooks/useChannelManagementAccess';
import * as Menu from 'components/menu';
import ChannelPermissionGate from 'components/permissions_gates/channel_permission_gate';

import {Constants, ModalIdentifiers} from 'utils/constants';
import {getSiteURL, getSpaceUrl} from 'utils/url';
import {copyToClipboard} from 'utils/utils';

import type {GlobalState} from 'types/store';

const AddToSpaceModal = makeAsyncComponent('AddToSpaceModal', lazy(() => import('components/add_to_space_modal')));

const messages = defineMessages({
    menu: {
        id: 'space_view.menu.label',
        defaultMessage: '{displayName} space menu',
    },
    copyLink: {
        id: 'space_view.menu.copy_link',
        defaultMessage: 'Copy link',
    },
});

type Props = {
    channel: Channel;
};

export default function SpaceViewHeader({channel}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;
    const isArchived = channel.delete_at !== 0;
    const isDefault = channel.name === Constants.DEFAULT_CHANNEL;

    const teamName = useSelector((state: GlobalState) => getTeam(state, channel.team_id)?.name);
    const user = useSelector(getCurrentUser);
    const isMember = useSelector((state: GlobalState) => Boolean(getMyChannelMember(state, channel.id)));
    const canManage = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES));
    const canInvite = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_MEMBERS : Permissions.MANAGE_PUBLIC_CHANNEL_MEMBERS));
    const canArchive = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, isPrivate ? Permissions.DELETE_PRIVATE_CHANNEL : Permissions.DELETE_PUBLIC_CHANNEL));

    const canLeave = isMember && !isDefault && !isGuest(user.roles);
    const showArchive = canArchive && !isDefault && !isArchived;

    // Unarchiving is authorised on manage_team, which the management decision does not reach through the
    // permission selectors, so ask it here. An archived space mounts no composer to prefetch it.
    const managementAllowedByPolicy = useChannelManagementAccess(isArchived ? channel.id : '');
    const showUnarchive = isArchived && !isDefault && managementAllowedByPolicy;

    const handleCopyLink = useCallback(() => {
        if (teamName) {
            copyToClipboard(`${getSiteURL()}${getSpaceUrl(teamName, channel.name)}`).catch(() => {});
        }
    }, [teamName, channel.name]);

    const handleInvite = useCallback(() => {
        dispatch(openModal({
            modalId: ModalIdentifiers.CHANNEL_INVITE,
            dialogType: ChannelInviteModal,
            dialogProps: {channel},
        }));
    }, [dispatch, channel]);

    const handleAddToSpace = useCallback(() => {
        dispatch(openModal({
            modalId: ModalIdentifiers.ADD_TO_SPACE,
            dialogType: AddToSpaceModal,
            dialogProps: {spaceId: channel.id},
        }));
    }, [dispatch, channel.id]);

    return (
        <header className='SpaceView__header'>
            <div className='SpaceView__titleRow'>
                <h1 className='SpaceView__title'>
                    <Menu.Container
                        menuButton={{
                            id: 'channelHeaderDropdownButton',
                            class: 'SpaceView__titleButton',
                            children: (
                                <>
                                    <span className='SpaceView__titleText'>{channel.display_name}</span>
                                    <ChevronDownIcon
                                        size={24}
                                        aria-hidden='true'
                                    />
                                </>
                            ),
                        }}
                        menu={{
                            id: 'spaceViewMenu',
                            'aria-label': formatMessage(messages.menu, {displayName: channel.display_name}),
                            compass: true,
                        }}
                        anchorOrigin={{vertical: 'bottom', horizontal: 'left'}}
                        transformOrigin={{vertical: 'top', horizontal: 'left'}}
                    >
                        {!isArchived && <MenuItemChannelSettings channel={channel}/>}
                        <Menu.Item
                            id='spaceViewCopyLink'
                            leadingElement={<LinkVariantIcon size={18}/>}
                            labels={<span>{formatMessage(messages.copyLink)}</span>}
                            onClick={handleCopyLink}
                        />
                        {(canLeave || showArchive) && <Menu.Separator/>}
                        {canLeave && (
                            <MenuItemLeaveChannel
                                id='spaceViewLeave'
                                channel={channel}
                            />
                        )}
                        {showArchive && <MenuItemArchiveChannel channel={channel}/>}
                        {showUnarchive && (
                            <ChannelPermissionGate
                                channelId={channel.id}
                                teamId={channel.team_id}
                                permissions={[Permissions.MANAGE_TEAM]}
                            >
                                <MenuItemUnarchiveChannel
                                    channel={channel}
                                    kind='space'
                                />
                            </ChannelPermissionGate>
                        )}
                    </Menu.Container>
                </h1>
                {!isArchived && (
                    <div className='SpaceView__actions'>
                        {canInvite && (
                            <Button
                                emphasis='tertiary'
                                size='small'
                                leadingIcon={<Icon glyph={<AccountPlusOutlineIcon/>}/>}
                                onClick={handleInvite}
                            >
                                <FormattedMessage
                                    id='space_view.invite'
                                    defaultMessage='Invite'
                                />
                            </Button>
                        )}
                        {canManage && (
                            <Button
                                emphasis='primary'
                                size='small'
                                leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                onClick={handleAddToSpace}
                            >
                                <FormattedMessage
                                    id='space_view.add_to_space'
                                    defaultMessage='Add to space'
                                />
                            </Button>
                        )}
                    </div>
                )}
            </div>
            {isArchived && (
                <p className='SpaceView__archived'>
                    <FormattedMessage
                        id='space_view.archived'
                        defaultMessage='You are viewing an archived space.'
                    />
                </p>
            )}
        </header>
    );
}
