// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallMenuRows} from './call_menu_items';
import {makeRows} from './call_menu_test_helpers';
import {CallMenuWithSplitButton} from './call_menu_with_split_button';

type Options = {
    label?: string;
    disabled?: boolean;
    connecting?: boolean;
    startUnavailableReason?: React.ReactNode;
};

const renderSplitButton = (rows: CallMenuRows, opts: Options = {}) => renderWithContext(
    <CallMenuWithSplitButton
        menuId='startCallMenu'
        buttonId='startCallMenuButton'
        label={opts.label ?? 'Start call'}
        disabled={opts.disabled}
        connecting={opts.connecting ?? false}
        startUnavailableReason={opts.startUnavailableReason}
        rows={rows}
    />,
);

describe('CallMenuWithSplitButton', () => {
    test('starts the call from the left half without opening the menu', async () => {
        const rows = makeRows({onStartCall: jest.fn(), showCallSettings: true});
        renderSplitButton(rows);

        expect(screen.getByRole('group')).toContainElement(screen.getByRole('button', {name: 'Start call'}));
        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));

        expect(rows.onStartCall).toHaveBeenCalledTimes(1);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('joins the call from the left half when there is one to join', async () => {
        const rows = makeRows({canJoin: true, onJoinCall: jest.fn()});
        renderSplitButton(rows, {label: 'Join call'});

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));

        expect(rows.onJoinCall).toHaveBeenCalledTimes(1);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('reaches each half separately from the keyboard, and the chevron opens the menu', async () => {
        const rows = makeRows({onStartCall: jest.fn(), showCallSettings: true});
        renderSplitButton(rows);
        const start = screen.getByRole('button', {name: 'Start call'});
        const options = screen.getByRole('button', {name: 'Call options'});
        expect(start).not.toHaveAttribute('aria-haspopup');
        expect(options).toHaveAttribute('aria-haspopup', 'true');
        expect(options).toHaveAttribute('aria-expanded', 'false');

        start.focus();
        await userEvent.tab();
        expect(options).toHaveFocus();
        await userEvent.keyboard('{Enter}');

        expect(options).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
        expect(rows.onStartCall).not.toHaveBeenCalled();
    });

    test('in a call, disables the left half and keeps the chevron opening the menu', async () => {
        renderSplitButton(makeRows({inCall: true, showCallSettings: true}), {label: 'In call'});

        const button = screen.getByRole('button', {name: 'In call'});
        expect(button).toBeDisabled();
        await userEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toBeEnabled();
        await userEvent.click(options);
        expect(screen.getByRole('menuitem', {name: 'In call'})).toBeInTheDocument();
    });

    test('while connecting, shows the spinner on the left half and disables both halves', () => {
        renderSplitButton(makeRows({onStartCall: jest.fn(), showCallSettings: true}), {label: 'Starting call…', connecting: true});

        const start = screen.getByRole('button', {name: 'Starting call…'});
        expect(start).toBeDisabled();
        expect(start.querySelector('[class*="spinner"]')).not.toBeNull();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toBeDisabled();
        expect(options.querySelector('[class*="spinner"]')).toBeNull();
        fireEvent.click(options);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('disables both halves while disabled, as just after the right-hand sidebar closes', () => {
        renderSplitButton(makeRows({onStartCall: jest.fn(), showCallSettings: true}), {disabled: true});

        expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Call options'})).toBeDisabled();
    });

    test('disables the chevron when the menu has nothing to offer', () => {
        renderSplitButton(makeRows());

        expect(screen.getByRole('button', {name: 'Start call'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Call options'})).toBeDisabled();
    });

    test('explains on the left half why a call can\'t be started, and leaves the chevron opening the menu', async () => {
        const reason = 'Calls are not available in archived channels.';
        renderSplitButton(makeRows({showCallSettings: true}), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toBeDisabled();
        expect(button).toHaveAccessibleDescription(reason);
        await userEvent.hover(button.parentElement!);
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        expect(screen.getByRole('button', {name: 'Call options'})).not.toHaveAccessibleDescription();

        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });

    test('gives the left half no description while a call can be started', () => {
        renderSplitButton(makeRows({onStartCall: jest.fn()}));

        expect(screen.getByRole('button', {name: 'Start call'})).not.toHaveAccessibleDescription();
    });
});
