// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import type {Channel} from '@mattermost/types/channels';

import {getChannelStats} from 'mattermost-redux/actions/channels';
import {getMissingProfilesByIds, getProfilesInChannel} from 'mattermost-redux/actions/users';
import {getAllChannelStats} from 'mattermost-redux/selectors/entities/channels';
import {getUser, getUserIdsInChannels, makeDisplayNameGetter} from 'mattermost-redux/selectors/entities/users';

import {showChannelMembers} from 'actions/views/rhs';

import Avatars from 'components/widgets/users/avatars';

import type {GlobalState} from 'types/store';

const displayNameGetter = makeDisplayNameGetter();

const AVATAR_COUNT = 5;

type Props = {
    channel: Channel;
};

export default function SpaceViewDetails({channel}: Props) {
    const {formatDate} = useIntl();
    const dispatch = useDispatch();

    const creator = useSelector((state: GlobalState) => (channel.creator_id ? getUser(state, channel.creator_id) : undefined));
    const creatorName = useSelector((state: GlobalState) => (creator ? displayNameGetter(state, true)(creator) : ''));
    const memberCount = useSelector((state: GlobalState) => getAllChannelStats(state)[channel.id]?.member_count);
    const memberIdSet = useSelector((state: GlobalState) => getUserIdsInChannels(state)[channel.id]);

    const hasCreator = Boolean(creator);
    useEffect(() => {
        if (channel.creator_id && !hasCreator) {
            dispatch(getMissingProfilesByIds([channel.creator_id]));
        }
    }, [dispatch, channel.creator_id, hasCreator]);

    useEffect(() => {
        dispatch(getChannelStats(channel.id));
        dispatch(getProfilesInChannel(channel.id, 0, AVATAR_COUNT));
    }, [dispatch, channel.id]);

    const memberIds = useMemo(() => (memberIdSet ? [...memberIdSet].slice(0, AVATAR_COUNT) : []), [memberIdSet]);

    const openMembers = useCallback(() => {
        dispatch(showChannelMembers(channel.id));
    }, [dispatch, channel.id]);

    const date = formatDate(channel.create_at, {month: 'short', day: 'numeric', year: 'numeric'});

    return (
        <div className='SpaceView__details'>
            {channel.purpose && (
                <p className='SpaceView__description'>{channel.purpose}</p>
            )}
            <div className='SpaceView__meta'>
                <span className='SpaceView__created'>
                    {creatorName ? (
                        <FormattedMessage
                            id='space_view.created_by'
                            defaultMessage='Created by {name} · {date}'
                            values={{name: creatorName, date}}
                        />
                    ) : (
                        <FormattedMessage
                            id='space_view.created_on'
                            defaultMessage='Created {date}'
                            values={{date}}
                        />
                    )}
                </span>
                {(memberIds.length > 0 || memberCount !== undefined) && (
                    <div className='SpaceView__members'>
                        {memberIds.length > 0 && (
                            <Avatars
                                userIds={memberIds}
                                totalUsers={memberCount}
                                size='sm'
                            />
                        )}
                        {memberCount !== undefined && (
                            <Button
                                emphasis='quaternary'
                                size='small'
                                onClick={openMembers}
                            >
                                <FormattedMessage
                                    id='space_view.members'
                                    defaultMessage='{count, plural, one {# member} other {# members}}'
                                    values={{count: memberCount}}
                                />
                            </Button>
                        )}
                    </div>
                )}
            </div>
        </div>
    );
}
