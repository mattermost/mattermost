// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';
import type {MessageValue} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Reaction as ReactionType} from '@mattermost/types/reactions';

type Props = {
    canAddReactions: boolean;
    canRemoveReactions: boolean;
    children: React.ReactNode;
    currentUserReacted: boolean;
    emojiName: string;
    onShow: () => void;
    reactions: ReactionType[];
    users: string[];
};

const ReactionTooltip: React.FC<Props> = (props: Props) => {
    const {
        canAddReactions,
        canRemoveReactions,
        children,
        currentUserReacted,
        emojiName,
        onShow,
        reactions,
        users,
    } = props;

    const intl = useIntl();

    const otherUsersCount = reactions.length - users.length;

    let names;
    if (otherUsersCount > 0) {
        if (users.length > 0) {
            names = intl.formatMessage<{readonly otherUsers: number | bigint; readonly users: MessageValue}>(
                {
                    id: 'reaction.usersAndOthersReacted',
                    defaultMessage: '{users} and {otherUsers, number} other {otherUsers, plural, one {user} other {users}}',
                },
                {
                    users: users.join(', '),
                    otherUsers: otherUsersCount,
                },
            );
        } else {
            names = intl.formatMessage<{readonly otherUsers: number | bigint}>(
                {
                    id: 'reaction.othersReacted',
                    defaultMessage: '{otherUsers, number} {otherUsers, plural, one {user} other {users}}',
                },
                {
                    otherUsers: otherUsersCount,
                },
            );
        }
    } else if (users.length > 1) {
        names = intl.formatMessage<{readonly lastUser: MessageValue; readonly users: MessageValue}>(
            {
                id: 'reaction.usersReacted',
                defaultMessage: '{users} and {lastUser}',
            },
            {
                users: users.slice(0, -1).join(', '),
                lastUser: users[users.length - 1],
            },
        );
    } else {
        names = users[0];
    }

    let reactionVerb;
    if (users.length + otherUsersCount > 1) {
        if (currentUserReacted) {
            reactionVerb = intl.formatMessage({
                id: 'reaction.reactionVerb.youAndUsers',
                defaultMessage: 'reacted',
            });
        } else {
            reactionVerb = intl.formatMessage({
                id: 'reaction.reactionVerb.users',
                defaultMessage: 'reacted',
            });
        }
    } else if (currentUserReacted) {
        reactionVerb = intl.formatMessage({
            id: 'reaction.reactionVerb.you',
            defaultMessage: 'reacted',
        });
    } else {
        reactionVerb = intl.formatMessage({
            id: 'reaction.reactionVerb.user',
            defaultMessage: 'reacted',
        });
    }

    const tooltipTitle = intl.formatMessage<{readonly emoji: MessageValue; readonly reactionVerb: MessageValue; readonly users: MessageValue}>(
        {
            id: 'reaction.reacted',
            defaultMessage: '{users} {reactionVerb} with {emoji}',
        },
        {
            users: names,
            reactionVerb,
            emoji: ':' + emojiName + ':',
        },
    );

    let tooltipHint;
    if (currentUserReacted && canRemoveReactions) {
        tooltipHint = intl.formatMessage({
            id: 'reaction.clickToRemove',
            defaultMessage: '(click to remove)',
        });
    } else if (!currentUserReacted && canAddReactions) {
        tooltipHint = intl.formatMessage({
            id: 'reaction.clickToAdd',
            defaultMessage: '(click to add)',
        });
    }

    if (!React.isValidElement(children)) {
        return null;
    }

    return (
        <WithTooltip
            title={tooltipTitle}
            hint={tooltipHint}
            emoji={emojiName}
            isEmojiLarge={true}
            onOpen={onShow}
        >
            {children}
        </WithTooltip>
    );
};

export default ReactionTooltip;
