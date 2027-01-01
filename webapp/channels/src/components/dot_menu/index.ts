// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ComponentProps} from 'react';
import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import type {Post} from '@mattermost/types/posts';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {ensureDmGmDecisionsWith} from 'mattermost-redux/actions/render_permissions';
import {setThreadFollow} from 'mattermost-redux/actions/threads';
import {General} from 'mattermost-redux/constants';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getLicense, getConfig, isPostAttributesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getPost} from 'mattermost-redux/selectors/entities/posts';
import {getBool, isCollapsedThreadsEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {makeGetPostAttributeFields} from 'mattermost-redux/selectors/entities/properties';
import {isDmGmWriteDenied} from 'mattermost-redux/selectors/entities/render_permissions';
import {isChannelWriteDenied} from 'mattermost-redux/selectors/entities/roles';
import {
    getCurrentTeamId,
    getCurrentTeam,
    getTeam,
    contentFlaggingEnabledInTeam,
} from 'mattermost-redux/selectors/entities/teams';
import {makeGetThreadOrSynthetic} from 'mattermost-redux/selectors/entities/threads';
import {getCurrentTimezone} from 'mattermost-redux/selectors/entities/timezone';
import {getCurrentUserId, getCurrentUserMentionKeys, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';
import {isSystemMessage} from 'mattermost-redux/utils/post_utils';
import {allowedOptions, getPropertyFieldOptions} from 'mattermost-redux/utils/property_utils';

import {burnPostNow} from 'actions/burn_on_read_deletion';
import {
    flagPost,
    unflagPost,
    pinPost,
    unpinPost,
    setEditingPost,
    markPostAsUnread,
} from 'actions/post_actions';
import {quoteTextFromPost} from 'actions/views/drafts';
import {openModal, closeModal} from 'actions/views/modals';
import {isBurnOnReadPost, isThisPostBurnOnReadPost, shouldDisplayConcealedPlaceholder} from 'selectors/burn_on_read_posts';
import {canQuoteFromPost} from 'selectors/drafts';
import {makeGetAbsoluteTeamURL} from 'selectors/urls';
import {getIsMobileView} from 'selectors/views/browser';

import {canEditPostAttributeValue, getCurrentUserSystemRoles, isChannelPropertyAdmin} from 'components/post_attributes/permissions';
import {hasPostAttributeContent} from 'components/post_attributes/utils';

import {isArchivedChannel} from 'utils/channel_utils';
import {Locations, Preferences} from 'utils/constants';
import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';
import * as PostUtils from 'utils/post_utils';
import {matchUserMentionTriggersWithMessageMentions} from 'utils/post_utils';
import {allAtMentions} from 'utils/text_formatting';

import type {GlobalState} from 'types/store';

import DotMenu from './dot_menu';

type Props = {
    post: Post;
    location?: ComponentProps<typeof DotMenu>['location'];
};

export function makeMapStateToProps() {
    const getThreadOrSynthetic = makeGetThreadOrSynthetic();
    const getPostAttributeFields = makeGetPostAttributeFields();
    const getTeamUrl = makeGetAbsoluteTeamURL();

    return function mapStateToProps(state: GlobalState, ownProps: Props) {
        const {post} = ownProps;

        const license = getLicense(state);
        const config = getConfig(state);
        const userId = getCurrentUserId(state);
        const channel = getChannel(state, post.channel_id);
        const currentTeam = getCurrentTeam(state);
        const team = channel ? getTeam(state, channel.team_id) : undefined;
        const teamUrl = getTeamUrl(state, team?.name || currentTeam?.name);
        const isMilitaryTime = getBool(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.USE_MILITARY_TIME, false);

        const systemMessage = isSystemMessage(post);
        const collapsedThreads = isCollapsedThreadsEnabled(state);

        const rootId = post.root_id || post.id;
        let threadId = rootId;
        let isFollowingThread = false;
        let isMentionedInRootPost = false;
        let threadReplyCount = 0;

        if (
            collapsedThreads &&
            rootId && !systemMessage &&
            (

                // default prop location would be CENTER
                !ownProps.location ||
                ownProps.location === Locations.RHS_ROOT ||
                ownProps.location === Locations.RHS_COMMENT ||
                ownProps.location === Locations.CENTER
            )
        ) {
            const root = getPost(state, rootId);
            if (root) {
                const thread = getThreadOrSynthetic(state, root);
                threadReplyCount = thread.reply_count;
                const currentUserMentionKeys = getCurrentUserMentionKeys(state);
                const rootMessageMentionKeys = allAtMentions(root.message);
                isFollowingThread = thread.is_following;
                isMentionedInRootPost = thread.reply_count === 0 &&
                    matchUserMentionTriggersWithMessageMentions(currentUserMentionKeys, rootMessageMentionKeys);
                threadId = thread.id;
            }
        }

        const canFlagContent = channel && !isSystemMessage(post) && !isThisPostBurnOnReadPost(post) && contentFlaggingEnabledInTeam(state, channel.team_id);

        const isBoRPost = isBurnOnReadPost(state, post.id);
        const isPostSender = post.user_id === userId;

        // Quote goes into the message box shown with the post
        const isCenter = !ownProps.location || ownProps.location === Locations.CENTER;
        const isRHS = ownProps.location === Locations.RHS_ROOT || ownProps.location === Locations.RHS_COMMENT;

        // Reduced to a boolean here on purpose. `dot_menu` renders once per post,
        // and handing it the field array would subscribe every one of them to a
        // reference that changes whenever any channel's fields are refetched.
        //
        // The item shows only when the modal would have something in it: a value
        // this user can see, or a field they are allowed to set. The permission
        // work is skipped for channels without fields.
        const postAttributeFields = isPostAttributesEnabled(state) ? getPostAttributeFields(state, post.channel_id) : [];
        let hasPostAttributes = false;
        if (postAttributeFields.length > 0) {
            const postValues = state.entities.properties.values.byTargetId[post.id];
            const isSysAdmin = isCurrentUserSystemAdmin(state);
            const isChanAdmin = channel ? isChannelPropertyAdmin(state, channel) : false;
            const userRoles = getCurrentUserSystemRoles(state);
            const enforced = isMinimumEnterpriseAdvancedLicense(license);

            // As the modal's add list: a field its rules lock (set_on_create with no
            // value yet) can't be added. No parents needed: a limit always admits
            // its parent's own option, so it never locks a field.
            hasPostAttributes = hasPostAttributeContent(
                postAttributeFields,
                (fieldId) => postValues?.[fieldId],
                (field) => canEditPostAttributeValue(field, post, userId, userRoles, isSysAdmin, isChanAdmin) &&
                    !allowedOptions(field, getPropertyFieldOptions(field), {stored: postValues?.[field.id]?.value, enforced}).locked,
            );
        }

        // A conversation post can only be forwarded back into its own conversation. Its Write
        // decision may not be cached, as for a post in search results or Saved messages, so the
        // menu asks for it when it opens.
        const isConversation = channel?.type === General.DM_CHANNEL || channel?.type === General.GM_CHANNEL;
        const forwardDenied = isConversation && isDmGmWriteDenied(state, channel?.id);

        return {
            channelIsArchived: isArchivedChannel(channel),
            components: state.plugins.components,
            postEditTimeLimit: config.PostEditTimeLimit,
            isLicensed: license.IsLicensed === 'true',
            teamId: getCurrentTeamId(state),
            canEdit: PostUtils.canEditPost(state, post, license, config, channel, userId),
            canDelete: PostUtils.canDeletePost(state, post, channel),
            teamUrl,
            userId,
            threadId,
            isFollowingThread,
            isMentionedInRootPost,
            threadReplyCount,
            isMobileView: getIsMobileView(state),
            timezone: getCurrentTimezone(state),
            isMilitaryTime,
            canReply: !systemMessage && !isBoRPost && ownProps.location === Locations.CENTER && !isChannelWriteDenied(state, post.channel_id),
            canForward: !systemMessage && !isBoRPost && !forwardDenied,
            isDmOrGmPost: isConversation,
            canFollowThread: !systemMessage && !isBoRPost && collapsedThreads && (
                !ownProps.location ||
                ownProps.location === Locations.CENTER ||
                ownProps.location === Locations.RHS_ROOT ||
                ownProps.location === Locations.RHS_COMMENT
            ),
            canPin: !systemMessage && !isBoRPost && !isArchivedChannel(channel) && !isChannelWriteDenied(state, post.channel_id),
            canCopyText: !systemMessage && !isBoRPost,
            canQuote: !systemMessage && (isCenter || isRHS) && canQuoteFromPost(state, post.id, isRHS),
            canCopyLink: !systemMessage && (!isBoRPost || isPostSender),
            canFlagContent,
            hasPostAttributes,
            isBurnOnReadPost: isBoRPost,
            isUnrevealedBurnOnReadPost: shouldDisplayConcealedPlaceholder(state, post.id),
        };
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            flagPost,
            unflagPost,
            setEditingPost,
            pinPost,
            unpinPost,
            openModal,
            closeModal,
            markPostAsUnread,
            setThreadFollow,
            burnPostNow,
            savePreferences,
            quoteTextFromPost,
            ensureDmGmDecisionsWith,
        }, dispatch),
    };
}

export default connect(makeMapStateToProps, mapDispatchToProps)(DotMenu);
