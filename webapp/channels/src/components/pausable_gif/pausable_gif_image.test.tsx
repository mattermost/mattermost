// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';
import {getCachedStillImageUrl, loadStillImageUrl} from 'utils/still_image';

import PausableGifImage from './pausable_gif_image';
import {TOUCH_PAUSE_BUTTON_TIMEOUT} from './use_pausable_gif';

jest.mock('utils/still_image', () => ({
    getCachedStillImageUrl: jest.fn(),
    loadStillImageUrl: jest.fn(),
}));

const GIF_URL = 'https://example.com/animated.gif';
const STILL_IMAGE_URL = 'data:image/png;base64,still';

function getState(autoplay: string) {
    return {
        entities: {
            preferences: {
                myPreferences: {
                    [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.AUTOPLAY_GIFS_AND_EMOJIS}`]: {
                        category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                        name: Preferences.AUTOPLAY_GIFS_AND_EMOJIS,
                        user_id: 'user_id',
                        value: autoplay,
                    },
                },
            },
        },
    };
}

function mockTouchScreen(isTouchScreen: boolean) {
    window.matchMedia = jest.fn().mockImplementation((query: string) => ({
        matches: isTouchScreen && query === '(hover: none)',
        media: query,
        addEventListener: jest.fn(),
        removeEventListener: jest.fn(),
    }));
}

describe('components/pausable_gif/PausableGifImage', () => {
    const originalMatchMedia = window.matchMedia;

    beforeEach(() => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(undefined);
        jest.mocked(loadStillImageUrl).mockResolvedValue(STILL_IMAGE_URL);
        mockTouchScreen(false);
    });

    afterEach(() => {
        window.matchMedia = originalMatchMedia;
        jest.useRealTimers();
    });

    test('should play the GIF and offer a pause button when autoplay is on', () => {
        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('true'),
        );

        const image = screen.getByRole('img', {name: 'funny cat'});
        expect(image).toHaveAttribute('src', GIF_URL);
        expect(image).toBeVisible();
        expect(screen.getByRole('button', {name: 'Pause GIF'})).toBeInTheDocument();
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should show a still image with a play button when autoplay is off', async () => {
        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('false'),
        );

        const image = screen.getByAltText('funny cat');

        // The animated image is hidden until its still image is ready.
        expect(image).not.toBeVisible();
        expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();

        await waitFor(() => expect(image).toHaveAttribute('src', STILL_IMAGE_URL));
        expect(image).toBeVisible();
    });

    test('should keep the GIF hidden when no still image can be made', async () => {
        jest.mocked(loadStillImageUrl).mockResolvedValue(null);

        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('false'),
        );

        await waitFor(() => expect(loadStillImageUrl).toHaveBeenCalled());
        await act(async () => {
            await Promise.resolve();
        });

        expect(screen.getByAltText('funny cat')).not.toBeVisible();
        expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();
    });

    test('should play and pause the GIF with the button without opening the preview', async () => {
        const onClick = jest.fn();
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
                onClick={onClick}
            />,
            getState('false'),
        );

        const image = screen.getByAltText('funny cat');
        expect(image).toHaveAttribute('src', STILL_IMAGE_URL);

        await userEvent.click(screen.getByRole('button', {name: 'Play GIF'}));
        expect(image).toHaveAttribute('src', GIF_URL);

        await userEvent.click(screen.getByRole('button', {name: 'Pause GIF'}));
        expect(image).toHaveAttribute('src', STILL_IMAGE_URL);

        expect(onClick).not.toHaveBeenCalled();
    });

    test('should open the preview when the image is clicked', async () => {
        const onClick = jest.fn();

        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
                onClick={onClick}
            />,
            getState('true'),
        );

        await userEvent.click(screen.getByAltText('funny cat'));

        expect(onClick).toHaveBeenCalledTimes(1);
    });

    test('should show the pause button for a short time after the first tap on a touch screen', async () => {
        jest.useFakeTimers();
        mockTouchScreen(true);
        const onClick = jest.fn();

        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
                onClick={onClick}
            />,
            getState('true'),
        );

        const user = userEvent.setup({advanceTimers: jest.advanceTimersByTime});
        const image = screen.getByAltText('funny cat');

        await user.click(image);
        expect(onClick).not.toHaveBeenCalled();
        expect(screen.getByRole('button', {name: 'Pause GIF'})).toHaveClass('GifPlayPauseButton--visible');

        // A second tap while the pause button shows opens the preview.
        await user.click(image);
        expect(onClick).toHaveBeenCalledTimes(1);

        act(() => {
            jest.advanceTimersByTime(TOUCH_PAUSE_BUTTON_TIMEOUT);
        });
        expect(screen.getByRole('button', {name: 'Pause GIF'})).not.toHaveClass('GifPlayPauseButton--visible');
    });

    test('should follow the setting when it changes', async () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        const {replaceStoreState} = renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('true'),
        );

        expect(screen.getByAltText('funny cat')).toHaveAttribute('src', GIF_URL);

        replaceStoreState(getState('false'));

        await waitFor(() => expect(screen.getByAltText('funny cat')).toHaveAttribute('src', STILL_IMAGE_URL));
        expect(screen.getByRole('button', {name: 'Play GIF'})).toBeVisible();
    });

    test('should keep keyboard focus on the button after playing and pausing', async () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('false'),
        );

        const playButton = screen.getByRole('button', {name: 'Play GIF'});
        playButton.focus();
        await userEvent.keyboard('{Enter}');

        expect(screen.getByRole('button', {name: 'Pause GIF'})).toHaveFocus();
    });

    test('should not follow a link around the GIF on the tap that shows the pause button', async () => {
        mockTouchScreen(true);
        const onLinkClick = jest.fn((e: React.MouseEvent) => e.defaultPrevented);

        renderWithContext(
            <a
                href='https://example.com'
                onClick={onLinkClick}
            >
                <PausableGifImage
                    src={GIF_URL}
                    alt='funny cat'
                />
            </a>,
            getState('true'),
        );

        const link = screen.getByRole('link');
        const clickEvent = new MouseEvent('click', {bubbles: true, cancelable: true});
        act(() => {
            screen.getByAltText('funny cat').dispatchEvent(clickEvent);
        });

        expect(clickEvent.defaultPrevented).toBe(true);
        expect(onLinkClick).not.toHaveBeenCalled();
        expect(link).toBeInTheDocument();
    });

    test('should start a new GIF from the setting when the source changes', async () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        const {rerender} = renderWithContext(
            <PausableGifImage
                src={GIF_URL}
                alt='funny cat'
            />,
            getState('false'),
        );

        await userEvent.click(screen.getByRole('button', {name: 'Play GIF'}));
        expect(screen.getByAltText('funny cat')).toHaveAttribute('src', GIF_URL);

        rerender(
            <PausableGifImage
                src='https://example.com/other.gif'
                alt='funny cat'
            />,
        );

        expect(screen.getByRole('button', {name: 'Play GIF'})).toBeInTheDocument();
        expect(screen.getByAltText('funny cat')).toHaveAttribute('src', STILL_IMAGE_URL);
    });
});

