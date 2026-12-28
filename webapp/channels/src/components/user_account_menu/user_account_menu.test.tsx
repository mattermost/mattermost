// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as userActions from 'mattermost-redux/actions/users';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {UserStatuses} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import UserAccountMenu from './index';

describe('UserAccountMenu', () => {
    const user = TestHelper.getUserMock({id: 'user1', username: 'user1'});

    function renderMenu(status: string) {
        return renderWithContext(
            <UserAccountMenu/>,
            {
                entities: {
                    users: {
                        currentUserId: user.id,
                        profiles: {[user.id]: user},
                        statuses: {[user.id]: status},
                    },
                },
            },
        );
    }

    async function openMenu() {
        await userEvent.click(screen.getByRole('button', {name: "User's account menu"}));
        return screen.findByRole('menu');
    }

    test.each([
        [UserStatuses.ONLINE, 'Online'],
        [UserStatuses.AWAY, 'Away'],
        [UserStatuses.DND, /^Do not disturb/],
        [UserStatuses.OFFLINE, 'Offline'],
    ])('should expose the statuses as radio items with only %s checked', async (status, checkedName) => {
        renderMenu(status);
        await openMenu();

        const radios = screen.getAllByRole('menuitemradio');
        expect(radios).toHaveLength(4);

        const checked = screen.getAllByRole('menuitemradio', {checked: true});
        expect(checked).toHaveLength(1);
        expect(checked[0]).toBe(screen.getByRole('menuitemradio', {name: checkedName}));
    });

    test('should expose out of office as the checked radio item when out of office', async () => {
        renderMenu(UserStatuses.OUT_OF_OFFICE);
        await openMenu();

        expect(screen.getByRole('menuitemradio', {name: /^Out of office/, checked: true})).toBeInTheDocument();
        expect(screen.getAllByRole('menuitemradio', {checked: true})).toHaveLength(1);
    });

    test('should set the status and close the menu when a status is selected', async () => {
        const setStatus = jest.spyOn(userActions, 'setStatus').mockImplementation((status) => () => Promise.resolve({data: status}));

        renderMenu(UserStatuses.ONLINE);
        await openMenu();

        await userEvent.click(screen.getByRole('menuitemradio', {name: 'Away'}));

        expect(setStatus).toHaveBeenCalledWith({user_id: user.id, status: UserStatuses.AWAY});
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });
});
