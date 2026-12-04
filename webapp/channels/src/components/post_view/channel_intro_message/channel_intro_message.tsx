// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {FormattedDate, FormattedMessage, defineMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {BellRingOutlineIcon, PencilOutlineIcon, StarOutlineIcon, StarIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {TileButton} from '@mattermost/compass-ui/components/tile-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel, ChannelMembership} from '@mattermost/types/channels';
import type {UserProfile as UserProfileType} from '@mattermost/types/users';

import {Permissions} from 'mattermost-redux/constants';
import {NotificationLevel} from 'mattermost-redux/constants/channels';
import {isChannelMuted} from 'mattermost-redux/utils/channel_utils';

import {openModal} from 'actions/views/modals';
import {getChannelIntroOverride} from 'selectors/channel_intro';

import AddGroupsToTeamModal from 'components/add_groups_to_team_modal';
import ChannelIntroRenderer from 'components/channel_intro_renderer/channel_intro_renderer';
import ChannelNotificationsModal from 'components/channel_notifications_modal';
import {ChannelIcon} from 'components/channel_type_icon';
import ChannelIntroPrivateSvg from 'components/common/svg_images_components/channel_intro_private_svg';
import ChannelIntroPublicSvg from 'components/common/svg_images_components/channel_intro_public_svg';
import ChannelIntroTownSquareSvg from 'components/common/svg_images_components/channel_intro_town_square_svg';
import EditChannelHeaderModal from 'components/edit_channel_header_modal';
import ChannelPermissionGate from 'components/permissions_gates/channel_permission_gate';
import TeamPermissionGate from 'components/permissions_gates/team_permission_gate';
import ProfilePicture from 'components/profile_picture';
import ToggleModalButton from 'components/toggle_modal_button';
import UserProfile from 'components/user_profile';

import type {KindMessages} from 'utils/channel_kind';
import {Constants, ModalIdentifiers} from 'utils/constants';
import {getMonthLong} from 'utils/i18n';
import * as Utils from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {ChannelKind} from 'types/store/plugins';

import AddMembersButton from './add_members_button';
import PluggableIntroButtons from './pluggable_intro_buttons';

type Props = {
    currentUserId: string;
    channel?: Channel;
    fullWidth: boolean;
    locale: string;
    channelProfiles: UserProfileType[];
    enableUserCreation?: boolean;
    isReadOnly?: boolean;
    isFavorite: boolean;
    isInManagedCategory: boolean;
    teamIsGroupConstrained?: boolean;
    creatorName: string;
    teammate?: UserProfileType;
    teammateName?: string;
    currentUser: UserProfileType;
    stats: any;
    usersLimit: number;
    channelMember?: ChannelMembership;
    isMobileView: boolean;
    channelKind: ChannelKind;
    actions: {
        getTotalUsersStats: () => any;
        favoriteChannel: (channelId: string) => any;
        unfavoriteChannel: (channelId: string) => any;
    };
};

export default class ChannelIntroMessage extends React.PureComponent<Props> {
    toggleFavorite = () => {
        if (!this.props.channel) {
            return;
        }

        if (this.props.isFavorite) {
            this.props.actions.unfavoriteChannel(this.props.channel.id);
        } else {
            this.props.actions.favoriteChannel(this.props.channel.id);
        }
    };

    componentDidMount() {
        if (!this.props.stats?.total_users_count) {
            this.props.actions.getTotalUsersStats();
        }
    }

    render() {
        const {
            currentUserId,
            channel,
            fullWidth,
            locale,
            channelProfiles,
            enableUserCreation,
            isReadOnly,
            isFavorite,
            isInManagedCategory,
            teamIsGroupConstrained,
            creatorName,
            teammate,
            teammateName,
            currentUser,
            stats,
            usersLimit,
            channelMember,
            isMobileView,
            channelKind,
        } = this.props;

        let centeredIntro = '';
        if (!fullWidth) {
            centeredIntro = 'channel-intro--centered';
        }

        if (!channel) {
            return null;
        }

        if (channel.type === Constants.DM_CHANNEL) {
            return createDMIntroMessage(channel, centeredIntro, currentUser, isFavorite, isMobileView, this.toggleFavorite, teammate, teammateName);
        } else if (channel.type === Constants.GM_CHANNEL) {
            return createGMIntroMessage(channel, centeredIntro, isFavorite, isMobileView, this.toggleFavorite, channelProfiles, currentUserId, currentUser, channelMember);
        } else if (channel.name === Constants.DEFAULT_CHANNEL) {
            return createDefaultIntroMessage(channel, centeredIntro, currentUser, isFavorite, isMobileView, this.toggleFavorite, stats, usersLimit, enableUserCreation, isReadOnly, teamIsGroupConstrained, isInManagedCategory);
        } else if (channel.name === Constants.OFFTOPIC_CHANNEL) {
            return createOffTopicIntroMessage(channel, centeredIntro, isFavorite, isMobileView, currentUser, this.toggleFavorite, stats, usersLimit, isInManagedCategory);
        } else if (channel.type === Constants.OPEN_CHANNEL || channel.type === Constants.PRIVATE_CHANNEL) {
            return createStandardIntroMessage(channel, centeredIntro, currentUser, isFavorite, isMobileView, this.toggleFavorite, stats, usersLimit, locale, creatorName, channelKind, isInManagedCategory);
        }
        return null;
    }
}

const gmIntroMessages = defineMessages({
    muted: {id: 'intro_messages.GM.muted', defaultMessage: 'This group message is currently <b>muted</b>, so you will not be notified.'},
    [NotificationLevel.ALL]: {id: 'intro_messages.GM.all', defaultMessage: 'You\'ll be notified <b>for all activity</b> in this group message.'},
    [NotificationLevel.DEFAULT]: {id: 'intro_messages.GM.all', defaultMessage: 'You\'ll be notified <b>for all activity</b> in this group message.'},
    [NotificationLevel.MENTION]: {id: 'intro_messages.GM.mention', defaultMessage: 'You have selected to be notified <b>only when mentioned</b> in this group message.'},
    [NotificationLevel.NONE]: {id: 'intro_messages.GM.none', defaultMessage: 'You have selected to <b>never</b> be notified in this group message.'},
});

const getGMIntroMessageSpecificPart = (userProfile: UserProfileType | undefined, membership: ChannelMembership | undefined) => {
    const isMuted = isChannelMuted(membership);
    if (isMuted) {
        return (
            <FormattedMessage
                {...gmIntroMessages.muted}
                values={{
                    b: (chunks) => <b>{chunks}</b>,
                }}
            />
        );
    }
    const channelNotifyProp = membership?.notify_props?.desktop || NotificationLevel.DEFAULT;
    const userNotifyProp = userProfile?.notify_props?.desktop || NotificationLevel.MENTION;
    let notifyLevelToUse = channelNotifyProp;
    if (notifyLevelToUse === NotificationLevel.DEFAULT) {
        notifyLevelToUse = userNotifyProp;
    }
    if (channelNotifyProp === NotificationLevel.DEFAULT && userNotifyProp === NotificationLevel.MENTION) {
        notifyLevelToUse = NotificationLevel.ALL;
    }

    return (
        <FormattedMessage
            {...gmIntroMessages[notifyLevelToUse]}
            values={{
                b: (chunks) => <b>{chunks}</b>,
            }}
        />
    );
};

function createGMIntroMessage(
    channel: Channel,
    centeredIntro: string,
    isFavorite: boolean,
    isMobileView: boolean,
    toggleFavorite: () => void,
    profiles: UserProfileType[],
    currentUserId: string,
    currentUser: UserProfileType,
    channelMembership?: ChannelMembership,
) {
    const channelIntroId = 'channelIntro';

    if (profiles.length > 0) {
        const currentUserProfile = profiles.find((v) => v.id === currentUserId);

        const pictures = profiles.
            filter((profile) => profile.id !== currentUserId).
            map((profile) => (
                <ProfilePicture
                    key={'introprofilepicture' + profile.id}
                    src={Utils.imageURLForUser(profile.id, profile.last_picture_update)}
                    size='xl-custom-GM'
                    userId={profile.id}
                    username={profile.username}
                />
            ));

        const actionButtons = (
            <div className='channel-intro__actions'>
                <FavoriteButton
                    isFavorite={isFavorite}
                    toggleFavorite={toggleFavorite}
                />
                <SetHeaderButton channel={channel}/>
                {!isMobileView && (
                    <NotificationPrefsButton
                        channel={channel}
                        currentUser={currentUser}
                    />
                )}
                <PluggableIntroButtons channel={channel}/>
            </div>
        );

        return (
            <div
                id={channelIntroId}
                className={'channel-intro ' + centeredIntro}
            >
                <div className='post-profile-img__container channel-intro-img channel-intro-img__group'>
                    {pictures}
                </div>
                <h2 className='channel-intro__title'>
                    {channel.display_name}
                </h2>
                <p className='channel-intro__text'>
                    <FormattedMessage
                        id='intro_messages.group_message'
                        defaultMessage={'This is the start of your group message history with these teammates. '}
                    />
                    {getGMIntroMessageSpecificPart(currentUserProfile, channelMembership)}
                </p>
                {actionButtons}
            </div>
        );
    }

    return (
        <div
            id={channelIntroId}
            className={'channel-intro ' + centeredIntro}
        >
            <p className='channel-intro__text'>
                <FormattedMessage
                    id='intro_messages.group_message'
                    defaultMessage='This is the start of your group message history with these teammates. '
                />
            </p>
        </div>
    );
}

function createDMIntroMessage(
    channel: Channel,
    centeredIntro: string,
    currentUser: UserProfileType,
    isFavorite: boolean,
    isMobileView: boolean,
    toggleFavorite: () => void,
    teammate?: UserProfileType,
    teammateName?: string,
) {
    const channelIntroId = 'channelIntro';
    if (teammate) {
        const src = teammate ? Utils.imageURLForUser(teammate.id, teammate.last_picture_update) : '';

        let pluggableButton = null;
        let setHeaderButton = null;
        if (!teammate?.is_bot) {
            pluggableButton = <PluggableIntroButtons channel={channel}/>;
            setHeaderButton = <SetHeaderButton channel={channel}/>;
        }

        const actionButtons = (
            <div className='channel-intro__actions'>
                <FavoriteButton
                    isFavorite={isFavorite}
                    toggleFavorite={toggleFavorite}
                />
                {setHeaderButton}
                {pluggableButton}
            </div>
        );

        return (
            <div
                id={channelIntroId}
                className={'channel-intro ' + centeredIntro}
            >
                <div className='post-profile-img__container channel-intro-img'>
                    <ProfilePicture
                        src={src}
                        size='xl-custom-DM'
                        status={teammate.is_bot ? '' : channel.status}
                        userId={teammate?.id}
                        username={teammate?.username}
                    />
                </div>
                <h2 className='channel-intro__title'>
                    <UserProfile
                        userId={teammate?.id}
                    />
                </h2>
                <p className='channel-intro__text'>
                    <FormattedMessage
                        id='intro_messages.DM'
                        defaultMessage='This is the start of your direct message history with {teammate}. Messages and files shared here are not shown to anyone else.'
                        values={{
                            teammate: teammateName,
                        }}
                    />
                </p>
                {actionButtons}
            </div>
        );
    }

    return (
        <div
            id={channelIntroId}
            className={'channel-intro ' + centeredIntro}
        >
            <p className='channel-intro__text'>
                <FormattedMessage
                    id='intro_messages.teammate'
                    defaultMessage='This is the start of your direct message history with this teammate. Messages and files shared here are not shown to anyone else.'
                />
            </p>
        </div>
    );
}

function createOffTopicIntroMessage(
    channel: Channel,
    centeredIntro: string,
    isFavorite: boolean,
    isMobileView: boolean,
    currentUser: UserProfileType,
    toggleFavorite: () => void,
    stats: any,
    usersLimit: number,
    isInManagedCategory?: boolean,
) {
    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;
    const totalUsers = stats.total_users_count;
    const inviteUsers = totalUsers < usersLimit;

    let setHeaderButton = null;
    let actionButtons = null;

    const channelIsArchived = channel.delete_at !== 0;
    if (!channelIsArchived) {
        setHeaderButton = (
            <ChannelPermissionGate
                teamId={channel.team_id}
                channelId={channel.id}
                permissions={[isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}
            >
                <SetHeaderButton channel={channel}/>
            </ChannelPermissionGate>
        );
    }

    const channelInviteButton = (
        <AddMembersButton
            totalUsers={totalUsers}
            usersLimit={usersLimit}
            channel={channel}
            pluginButtons={<PluggableIntroButtons channel={channel}/>}
        />
    );

    if (totalUsers === undefined) {
        actionButtons = null;
    } else if (inviteUsers) {
        actionButtons = (
            <div className='channel-intro__actions'>
                {actionButtons = channelInviteButton}
            </div>
        );
    } else {
        actionButtons = (
            <div className='channel-intro__actions'>
                <FavoriteButton
                    isFavorite={isFavorite}
                    toggleFavorite={toggleFavorite}
                    disabled={isInManagedCategory}
                />
                {setHeaderButton}
                <NotificationPrefsButton
                    channel={channel}
                    currentUser={currentUser}
                />
            </div>
        );
    }

    return (
        <div
            id='channelIntro'
            className={'channel-intro ' + centeredIntro}
        >
            <ChannelIntroPublicSvg/>
            <h2 className='channel-intro__title'>
                {channel.display_name}
            </h2>
            <p className='channel-intro__text'>
                <FormattedMessage
                    id='intro_messages.offTopic'
                    defaultMessage='This is the start of {display_name}, a channel for non-work-related conversations.'
                    values={{
                        display_name: channel.display_name,
                    }}
                />
            </p>
            {actionButtons}
        </div>
    );
}

function createDefaultIntroMessage(
    channel: Channel,
    centeredIntro: string,
    currentUser: UserProfileType,
    isFavorite: boolean,
    isMobileView: boolean,
    toggleFavorite: () => void,
    stats: any,
    usersLimit: number,
    enableUserCreation?: boolean,
    isReadOnly?: boolean,
    teamIsGroupConstrained?: boolean,
    isInManagedCategory?: boolean,
) {
    let teamInviteLink = null;
    const totalUsers = stats.total_users_count;
    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;
    const inviteUsers = totalUsers < usersLimit;

    let setHeaderButton = null;
    let pluginButtons = null;
    let actionButtons = null;

    if (!isReadOnly) {
        pluginButtons = <PluggableIntroButtons channel={channel}/>;
        const channelIsArchived = channel.delete_at !== 0;
        if (!channelIsArchived) {
            setHeaderButton = (
                <ChannelPermissionGate
                    teamId={channel.team_id}
                    channelId={channel.id}
                    permissions={[isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}
                >
                    <SetHeaderButton channel={channel}/>
                </ChannelPermissionGate>
            );
        }
    }

    if (!isReadOnly && enableUserCreation) {
        teamInviteLink = (
            <TeamPermissionGate
                teamId={channel.team_id}
                permissions={[Permissions.INVITE_USER]}
            >
                <TeamPermissionGate
                    teamId={channel.team_id}
                    permissions={[Permissions.ADD_USER_TO_TEAM]}
                >
                    {!teamIsGroupConstrained &&
                        <AddMembersButton
                            totalUsers={totalUsers}
                            usersLimit={usersLimit}
                            channel={channel}
                            pluginButtons={pluginButtons}
                        />
                    }
                    {teamIsGroupConstrained &&
                    <TeamPermissionGate
                        teamId={channel.team_id}
                        permissions={[Permissions.MANAGE_TEAM]}
                    >
                        <ToggleModalButton
                            className='intro-links color--link'
                            modalId={ModalIdentifiers.ADD_GROUPS_TO_TEAM}
                            dialogType={AddGroupsToTeamModal}
                            dialogProps={{channel}}
                        >
                            <i
                                className='fa fa-user-plus'
                            />
                            <FormattedMessage
                                id='intro_messages.addGroupsToTeam'
                                defaultMessage='Add other groups to this team'
                            />
                        </ToggleModalButton>
                    </TeamPermissionGate>
                    }
                </TeamPermissionGate>
            </TeamPermissionGate>
        );
    }

    if (totalUsers === undefined) {
        actionButtons = null;
    } else if (inviteUsers) {
        actionButtons = (
            <div className='channel-intro__actions'>
                {actionButtons = teamInviteLink}
            </div>
        );
    } else {
        actionButtons = (
            <div className='channel-intro__actions'>
                <FavoriteButton
                    isFavorite={isFavorite}
                    toggleFavorite={toggleFavorite}
                    disabled={isInManagedCategory}
                />
                {setHeaderButton}
                <NotificationPrefsButton
                    channel={channel}
                    currentUser={currentUser}
                />
                {teamIsGroupConstrained && pluginButtons}
            </div>
        );
    }

    return (
        <div
            id='channelIntro'
            className={'channel-intro ' + centeredIntro}
        >
            <ChannelIntroTownSquareSvg/>
            <h2 className='channel-intro__title'>
                {channel.display_name}
            </h2>
            <p className='channel-intro__text'>
                {!isReadOnly &&
                    <FormattedMessage
                        id='intro_messages.default'
                        defaultMessage='Welcome to {display_name}. Post messages here that you want everyone to see. Everyone automatically becomes a member of this channel when they join the team.'
                        values={{
                            display_name: channel.display_name,
                        }}
                    />
                }
                {isReadOnly &&
                    <FormattedMessage
                        id='intro_messages.readonly.default'
                        defaultMessage='Welcome to {display_name}. Messages can only be posted by admins. Everyone automatically becomes a permanent member of this channel when they join the team.'
                        values={{
                            display_name: channel.display_name,
                        }}
                    />
                }
            </p>
            {actionButtons}
        </div>
    );
}

/**
 * Renders either a plugin-supplied intro body for channels the plugin's matcher selects, or the
 * default children. Action buttons (favorite, add members, etc.) are rendered outside this
 * component so the server controls them regardless of any override.
 */
const ChannelIntroBody = ({channel, children}: {channel: Channel; children: React.ReactNode}) => {
    const override = useSelector((state: GlobalState) => getChannelIntroOverride(state, channel.id));
    if (override) {
        return (
            <ChannelIntroRenderer
                registration={override}
                channel={channel}
            />
        );
    }
    return <>{children}</>;
};

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const standardIntroMessages = {
    onlyInvited: {
        channel: defineMessage({
            id: 'intro_messages.onlyInvited',
            defaultMessage: 'This is the start of {display_name}. Only invited members can see this private channel.',
        }),
        board: defineMessage({
            id: 'intro_messages.onlyInvited.board',
            defaultMessage: 'This is the start of {display_name}. Only invited members can see this private board.',
        }),
        space: defineMessage({
            id: 'intro_messages.onlyInvited.space',
            defaultMessage: 'This is the start of {display_name}. Only invited members can see this private space.',
        }),
    },
    anyMember: {
        channel: defineMessage({
            id: 'intro_messages.anyMember',
            defaultMessage: 'This is the start of {display_name}. Any team member can join and read this channel.',
        }),
        board: defineMessage({
            id: 'intro_messages.anyMember.board',
            defaultMessage: 'This is the start of {display_name}. Any team member can join and read this board.',
        }),
        space: defineMessage({
            id: 'intro_messages.anyMember.space',
            defaultMessage: 'This is the start of {display_name}. Any team member can join and read this space.',
        }),
    },
    noCreatorPrivate: {
        channel: defineMessage({
            id: 'intro_messages.noCreatorPrivate',
            defaultMessage: 'Private channel created on {date}.',
        }),
        board: defineMessage({
            id: 'intro_messages.noCreatorPrivate.board',
            defaultMessage: 'Private board created on {date}.',
        }),
        space: defineMessage({
            id: 'intro_messages.noCreatorPrivate.space',
            defaultMessage: 'Private space created on {date}.',
        }),
    },
    noCreator: {
        channel: defineMessage({
            id: 'intro_messages.noCreator',
            defaultMessage: 'Public channel created on {date}.',
        }),
        board: defineMessage({
            id: 'intro_messages.noCreator.board',
            defaultMessage: 'Public board created on {date}.',
        }),
        space: defineMessage({
            id: 'intro_messages.noCreator.space',
            defaultMessage: 'Public space created on {date}.',
        }),
    },
    creatorPrivate: {
        channel: defineMessage({
            id: 'intro_messages.creatorPrivate',
            defaultMessage: 'Private channel created by {creator} on {date}.',
        }),
        board: defineMessage({
            id: 'intro_messages.creatorPrivate.board',
            defaultMessage: 'Private board created by {creator} on {date}.',
        }),
        space: defineMessage({
            id: 'intro_messages.creatorPrivate.space',
            defaultMessage: 'Private space created by {creator} on {date}.',
        }),
    },
    creator: {
        channel: defineMessage({
            id: 'intro_messages.creator',
            defaultMessage: 'Public channel created by {creator} on {date}.',
        }),
        board: defineMessage({
            id: 'intro_messages.creator.board',
            defaultMessage: 'Public board created by {creator} on {date}.',
        }),
        space: defineMessage({
            id: 'intro_messages.creator.space',
            defaultMessage: 'Public space created by {creator} on {date}.',
        }),
    },
    purpose: {
        channel: defineMessage({
            id: 'intro_messages.purpose',
            defaultMessage: " This channel's purpose is: {purpose}",
        }),
        board: defineMessage({
            id: 'intro_messages.purpose.board',
            defaultMessage: " This board's purpose is: {purpose}",
        }),
        space: defineMessage({
            id: 'intro_messages.purpose.space',
            defaultMessage: " This space's purpose is: {purpose}",
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

function createStandardIntroMessage(
    channel: Channel,
    centeredIntro: string,
    currentUser: UserProfileType,
    isFavorite: boolean,
    isMobileView: boolean,
    toggleFavorite: () => void,
    stats: any,
    usersLimit: number,
    locale: string,
    creatorName: string,
    kind: ChannelKind,
    isInManagedCategory?: boolean,
) {
    let memberMessage;
    let teamInviteLink = null;
    const channelIsArchived = channel.delete_at !== 0;
    const totalUsers = stats.total_users_count;
    const inviteUsers = totalUsers < usersLimit;

    if (channelIsArchived) {
        memberMessage = '';
    } else if (channel.type === Constants.PRIVATE_CHANNEL) {
        memberMessage = (
            <FormattedMessage
                {...standardIntroMessages.onlyInvited[kind]}
                values={{
                    display_name: channel.display_name,
                }}
            />
        );
    } else {
        memberMessage = (
            <FormattedMessage
                {...standardIntroMessages.anyMember[kind]}
                values={{
                    display_name: channel.display_name,
                }}
            />
        );
    }

    const date = (
        <FormattedDate
            value={channel.create_at}
            month={getMonthLong(locale)}
            day='2-digit'
            year='numeric'
        />
    );

    let createMessage;
    if (creatorName === '') {
        if (channel.type === Constants.PRIVATE_CHANNEL) {
            createMessage = (
                <FormattedMessage
                    {...standardIntroMessages.noCreatorPrivate[kind]}
                    values={{date}}
                />
            );
        } else if (channel.type === Constants.OPEN_CHANNEL) {
            createMessage = (
                <FormattedMessage
                    {...standardIntroMessages.noCreator[kind]}
                    values={{date}}
                />
            );
        }
    } else if (channel.type === Constants.PRIVATE_CHANNEL) {
        createMessage = (
            <span>
                <FormattedMessage
                    {...standardIntroMessages.creatorPrivate[kind]}
                    values={{
                        creator: (creatorName),
                        date,
                    }}
                />
            </span>
        );
    } else if (channel.type === Constants.OPEN_CHANNEL) {
        createMessage = (
            <span>
                <FormattedMessage
                    {...standardIntroMessages.creator[kind]}
                    values={{
                        creator: (creatorName),
                        date,
                    }}
                />
            </span>
        );
    }

    let purposeMessage;
    if (channel.purpose && channel.purpose !== '') {
        purposeMessage = (
            <span>
                <FormattedMessage
                    {...standardIntroMessages.purpose[kind]}
                    values={{purpose: channel.purpose}}
                />
            </span>
        );
    }

    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;
    const isSpace = kind === 'space';
    let setHeaderButton = null;
    let actionButtons = null;
    if (!channelIsArchived && !isSpace) {
        setHeaderButton = (
            <ChannelPermissionGate
                teamId={channel.team_id}
                channelId={channel.id}
                permissions={[isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}
            >
                <SetHeaderButton channel={channel}/>
            </ChannelPermissionGate>
        );
    }

    teamInviteLink = (
        <AddMembersButton
            totalUsers={totalUsers}
            usersLimit={usersLimit}
            channel={channel}
            pluginButtons={<PluggableIntroButtons channel={channel}/>}
        />
    );

    if (totalUsers === undefined) {
        actionButtons = null;
    } else if (inviteUsers) {
        actionButtons = (
            <div className='channel-intro__actions'>
                {actionButtons = teamInviteLink}
            </div>
        );
    } else {
        actionButtons = (
            <div className='channel-intro__actions'>
                {!isSpace && (
                    <FavoriteButton
                        isFavorite={isFavorite}
                        toggleFavorite={toggleFavorite}
                        disabled={isInManagedCategory}
                    />
                )}
                {teamInviteLink}
                {setHeaderButton}
                {!isMobileView && !isSpace && (
                    <NotificationPrefsButton
                        channel={channel}
                        currentUser={currentUser}
                    />
                )}
                {!isSpace && <PluggableIntroButtons channel={channel}/>}
            </div>
        );
    }

    return (
        <div
            id='channelIntro'
            className={'channel-intro ' + centeredIntro}
        >
            <ChannelIntroBody channel={channel}>
                {isPrivate ? <ChannelIntroPrivateSvg/> : <ChannelIntroPublicSvg/>}
                <h2 className='channel-intro__title'>
                    {channel.display_name}
                </h2>
                <div className='channel-intro__created'>
                    <ChannelIcon
                        channel={channel}
                        size={14}
                    />
                    {createMessage}
                </div>
                <p className='channel-intro__text'>
                    {memberMessage}
                    {purposeMessage}
                </p>
            </ChannelIntroBody>
            {actionButtons}
        </div>
    );
}

const SetHeaderButton = ({channel}: {channel: Channel}) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const channelIsArchived = channel.delete_at !== 0;
    if (channelIsArchived) {
        return null;
    }

    const label = formatMessage({id: 'intro_messages.setHeader', defaultMessage: 'Set header'});

    const handleClick = () => {
        dispatch(openModal({
            modalId: ModalIdentifiers.EDIT_CHANNEL_HEADER,
            dialogType: EditChannelHeaderModal,
            dialogProps: {channel},
        }));
    };

    return (
        <TileButton
            aria-label={label}
            aria-haspopup='dialog'
            icon={<Icon glyph={<PencilOutlineIcon/>}/>}
            label={label}
            onClick={handleClick}
        />
    );
};

const NotificationPrefsButton = ({channel, currentUser}: {channel: Channel; currentUser: UserProfileType}) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const label = formatMessage({id: 'intro_messages.notificationPreferences', defaultMessage: 'Notifications'});

    const handleClick = useCallback(() => {
        dispatch(openModal({
            modalId: ModalIdentifiers.CHANNEL_NOTIFICATIONS,
            dialogType: ChannelNotificationsModal,
            dialogProps: {channel, currentUser, focusOriginElement: 'channelIntroNotificationPreferencesButton'},
        }));
    }, [channel, currentUser, dispatch]);

    return (
        <TileButton
            id='channelIntroNotificationPreferencesButton'
            aria-label={label}
            aria-haspopup='dialog'
            icon={<Icon glyph={<BellRingOutlineIcon/>}/>}
            label={label}
            onClick={handleClick}
        />
    );
};

const FavoriteButton = ({
    isFavorite,
    toggleFavorite,
    disabled,
}: {
    isFavorite: boolean;
    toggleFavorite: () => void;
    disabled?: boolean;
}) => {
    const {formatMessage} = useIntl();
    const label = formatMessage({id: 'channel_info_rhs.top_buttons.favorite', defaultMessage: 'Favorite'});

    const button = (
        <TileButton
            id='toggleFavoriteIntroButton'
            toggled={isFavorite}
            onClick={toggleFavorite}
            disabled={disabled}
            aria-label={label}
            icon={<Icon glyph={isFavorite ? <StarIcon/> : <StarOutlineIcon/>}/>}
            label={label}
        />
    );

    if (disabled) {
        return (
            <WithTooltip
                title={
                    <FormattedMessage
                        id='channelHeader.managedCategoryFavoriteDisabled'
                        defaultMessage='Channels in managed categories cannot be favorited.'
                    />
                }
            >
                {button}
            </WithTooltip>
        );
    }

    return button;
};
