// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallMenuRows} from './call_menu_items';
import {dsnPhone, makeRows} from './call_menu_test_helpers';
import {CallMenuWithIconButton} from './call_menu_with_icon_button';

type Options = {
    label?: string;
    disabled?: boolean;
    connecting?: boolean;
    startUnavailableReason?: React.ReactNode;
};

const renderIconButton = (rows: CallMenuRows, opts: Options = {}) => renderWithContext(
    <CallMenuWithIconButton
        menuId='profilePopoverStartCallMenu'
        buttonId='startCallButton'
        label={opts.label ?? 'Start call'}
        disabled={opts.disabled}
        connecting={opts.connecting ?? false}
        startUnavailableReason={opts.startUnavailableReason}
        rows={rows}
    />,
);

describe('CallMenuWithIconButton', () => {
    test('opens the menu instead of starting a call', async () => {
        const rows = makeRows({onStartCall: jest.fn(), showCallSettings: true});
        renderIconButton(rows);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(screen.getByRole('menu', {name: 'Start call'})).toBeInTheDocument();
        expect(rows.onStartCall).not.toHaveBeenCalled();
    });

    test('works from the keyboard and returns focus to the button on Escape', async () => {
        renderIconButton(makeRows({onStartCall: jest.fn(), phones: [dsnPhone], showCallSettings: true}));
        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-haspopup', 'true');
        expect(button).toHaveAttribute('aria-expanded', 'false');

        button.focus();
        await userEvent.keyboard('{Enter}');

        expect(button).toHaveAttribute('aria-expanded', 'true');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: /Call DSN/})).toHaveFocus();
        await userEvent.keyboard('{End}');
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus();
        await userEvent.keyboard('{Home}');
        expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveFocus();

        await userEvent.keyboard('{Escape}');
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        expect(button).toHaveFocus();
    });

    test('while connecting, shows a spinner in place of its icons and ignores clicks', () => {
        renderIconButton(makeRows({onStartCall: jest.fn(), showCallSettings: true}), {label: 'Starting call…', connecting: true});

        const button = screen.getByRole('button', {name: 'Starting call…'});
        expect(button).toBeDisabled();
        expect(button.querySelector('[class*="spinner"]')).not.toBeNull();
        expect(button.querySelector('.CallMenu__chevron')).toBeNull();
        fireEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('is disabled while disabled, as just after the right-hand sidebar closes', () => {
        renderIconButton(makeRows({onStartCall: jest.fn()}), {disabled: true});

        expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();
    });

    test('is disabled when the menu has nothing to offer', () => {
        renderIconButton(makeRows());

        expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();
    });

    test('keeps the reason a call can\'t be started on the button, and the rest of the menu open to it', async () => {
        const reason = 'Calls are not available with a deactivated user.';
        renderIconButton(makeRows({showCallSettings: true}), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAccessibleDescription(reason);
        await userEvent.click(button);
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
    });

    test('gives the button no description while a call can be started', () => {
        renderIconButton(makeRows({onStartCall: jest.fn()}));

        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAccessibleDescription();
    });
});
