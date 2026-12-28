// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import {FAILED_STILL_IMAGE_RETRY_DELAY, getCachedStillImageUrl, loadStillImageUrl} from 'utils/still_image';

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

    // Changing this runs the effect again, to try a failed still image once more.
    const [retryCount, setRetryCount] = useState(0);

    useEffect(() => {
        if (!enabled || !src) {
            return undefined;
        }

        const cached = getCachedStillImageUrl(src);
        if (typeof cached === 'string') {
            return undefined;
        }

        // Drop the result if src changes before the still image is ready.
        let isCurrentRequest = true;
        let retryTimeout: NodeJS.Timeout | undefined;
        const retryLater = () => {
            retryTimeout = setTimeout(() => setRetryCount((count) => count + 1), FAILED_STILL_IMAGE_RETRY_DELAY);
        };

        if (cached === null) {
            retryLater();
        } else {
            loadStillImageUrl(src).then((url) => {
                if (!isCurrentRequest) {
                    return;
                }

                setLoaded({src, url});
                if (url === null) {
                    retryLater();
                }
            });
        }

        return () => {
            isCurrentRequest = false;
            clearTimeout(retryTimeout);
        };
    }, [src, enabled, retryCount]);

    if (!enabled || !src) {
        return {status: 'off'};
    }

    // A still image made for this component wins, so that it stays when the cache drops it later. A failure
    // made here doesn't win, so that a still image that another component made later is used.
    const local = loaded?.src === src ? loaded.url : undefined;
    let url = typeof local === 'string' ? local : getCachedStillImageUrl(src);
    if (url === undefined && local === null) {
        // The failure expired from the cache, and the retry is waiting to run.
        url = null;
    }

    if (typeof url === 'string' && local !== url) {
        setLoaded({src, url});
    }

    if (url === undefined) {
        return {status: 'loading'};
    }

    return url ? {status: 'ready', url} : {status: 'failed'};
}
