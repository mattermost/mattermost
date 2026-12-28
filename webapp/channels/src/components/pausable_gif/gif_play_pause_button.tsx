// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import type {KeyboardEvent, MouseEvent} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {PauseIcon, PlayIcon} from '@mattermost/compass-icons/components';

import './gif_play_pause_button.scss';

type Props = {
    isPlaying: boolean;

    /*
    * Shows the pause button without hover or focus, for example after a tap on a touch screen
    */
    isPauseButtonVisible?: boolean;

    onClick: (e: MouseEvent<HTMLButtonElement>) => void;
};

/**
 * A button on top of a GIF that plays or pauses it. The play button always shows on a paused GIF. The pause
 * button shows when the user hovers over or focuses the GIF, as described in WCAG technique G152.
 */
export default function GifPlayPauseButton({isPlaying, isPauseButtonVisible = false, onClick}: Props) {
    const {formatMessage} = useIntl();

    // The button sits on top of the image, so a click or key press must not also open the image preview.
    const handleClick = (e: MouseEvent<HTMLButtonElement>) => {
        e.stopPropagation();
        onClick(e);
    };
    const handleKeyDown = (e: KeyboardEvent<HTMLButtonElement>) => {
        if (e.key === 'Enter' || e.key === ' ') {
            e.stopPropagation();
        }
    };

    if (isPlaying) {
        return (
            <button
                type='button'
                className={classNames('GifPlayPauseButton', 'GifPlayPauseButton--pause', {
                    'GifPlayPauseButton--visible': isPauseButtonVisible,
                })}
                aria-label={formatMessage({
                    id: 'gif_play_pause_button.pause',
                    defaultMessage: 'Pause GIF',
                    description: 'Accessible label of the button on top of a playing GIF in a message that pauses it.',
                })}
                data-testid='gifPauseButton'
                onClick={handleClick}
                onKeyDown={handleKeyDown}
            >
                <PauseIcon size={20}/>
            </button>
        );
    }

    return (
        <button
            type='button'
            className='GifPlayPauseButton GifPlayPauseButton--play'
            aria-label={formatMessage({
                id: 'gif_play_pause_button.play',
                defaultMessage: 'Play GIF',
                description: 'Accessible label of the button on top of a paused GIF in a message that plays it.',
            })}
            data-testid='gifPlayButton'
            onClick={handleClick}
            onKeyDown={handleKeyDown}
        >
            <PlayIcon size={20}/>
            <span aria-hidden={true}>
                <FormattedMessage
                    id='gif_play_pause_button.gif'
                    defaultMessage='GIF'
                    description='Short text next to the play icon on a paused GIF in a message. GIF is a file format name.'
                />
            </span>
        </button>
    );
}
