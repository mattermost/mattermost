// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import type {ImgHTMLAttributes, MouseEvent} from 'react';

import GifPlayPauseButton from './gif_play_pause_button';
import usePausableGif from './use_pausable_gif';

type Props = ImgHTMLAttributes<HTMLImageElement> & {
    src: string;
};

/**
 * An animated GIF with a play and pause button. The parent element must have the
 * GifPlayPauseButton__container class so that the button is placed on top of the image.
 */
export default function PausableGifImage({src, style, alt, onClick, ...props}: Props) {
    const {
        displayedSrc,
        isHidden,
        isPlaying,
        isPauseButtonVisible,
        togglePlaying,
        showPauseButtonOnTap,
    } = usePausableGif(src, true);

    const handleClick = useCallback((e: MouseEvent<HTMLImageElement>) => {
        if (showPauseButtonOnTap()) {
            // The tap only shows the pause button, so it must not also open the preview or follow a link
            // around the image. The next tap does that.
            e.preventDefault();
            e.stopPropagation();
            return;
        }

        onClick?.(e);
    }, [onClick, showPauseButtonOnTap]);

    return (
        <>
            <img
                {...props}
                alt={alt}
                src={displayedSrc}
                style={isHidden ? {...style, visibility: 'hidden'} : style}
                onClick={handleClick}
                data-gif-playing={isPlaying}
            />
            <GifPlayPauseButton
                isPlaying={isPlaying}
                isPauseButtonVisible={isPauseButtonVisible}
                onClick={togglePlaying}
            />
        </>
    );
}
