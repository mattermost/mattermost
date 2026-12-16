// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallMenuRows} from './call_menu_items';
import {dsnPhone, makeRows} from './call_menu_test_helpers';
import {CallMenuWithIconButton} from './call_menu_with_icon_button';

type Options = {
    label?: string;
    disabled?: boolean;
    connecting?: boolean;
    startUnavailableReason?: string;
};

const iconButton = (rows: CallMenuRows, opts: Options = {}) => (
    <CallMenuWithIconButton
        menuId='profilePopoverStartCallMenu'
        buttonId='startCallButton'
        label={opts.label ?? 'Start call'}
        disabled={opts.disabled}
        connecting={opts.connecting ?? false}
        startUnavailableReason={opts.startUnavailableReason}
        rows={rows}
    />
);

const renderIconButton = (rows: CallMenuRows, opts: Options = {}) => renderWithContext(iconButton(rows, opts));

describe('CallMenuWithIconButton', () => {
    test('opens the menu instead of starting a call', async () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
        renderIconButton(rows);

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(screen.getByRole('menu', {name: 'Start call'})).toBeInTheDocument();
        expect(rows.onStartCall).not.toHaveBeenCalled();
    });

    test('works from the keyboard and returns focus to the button on Escape', async () => {
        renderIconButton(makeRows({onStartCall: jest.fn(), phones: [dsnPhone], onOpenCallSettings: jest.fn()}));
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

    test('while connecting, shows a spinner in place of its icons and ignores clicks, but stays reachable by keyboard', async () => {
        renderIconButton(makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()}), {label: 'Starting call…', connecting: true});

        const button = screen.getByRole('button', {name: 'Starting call…'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button.querySelector('[class*="spinner"]')).not.toBeNull();
        expect(button.querySelector('.CallMenu__chevron')).toBeNull();

        await userEvent.tab();
        expect(button).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        await userEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('ignores clicks while disabled, as just after the right-hand sidebar closes, keeping focus', async () => {
        const rows = makeRows({onStartCall: jest.fn()});
        const {rerender} = renderIconButton(rows);
        const button = screen.getByRole('button', {name: 'Start call'});
        act(() => button.focus());

        rerender(iconButton(rows, {disabled: true}));

        expect(button).toHaveFocus();
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('keeps focus when its menu empties, as when a call can no longer be started', () => {
        const {rerender} = renderIconButton(makeRows({onStartCall: jest.fn()}));
        const button = screen.getByRole('button', {name: 'Start call'});
        act(() => button.focus());

        rerender(iconButton(makeRows(), {startUnavailableReason: 'Calls are not available with a deactivated user.'}));

        expect(button).toHaveFocus();
        expect(button).toHaveAttribute('aria-disabled', 'true');
    });

    test('tells screen readers why a call can\'t be started while its menu still has rows', () => {
        const reason = 'Calls are not available with a deactivated user.';
        renderIconButton(makeRows({onOpenCallSettings: jest.fn()}), {startUnavailableReason: reason});

        expect(screen.getByRole('button', {name: 'Start call'})).toHaveAccessibleDescription(reason);
    });

    test('with nothing to offer, ignores clicks but stays reachable by keyboard', async () => {
        renderIconButton(makeRows());

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');

        await userEvent.tab();
        expect(button).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        await userEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('with nothing to offer, explains why a call can\'t be started on keyboard focus, and to screen readers', async () => {
        const reason = 'Calls are not available with a deactivated user.';
        renderIconButton(makeRows(), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAccessibleDescription(reason);

        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
    });

    test('shows the reason a call can\'t be started as the button\'s tooltip, and the rest of the menu open to it', async () => {
        const reason = 'Calls are not available with a deactivated user.';
        renderIconButton(makeRows({onOpenCallSettings: jest.fn()}), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        await userEvent.click(button);
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
    });
});
