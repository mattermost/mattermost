// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';
import {useDispatch} from 'react-redux';

import {getChannelParentPermissionPolicies} from 'mattermost-redux/actions/channels';

/**
 * Whether team or system permission policies apply to the channel. False while
 * loading, on error, and when channelId is empty (which skips the request).
 */
export function useParentPermissionPolicies(channelId: string): boolean {
    const dispatch = useDispatch();

    // Keyed by channel so a result never outlives the channel it was fetched for,
    // not even for the render right after channelId changes.
    const [result, setResult] = useState<{channelId: string; applies: boolean}>();

    useEffect(() => {
        if (!channelId) {
            return undefined;
        }

        // Drop a response that arrives after the channel changed.
        let current = true;
        dispatch(getChannelParentPermissionPolicies(channelId)).then(({data}) => {
            if (current) {
                setResult({channelId, applies: Boolean(data?.applies)});
            }
        });

        return () => {
            current = false;
        };
    }, [channelId, dispatch]);

    return Boolean(channelId) && result?.channelId === channelId && result.applies;
}
