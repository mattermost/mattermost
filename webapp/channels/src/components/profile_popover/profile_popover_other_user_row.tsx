// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useSelector, useDispatch} from 'react-redux';

import {SendIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_START} from '@mattermost/types/access_control';
import type {GlobalState} from '@mattermost/types/store';
import type {UserProfile} from '@mattermost/types/users';

import {hasDirectChannelWithUser} from 'mattermost-redux/selectors/entities/channels';
import {getFeatureFlagValue} from 'mattermost-redux/selectors/entities/general';
import {canStartDmGm, isDmGmReadDeniedWith, isDmGmStartDeniedForUsers} from 'mattermost-redux/selectors/entities/render_permissions';

import {canUserDirectMessage} from 'actions/user_actions';

import {useDmGmDecisionWith} from 'components/common/hooks/useDmGmDecisionWith';
import ProfilePopoverAddToChannel from 'components/profile_popover/profile_popover_add_to_channel';
import ProfilePopoverCallButtonWrapper from 'components/profile_popover/profile_popover_call_button_wrapper';

type Props = {
    user: UserProfile;
    fullname: string;
    currentUserId: string;
    haveOverrideProp: boolean;
    handleShowDirectChannel: (e: React.MouseEvent<HTMLButtonElement>) => void;
    returnFocus: () => void;
    handleCloseModals: () => void;
    hide?: () => void;
};

const ProfilePopoverOtherUserRow = ({
    currentUserId,
    haveOverrideProp,
    user,
    handleShowDirectChannel,
    handleCloseModals,
    returnFocus,
    hide,
    fullname,
}: Props) => {
    const intl = useIntl();
    const dispatch = useDispatch();

    const [canMessage, setCanMessage] = useState<boolean | null>(null);
    const [isLoading, setIsLoading] = useState(false);

    const isSharedChannelsDMsEnabled = useSelector((state: GlobalState) => {
        return getFeatureFlagValue(state, 'EnableSharedChannelsDMs') === 'true';
    });

    // Read, the session's or a rule's about this person, decides whether there is a DM to open.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, undefined, [user.id]);
    const dmGmReadDenied = useSelector((state: GlobalState) => isDmGmReadDeniedWith(state, [user.id]));

    // Messaging someone the user has no DM with yet starts a conversation, which a Start rule about
    // them may refuse.
    const hasDM = useSelector((state: GlobalState) => hasDirectChannelWithUser(state, user.id));
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_START, undefined, hasDM ? undefined : [user.id]);
    const startDenied = useSelector((state: GlobalState) => !hasDM && !canStartDmGm(state, [user.id]));
    const startDeniedForUser = useSelector((state: GlobalState) => startDenied && isDmGmStartDeniedForUsers(state, [user.id]));

    // Check if this user can be messaged directly using server-side validation
    useEffect(() => {
        const checkCanMessage = async () => {
            if (!user.remote_id) {
                // Local users can always be messaged
                setCanMessage(true);
                return;
            }

            if (!isSharedChannelsDMsEnabled) {
                // Feature disabled - don't allow remote user messaging
                setCanMessage(false);
                return;
            }

            setIsLoading(true);
            try {
                const result = await dispatch(canUserDirectMessage(currentUserId, user.id));
                if (result.data) {
                    setCanMessage(result.data.can_dm);
                } else {
                    setCanMessage(false);
                }
            } catch {
                // Error checking DM permissions
                setCanMessage(false);
            } finally {
                setIsLoading(false);
            }
        };

        checkCanMessage();
    }, [dispatch, currentUserId, user.id, user.remote_id, isSharedChannelsDMsEnabled]);

    if (user.id === currentUserId || haveOverrideProp) {
        return null;
    }

    // For remote users, we need to check permissions; for local users, always show
    const isRemoteUser = Boolean(user.remote_id);
    const shouldShowButton = !dmGmReadDenied && (!isRemoteUser || (isSharedChannelsDMsEnabled && canMessage !== null));

    let disabledTitle = intl.formatMessage({
        id: 'user_profile.send.dm.no_connection',
        defaultMessage: 'Cannot message users from indirectly connected servers',
    });
    let disabledAriaLabel = intl.formatMessage({
        id: 'user_profile.send.dm.no_connection.aria_label',
        defaultMessage: 'Cannot message {user}. Their server is not directly connected.',
    }, {user: user.username});
    if (canMessage && startDeniedForUser) {
        disabledTitle = intl.formatMessage({
            id: 'user_profile.send.dm.start_denied_for_user',
            defaultMessage: 'You can\'t start a conversation with this person',
        });
        disabledAriaLabel = intl.formatMessage({
            id: 'user_profile.send.dm.start_denied_for_user.aria_label',
            defaultMessage: 'Cannot message {user}. You can\'t start a conversation with this person.',
        }, {user: user.username});
    } else if (canMessage) {
        disabledTitle = intl.formatMessage({
            id: 'user_profile.send.dm.start_denied',
            defaultMessage: 'You can\'t start new direct messages',
        });
        disabledAriaLabel = intl.formatMessage({
            id: 'user_profile.send.dm.start_denied.aria_label',
            defaultMessage: 'Cannot message {user}. You can\'t start new direct messages.',
        }, {user: user.username});
    }

    return (
        <div className='user-popover__bottom-row-container'>
            {shouldShowButton && (
                <>
                    {isLoading ? (
                        <Button
                            type='button'
                            emphasis='primary'
                            size='small'
                            className='disabled'
                            disabled={true}
                            loading={true}
                        >
                            <FormattedMessage
                                id='user_profile.send.dm.checking'
                                defaultMessage='Checking...'
                            />
                        </Button>
                    ) : (
                        <>
                            {canMessage && !startDenied ? (
                                <Button
                                    type='button'
                                    emphasis='primary'
                                    size='small'
                                    onClick={handleShowDirectChannel}
                                    aria-label={intl.formatMessage({
                                        id: 'user_profile.send.dm.aria_label',
                                        defaultMessage: 'Send message to {user}',
                                    }, {user: user.username})}
                                    leadingIcon={<Icon glyph={<SendIcon/>}/>}
                                >
                                    <FormattedMessage
                                        id='user_profile.send.dm'
                                        defaultMessage='Message'
                                    />
                                </Button>
                            ) : (
                                <Button
                                    type='button'
                                    emphasis='primary'
                                    size='small'
                                    className='disabled'
                                    disabled={true}
                                    title={disabledTitle}
                                    aria-label={disabledAriaLabel}
                                >
                                    <i
                                        className='icon icon-send'
                                        aria-hidden='true'
                                    />
                                    <FormattedMessage
                                        id='user_profile.send.dm'
                                        defaultMessage='Message'
                                    />
                                </Button>
                            )}
                        </>
                    )}
                </>
            )}
            <div className='user-popover__bottom-row-end'>
                <ProfilePopoverAddToChannel
                    handleCloseModals={handleCloseModals}
                    returnFocus={returnFocus}
                    user={user}
                    hide={hide}
                />
                <ProfilePopoverCallButtonWrapper
                    currentUserId={currentUserId}
                    fullname={fullname}
                    userId={user.id}
                    username={user.username}
                    hide={hide}
                />
            </div>
        </div>
    );
};

export default ProfilePopoverOtherUserRow;
