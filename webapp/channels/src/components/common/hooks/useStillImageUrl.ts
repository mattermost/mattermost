// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import {getCachedStillImageUrl, loadStillImageUrl} from 'utils/still_image';

export type StillImage =
    | {status: 'off'} |
    {status: 'loading'} |
    {status: 'ready'; url: string} |
    {status: 'failed'};

/**
 * Returns a still copy of the first frame of the image at src, so that an animated image can be shown
 * without moving. Nothing is loaded while enabled is false.
 */
export default function useStillImageUrl(src: string, enabled: boolean): StillImage {
    const [loaded, setLoaded] = useState<{src: string; url: string | null}>();

    useEffect(() => {
        if (!enabled || !src || getCachedStillImageUrl(src) !== undefined) {
            return undefined;
        }

        // Drop the result if src changes before the still image is ready.
        let isCurrentRequest = true;
        loadStillImageUrl(src).then((url) => {
            if (isCurrentRequest) {
                setLoaded({src, url});
            }
        });

        return () => {
            isCurrentRequest = false;
        };
    }, [src, enabled]);

    if (!enabled || !src) {
        return {status: 'off'};
    }

    const url = loaded?.src === src ? loaded.url : getCachedStillImageUrl(src);

    // Keep a cached still image here too, so that the image stays when the cache drops it later.
    if (url !== undefined && loaded?.src !== src) {
        setLoaded({src, url});
    }

    if (url === undefined) {
        return {status: 'loading'};
    }

    return url ? {status: 'ready', url} : {status: 'failed'};
}
