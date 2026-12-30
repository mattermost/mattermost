// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import UserGroupsFilter from './user_groups_filter';

describe('UserGroupsFilter', () => {
    function renderFilter(selectedFilter: string, getGroups = jest.fn()) {
        renderWithContext(
            <UserGroupsFilter
                selectedFilter={selectedFilter}
                getGroups={getGroups}
                onToggle={jest.fn()}
            />,
        );
        return getGroups;
    }

    test.each([
        ['all', 'All Groups'],
        ['my', 'My Groups'],
        ['archived', 'Archived Groups'],
    ])('should expose the filters as radio items with only %s checked', async (filter, label) => {
        renderFilter(filter);

        await userEvent.click(screen.getByRole('button', {name: `Show: ${label}`}));

        expect(screen.getAllByRole('menuitemradio')).toHaveLength(3);
        expect(screen.getAllByRole('menuitemradio', {checked: true})).toEqual([
            screen.getByRole('menuitemradio', {name: label}),
        ]);
    });

    test('should apply the selected filter and close the menu', async () => {
        const getGroups = renderFilter('all');

        await userEvent.click(screen.getByRole('button', {name: 'Show: All Groups'}));
        await userEvent.click(screen.getByRole('menuitemradio', {name: 'Archived Groups'}));

        expect(getGroups).toHaveBeenCalledWith(0, 'archived');
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });
});
