// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import Constants from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import SearchChannelProvider from './search_channel_provider';

describe('SearchChannelProvider', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('should search when no team is passed, as SuggestionBox does', async () => {
        const channel = TestHelper.getChannelMock({id: 'off-topic', name: 'off-topic', display_name: 'Off-Topic', type: 'O'});
        const search = jest.fn((term: string, teamId: string, success?: (channels: Channel[]) => void) => success?.([channel]));
        const provider = new SearchChannelProvider(search);
        const callback = jest.fn();

        expect((provider.handlePretextChanged as any)('in:', callback)).toBe(true);

        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        await Promise.resolve();

        expect(search).toHaveBeenCalledWith('', undefined, expect.any(Function));
        expect(callback).toHaveBeenCalledTimes(1);
        expect(callback.mock.calls[0][0].groups[0].items).toEqual([channel]);
    });
});
