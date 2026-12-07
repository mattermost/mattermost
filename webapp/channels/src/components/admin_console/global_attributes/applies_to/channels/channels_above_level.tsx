// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';
import {useDispatch} from 'react-redux';

import type {PropertyBoundsBreachesRequest, PropertyField} from '@mattermost/types/properties';

import {openModal} from 'actions/views/modals';

import AlertBanner from 'components/alert_banner';

import {ModalIdentifiers} from 'utils/constants';

import {parseChannelFieldConfig} from './channel_field_payload';
import ChannelsAboveLevelModal from './channels_above_level_modal';

import {fetchBoundsBreaches} from '../../utils';

// The refusals the breaches read explains: a Channels limit that stored channel
// values already break, and a server value set below channels under the limit.
export const LIMIT_REFUSED_ERROR_ID = 'app.property_field.bounds_stored_values.app_error';
export const SERVER_VALUE_REFUSED_ERROR_ID = 'app.property_value.bounds_contained_values.app_error';

export function serverValueRequest(systemFieldId: string, value: unknown): PropertyBoundsBreachesRequest {
    return {value: {field_id: systemFieldId, target_type: 'system', target_id: 'system', value}};
}

// A "Changing the value" rule that refuses lowering a channel.
export type LoweringLock = 'raise_only' | 'write_once' | 'set_on_create';

// What a refused save would leave above the level, from the breaches read.
export type ChannelsAboveLevel = {
    request: PropertyBoundsBreachesRequest;

    // The level channels must not be above: the server's for a refused limit,
    // the refused one for a refused server value.
    level: string;
    channels: number;

    // Posts in channels with no value, which fall back to the server's level.
    posts: number;
    optionNames: Record<string, string>;
    lockedBy?: LoweringLock;
};

// The kind of save that was refused: adding the Channels limit, or setting the
// server's value. The fix differs: the limit can be left off while channels are
// lowered, the server's value can't be set until they are.
export type ChannelsAboveLevelKind = 'limit' | 'server_level';

export function loweringLock(channelField: PropertyField | null | undefined): LoweringLock | undefined {
    if (!channelField) {
        return undefined;
    }
    const change = parseChannelFieldConfig(channelField).rules.change;
    return change === 'raise_only' || change === 'write_once' || change === 'set_on_create' ? change : undefined;
}

// Null when the read fails or finds no channel or post above the level (users
// only, or fixed since): the caller then shows the server's own message alone.
export async function loadChannelsAboveLevel(args: Omit<ChannelsAboveLevel, 'channels' | 'posts'>): Promise<ChannelsAboveLevel | null> {
    try {
        const result = await fetchBoundsBreaches(args.request, 0, 1);
        const channels = result.target_type_counts?.channel ?? 0;
        const posts = result.target_type_counts?.post ?? 0;
        if (channels === 0 && posts === 0) {
            return null;
        }
        return {...args, channels, posts};
    } catch {
        return null;
    }
}

type Props = {
    breaches: ChannelsAboveLevel;
    kind: ChannelsAboveLevelKind;
};

// Calls open when a new notice arrives, so a refusal explained in a row can't
// stay hidden in a collapsed one. Runs during render, so the row opens in the
// same render that first shows the notice.
export function useOpenOnNotice(notice: ChannelsAboveLevel | null | undefined, open: () => void) {
    const [shown, setShown] = useState(notice);
    if (notice !== shown) {
        setShown(notice);
        if (notice) {
            open();
        }
    }
}

export function ChannelsAboveLevelNotice({breaches, kind}: Props) {
    const dispatch = useDispatch();
    const {channels, posts, level} = breaches;

    const openList = () => {
        dispatch(openModal({
            modalId: ModalIdentifiers.GLOBAL_ATTRIBUTE_CHANNELS_ABOVE_LEVEL,
            dialogType: ChannelsAboveLevelModal,
            dialogProps: {breaches, kind},
        }));
    };

    const title = channels > 0 ? (
        <FormattedMessage
            {...messages.channelsTitle}
            values={{count: channels, level}}
        />
    ) : (
        <FormattedMessage
            {...messages.postsTitle}
            values={{count: posts, level}}
        />
    );

    let message;
    if (kind === 'limit') {
        message = (
            <FormattedMessage
                {...messages.limitMessage}
                values={{count: channels > 0 ? channels : posts, level}}
            />
        );
    } else {
        message = (
            <FormattedMessage
                {...messages.serverLevelMessage}
                values={{count: channels > 0 ? channels : posts, level}}
            />
        );
    }

    return (
        <AlertBanner
            id={kind === 'limit' ? 'channelLimitBreaches' : 'serverLevelBreaches'}
            mode='warning'
            title={title}
            message={message}
            actionButtonRight={(
                <button
                    type='button'
                    className='AlertBanner__buttonRight'
                    onClick={openList}
                    data-testid='channelsAboveLevelReview'
                >
                    <FormattedMessage {...messages.review}/>
                </button>
            )}
        />
    );
}

const messages = defineMessages({
    channelsTitle: {
        id: 'admin.global_attributes.applies_to.channels.above_level.title',
        defaultMessage: '{count, plural, one {# channel is} other {# channels are}} above {level}',
    },
    postsTitle: {
        id: 'admin.global_attributes.applies_to.channels.above_level.title_posts',
        defaultMessage: '{count, plural, one {# post is} other {# posts are}} above {level}',
    },
    limitMessage: {
        id: 'admin.global_attributes.applies_to.channels.above_level.limit_message',
        defaultMessage: 'This limit can\'t be saved until {count, plural, one {it is} other {they are}} lowered to {level} or below.',
    },
    serverLevelMessage: {
        id: 'admin.global_attributes.applies_to.channels.above_level.server_level_message',
        defaultMessage: 'The server level can\'t be set to {level} until {count, plural, one {that one is} other {those are}} lowered.',
    },
    review: {
        id: 'admin.global_attributes.applies_to.channels.above_level.review',
        defaultMessage: 'Review channels',
    },
});
