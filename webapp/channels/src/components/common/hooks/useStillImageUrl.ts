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

        // Another component can fill the cache between the render and this effect, so store what the cache
        // has now. Without that, this component would show loading until something else renders it again.
        const cached = getCachedStillImageUrl(src);
        if (typeof cached === 'string') {
            setLoaded({src, url: cached});
            return undefined;
        }

        // Drop the result if src changes before the still image is ready.
        let isCurrentRequest = true;
        let retryTimeout: NodeJS.Timeout | undefined;
        const retryLater = () => {
            retryTimeout = setTimeout(() => setRetryCount((count) => count + 1), FAILED_STILL_IMAGE_RETRY_DELAY);
        };

        if (cached === null) {
            setLoaded({src, url: null});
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

    // A still image stored here wins, so that it stays when the cache drops it later. A failure stored here
    // doesn't win, so that a still image that another component made later is used. A failure stays until
    // the retry runs, even when it expires from the cache before that.
    const local = loaded?.src === src ? loaded.url : undefined;
    let url = typeof local === 'string' ? local : getCachedStillImageUrl(src);
    if (url === undefined && local === null) {
        // The failure expired from the cache, and the retry is waiting to run.
        url = null;
    }

    if (url !== undefined && local !== url) {
        setLoaded({src, url});
    }

    if (url === undefined) {
        return {status: 'loading'};
    }

    return url ? {status: 'ready', url} : {status: 'failed'};
}
