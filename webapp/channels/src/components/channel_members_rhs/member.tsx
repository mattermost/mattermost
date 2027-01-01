// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useEffect} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {SendIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel} from '@mattermost/types/channels';
import type {GlobalState} from '@mattermost/types/store';
import type {UserProfile} from '@mattermost/types/users';

import {Client4} from 'mattermost-redux/client';
import {hasDirectChannelWithUser} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, isDmGmReadDeniedWith, isDmGmStartDeniedForUsers} from 'mattermost-redux/selectors/entities/render_permissions';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import ChannelMembersDropdown from 'components/channel_members_dropdown';
import CustomStatusEmoji from 'components/custom_status/custom_status_emoji';
import ProfilePicture from 'components/profile_picture';
import ProfilePopover from 'components/profile_popover';
import SharedChannelIndicator from 'components/shared_channel_indicator';
import GuestTag from 'components/widgets/tag/guest_tag';

import type {ChannelMember as ChannelMemberType} from './member_list';

interface Props {
    channel: Channel;
    member: ChannelMemberType;
    index: number;
    totalUsers: number;
    editing: boolean;
    actions: {
        openDirectMessage: (user: UserProfile) => void;
        fetchRemoteClusterInfo: (remoteId: string, includeDeleted?: boolean, forceRefresh?: boolean) => void;
    };
}

const Member = ({channel, member, index, totalUsers, editing, actions}: Props) => {
    const {formatMessage} = useIntl();

    // Read, the session's or a rule's about this member, decides whether there is a DM to open. A
    // refused click on an existing DM caches the rule's answer, which hides the button.
    const dmGmReadDenied = useSelector((state: GlobalState) => isDmGmReadDeniedWith(state, [member.user.id]));

    // Messaging a member the user has no DM with yet starts a conversation.
    // A rule about the member decides too, once known: a refused click caches it. Not fetched for
    // every row up front, which would be a request per member.
    const startDenied = useSelector((state: GlobalState) => !hasDirectChannelWithUser(state, member.user.id) && !canStartDmGm(state, [member.user.id]));
    const startDeniedForUser = useSelector((state: GlobalState) => startDenied && isDmGmStartDeniedForUsers(state, [member.user.id]));

    // Fetch remote info when component mounts for remote users
    useEffect(() => {
        if (member.user.remote_id) {
            actions.fetchRemoteClusterInfo(member.user.remote_id, true);
        }
    }, [member.user.remote_id]);

    let sendMessageTitle = formatMessage({
        id: 'channel_members_rhs.member.send_message',
        defaultMessage: 'Send message',
    });
    if (startDeniedForUser) {
        sendMessageTitle = formatMessage({
            id: 'user_profile.send.dm.start_denied_for_user',
            defaultMessage: 'You can\'t start a conversation with this person',
        });
    } else if (startDenied) {
        sendMessageTitle = formatMessage({
            id: 'user_profile.send.dm.start_denied',
            defaultMessage: 'You can\'t start new direct messages',
        });
    }

    const userProfileSrc = Client4.getProfilePictureUrl(member.user.id, member.user.last_picture_update);

    return (
        <div
            className='channel-members-rhs__member'
            style={{height: '48px'}}
            data-testid={`memberline-${member.user.id}`}
        >
            <span className='ProfileSpan'>
                <div className='channel-members-rhs__avatar'>
                    <ProfilePicture
                        size='sm'
                        status={member.status}
                        isBot={member.user.is_bot}
                        userId={member.user.id}
                        username={member.displayName}
                        src={userProfileSrc}
                    />
                </div>
                <ProfilePopover
                    triggerComponentClass='profileSpan_userInfo'
                    userId={member.user.id}
                    src={userProfileSrc}
                    hideStatus={member.user.is_bot}
                >
                    <span className='channel-members-rhs__display-name'>
                        {member.displayName}
                        {isGuest(member.user.roles) && <GuestTag/>}
                        {member.user.remote_id &&
                        (
                            <span className='channel-members-rhs__shared-icon'>
                                <SharedChannelIndicator
                                    withTooltip={true}
                                    remoteNames={member.remoteDisplayName ? [member.remoteDisplayName] : undefined}
                                />
                            </span>
                        )}
                    </span>
                    {
                        member.displayName === member.user.username ? null : <span className='channel-members-rhs__username'>{'@'}{member.user.username}</span>
                    }
                    <CustomStatusEmoji
                        userID={member.user.id}
                        showTooltip={true}
                        emojiSize={16}
                        spanStyle={{
                            display: 'flex',
                            flex: '0 0 auto',
                            alignItems: 'center',
                        }}
                        emojiStyle={{
                            marginLeft: '8px',
                            alignItems: 'center',
                        }}
                    />
                </ProfilePopover>
            </span>

            <div
                className={classNames('channel-members-rhs__role-chooser', {editing})}
                data-testid='rolechooser'
            >
                {member.membership && (
                    <ChannelMembersDropdown
                        channel={channel}
                        user={member.user}
                        channelMember={member.membership}
                        index={index}
                        totalUsers={totalUsers}
                        channelAdminLabel={
                            <FormattedMessage
                                id='channel_members_rhs.member.select_role_channel_admin'
                                defaultMessage='Admin'
                            />
                        }
                        channelMemberLabel={
                            <FormattedMessage
                                id='channel_members_rhs.member.select_role_channel_member'
                                defaultMessage='Member'
                            />
                        }
                        guestLabel={
                            <FormattedMessage
                                id='channel_members_rhs.member.select_role_guest'
                                defaultMessage='Guest'
                            />
                        }
                    />
                )}
            </div>
            {!editing && !dmGmReadDenied && (
                <WithTooltip
                    title={sendMessageTitle}
                >
                    <IconButton
                        size='small'
                        className='channel-members-rhs__send-message'
                        icon={<Icon glyph={<SendIcon/>}/>}
                        aria-disabled={startDenied || undefined}
                        onClick={startDenied ? undefined : () => actions.openDirectMessage(member.user)}
                        aria-label={formatMessage({
                            id: 'channel_members_rhs.member.send_message',
                            defaultMessage: 'Send message',
                        })}
                    />
                </WithTooltip>
            )}
        </div>
    );
};

export default Member;
