// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import Toast from './toast';
import type {Props} from './toast';

describe('components/Toast', () => {
    const baseProps: Props = {
        show: true,
        showActions: true,
        onClickMessage: (
            <FormattedMessage
                id='postlist.toast.scrollToBottom'
                defaultMessage='Jump to recents'
            />
        ),
        width: 1000,
    };

    test('should render the jump action and the close control as buttons', () => {
        renderWithContext(<Toast {...baseProps}><span>{'10 new messages'}</span></Toast>);

        expect(screen.getByRole('button', {name: /Jump to recents/})).toHaveTextContent('10 new messages');
        expect(screen.getByRole('button', {name: 'Close'})).toBeInTheDocument();
    });

    test('should jump with the keyboard', async () => {
        const onClick = jest.fn();
        renderWithContext(
            <Toast
                {...baseProps}
                onClick={onClick}
            >
                <span>{'child'}</span>
            </Toast>,
        );

        await userEvent.tab();
        expect(screen.getByRole('button', {name: /Jump to recents/})).toHaveFocus();

        await userEvent.keyboard('{Enter}');
        expect(onClick).toHaveBeenCalledTimes(1);

        await userEvent.keyboard(' ');
        expect(onClick).toHaveBeenCalledTimes(2);
    });

    test('should dismiss with the keyboard', async () => {
        const onDismiss = jest.fn();
        renderWithContext(
            <Toast
                {...baseProps}
                onDismiss={onDismiss}
            >
                <span>{'child'}</span>
            </Toast>,
        );

        await userEvent.tab();
        await userEvent.tab();
        expect(screen.getByRole('button', {name: 'Close'})).toHaveFocus();

        await userEvent.keyboard('{Enter}');
        expect(onDismiss).toHaveBeenCalledTimes(1);
    });

    test('should not render a jump button without actions', () => {
        renderWithContext(
            <Toast
                {...baseProps}
                showActions={false}
            >
                <span>{'Viewing message history'}</span>
            </Toast>,
        );

        expect(screen.getByText('Viewing message history')).toBeInTheDocument();
        expect(screen.getAllByRole('button')).toEqual([screen.getByRole('button', {name: 'Close'})]);
    });
});
