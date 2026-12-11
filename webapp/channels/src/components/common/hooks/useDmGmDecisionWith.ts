// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {ActionSearchContext} from '@mattermost/types/render_permissions';

import {fetchDmGmDecisionWith} from 'mattermost-redux/actions/render_permissions';
import {needsDmGmDecisionWith} from 'mattermost-redux/selectors/entities/render_permissions';

import type {GlobalState} from 'types/store';

// Fetches the session's decision for a direct and group message action with particular people,
// when its own decision depends on them: channelId for an existing conversation, otherUserIds for a
// conversation not started yet. Pass neither when there is nothing to check. Selectors given the
// same channel or people then read the answer.
export function useDmGmDecisionWith(action: string, channelId?: string, otherUserIds?: string[]) {
    const dispatch = useDispatch();
    const usersKey = otherUserIds?.length ? [...otherUserIds].sort().join(',') : '';

    const needed = useSelector((state: GlobalState) => {
        const context = toContext(channelId, usersKey);
        return Boolean(context) && needsDmGmDecisionWith(state, action, context!);
    });

    useEffect(() => {
        const context = toContext(channelId, usersKey);
        if (needed && context) {
            dispatch(fetchDmGmDecisionWith(action, context));
        }
    }, [dispatch, needed, action, channelId, usersKey]);
}

function toContext(channelId: string | undefined, usersKey: string): ActionSearchContext | undefined {
    if (channelId) {
        return {channel_id: channelId};
    }
    if (usersKey) {
        return {other_user_ids: usersKey.split(',')};
    }
    return undefined;
}
