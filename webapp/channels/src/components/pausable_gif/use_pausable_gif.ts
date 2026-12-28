// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useState} from 'react';
import {useSelector} from 'react-redux';

import {isAutoplayGifsAndEmojisEnabled} from 'selectors/preferences';

import useStillImageUrl from 'components/common/hooks/useStillImageUrl';

// How long the pause button stays visible after a tap on a playing GIF on a touch screen.
export const TOUCH_PAUSE_BUTTON_TIMEOUT = 4000;

export function isTouchScreen() {
    return window.matchMedia?.('(hover: none)').matches ?? false;
}

/**
 * Holds the play and pause state of a GIF. A GIF starts playing when the user's "Autoplay GIFs and
 * animated emojis" setting is on. A paused GIF shows a still image of its first frame.
 */
export default function usePausableGif(src: string, isGif: boolean) {
    const autoplay = useSelector(isAutoplayGifsAndEmojisEnabled);

    const [isPlaying, setIsPlaying] = useState(autoplay);
    const [isPauseButtonVisible, setIsPauseButtonVisible] = useState(false);

    // Start again from the setting when the user changes it or when another GIF is shown in this place.
    const [previous, setPrevious] = useState({autoplay, src});
    if (autoplay !== previous.autoplay || src !== previous.src) {
        setPrevious({autoplay, src});
        setIsPlaying(autoplay);
        setIsPauseButtonVisible(false);
    }

    const stillImage = useStillImageUrl(src, isGif && !isPlaying);

    useEffect(() => {
        if (!isPauseButtonVisible) {
            return undefined;
        }

        const timeout = setTimeout(() => setIsPauseButtonVisible(false), TOUCH_PAUSE_BUTTON_TIMEOUT);
        return () => clearTimeout(timeout);
    }, [isPauseButtonVisible]);

    const togglePlaying = useCallback(() => {
        setIsPlaying((playing) => !playing);
        setIsPauseButtonVisible(false);
    }, []);

    // A touch screen has no hover, so the first tap on a playing GIF shows the pause button instead of opening
    // the preview. Returns true when the tap was used for that.
    const showPauseButtonOnTap = useCallback(() => {
        if (!isGif || !isPlaying || isPauseButtonVisible || !isTouchScreen()) {
            return false;
        }

        setIsPauseButtonVisible(true);
        return true;
    }, [isGif, isPlaying, isPauseButtonVisible]);

    let displayedSrc = src;
    let isHidden = false;
    if (isGif && !isPlaying) {
        if (stillImage.status === 'ready') {
            displayedSrc = stillImage.url;
        } else {
            // Keep the space of the image but don't show it moving while the still image loads, or when the
            // still image can't be made because another site doesn't allow it.
            isHidden = true;
        }
    }

    return {
        displayedSrc,
        isHidden,
        isPlaying,
        isPauseButtonVisible,
        togglePlaying,
        showPauseButtonOnTap,
    };
}
