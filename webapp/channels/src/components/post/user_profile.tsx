// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {JSX, ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagSize} from '@mattermost/compass-ui/components/tag';
import type {Post} from '@mattermost/types/posts';

import {ensureString} from 'mattermost-redux/utils/post_utils';

import AiGeneratedIndicator from 'components/post_view/ai_generated_indicator/ai_generated_indicator';
import PostHeaderCustomStatus from 'components/post_view/post_header_custom_status/post_header_custom_status';
import UserProfile from 'components/user_profile';
import BotTag from 'components/widgets/tag/bot_tag';

import {fromAutoResponder, hasAiGeneratedMetadata, isFromWebhook} from 'utils/post_utils';

// The tags next to a name in the post header (BOT, GUEST, AUTOMATIC REPLY and
// the imported-inactive tag) are 18px, like the attribute chips under the name.
// That is the compass Tag `small` size.
const TAG_SIZE: TagSize = 'small';

type Props = {
    post: Post;
    compactDisplay?: boolean;
    colorizeUsernames?: boolean;
    enablePostUsernameOverride?: boolean;
    isConsecutivePost?: boolean;
    isBot: boolean;
    isSystemMessage: boolean;
    isMobileView: boolean;
    location: string;
};

const PostUserProfile = (props: Props): JSX.Element | null => {
    const intl = useIntl();
    const {post, compactDisplay, isMobileView, isConsecutivePost, enablePostUsernameOverride, isBot, isSystemMessage, colorizeUsernames, location} = props;
    const isFromAutoResponder = fromAutoResponder(post);
    const colorize = compactDisplay && colorizeUsernames;

    // Bot/webhook posts should never show a GUEST tag, even if the underlying
    // account (e.g. the webhook creator) has been demoted to a guest.
    const hideGuestTag = isBot || isFromWebhook(post);

    let userProfile: ReactNode = null;
    let botIndicator = null;
    let colon = null;
    let aiIndicator = null;

    if (props.compactDisplay) {
        colon = <strong className='colon'>{':'}</strong>;

        // Add AI indicator in compact mode after username, but not in RHS thread view (it goes after timestamp there)
        if (hasAiGeneratedMetadata(post) && !(location === 'RHS_ROOT' || location === 'RHS_COMMENT')) {
            aiIndicator = (
                <AiGeneratedIndicator
                    userId={post.props.ai_generated_by as string}
                    username={post.props.ai_generated_by_username as string}
                    postAuthorId={post.user_id}
                />
            );
        }
    }

    const customStatus = (
        <PostHeaderCustomStatus
            userId={props.post.user_id}
            isBot={props.isBot || post.props.from_webhook === 'true'}
            isSystemMessage={isSystemMessage}
        />
    );

    if (compactDisplay || isMobileView) {
        userProfile = (
            <UserProfile
                userId={post.user_id}
                tagSize={TAG_SIZE}
                channelId={post.channel_id}
                colorize={colorize}
                hideGuestTag={hideGuestTag}
            />
        );
    }

    if (isConsecutivePost) {
        userProfile = (
            <UserProfile
                userId={post.user_id}
                tagSize={TAG_SIZE}
                channelId={post.channel_id}
                colorize={colorize}
                hideGuestTag={hideGuestTag}
            />
        );
    } else {
        userProfile = (
            <UserProfile
                userId={post.user_id}
                tagSize={TAG_SIZE}
                channelId={post.channel_id}
                colorize={colorize}
                hideGuestTag={hideGuestTag}
            />
        );

        if (isFromWebhook(post)) {
            const propOverrideName = ensureString(post.props.override_username);
            const overwriteName = propOverrideName && enablePostUsernameOverride ? propOverrideName : undefined;
            const propOverrideIcon = ensureString(post.props.override_icon_url);
            const overwriteIcon = propOverrideIcon || undefined;
            userProfile = (
                <UserProfile
                    userId={post.user_id}
                    tagSize={TAG_SIZE}
                    channelId={post.channel_id}
                    hideStatus={true}
                    hideGuestTag={hideGuestTag}
                    fromWebhook={true}
                    overwriteName={overwriteName}
                    colorize={colorize}
                    overwriteIcon={overwriteIcon}
                />
            );

            // user profile component checks and add bot tag in case webhook is from bot account, but if webhook is from user account we need this.

            if (!isBot) {
                botIndicator = (<BotTag size={TAG_SIZE}/>);
            }
        } else if (isFromAutoResponder) {
            userProfile = (
                <span className='auto-responder'>
                    <UserProfile
                        userId={post.user_id}
                        tagSize={TAG_SIZE}
                        channelId={post.channel_id}
                        hideStatus={true}
                        colorize={colorize}
                    />
                </span>
            );
            botIndicator = (
                <Tag
                    className='Tag'
                    size={TAG_SIZE}
                    label={
                        <FormattedMessage
                            id='post_info.auto_responder'
                            defaultMessage='AUTOMATIC REPLY'
                        />
                    }
                />
            );
        } else if (isSystemMessage && isBot) {
            userProfile = (
                <UserProfile
                    userId={post.user_id}
                    tagSize={TAG_SIZE}
                    channelId={post.channel_id}
                    hideStatus={true}
                    hideGuestTag={hideGuestTag}
                    colorize={colorize}
                />
            );
        } else if (isSystemMessage) {
            userProfile = (
                <UserProfile
                    overwriteName={intl.formatMessage({
                        id: 'post_info.system',
                        defaultMessage: 'System',
                    })}
                    userId={post.user_id}
                    disablePopover={true}
                    channelId={post.channel_id}
                    colorize={colorize}
                />
            );
        }
    }

    return (<div className='col col__name'>
        {userProfile}
        {colon}
        {botIndicator}
        {customStatus}
        {aiIndicator}
    </div>);
};

export default PostUserProfile;
