// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {autocompleteUsersInTeam} from 'actions/user_actions';

import {act, renderHookWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';

import {useSearchSuggestions} from './hooks';

jest.mock('actions/user_actions', () => ({
    autocompleteUsersInTeam: jest.fn(() => () => Promise.resolve({users: []})),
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
});
