// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';

/**
 * Saves that the current user has seen a tour tip: a preference in `category`, named by the
 * user's id, with the value '1'. Tour tips read it back with `getInt` on the same category.
 */
export default function useMarkTourTipSeen(category: string) {
    const dispatch = useDispatch();
    const currentUserId = useSelector(getCurrentUserId);

    return useCallback(() => {
        dispatch(savePreferences(currentUserId, [{
            user_id: currentUserId,
            category,
            name: currentUserId,
            value: '1',
        }]));
    }, [category, currentUserId, dispatch]);
}
