// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import {
    renderWithContext,
    screen,
    fireEvent,
    act,
    userEvent,
    waitFor,
} from 'tests/react_testing_utils';
import a11yController from 'utils/a11y_controller_instance';

import NewSearch from './new_search';

const mockDispatch = jest.fn();

jest.mock('react-redux', () => ({
    ...jest.requireActual('react-redux') as typeof import('react-redux'),
    useDispatch: () => mockDispatch,
}));

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    ...jest.requireActual('@mattermost/shared/utils/user_agent'),
    isDesktopApp: jest.fn(() => false),
}));

describe('components/new_search/NewSearch', () => {
    test('should open the search box on click search', async () => {
        renderWithContext(<NewSearch/>);
        expect(screen.queryByText('Messages')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Search'));

        expect(screen.getByText('Messages')).toBeInTheDocument();
    });

    test.each([
        ['Enter', '{Enter}'],
        ['Space', ' '],
    ])('should open the search box when pressing %s on the focused search button', async (_, key) => {
        renderWithContext(<NewSearch/>);

        act(() => {
            screen.getByRole('button', {name: 'Search'}).focus();
        });
        await userEvent.keyboard(key);

        expect(screen.getByPlaceholderText('Search messages by keyword')).toHaveFocus();
        expect(screen.getByPlaceholderText('Search messages by keyword')).toHaveValue('');
    });

    test.each([
        ['a printable key', 'a'],
        ['Ctrl+K', '{Control>}k{/Control}'],
        ['an arrow key', '{ArrowDown}'],
    ])('should not open the search box when pressing %s on the focused search button', async (_, key) => {
        renderWithContext(<NewSearch/>);
        const searchButton = screen.getByRole('button', {name: 'Search'});

        act(() => {
            searchButton.focus();
        });
        await userEvent.keyboard(key);

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
        expect(searchButton).toHaveFocus();
    });

    test('should not reopen the search box when pressing Ctrl+K after closing it with Escape', async () => {
        renderWithContext(<NewSearch/>);

        act(() => {
            screen.getByRole('button', {name: 'Search'}).focus();
        });
        await userEvent.keyboard('{Enter}');
        expect(screen.getByText('Messages')).toBeInTheDocument();

        await userEvent.keyboard('{Escape}');
        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Search'})).toHaveFocus();

        await userEvent.keyboard('{Control>}k{/Control}');

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
    });

    describe('region navigation', () => {
        let offsetParentSpy: jest.SpyInstance;

        beforeEach(() => {
            // jsdom doesn't do layout, so the a11y controller would treat every region as hidden
            offsetParentSpy = jest.spyOn(HTMLElement.prototype, 'offsetParent', 'get').mockImplementation(() => document.body);
        });

        afterEach(() => {
            a11yController.cancelNavigation();
            a11yController.resetOriginElement();
            offsetParentSpy.mockRestore();
            jest.mocked(isDesktopApp).mockReturnValue(false);
        });

        const renderWithOtherRegion = () => renderWithContext(
            <div>
                <button
                    className='a11y__region'
                    data-testid='otherRegion'
                >
                    {'Other region'}
                </button>
                <NewSearch/>
            </div>,
        );

        test.each([
            ['Ctrl+F6 in the browser', false, '{Control>}{F6}{/Control}'],
            ['F6 in the desktop app', true, '{F6}'],
        ])('should open the search box when %s reaches it and close it when moving to the next region', async (_, desktopApp, regionNavigationKey) => {
            jest.mocked(isDesktopApp).mockReturnValue(desktopApp);
            renderWithOtherRegion();

            await userEvent.keyboard(regionNavigationKey);
            expect(screen.getByTestId('otherRegion')).toHaveFocus();
            expect(screen.queryByText('Messages')).not.toBeInTheDocument();

            await userEvent.keyboard(regionNavigationKey);
            expect(screen.getByText('Messages')).toBeInTheDocument();
            await waitFor(() => expect(screen.getByPlaceholderText('Search messages by keyword')).toHaveFocus());

            await userEvent.keyboard(regionNavigationKey);
            expect(screen.queryByText('Messages')).not.toBeInTheDocument();
            expect(screen.getByTestId('otherRegion')).toHaveFocus();
        });

        test('should move to the region before the search box with Ctrl+Shift+F6 after Ctrl+F6 opened it', async () => {
            renderWithContext(
                <div>
                    <button
                        className='a11y__region'
                        data-testid='firstRegion'
                    >
                        {'First region'}
                    </button>
                    <button
                        className='a11y__region'
                        data-testid='secondRegion'
                    >
                        {'Second region'}
                    </button>
                    <NewSearch/>
                </div>,
            );

            await userEvent.keyboard('{Control>}{F6}{F6}{F6}{/Control}');
            expect(screen.getByText('Messages')).toBeInTheDocument();
            await waitFor(() => expect(screen.getByPlaceholderText('Search messages by keyword')).toHaveFocus());

            await userEvent.keyboard('{Control>}{Shift>}{F6}{/Shift}{/Control}');

            expect(screen.queryByText('Messages')).not.toBeInTheDocument();
            expect(screen.getByTestId('secondRegion')).toHaveFocus();
        });

        test('should not open the search box when Tab moves focus to it', async () => {
            renderWithOtherRegion();

            act(() => {
                screen.getByTestId('otherRegion').focus();
            });
            await userEvent.tab();

            expect(screen.getByRole('button', {name: 'Search'})).toHaveFocus();
            expect(screen.getByRole('button', {name: 'Search'})).toHaveClass('a11y--active');
            expect(screen.queryByText('Messages')).not.toBeInTheDocument();
        });
    });

    test('should close the search box on click outside the searchbox', async () => {
        renderWithContext(<div><NewSearch/>{'Outside'}</div>);

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Search'));

        expect(screen.getByText('Messages')).toBeInTheDocument();

        await userEvent.click(screen.getByText('Outside'));

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
    });

    test('should close the search box on Esc key is pressed', async () => {
        renderWithContext(<NewSearch/>);

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Search'));

        expect(screen.getByText('Messages')).toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Search messages by keyword'), '{escape}');

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
    });

    test('should close on search after calling dispatch', async () => {
        renderWithContext(<NewSearch/>);

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Search'));

        expect(screen.getByText('Messages')).toBeInTheDocument();

        await userEvent.type(screen.getByPlaceholderText('Search messages by keyword'), '{enter}');

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();
        expect(mockDispatch).toHaveBeenCalledWith({searchType: 'messages', type: 'UPDATE_RHS_SEARCH_TYPE'});
        expect(mockDispatch).toHaveBeenCalledWith({terms: '', type: 'UPDATE_RHS_SEARCH_TERMS'});
        expect(mockDispatch).toHaveBeenCalledWith({teamId: '', type: 'UPDATE_RHS_SEARCH_TEAM'});
        expect(mockDispatch).toHaveBeenCalledTimes(4);
    });

    test('should open the search ctrl+shift+f is press on web app', async () => {
        renderWithContext(<div><NewSearch/>{'Outside'}</div>);

        expect(screen.queryByText('Messages')).not.toBeInTheDocument();

        // Trigger global keyboard shortcut (Ctrl+Shift+F) to open search from any element - fireEvent used because userEvent.keyboard requires element focus
        await act(() => fireEvent.keyDown(
            screen.getByText('Outside'),
            {key: 'f', code: 'KeyF', keyCode: 70, charCode: 70, ctrlKey: true, shiftKey: true},
        ));

        expect(screen.getByText('Messages')).toBeInTheDocument();
    });
});
