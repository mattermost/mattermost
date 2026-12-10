// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {screen, userEvent, renderWithContext, within} from 'tests/react_testing_utils';

import SubMenuItem from './submenu_item';

jest.mock('../is_mobile_view_hack', () => ({
    isMobile: jest.fn(() => false),
}));

describe('components/widgets/menu/menu_items/submenu_item', () => {
    test('test subMenu click triggers action', async () => {
        const action1 = jest.fn();
        const action2 = jest.fn();
        const action3 = jest.fn();

        renderWithContext(
            <SubMenuItem
                key={'_pluginmenuitem'}
                id={'Z'}
                text={'test'}
                subMenu={[
                    {
                        id: 'A',
                        text: 'Test A',
                        action: action2,
                        direction: 'left',
                    },
                    {
                        id: 'B',
                        text: 'Test B',
                        action: action3,
                        direction: 'left',
                    },
                ]}
                action={action1}
                root={true}
            />,
        );

        await userEvent.click(screen.getByText('test'));
        expect(action1).toHaveBeenCalledTimes(1);

        await userEvent.click(screen.getByText('Test A'));
        expect(action2).toHaveBeenCalledTimes(1);

        await userEvent.click(screen.getByText('Test B'));
        expect(action3).toHaveBeenCalledTimes(1);

        // Confirm that the parent's action wasn't called again when clicking on a child item
        expect(action1).toHaveBeenCalledTimes(1);
    });

    describe('submenu accessibility', () => {
        const renderSubMenu = (rootAction?: jest.Mock, direction?: 'left' | 'right') => {
            const actionA = jest.fn();
            const actionB = jest.fn();

            renderWithContext(
                <ul role='menu'>
                    <SubMenuItem
                        id='root'
                        text='Submenu Example'
                        subMenu={[
                            {id: 'A', text: 'First Item', action: actionA},
                            {id: 'B', text: 'Second Item', action: actionB},
                        ]}
                        action={rootAction}
                        root={true}
                        direction={direction}
                    />
                </ul>,
            );

            const rootButton = screen.getByRole('button', {name: /Submenu Example/});
            const [firstItem, secondItem] = within(document.getElementById('root_submenu')!).getAllByRole('button', {hidden: true});

            return {actionA, actionB, rootButton, firstItem, secondItem};
        };

        test('renders the submenu items as menu items of a menu with no extra tab stops', () => {
            renderSubMenu();

            const subMenu = document.getElementById('root_submenu')!;
            expect(subMenu).toHaveAttribute('role', 'menu');

            const items = within(subMenu).getAllByRole('menuitem', {hidden: true});
            expect(items.map((item) => item.textContent)).toEqual(['First Item', 'Second Item']);
            items.forEach((item) => expect(item.parentElement).toBe(subMenu));

            const tabStops = Array.from(subMenu.querySelectorAll('[tabindex]')).filter((el) => el.getAttribute('tabindex') !== '-1');
            expect(tabStops).toEqual(items.map((item) => item.firstElementChild));
            tabStops.forEach((el) => {
                expect(el).toHaveAttribute('role', 'button');
                expect(el).toHaveAttribute('tabindex', '0');
            });
        });

        test('opens with the arrow key, moves between items, and returns focus to the parent', async () => {
            const {rootButton, firstItem, secondItem} = renderSubMenu();

            rootButton.focus();
            await userEvent.keyboard('{ArrowLeft}');
            expect(screen.getByRole('menuitem', {name: /Submenu Example/})).toHaveAttribute('aria-expanded', 'true');
            expect(firstItem).toHaveFocus();

            await userEvent.keyboard('{ArrowDown}');
            expect(secondItem).toHaveFocus();

            await userEvent.keyboard('{ArrowDown}');
            expect(firstItem).toHaveFocus();

            await userEvent.keyboard('{ArrowUp}');
            expect(secondItem).toHaveFocus();

            await userEvent.keyboard('{ArrowRight}');
            expect(rootButton).toHaveFocus();
            expect(screen.getByRole('menuitem', {name: /Submenu Example/})).toHaveAttribute('aria-expanded', 'false');
        });

        test('opens with ArrowRight and closes with ArrowLeft when the submenu opens to the right', async () => {
            const {rootButton, firstItem} = renderSubMenu(undefined, 'right');

            rootButton.focus();
            await userEvent.keyboard('{ArrowLeft}');
            expect(firstItem).not.toHaveFocus();

            await userEvent.keyboard('{ArrowRight}');
            expect(screen.getByRole('menuitem', {name: /Submenu Example/})).toHaveAttribute('aria-expanded', 'true');
            expect(firstItem).toHaveFocus();

            await userEvent.keyboard('{ArrowLeft}');
            expect(rootButton).toHaveFocus();
            expect(screen.getByRole('menuitem', {name: /Submenu Example/})).toHaveAttribute('aria-expanded', 'false');
        });

        test.each([
            ['Enter', '{Enter}'],
            ['Space', ' '],
        ])('%s runs only the focused submenu item action', async (_, key) => {
            const rootAction = jest.fn();
            const {actionA, actionB, rootButton, secondItem} = renderSubMenu(rootAction);

            rootButton.focus();
            await userEvent.keyboard('{ArrowLeft}{ArrowDown}');
            expect(secondItem).toHaveFocus();

            await userEvent.keyboard(key);
            expect(actionB).toHaveBeenCalledTimes(1);
            expect(actionA).not.toHaveBeenCalled();
            expect(rootAction).not.toHaveBeenCalled();
        });

        test('Enter opens the submenu when the parent item has no action', async () => {
            const {rootButton, firstItem} = renderSubMenu();

            rootButton.focus();
            await userEvent.keyboard('{Enter}');
            expect(firstItem).toHaveFocus();
        });
    });
});
