// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback} from 'react';
import {useDispatch, useStore} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {createDirectChannel} from 'mattermost-redux/actions/channels';
import {getMyChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

export default function useDMCallActions(userId: string, dmChannel?: Channel | null) {
    const dispatch = useDispatch();
    const store = useStore<GlobalState>();

    const getDMChannel = useCallback(async () => {
        return dmChannel ?? (await dispatch(createDirectChannel(getCurrentUserId(store.getState()), userId))).data;
    }, [dispatch, store, dmChannel, userId]);

    const startDMCall = useCallback(async (button: CallButtonAction) => {
        const channel = await getDMChannel();
        if (!channel) {
            return;
        }

        button.startCallAction?.(channel, getMyChannelMembership(store.getState(), channel.id));
    }, [store, getDMChannel]);

    return {getDMChannel, startDMCall};
}
