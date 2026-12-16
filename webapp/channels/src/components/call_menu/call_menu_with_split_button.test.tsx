// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallMenuRows} from './call_menu_items';
import {makeRows} from './call_menu_test_helpers';
import {CallMenuWithSplitButton} from './call_menu_with_split_button';

type Options = {
    label?: string;
    disabled?: boolean;
    connecting?: boolean;
    startUnavailableReason?: string;
};

const splitButton = (rows: CallMenuRows, opts: Options = {}) => (
    <CallMenuWithSplitButton
        menuId='startCallMenu'
        buttonId='startCallMenuButton'
        label={opts.label ?? 'Start call'}
        disabled={opts.disabled}
        connecting={opts.connecting ?? false}
        startUnavailableReason={opts.startUnavailableReason}
        rows={rows}
    />
);

const renderSplitButton = (rows: CallMenuRows, opts: Options = {}) => renderWithContext(splitButton(rows, opts));

describe('CallMenuWithSplitButton', () => {
    test('starts the call from the left half without opening the menu', async () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
        renderSplitButton(rows);

        const start = screen.getByRole('button', {name: 'Start call'});
        expect(screen.getByRole('group')).toContainElement(start);
        expect(start).not.toHaveAttribute('aria-pressed');
        await userEvent.click(start);

        expect(rows.onStartCall).toHaveBeenCalledTimes(1);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('joins the call from the left half when there is one to join', async () => {
        const rows = makeRows({onJoinCall: jest.fn()});
        renderSplitButton(rows, {label: 'Join call'});

        await userEvent.click(screen.getByRole('button', {name: 'Join call'}));

        expect(rows.onJoinCall).toHaveBeenCalledTimes(1);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('reaches each half separately from the keyboard, and the chevron opens the menu', async () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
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

    test('in a call, shows the left half pressed and ignoring clicks but focusable, and keeps the chevron opening the menu', async () => {
        renderSplitButton(makeRows({inCall: true, onOpenCallSettings: jest.fn()}), {label: 'In call'});

        const button = screen.getByRole('button', {name: 'In call'});
        expect(button).toHaveAttribute('aria-pressed', 'true');
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.tab();
        expect(button).toHaveFocus();
        await userEvent.click(button);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toBeEnabled();
        await userEvent.click(options);
        expect(screen.getByRole('menuitem', {name: 'In call'})).toBeInTheDocument();
    });

    test('while connecting, shows the spinner on the left half, and both halves ignore clicks but stay reachable by keyboard', async () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
        renderSplitButton(rows, {label: 'Starting call…', connecting: true});

        const start = screen.getByRole('button', {name: 'Starting call…'});
        expect(start).toHaveAttribute('aria-disabled', 'true');
        expect(start).toHaveAttribute('aria-busy', 'true');
        expect(start.querySelector('[class*="spinner"]')).not.toBeNull();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toHaveAttribute('aria-disabled', 'true');
        expect(options.querySelector('[class*="spinner"]')).toBeNull();

        await userEvent.tab();
        expect(start).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        expect(rows.onStartCall).not.toHaveBeenCalled();

        await userEvent.tab();
        expect(options).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        await userEvent.keyboard('{ArrowDown}');
        await userEvent.click(options);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('ignores both halves while disabled, as just after the right-hand sidebar closes', async () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
        renderSplitButton(rows, {disabled: true});

        const start = screen.getByRole('button', {name: 'Start call'});
        expect(start).toHaveAttribute('aria-disabled', 'true');
        await userEvent.click(start);
        expect(rows.onStartCall).not.toHaveBeenCalled();

        const chevron = screen.getByRole('button', {name: 'Call options'});
        expect(chevron).toHaveAttribute('aria-disabled', 'true');
        expect(chevron).toBeEnabled();
        await userEvent.click(chevron);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('keeps focus on either half when it turns disabled, as when the right-hand sidebar closes from the keyboard', () => {
        const rows = makeRows({onStartCall: jest.fn(), onOpenCallSettings: jest.fn()});
        const {rerender} = renderSplitButton(rows);

        for (const name of ['Start call', 'Call options']) {
            rerender(splitButton(rows));
            const button = screen.getByRole('button', {name});
            act(() => button.focus());

            rerender(splitButton(rows, {disabled: true}));

            expect(button).toHaveFocus();
            expect(button).toHaveAttribute('aria-disabled', 'true');
        }
    });

    test('keeps focus on the left half when the reason a call can\'t be started comes or goes', () => {
        const rows = makeRows({onOpenCallSettings: jest.fn()});
        const {rerender} = renderSplitButton(rows);
        const button = screen.getByRole('button', {name: 'Start call'});
        act(() => button.focus());

        rerender(splitButton(rows, {startUnavailableReason: 'Calls are not available in archived channels.'}));
        expect(button).toHaveFocus();
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');

        rerender(splitButton(rows));
        expect(button).toHaveFocus();
    });

    test('makes the chevron ignore clicks, keeping focus, when the menu has nothing to offer', () => {
        renderSplitButton(makeRows());

        expect(screen.getByRole('button', {name: 'Start call'})).toHaveAttribute('aria-disabled', 'true');
        const chevron = screen.getByRole('button', {name: 'Call options'});
        expect(chevron).toHaveAttribute('aria-disabled', 'true');
        expect(chevron).toBeEnabled();
    });

    test('explains why a call can\'t be started when the left half has keyboard focus, and to screen readers', async () => {
        const reason = 'Calls are not available in archived channels.';
        renderSplitButton(makeRows({onOpenCallSettings: jest.fn()}), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription(reason);

        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
    });

    test('explains in the left half\'s tooltip why a call can\'t be started, and leaves the chevron opening the menu', async () => {
        const reason = 'Calls are not available in archived channels.';
        renderSplitButton(makeRows({onOpenCallSettings: jest.fn()}), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        await userEvent.hover(button);
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);

        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });
});
