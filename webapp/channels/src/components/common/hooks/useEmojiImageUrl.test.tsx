// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PreferencesType} from '@mattermost/types/preferences';

import {Client4} from 'mattermost-redux/client';

import {act, renderHookWithContext, waitFor} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';
import {FAILED_STILL_IMAGE_RETRY_DELAY, getCachedStillImageUrl, loadStillImageUrl} from 'utils/still_image';

import useEmojiImageUrl, {EMPTY_EMOJI_IMAGE_URL} from './useEmojiImageUrl';

jest.mock('utils/still_image', () => ({
    FAILED_STILL_IMAGE_RETRY_DELAY: 60000,
    getCachedStillImageUrl: jest.fn(),
    loadStillImageUrl: jest.fn(),
}));

const STILL_IMAGE_URL = 'data:image/png;base64,still';

function getState(autoplay?: string) {
    const myPreferences: PreferencesType = {};
    if (autoplay !== undefined) {
        myPreferences[`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.AUTOPLAY_GIFS_AND_EMOJIS}`] = {
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.AUTOPLAY_GIFS_AND_EMOJIS,
            user_id: 'user_id',
            value: autoplay,
        };
    }

    return {
        entities: {
            preferences: {myPreferences},
        },
    };
}

describe('useEmojiImageUrl', () => {
    const customEmojiUrl = Client4.getEmojiRoute('emoji_id') + '/image';
    const systemEmojiUrl = Client4.getSystemEmojiImageUrl('1f600');

    beforeEach(() => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(undefined);
        jest.mocked(loadStillImageUrl).mockResolvedValue(STILL_IMAGE_URL);
    });

    test('should return the animated image when autoplay is on by default', () => {
        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState());

        expect(result.current).toBe(customEmojiUrl);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should return a system emoji as it is when autoplay is off', () => {
        const {result} = renderHookWithContext(() => useEmojiImageUrl(systemEmojiUrl), getState('false'));

        expect(result.current).toBe(systemEmojiUrl);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should return a still image of a custom emoji when autoplay is off', async () => {
        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));

        // The emoji keeps its space but shows nothing until the still image is ready.
        expect(result.current).toBe(EMPTY_EMOJI_IMAGE_URL);
        expect(loadStillImageUrl).toHaveBeenCalledWith(customEmojiUrl);

        await act(async () => {
            await Promise.resolve();
        });
        expect(result.current).toBe(STILL_IMAGE_URL);
    });

    test('should return a cached still image right away', () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));

        expect(result.current).toBe(STILL_IMAGE_URL);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should keep a cached still image when the cache drops it later', () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);

        const {result, rerender} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));
        expect(result.current).toBe(STILL_IMAGE_URL);

        jest.mocked(getCachedStillImageUrl).mockReturnValue(undefined);
        rerender();

        expect(result.current).toBe(STILL_IMAGE_URL);
    });

    test('should try a failed still image again while the emoji stays on screen', async () => {
        jest.useFakeTimers();
        jest.mocked(loadStillImageUrl).mockResolvedValueOnce(null).mockResolvedValueOnce(STILL_IMAGE_URL);

        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));
        await act(async () => {
            await Promise.resolve();
        });
        expect(result.current).toBe(customEmojiUrl);

        await act(async () => {
            jest.advanceTimersByTime(FAILED_STILL_IMAGE_RETRY_DELAY);
            await Promise.resolve();
        });

        expect(loadStillImageUrl).toHaveBeenCalledTimes(2);
        expect(result.current).toBe(STILL_IMAGE_URL);

        jest.useRealTimers();
    });

    test('should use a still image that another component made after a failure here', async () => {
        jest.mocked(loadStillImageUrl).mockResolvedValue(null);

        const {result, rerender} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));
        await waitFor(() => expect(result.current).toBe(customEmojiUrl));

        jest.mocked(getCachedStillImageUrl).mockReturnValue(STILL_IMAGE_URL);
        rerender();

        expect(result.current).toBe(STILL_IMAGE_URL);
    });

    test('should use a still image that another component cached between the render and the effect', () => {
        // The render sees an empty cache. The effect then finds the still image.
        jest.mocked(getCachedStillImageUrl).mockReturnValueOnce(undefined).mockReturnValue(STILL_IMAGE_URL);

        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));

        expect(result.current).toBe(STILL_IMAGE_URL);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should use a failure that another component cached between the render and the effect', () => {
        // The render sees an empty cache. The effect then finds the failure.
        jest.mocked(getCachedStillImageUrl).mockReturnValueOnce(undefined).mockReturnValue(null);

        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));

        expect(result.current).toBe(customEmojiUrl);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should keep a cached failure until the retry runs, even when the cache drops it before that', () => {
        jest.mocked(getCachedStillImageUrl).mockReturnValue(null);

        const {result, rerender} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));
        expect(result.current).toBe(customEmojiUrl);

        jest.mocked(getCachedStillImageUrl).mockReturnValue(undefined);
        rerender();

        // The fallback stays instead of the empty placeholder, and no request starts before the retry.
        expect(result.current).toBe(customEmojiUrl);
        expect(loadStillImageUrl).not.toHaveBeenCalled();
    });

    test('should return the original image when no still image can be made', async () => {
        jest.mocked(loadStillImageUrl).mockResolvedValue(null);

        const {result} = renderHookWithContext(() => useEmojiImageUrl(customEmojiUrl), getState('false'));

        await waitFor(() => expect(result.current).toBe(customEmojiUrl));
    });
});
