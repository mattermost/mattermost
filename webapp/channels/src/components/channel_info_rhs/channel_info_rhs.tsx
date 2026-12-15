// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {memo} from 'react';
import {FormattedMessage, defineMessage} from 'react-intl';
import styled from 'styled-components';

import {ArchiveOutlineIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {Channel, ChannelStats} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {Permissions} from 'mattermost-redux/constants';

import ChannelInviteModal from 'components/channel_invite_modal';
import ChannelNotificationsModal from 'components/channel_notifications_modal';
import ChannelSettingsModal from 'components/channel_settings_modal/channel_settings_modal';
import type {InfoTabTextbox} from 'components/channel_settings_modal/info_tab_textbox_ids';
import {useChannelManagementAccess} from 'components/common/hooks/useChannelManagementAccess';
import Scrollbars from 'components/common/scrollbars';
import EditChannelHeaderModal from 'components/edit_channel_header_modal';
import MoreDirectChannels from 'components/more_direct_channels';
import ChannelPermissionGate from 'components/permissions_gates/channel_permission_gate';
import RenameChannelModal from 'components/rename_channel_modal';
import UnarchiveChannelModal from 'components/unarchive_channel_modal';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import Constants, {ModalIdentifiers} from 'utils/constants';
import {getSiteURL} from 'utils/url';

import type {ModalData} from 'types/actions';

import AboutArea from './about_area';
import Header from './header';
import Menu from './menu';
import TopButtons from './top_buttons';

const Container = styled.div`
    display: flex;
    flex-direction: column;
    flex: 1;
    overflow-y: auto;
`;

const Divider = styled.div`
    width: 88%;
    border: 1px solid rgba(var(--center-channel-color-rgb), 0.04);
    margin: 0 auto;
`;

const ArchivedNoticeContainer = styled.div`
    margin: 24px 24px 0 24px;
`;

const UnarchiveButton = styled(Button)`
    display: inline-flex;
    margin-left: 4px;
    vertical-align: baseline;
`;

export interface DMUser {
    user: UserProfile;
    display_name: string;
    is_guest: boolean;
    status: string;
}

export interface Props {
    channel: Channel;
    channelStats: ChannelStats;
    currentUser: UserProfile;
    currentTeam: Team;
    isArchived: boolean;
    isFavorite: boolean;
    isMuted: boolean;
    isMobile: boolean;
    isInManagedCategory: boolean;
    canManageMembers: boolean;
    canManageProperties: boolean;
    dmUser?: DMUser;
    channelMembers: UserProfile[];
    actions: {
        closeRightHandSide: () => void;
        unfavoriteChannel: (channelId: string) => void;
        favoriteChannel: (channelId: string) => void;
        unmuteChannel: (userId: string, channelId: string) => void;
        muteChannel: (userId: string, channelId: string) => void;
        openModal: <P>(modalData: ModalData<P>) => void;
        showChannelFiles: (channelId: string) => void;
        showPinnedPosts: (channelId: string | undefined) => void;
        showChannelMembers: (channelId: string) => void;
        getChannelStats: (channelId: string) => Promise<{data: ChannelStats}>;
    };
}

const archivedTitleMessages: KindMessages = {
    channel: defineMessage({
        id: 'channel_info_rhs.archived.title',
        defaultMessage: 'This channel is archived.',
    }),
    board: defineMessage({
        id: 'channel_info_rhs.archived.title.board',
        defaultMessage: 'This board is archived.',
    }),
};

const ChannelInfoRhs = ({
    channel,
    channelStats,
    isArchived,
    isFavorite,
    isMuted,
    isMobile,
    isInManagedCategory,
    currentTeam,
    currentUser,
    dmUser,
    channelMembers,
    canManageMembers,
    canManageProperties,
    actions,
}: Props) => {
    const channelKind = useChannelKind(channel);
    const currentUserId = currentUser.id;
    const channelURL = getSiteURL() + '/' + currentTeam.name + '/channels/' + channel.name;

    const toggleFavorite = () => {
        if (isFavorite) {
            actions.unfavoriteChannel(channel.id);
            return;
        }
        actions.favoriteChannel(channel.id);
    };

    const toggleMute = () => {
        if (isMuted) {
            actions.unmuteChannel(currentUserId, channel.id);
            return;
        }
        actions.muteChannel(currentUserId, channel.id);
    };

    const addPeople = () => {
        if (channel.type === Constants.GM_CHANNEL) {
            return actions.openModal({
                modalId: ModalIdentifiers.CREATE_DM_CHANNEL,
                dialogType: MoreDirectChannels,
                dialogProps: {isExistingChannel: true, focusOriginElement: 'channelInfoRHSAddPeopleButton'},
            });
        }

        return actions.openModal({
            modalId: ModalIdentifiers.CHANNEL_INVITE,
            dialogType: ChannelInviteModal,
            dialogProps: {channel},
        });
    };

    const openChannelSettingsInfo = (initialFocusField: InfoTabTextbox) => actions.openModal({
        modalId: ModalIdentifiers.CHANNEL_SETTINGS,
        dialogType: ChannelSettingsModal,
        dialogProps: {
            channelId: channel.id,
            isOpen: true,
            initialTab: 'info',
            initialFocusField,
        },
    });

    const editChannelPurpose = () => openChannelSettingsInfo('purpose');

    const editChannelHeader = () => {
        if (channel.type === Constants.DM_CHANNEL || channel.type === Constants.GM_CHANNEL) {
            return actions.openModal({
                modalId: ModalIdentifiers.EDIT_CHANNEL_HEADER,
                dialogType: EditChannelHeaderModal,
                dialogProps: {channel},
            });
        }

        return openChannelSettingsInfo('header');
    };

    const editChannelName = () => actions.openModal({
        modalId: ModalIdentifiers.RENAME_CHANNEL,
        dialogType: RenameChannelModal,
        dialogProps: {channel, teamName: currentTeam.name},
    });

    const openNotificationSettings = () => actions.openModal({
        modalId: ModalIdentifiers.CHANNEL_NOTIFICATIONS,
        dialogType: ChannelNotificationsModal,
        dialogProps: {channel, currentUser, focusOriginElement: 'channelInfoRHSNotificationSettings'},
    });

    const openUnarchiveChannel = () => actions.openModal({
        modalId: ModalIdentifiers.UNARCHIVE_CHANNEL,
        dialogType: UnarchiveChannelModal,
        dialogProps: {channel},
    });

    const gmUsers = channelMembers.filter((user) => {
        return user.id !== currentUser.id;
    });

    const canEditChannelProperties = !isArchived && canManageProperties;

    // Unarchiving is authorised on manage_team, which the management decision does not
    // reach through the permission selectors, and an archived channel mounts no composer
    // to prefetch it.
    const managementAllowedByPolicy = useChannelManagementAccess(isArchived ? channel.id : '');

    return (
        <div
            id='rhsContainer'
            className='sidebar-right__body'
        >
            <Header
                channel={channel}
                isMobile={isMobile}
                onClose={actions.closeRightHandSide}
            />
            <Scrollbars
                color='--center-channel-color-rgb'
            >
                <Container>
                    {isArchived && (
                        <ArchivedNoticeContainer>
                            <SectionNotice
                                type='warning'
                                icon={<Icon glyph={<ArchiveOutlineIcon/>}/>}
                                title={
                                    <>
                                        <FormattedMessage {...archivedTitleMessages[channelKind]}/>
                                        {channel.name !== Constants.DEFAULT_CHANNEL && managementAllowedByPolicy && (
                                            <ChannelPermissionGate
                                                channelId={channel.id}
                                                teamId={channel.team_id}
                                                permissions={[Permissions.MANAGE_TEAM]}
                                            >
                                                <UnarchiveButton
                                                    emphasis='link'
                                                    onClick={openUnarchiveChannel}
                                                >
                                                    <FormattedMessage
                                                        id='channel_info_rhs.archived.unarchive'
                                                        defaultMessage='Unarchive'
                                                    />
                                                </UnarchiveButton>
                                            </ChannelPermissionGate>
                                        )}
                                    </>
                                }
                            />
                        </ArchivedNoticeContainer>
                    )}
                    <TopButtons
                        channelKind={channelKind}
                        channelType={channel.type}
                        channelURL={channelURL}
                        isFavorite={isFavorite}
                        isMuted={isMuted}
                        isArchived={isArchived}
                        isInManagedCategory={isInManagedCategory}
                        canAddPeople={!isArchived && canManageMembers}
                        actions={{toggleFavorite, toggleMute, addPeople}}
                    />
                    <AboutArea
                        channel={channel}
                        dmUser={dmUser}
                        gmUsers={gmUsers}
                        canEditChannelProperties={canEditChannelProperties}
                        actions={{
                            editChannelName,
                            editChannelHeader,
                            editChannelPurpose,
                        }}
                    />
                    <Divider/>
                    <Menu
                        channel={channel}
                        channelStats={channelStats}
                        isArchived={isArchived}
                        actions={{
                            openNotificationSettings,
                            showChannelFiles: actions.showChannelFiles,
                            showPinnedPosts: actions.showPinnedPosts,
                            showChannelMembers: actions.showChannelMembers,
                            getChannelStats: actions.getChannelStats,
                        }}
                    />
                </Container>
            </Scrollbars>
        </div>
    );
};

export default memo(ChannelInfoRhs);
