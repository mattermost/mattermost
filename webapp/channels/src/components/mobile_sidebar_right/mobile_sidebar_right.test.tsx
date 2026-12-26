// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {openMenu} from 'actions/views/rhs';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import MobileSidebarRight from './index';

jest.mock('./mobile_sidebar_right_items', () => () => <button>{'Recent Mentions'}</button>);

describe('components/mobile_sidebar_right', () => {
    const userId = 'user_id';
    const initialState = {
        entities: {
            users: {
                currentUserId: userId,
                profiles: {[userId]: {id: userId, username: 'username'}},
            },
        },
        views: {rhs: {isMenuOpen: false}},
    };

    async function renderAndOpenFromTrigger() {
        const result = renderWithContext(
            <>
                <button>{'Toggle right sidebar'}</button>
                <MobileSidebarRight/>
            </>,
            initialState,
        );
        const trigger = screen.getByRole('button', {name: 'Toggle right sidebar'});
        trigger.focus();

        await act(async () => {
            result.store.dispatch(openMenu());
        });

        const menu = screen.getByRole('dialog', {name: 'Mobile menu'});
        expect(menu).toHaveFocus();

        return {...result, trigger, menu};
    }

    test('closes on Escape and returns focus to the opener', async () => {
        const {store, trigger, menu} = await renderAndOpenFromTrigger();

        await userEvent.keyboard('{Escape}');

        expect(store.getState().views.rhs.isMenuOpen).toBe(false);
        expect(menu).not.toHaveClass('move--left');
        expect(trigger).toHaveFocus();
    });

    test('closes from a labelled Close button and returns focus to the opener', async () => {
        const {store, trigger} = await renderAndOpenFromTrigger();

        await userEvent.click(screen.getByRole('button', {name: 'Close'}));

        expect(store.getState().views.rhs.isMenuOpen).toBe(false);
        expect(trigger).toHaveFocus();
    });

    test('leaves the menu open when an inner control already handled Escape', async () => {
        const {store} = await renderAndOpenFromTrigger();
        const item = screen.getByRole('button', {name: 'Recent Mentions'});
        item.addEventListener('keydown', (e) => e.preventDefault());
        item.focus();

        await userEvent.keyboard('{Escape}');

        expect(store.getState().views.rhs.isMenuOpen).toBe(true);
    });
});
