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
    const [applies, setApplies] = useState(false);

    useEffect(() => {
        setApplies(false);
        if (!channelId) {
            return undefined;
        }

        // Drop a response that arrives after the channel changed.
        let current = true;
        dispatch(getChannelParentPermissionPolicies(channelId)).then((result) => {
            if (current) {
                setApplies(Boolean(result.data?.applies));
            }
        });

        return () => {
            current = false;
        };
    }, [channelId, dispatch]);

    return applies;
}
