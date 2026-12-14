// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import {autocompleteChannelsForSearchInTeam} from 'actions/channel_actions';
import {autocompleteUsersInTeam} from 'actions/user_actions';

import {flattenItems, flattenTerms} from 'components/suggestion/suggestion_results';

import {act, renderHookWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import {useSearchSuggestions} from './hooks';

jest.mock('actions/user_actions', () => ({
    autocompleteUsersInTeam: jest.fn(() => () => Promise.resolve({users: []})),
    loadProfilesForGroupChannels: jest.fn(() => () => Promise.resolve({data: true})),
}));

jest.mock('actions/channel_actions', () => ({
    autocompleteChannelsForSearchInTeam: jest.fn(() => () => Promise.resolve({data: []})),
}));

type HookProps = {searchTerms: string; caretPosition: number};

describe('useSearchSuggestions', () => {
    beforeEach(() => {
        jest.useFakeTimers();
        jest.mocked(autocompleteUsersInTeam).mockClear();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    function renderSuggestions(initialProps: HookProps) {
        let props = initialProps;
        const result = renderHookWithContext(() => useSearchSuggestions('', props.searchTerms, 'team1', props.caretPosition, () => props.caretPosition));

        return {
            ...result,
            rerender: (nextProps: HookProps) => {
                props = nextProps;
                result.rerender();
            },
        };
    }

    test('should not search the server for text replaced before typing paused', async () => {
        const {rerender} = renderSuggestions({searchTerms: 'from:jo', caretPosition: 7});

        rerender({searchTerms: 'meeting', caretPosition: 7});
        await act(async () => {
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        });

        expect(autocompleteUsersInTeam).not.toHaveBeenCalled();
    });

    test('should not search the server after unmounting', async () => {
        const {unmount} = renderSuggestions({searchTerms: 'from:jo', caretPosition: 7});

        unmount();
        await act(async () => {
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        });

        expect(autocompleteUsersInTeam).not.toHaveBeenCalled();
    });

    test('should search the server once typing pauses', async () => {
        renderSuggestions({searchTerms: 'from:jo', caretPosition: 7});

        await act(async () => {
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        });

        expect(autocompleteUsersInTeam).toHaveBeenCalledWith('jo', 'team1');
    });

    test('should keep showing the users the last search found that still match while the next search waits', async () => {
        const john = TestHelper.getUserMock({id: 'john', username: 'john'});
        const joan = TestHelper.getUserMock({id: 'joan', username: 'joan'});
        jest.mocked(autocompleteUsersInTeam).mockImplementationOnce(() => () => Promise.resolve({users: [john, joan]}) as any);

        const {result, rerender} = renderSuggestions({searchTerms: 'from:jo', caretPosition: 7});
        await act(async () => {
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        });
        expect(flattenTerms(result.current)).toEqual(['john', 'joan']);

        rerender({searchTerms: 'from:joh', caretPosition: 8});
        expect(flattenTerms(result.current)).toEqual(['john']);
    });

    test('should keep showing the channels the last search found that still match while the next search waits', async () => {
        const townHall = TestHelper.getChannelMock({id: 'town-hall', name: 'town-hall', display_name: 'Town Hall', type: 'O'});
        const tower = TestHelper.getChannelMock({id: 'tower', name: 'tower', display_name: 'Tower', type: 'O'});
        jest.mocked(autocompleteChannelsForSearchInTeam).mockImplementationOnce((term, teamId, success?: (channels: Channel[]) => void) => () => {
            success?.([townHall, tower]);
            return Promise.resolve({data: true}) as any;
        });

        const {result, rerender} = renderSuggestions({searchTerms: 'in:tow', caretPosition: 6});
        await act(async () => {
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        });
        expect(flattenItems(result.current)).toEqual([tower, townHall]);

        rerender({searchTerms: 'in:town', caretPosition: 7});
        expect(flattenItems(result.current)).toEqual([townHall]);
    });
});
