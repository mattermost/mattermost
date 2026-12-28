// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {Client4} from 'mattermost-redux/client';

import {isAutoplayGifsAndEmojisEnabled} from 'selectors/preferences';

import useStillImageUrl from './useStillImageUrl';

// A transparent GIF that keeps the space of a custom emoji while its still image is made.
export const EMPTY_EMOJI_IMAGE_URL = 'data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7';

export function isCustomEmojiImageUrl(url: string) {
    return url.startsWith(Client4.getEmojisRoute() + '/');
}

/**
 * Returns the URL to show for an emoji image. When the user turned off "Autoplay GIFs and animated emojis",
 * a custom emoji is shown as a still image of its first frame. System emojis are never animated, so their
 * URL is returned as it is.
 */
export default function useEmojiImageUrl(url: string): string {
    const autoplay = useSelector(isAutoplayGifsAndEmojisEnabled);
    const shouldPause = !autoplay && Boolean(url) && isCustomEmojiImageUrl(url);
    const stillImage = useStillImageUrl(url, shouldPause);

    if (stillImage.status === 'ready') {
        return stillImage.url;
    }

    if (stillImage.status === 'loading') {
        return EMPTY_EMOJI_IMAGE_URL;
    }

    // Custom emojis come from this server, so a still image only fails when the image itself is broken.
    return url;
}
