// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect} from 'react';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {SendIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {Client4} from 'mattermost-redux/client';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import ChannelMembersDropdown from 'components/channel_members_dropdown';
import CustomStatusEmoji from 'components/custom_status/custom_status_emoji';
import ProfilePicture from 'components/profile_picture';
import ProfilePopover from 'components/profile_popover';
import SharedChannelIndicator from 'components/shared_channel_indicator';

import type {GlobalState} from 'types/store';

import type {ChannelMember as ChannelMemberType} from './member_list';

const guestTagLabel = defineMessage({
    id: 'channel_members_rhs.member.guest_tag',
    defaultMessage: 'Guest',
    description: 'Tag next to the name of a guest account in the members panel. It marks the account type, not the channel role.',
});

interface Props {
    channel: Channel;
    member: ChannelMemberType;
    actions: {
        openDirectMessage: (user: UserProfile) => void;
        fetchRemoteClusterInfo: (remoteId: string, includeDeleted?: boolean, forceRefresh?: boolean) => void;
    };
}

const Member = ({channel, member, actions}: Props) => {
    const {formatMessage} = useIntl();
    const currentUserId = useSelector(getCurrentUserId);
    const hideGuestTags = useSelector((state: GlobalState) => getConfig(state).HideGuestTags === 'true');

    // Fetch remote info when component mounts for remote users
    useEffect(() => {
        if (member.user.remote_id) {
            actions.fetchRemoteClusterInfo(member.user.remote_id, true);
        }
    }, [member.user.remote_id]);

    const userProfileSrc = Client4.getProfilePictureUrl(member.user.id, member.user.last_picture_update);

    return (
        <div
            className='channel-members-rhs__member'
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
                        {member.user.id === currentUserId && (
                            <span className='channel-members-rhs__you'>
                                <FormattedMessage
                                    id='channel_members_rhs.member.you'
                                    defaultMessage='(you)'
                                    description='Marks the row of the current user in the members panel.'
                                />
                            </span>
                        )}
                        {isGuest(member.user.roles) && !hideGuestTags && (
                            <Tag
                                className='channel-members-rhs__guest-tag'
                                type='default'
                                label={formatMessage(guestTagLabel)}
                            />
                        )}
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
                className='channel-members-rhs__role-chooser'
                data-testid='rolechooser'
            >
                {member.membership && (
                    <ChannelMembersDropdown
                        channel={channel}
                        user={member.user}
                        channelMember={member.membership}
                    />
                )}
            </div>
            <WithTooltip
                title={formatMessage({
                    id: 'channel_members_rhs.member.send_message',
                    defaultMessage: 'Send message',
                })}
            >
                <IconButton
                    size='small'
                    padding='compact'
                    className='channel-members-rhs__send-message'
                    icon={<Icon glyph={<SendIcon/>}/>}
                    onClick={() => actions.openDirectMessage(member.user)}
                    aria-label={formatMessage({
                        id: 'channel_members_rhs.member.send_message',
                        defaultMessage: 'Send message',
                    })}
                />
            </WithTooltip>
        </div>
    );
};

export default Member;
