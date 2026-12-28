// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {memo, forwardRef, useMemo} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import type {UserProfile} from '@mattermost/types/users';

import {makeGetChannel} from 'mattermost-redux/selectors/entities/channels';
import {getPost, getLimitedViews} from 'mattermost-redux/selectors/entities/posts';

import AdvancedCreateComment from 'components/advanced_create_comment';
import {compassIconForName, useChannelIconOverrideName} from 'components/channel_type_icon';
import {ChannelComposerBanner} from 'components/channel_view/channel_composer_banner';
import BasicSeparator from 'components/widgets/separator/basic-separator';

import {getArchiveIconComponent} from 'utils/channel_utils';
import Constants from 'utils/constants';

import type {GlobalState} from 'types/store';

type Props = {
    teammate?: UserProfile;
    threadId: string;
    isThreadView?: boolean;
    placeholder?: string;
    agentMode?: boolean;
    onStop?: () => void;

    /** When false, hides the reply composer. Defaults to true. */
    canReply?: boolean;

    /** Text shown in place of the composer when canReply is false. Omitting it hides the area entirely. */
    replyDisabledPlaceholder?: string;
};

const CreateComment = forwardRef<HTMLDivElement, Props>(({
    teammate,
    threadId,
    isThreadView,
    placeholder,
    agentMode,
    onStop,
    canReply = true,
    replyDisabledPlaceholder,
}: Props, ref) => {
    const getChannel = useMemo(makeGetChannel, []);
    const rootPost = useSelector((state: GlobalState) => getPost(state, threadId));
    const threadIsLimited = useSelector(getLimitedViews).threads[threadId];
    const channel = useSelector((state: GlobalState) => {
        if (threadIsLimited) {
            return null;
        }
        return getChannel(state, rootPost.channel_id);
    });
    const overrideName = useChannelIconOverrideName(channel ?? undefined);

    if (!canReply) {
        if (replyDisabledPlaceholder) {
            return (
                <div className='post-create-message'>
                    {replyDisabledPlaceholder}
                </div>
            );
        }
        return null;
    }

    if (!channel || threadIsLimited) {
        return null;
    }
    const isFakeDeletedPost = rootPost.type === Constants.PostTypes.FAKE_PARENT_DELETED;

    const channelType = channel.type;
    const channelIsArchived = channel.delete_at !== 0;

    if (channelType === Constants.DM_CHANNEL && teammate?.delete_at) {
        return (
            <div
                className='post-create-message'
            >
                <FormattedMessage
                    id='createComment.threadFromDeactivatedUserMessage'
                    defaultMessage='You are viewing an archived channel with a <strong>deactivated user</strong>. New messages cannot be posted.'
                    values={{
                        strong: (chunks) => <strong>{chunks}</strong>,
                    }}
                />
            </div>
        );
    }

    if (isFakeDeletedPost) {
        return null;
    }

    if (channelIsArchived) {
        const OverrideIcon = overrideName ? compassIconForName(overrideName) : null;
        const IconComponent = OverrideIcon ?? getArchiveIconComponent(channelType);

        const archiveIconEl = (
            <IconComponent
                size={20}
                color={'rgba(var(--center-channel-color-rgb), 0.75)'}
            />
        );
        return (
            <div className='channel-archived-warning__container'>
                <BasicSeparator/>
                <div className='channel-archived-warning__content'>
                    {archiveIconEl}
                    <FormattedMessage
                        id='createComment.threadFromArchivedChannelMessage'
                        defaultMessage='You are viewing a thread from an <strong>archived channel</strong>. New messages cannot be posted.'
                        values={{
                            strong: (chunks) => <strong>{chunks}</strong>,
                        }}
                    />
                </div>
            </div>
        );
    }

    return (
        <div
            className='post-create__container'
            ref={ref}
            data-testid='comment-create'
        >
            <ChannelComposerBanner channelId={channel.id}/>
            <AdvancedCreateComment
                placeholder={placeholder}
                channelId={channel.id}
                rootId={threadId}
                isThreadView={isThreadView}
                agentMode={agentMode}
                onStop={onStop}
            />
        </div>
    );
});

export default memo(CreateComment);
