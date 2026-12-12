// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import ModalController from 'components/modal_controller';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import FilesFilterMenu from './files_filter_menu';

const fileTypes = ['All file types', 'Documents', 'Spreadsheets', 'Presentations', 'Code', 'Images', 'Audio', 'Videos'];

function renderMenu(selectedFilter = 'all', onFilter = jest.fn()) {
    renderWithContext(
        <FilesFilterMenu
            selectedFilter={selectedFilter}
            onFilter={onFilter}
        />,
    );
    return {onFilter, trigger: screen.getByRole('button', {name: /^Filter/})};
}

describe('components/search_results/FilesFilterMenu', () => {
    test('exposes each file type as a radio item with only the selected one checked', async () => {
        const {trigger} = renderMenu('images');

        await userEvent.click(trigger);

        expect(screen.getByRole('menu', {name: 'file menu'})).toBeInTheDocument();
        const items = screen.getAllByRole('menuitemradio');
        expect(items.map((item) => item.textContent)).toEqual(fileTypes);

        const checked = screen.getByRole('menuitemradio', {checked: true});
        expect(checked).toHaveAccessibleName('Images');
        expect(checked.querySelector('svg')).toBeInTheDocument();
        for (const item of items.filter((i) => i !== checked)) {
            expect(item).toHaveAttribute('aria-checked', 'false');
            expect(item.querySelector('svg')).not.toBeInTheDocument();
        }
    });

    test.each([
        {name: 'Documents', filter: 'documents'},
        {name: 'Videos', filter: 'video'},
        {name: 'All file types', filter: 'all'},
    ])('selecting $name calls onFilter with $filter and closes the menu', async ({name, filter}) => {
        const {trigger, onFilter} = renderMenu('code');

        await userEvent.click(trigger);
        await userEvent.click(screen.getByRole('menuitemradio', {name}));

        expect(onFilter).toHaveBeenCalledTimes(1);
        expect(onFilter).toHaveBeenCalledWith(filter);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
    });

    test('is keyboard operable and Escape returns focus to the trigger', async () => {
        const {trigger, onFilter} = renderMenu();

        trigger.focus();
        await userEvent.keyboard('{Enter}');
        expect(screen.getByRole('menuitemradio', {name: 'All file types'})).toHaveFocus();

        await userEvent.keyboard('{ArrowDown}{ArrowDown}');
        expect(screen.getByRole('menuitemradio', {name: 'Spreadsheets'})).toHaveFocus();

        await userEvent.keyboard('{Escape}');
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        expect(trigger).toHaveFocus();
        expect(onFilter).not.toHaveBeenCalled();
    });

    test.each([
        {selectedFilter: 'all', shown: false},
        {selectedFilter: 'audio', shown: true},
    ])('shows the active-filter badge on the trigger: $selectedFilter -> $shown', ({selectedFilter, shown}) => {
        const {trigger} = renderMenu(selectedFilter);

        expect(trigger).toHaveAttribute('aria-haspopup', 'true');
        expect(Boolean(trigger.querySelector('[class*="icon-button__unread-badge"]'))).toBe(shown);
    });

    test.each([
        {selectedFilter: 'all', name: 'Filter'},
        {selectedFilter: 'images', name: 'Filter: Images'},
        {selectedFilter: 'video', name: 'Filter: Videos'},
    ])('names the closed trigger after the selected type: $selectedFilter -> $name', ({selectedFilter, name}) => {
        const {trigger} = renderMenu(selectedFilter);

        expect(trigger).toHaveAccessibleName(name);
        expect(trigger).not.toHaveAttribute('aria-pressed');
    });

    test('in mobile view, selecting a type with Enter calls onFilter once and closes the menu', async () => {
        const onFilter = jest.fn();
        renderWithContext(
            <>
                <FilesFilterMenu
                    selectedFilter='all'
                    onFilter={onFilter}
                />
                <ModalController/>
            </>,
            {views: {browser: {windowSize: WindowSizes.MOBILE_VIEW}}},
        );

        await userEvent.click(screen.getByRole('button', {name: 'Filter'}));
        expect(document.querySelector('.modal-dialog.menuModal')).toBeVisible();

        screen.getByRole('menuitemradio', {name: 'Images'}).focus();
        await userEvent.keyboard('{Enter}');

        expect(onFilter).toHaveBeenCalledTimes(1);
        expect(onFilter).toHaveBeenCalledWith('images');
        expect(document.querySelector('.modal-dialog.menuModal')).toBeNull();
    });
});
