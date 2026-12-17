// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import Constants from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import SearchUserProvider from './search_user_provider';

describe('SearchUserProvider', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('should search when no team is passed, as SuggestionBox does', async () => {
        const user = TestHelper.getUserMock({id: 'user1', username: 'sysadmin'});
        const search = jest.fn().mockResolvedValue({users: [user]});
        const provider = new SearchUserProvider(search);
        const callback = jest.fn();

        expect((provider.handlePretextChanged as any)('from:', callback)).toBe(true);

        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        await Promise.resolve();
        await Promise.resolve();

        expect(search).toHaveBeenCalledWith('', undefined);
        expect(callback).toHaveBeenCalledTimes(1);
        expect(callback.mock.calls[0][0].groups[0].items).toEqual([user]);
    });
});
