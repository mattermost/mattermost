// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback, useRef, useState, useMemo} from 'react';
import {FormattedList, FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import type {OnChangeValue} from 'react-select';

import {GenericModal} from '@mattermost/components';
import {ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_START, ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS} from '@mattermost/types/access_control';
import type {Post, PostPreviewMetadata} from '@mattermost/types/posts';

import {General, Permissions} from 'mattermost-redux/constants';
import {getMyChannelMember, makeGetChannel} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, canWriteDmGm, isDmGmWriteDeniedWith} from 'mattermost-redux/selectors/entities/render_permissions';
import {haveIChannelPermission, haveITeamPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {openDirectChannelToUserId, READ_DENIED_FOR_USERS_ERROR, START_DENIED_ERROR, START_DENIED_FOR_USERS_ERROR, startDeniedMessage} from 'actions/channel_actions';
import {joinChannelById, switchToChannel} from 'actions/views/channel';
import {forwardPost} from 'actions/views/posts';
import {getPermalinkURL} from 'selectors/urls';

import {useDmGmDecisionWith} from 'components/common/hooks/useDmGmDecisionWith';
import NotificationBox from 'components/notification_box';
import PostMessagePreview from 'components/post_view/post_message_preview';

import Constants from 'utils/constants';
import {getSiteURL} from 'utils/url';

import type {GlobalState} from 'types/store';

import ForwardPostChannelSelect, {makeSelectedChannelOption} from './forward_post_channel_select';
import type {ChannelOption} from './forward_post_channel_select';
import ForwardPostCommentInput from './forward_post_comment_input';

import './forward_post_modal.scss';

type Props = {

    // The function called immediately after the modal is hidden
    onExited?: () => void;

    // the post that is going to be forwarded
    post: Post;
};

const noop = () => {};

const CHANNEL_TYPES_ONLY = [Constants.OPEN_CHANNEL, Constants.PRIVATE_CHANNEL];

const ForwardPostModal = ({onExited, post}: Props) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const getChannel = useMemo(() => makeGetChannel(), []);

    const channel = useSelector((state: GlobalState) => getChannel(state, post.channel_id));
    const currentTeam = useSelector(getCurrentTeam);
    const dmGmWritable = useSelector(canWriteDmGm);

    const relativePermaLink = useSelector((state: GlobalState) => (currentTeam ? getPermalinkURL(state, currentTeam.id, post.id) : ''));
    const permaLink = `${getSiteURL()}${relativePermaLink}`;

    const isPrivateConversation = channel?.type !== Constants.OPEN_CHANNEL;

    // A post in a DM or GM can only be forwarded back into it.
    const isSourceDmOrGm = channel?.type === Constants.DM_CHANNEL || channel?.type === Constants.GM_CHANNEL;

    const [comment, setComment] = useState('');
    const [bodyHeight, setBodyHeight] = useState<number>(0);
    const [hasError, setHasError] = useState<boolean>(false);
    const [postError, setPostError] = useState<React.ReactNode>(null);

    // Why the last Forward failed. Unlike postError it doesn't disable Forward, so the
    // user can retry, and picking another destination clears it.
    const [submitError, setSubmitError] = useState<React.ReactNode>(null);
    const [selectedChannel, setSelectedChannel] = useState<ChannelOption>();

    const bodyRef = useRef<HTMLDivElement>(undefined);

    const measuredRef = useCallback((node: HTMLDivElement) => {
        if (node !== null) {
            bodyRef.current = node;
            setBodyHeight(node.getBoundingClientRect().height);
        }
    }, []);

    const onHeightChange = () => {
        if (bodyRef.current) {
            setBodyHeight(bodyRef.current.getBoundingClientRect().height);
        }
    };

    const selectedChannelId = selectedChannel?.details?.id || '';

    // The existing DM or GM the post would go to: its own, or the one picked. A rule about the
    // other members can deny writing there even when the session's own decision allows it, so ask
    // about that conversation. haveIChannelPermission then reads the answer for CREATE_POST.
    const selectedType = selectedChannel?.details?.type;
    const targetConversationId = useSelector((state: GlobalState) => {
        if (isPrivateConversation) {
            return isSourceDmOrGm ? post.channel_id : undefined;
        }
        const isDmOrGm = selectedType === Constants.DM_CHANNEL || selectedType === Constants.GM_CHANNEL;
        return isDmOrGm && state.entities.channels.channels[selectedChannelId] ? selectedChannelId : undefined;
    });
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS, targetConversationId);
    const targetConversationWritable = useSelector((state: GlobalState) => canWriteDmGm(state, targetConversationId));

    // A DM not created yet is started by forwarding to it, which a rule about the person may refuse,
    // and the post is then written there, which a Write rule about them may refuse. A person found by
    // search may have no decision cached, so ask once they're picked.
    const newDmUserId = !isPrivateConversation && selectedType === Constants.DM_CHANNEL && !targetConversationId ? selectedChannel?.details?.userId : undefined;
    const newDmUserIds = newDmUserId ? [newDmUserId] : undefined;
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_START, undefined, newDmUserIds);
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, undefined, newDmUserIds);
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS, undefined, newDmUserIds);
    const newDmStartDenied = useSelector((state: GlobalState) => (newDmUserId ? !canStartDmGm(state, [newDmUserId]) : false));
    const newDmWriteDenied = useSelector((state: GlobalState) => (newDmUserId ? isDmGmWriteDeniedWith(state, [newDmUserId]) : false));

    const isSelectedChannelUnjoinedPublic = useSelector((state: GlobalState) => (
        selectedChannel?.details?.type === Constants.OPEN_CHANNEL && !getMyChannelMember(state, selectedChannelId)
    ));

    const canPostInSelectedChannel = useSelector(
        (state: GlobalState) => {
            const channelId = isPrivateConversation ? post.channel_id : selectedChannelId;

            // A DM option can be a user with no channel yet, leaving no channel permission to check.
            const isDMChannel = selectedType === Constants.DM_CHANNEL && targetConversationWritable;
            const teamId = isPrivateConversation ? currentTeam?.id : selectedChannel?.details?.team_id;

            if (isSelectedChannelUnjoinedPublic) {
                return Boolean(haveITeamPermission(state, teamId, Permissions.JOIN_PUBLIC_CHANNELS));
            }

            // The DM would have to be created, or written in, which a rule about the person refuses.
            if (newDmStartDenied || newDmWriteDenied) {
                return false;
            }

            const hasChannelPermission = haveIChannelPermission(
                state,
                teamId || currentTeam?.id,
                channelId,
                Permissions.CREATE_POST,
            );

            return Boolean(channelId) && (hasChannelPermission || isDMChannel);
        },
    );

    // A private channel's post goes back into that channel, which the user is a member of.
    const canForwardToSource = !isSourceDmOrGm || targetConversationWritable;
    const canForwardPost = (isPrivateConversation ? canForwardToSource : canPostInSelectedChannel) && !postError;

    const conversationDeniedMessage = formatMessage({
        id: 'forward_post_modal.dm_gm_denied',
        defaultMessage: 'You can\'t forward messages to this conversation.',
        description: 'Shown in the Forward Message modal when a permission policy keeps the user from writing in, or opening, the direct or group message the post would be forwarded to, which may be the one it was posted in.',
    });

    // Says why Forward is disabled for the conversation picked, or the post's own.
    let deniedMessage: string | undefined;
    if (newDmStartDenied) {
        deniedMessage = formatMessage(startDeniedMessage);
    } else if (newDmWriteDenied || (targetConversationId && !targetConversationWritable)) {
        deniedMessage = conversationDeniedMessage;
    }

    const onHide = useCallback(() => {
        onExited?.();
    }, [onExited]);

    const handleChannelSelect = useCallback(
        (channel: OnChangeValue<ChannelOption, boolean>) => {
            setSubmitError(null);
            if (Array.isArray(channel)) {
                setSelectedChannel(channel[0]);
            }
            setSelectedChannel(channel as ChannelOption);
        },
        [],
    );

    // since the original post has a click handler specified we should prevent any action here
    const preventActionOnPreview = (e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
    };

    const messagePreviewTitle = formatMessage({
        id: 'forward_post_modal.preview.title',
        defaultMessage: 'Message preview',
    });

    const previewMetaData: PostPreviewMetadata = {
        post,
        post_id: post.id,
        team_name: currentTeam?.name || '',
        channel_display_name: channel?.display_name || '',
        channel_type: channel?.type || 'O',
        channel_id: post.channel_id,
    };

    let notification;
    if (isPrivateConversation) {
        let notificationText;
        if (channel?.type === General.PRIVATE_CHANNEL) {
            const channelName = `~${channel.display_name}`;
            notificationText = (
                <FormattedMessage
                    id='forward_post_modal.notification.private_channel'
                    defaultMessage='This message is from a private channel and can only be shared with <strong>{channelName}</strong>'
                    values={{
                        channelName,
                        strong: (x: React.ReactNode) => <strong>{x}</strong>,
                    }}
                />
            );
        } else {
            const allParticipants = channel?.display_name.split(', ') || [];
            const participants = allParticipants.map((participant) => <strong key={participant}>{participant}</strong>);

            notificationText = (
                <FormattedMessage
                    id='forward_post_modal.notification.dm_or_gm'
                    defaultMessage='This message is from a private conversation and can only be shared with {participants}'
                    values={{
                        participants: <FormattedList value={participants}/>,
                    }}
                />
            );
        }

        notification = (
            <NotificationBox
                variant={'info'}
                text={notificationText}
                id={'forward_post'}
            />
        );
    }

    const highlightError = () => {
        setHasError(true);
        setTimeout(() => setHasError(false), Constants.ANIMATION_TIMEOUT);
    };

    const handlePostError = (error: React.ReactNode) => {
        setPostError(error);
        highlightError();
    };

    const handleSubmitError = (error: React.ReactNode) => {
        setSubmitError(error);
        highlightError();
    };

    const handleSubmit = () => {
        if (postError) {
            return Promise.resolve();
        }

        if (!channel) {
            return Promise.resolve();
        }

        const channelToForward = isPrivateConversation ? makeSelectedChannelOption(channel) : selectedChannel;

        if (!channelToForward) {
            return Promise.resolve();
        }

        const {type, userId} = channelToForward.details;

        setSubmitError(null);

        return Promise.resolve().then(() => {
            if (type === Constants.DM_CHANNEL && userId) {
                return dispatch(openDirectChannelToUserId(userId));
            }
            return {data: false} as ActionResult;
        }).then(async ({data, error}) => {
            // The DM couldn't be opened or created, so there is nowhere to forward to.
            if (error) {
                let message = error.message;
                if (error === START_DENIED_ERROR || error === START_DENIED_FOR_USERS_ERROR) {
                    message = formatMessage(startDeniedMessage);
                } else if (error === READ_DENIED_FOR_USERS_ERROR) {
                    message = conversationDeniedMessage;
                }
                throw new Error(message || formatMessage({
                    id: 'forward_post_modal.open_conversation_error',
                    defaultMessage: 'Unable to open the conversation.',
                    description: 'Error shown in the Forward Message modal when opening or creating the direct message to forward to fails without a specific error message.',
                }));
            }

            if (data) {
                channelToForward.details.id = data.id;
            }

            if (isSelectedChannelUnjoinedPublic) {
                const {error} = await dispatch(joinChannelById(channelToForward.details.id));
                if (error) {
                    throw new Error(error.message || formatMessage({
                        id: 'forward_post_modal.join_error',
                        defaultMessage: 'Unable to join the channel.',
                        description: 'Error shown in the Forward Message modal when joining the selected public channel fails without a specific error message.',
                    }));
                }
            }

            return dispatch(forwardPost(
                post,
                channelToForward.details,
                comment,
            ));
        }).then(() => {
            // only switch channels when we are not in a private conversation
            if (!isPrivateConversation) {
                return dispatch(switchToChannel(channelToForward.details));
            }
            return {data: false};
        }).then(() => {
            onHide();
        }).catch((result) => {
            if (result instanceof Error) {
                handleSubmitError(result.message);
            } else if (result?.error) {
                handleSubmitError(result.error);
            }
        });
    };

    const postPreviewFooterMessage = formatMessage({
        id: 'forward_post_modal.preview.footer_message',
        defaultMessage: 'Originally posted in ~{channel}',
    },
    {
        channel: channel?.display_name || '',
    });

    return (
        <GenericModal
            className='a11y__modal forward-post'
            id='forward-post-modal'
            show={true}
            autoCloseOnConfirmButton={false}
            compassDesign={true}
            modalHeaderText={formatMessage({
                id: 'forward_post_modal.title',
                defaultMessage: 'Forward message',
            })}
            confirmButtonText={formatMessage({
                id: 'forward_post_modal.button.forward',
                defaultMessage: 'Forward',
            })}
            cancelButtonText={formatMessage({
                id: 'forward_post_modal.button.cancel',
                defaultMessage: 'Cancel',
            })}
            isConfirmDisabled={!canForwardPost}
            handleConfirm={handleSubmit}
            handleCancel={onHide}
            onExited={onHide}
        >
            <div
                className={'forward-post__body'}
                ref={measuredRef}
            >
                {isPrivateConversation ? (
                    notification
                ) : (
                    <ForwardPostChannelSelect

                        // The select keeps its Recent list from its first render, so it starts
                        // over when the DM/GM Write decision arrives or changes while open.
                        key={dmGmWritable ? 'all' : 'channels-only'}
                        onSelect={handleChannelSelect}
                        value={selectedChannel}
                        currentBodyHeight={bodyHeight}
                        validChannelTypes={dmGmWritable ? undefined : CHANNEL_TYPES_ONLY}
                    />
                )}
                <ForwardPostCommentInput
                    canForwardPost={canForwardPost}
                    channelId={selectedChannelId}
                    comment={comment}
                    onChange={setComment}
                    onError={handlePostError}
                    onSubmit={handleSubmit}
                    onHeightChange={onHeightChange}
                    permaLinkLength={permaLink.length}
                />
                <div className={'forward-post__post-preview'}>
                    <span className={'forward-post__post-preview--title'}>
                        {messagePreviewTitle}
                    </span>
                    <div
                        className='post forward-post__post-preview--override'
                        onClick={preventActionOnPreview}
                    >
                        <PostMessagePreview
                            metadata={previewMetaData}
                            handleFileDropdownOpened={noop}
                            preventClickAction={true}
                            previewFooterMessage={postPreviewFooterMessage}
                        />
                    </div>
                    {deniedMessage && !postError && !submitError && (
                        <label
                            className='post-error'
                            role='alert'
                        >
                            {deniedMessage}
                        </label>
                    )}
                    {(postError || submitError) && (
                        <label
                            className={classNames('post-error', {
                                'animation--highlight': hasError,
                            })}
                        >
                            {postError || submitError}
                        </label>
                    )}
                </div>
            </div>
        </GenericModal>
    );
};

export default ForwardPostModal;
