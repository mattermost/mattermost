// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {memo, useCallback} from 'react';
import {defineMessage, useIntl} from 'react-intl';

import {AlertCircleOutlineIcon} from '@mattermost/compass-icons/components';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import type {Channel} from '@mattermost/types/channels';

import ChannelTypeIcon from 'components/channel_type_icon';

import {useChannelKind} from 'hooks/useChannelKind';

import {getKindLabel} from './utils';
import type {DisabledReason} from './utils';

const messages = {
    inSpace: defineMessage({
        id: 'add_to_space_modal.reason.in_space',
        defaultMessage: 'Already in this space',
    }),
    inOtherSpace: defineMessage({
        id: 'add_to_space_modal.reason.in_other_space',
        defaultMessage: 'Already in {spaceName}',
    }),
    inAnotherSpace: defineMessage({
        id: 'add_to_space_modal.reason.in_another_space',
        defaultMessage: 'Already in another space',
    }),
    noPermission: defineMessage({
        id: 'add_to_space_modal.reason.no_permission',
        defaultMessage: "You can't manage this, so you can't add it",
    }),
    kindWithMembers: defineMessage({
        id: 'add_to_space_modal.kind_with_members',
        defaultMessage: '{kind} · {count, plural, one {# member} other {# members}}',
    }),
};

type Props = {
    channel: Channel;
    disabledReason?: DisabledReason;
    memberCount?: number;
    selected: boolean;
    error?: string;

    /** Locks the row while an add is in flight, so the selection cannot change under it. */
    isSubmitting?: boolean;
    onToggle: (channelId: string, selected: boolean) => void;
};

function CandidateRow({channel, disabledReason, memberCount, selected, error, isSubmitting = false, onToggle}: Props) {
    const {formatMessage} = useIntl();
    const kind = useChannelKind(channel);

    const handleChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        onToggle(channel.id, e.target.checked);
    }, [channel.id, onToggle]);

    let detail: string;
    if (disabledReason?.type === 'in_space') {
        detail = formatMessage(messages.inSpace);
    } else if (disabledReason?.type === 'in_other_space') {
        detail = disabledReason.spaceName ? formatMessage(messages.inOtherSpace, {spaceName: disabledReason.spaceName}) : formatMessage(messages.inAnotherSpace);
    } else if (disabledReason?.type === 'no_permission') {
        detail = formatMessage(messages.noPermission);
    } else {
        const kindLabel = formatMessage(getKindLabel(kind));
        detail = memberCount === undefined ? kindLabel : formatMessage(messages.kindWithMembers, {kind: kindLabel, count: memberCount});
    }

    return (
        <li className='AddToSpaceModal__item'>
            <Checkbox
                size='medium'
                className='AddToSpaceModal__row'
                checked={selected}
                disabled={Boolean(disabledReason) || isSubmitting}
                onChange={handleChange}
            >
                <span className='AddToSpaceModal__rowContent'>
                    <ChannelTypeIcon
                        channel={channel}
                        className='AddToSpaceModal__rowIcon'
                        aria-hidden='true'
                    />
                    <span className='AddToSpaceModal__rowText'>
                        <span className='AddToSpaceModal__rowName'>{channel.display_name}</span>
                        <span className='AddToSpaceModal__rowDetail'>{detail}</span>
                        {error && (
                            <span className='AddToSpaceModal__rowError'>
                                <AlertCircleOutlineIcon
                                    size={12}
                                    aria-hidden='true'
                                />
                                {error}
                            </span>
                        )}
                    </span>
                </span>
            </Checkbox>
        </li>
    );
}

export default memo(CandidateRow);
