// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ErrorTypes} from 'mattermost-redux/action_types';

import mockStore from 'tests/test_store';

import {notifySaveFailed} from './index';

describe('notifySaveFailed', () => {
    const state = {entities: {users: {currentUserId: 'user1'}}};

    it('shows the translated message in the announcement bar', () => {
        const store = mockStore(state);

        store.dispatch(notifySaveFailed('user1'));

        expect(store.getActions()).toEqual([expect.objectContaining({
            type: ErrorTypes.LOG_ERROR,
            displayable: true,
            error: expect.objectContaining({message: 'Could not save your theme settings. Try again.'}),
        })]);
    });

    it('does nothing after the account changed', () => {
        const store = mockStore(state);

        store.dispatch(notifySaveFailed('user2'));

        expect(store.getActions()).toEqual([]);
    });
});
