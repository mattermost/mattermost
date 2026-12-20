// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallMenuRows} from './call_menu_items';
import {makeRows} from './call_menu_test_helpers';
import {CallMenuWithSplitIconButton} from './call_menu_with_split_icon_button';

type Options = {
    label?: string;
    onCall?: () => void;
    inCall?: boolean;
    disabled?: boolean;
    connecting?: boolean;
    startUnavailableReason?: string;
};

const splitIconButton = (rows: CallMenuRows, opts: Options = {}) => (
    <CallMenuWithSplitIconButton
        menuId='startCallMenu'
        buttonId='startCallMenuButton'
        label={opts.label ?? 'Start call'}
        onCall={opts.onCall}
        inCall={opts.inCall ?? false}
        callOngoing={opts.inCall ?? false}
        disabled={opts.disabled}
        connecting={opts.connecting ?? false}
        startUnavailableReason={opts.startUnavailableReason}
        rows={rows}
    />
);

const renderSplitIconButton = (rows: CallMenuRows, opts: Options = {}) => renderWithContext(splitIconButton(rows, opts));

const withSettings = () => makeRows({onOpenCallSettings: jest.fn()});

describe('CallMenuWithSplitIconButton', () => {
    test('starts the call from the phone without opening the menu, and names it in a tooltip', async () => {
        const onCall = jest.fn();
        renderSplitIconButton(withSettings(), {onCall});

        const start = screen.getByRole('button', {name: 'Start call'});
        expect(screen.getByRole('group')).toContainElement(start);
        expect(start).not.toHaveAttribute('aria-pressed');
        expect(start).not.toHaveAttribute('aria-haspopup');

        await userEvent.hover(start);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Start call');

        await userEvent.click(start);
        expect(onCall).toHaveBeenCalledTimes(1);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('shows only the phone, with no chevron, when the menu has nothing to offer', async () => {
        const onCall = jest.fn();
        renderSplitIconButton(makeRows(), {onCall});

        expect(screen.getAllByRole('button')).toHaveLength(1);
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Start call'}));
        expect(onCall).toHaveBeenCalledTimes(1);
    });

    test('reaches each half separately from the keyboard, and the chevron opens the menu', async () => {
        const onCall = jest.fn();
        renderSplitIconButton(withSettings(), {onCall});
        const start = screen.getByRole('button', {name: 'Start call'});
        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).toHaveAttribute('aria-haspopup', 'true');
        expect(options).toHaveAttribute('aria-expanded', 'false');

        start.focus();
        await userEvent.tab();
        expect(options).toHaveFocus();
        await userEvent.keyboard('{Enter}');

        expect(options).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
        expect(onCall).not.toHaveBeenCalled();
    });

    test('in a call, shows the phone pressed and ignoring clicks but focusable, and keeps the chevron opening the menu', async () => {
        renderSplitIconButton(withSettings(), {label: 'In call', inCall: true});

        const button = screen.getByRole('button', {name: 'In call'});
        expect(button).toHaveAttribute('aria-pressed', 'true');
        expect(button).toHaveAttribute('aria-disabled', 'true');
        await userEvent.tab();
        expect(button).toHaveFocus();

        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
    });

    test('in a call with nothing else to offer, shows no chevron', () => {
        renderSplitIconButton(makeRows(), {label: 'In call', inCall: true});

        expect(screen.getByRole('button', {name: 'In call'})).toHaveAttribute('aria-pressed', 'true');
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
    });

    test('while connecting, shows a spinner on the phone, which ignores clicks but stays reachable, and leaves the chevron usable', async () => {
        const onCall = jest.fn();
        renderSplitIconButton(withSettings(), {label: 'Starting call…', connecting: true, onCall});

        const start = screen.getByRole('button', {name: 'Starting call…'});
        expect(start).toHaveAttribute('aria-disabled', 'true');
        expect(start).toHaveAttribute('aria-busy', 'true');
        expect(start.querySelector('[class*="spinner"]')).not.toBeNull();

        await userEvent.tab();
        expect(start).toHaveFocus();
        await userEvent.keyboard('{Enter}');
        expect(onCall).not.toHaveBeenCalled();

        const options = screen.getByRole('button', {name: 'Call options'});
        expect(options).not.toHaveAttribute('aria-disabled');
        expect(options.querySelector('[class*="spinner"]')).toBeNull();
        await userEvent.click(options);
        expect(screen.getByRole('menu', {name: 'Call options'})).toBeInTheDocument();
    });

    test('ignores both halves while disabled, as just after the right-hand sidebar closes', async () => {
        const onCall = jest.fn();
        renderSplitIconButton(withSettings(), {disabled: true, onCall});

        const start = screen.getByRole('button', {name: 'Start call'});
        expect(start).toHaveAttribute('aria-disabled', 'true');
        await userEvent.click(start);
        expect(onCall).not.toHaveBeenCalled();

        const chevron = screen.getByRole('button', {name: 'Call options'});
        expect(chevron).toHaveAttribute('aria-disabled', 'true');
        expect(chevron).toBeEnabled();
        await userEvent.click(chevron);
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('keeps focus on either half when it turns disabled, as when the right-hand sidebar closes from the keyboard', () => {
        const rows = withSettings();
        const onCall = jest.fn();
        const {rerender} = renderSplitIconButton(rows, {onCall});

        for (const name of ['Start call', 'Call options']) {
            rerender(splitIconButton(rows, {onCall}));
            const button = screen.getByRole('button', {name});
            act(() => button.focus());

            rerender(splitIconButton(rows, {onCall, disabled: true}));

            expect(button).toHaveFocus();
            expect(button).toHaveAttribute('aria-disabled', 'true');
        }
    });

    test('keeps focus on the phone when the chevron comes or goes', () => {
        const onCall = jest.fn();
        const {rerender} = renderSplitIconButton(withSettings(), {onCall});
        const button = screen.getByRole('button', {name: 'Start call'});
        act(() => button.focus());

        rerender(splitIconButton(makeRows(), {onCall}));
        expect(screen.queryByRole('button', {name: 'Call options'})).not.toBeInTheDocument();
        expect(button).toHaveFocus();

        rerender(splitIconButton(withSettings(), {onCall}));
        expect(screen.getByRole('button', {name: 'Call options'})).toBeInTheDocument();
        expect(button).toHaveFocus();
    });

    test('keeps focus on the phone when the reason a call can\'t be started comes or goes', () => {
        const rows = withSettings();
        const onCall = jest.fn();
        const {rerender} = renderSplitIconButton(rows, {onCall});
        const button = screen.getByRole('button', {name: 'Start call'});
        act(() => button.focus());

        rerender(splitIconButton(rows, {startUnavailableReason: 'Calls are not available in archived channels.'}));
        expect(button).toHaveFocus();
        expect(button).toHaveAccessibleDescription('Calls are not available in archived channels.');

        rerender(splitIconButton(rows, {onCall}));
        expect(button).toHaveFocus();
    });

    test('explains why a call can\'t be started in the phone\'s tooltip and to screen readers, and leaves the chevron opening the menu', async () => {
        const reason = 'Calls are not available in archived channels.';
        renderSplitIconButton(withSettings(), {startUnavailableReason: reason});

        const button = screen.getByRole('button', {name: 'Start call'});
        expect(button).toHaveAttribute('aria-disabled', 'true');
        expect(button).toHaveAccessibleDescription(reason);

        await userEvent.tab();
        expect(button).toHaveFocus();
        expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);

        await userEvent.click(screen.getByRole('button', {name: 'Call options'}));
        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Call settings']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });
});
