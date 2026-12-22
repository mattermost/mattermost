// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import JoinChannelRejectedModal from './join_channel_rejected_modal';

describe('components/JoinChannelRejectedModal', () => {
    test('explains why the join failed and offers only an Okay button', () => {
        renderWithContext(
            <JoinChannelRejectedModal onExited={jest.fn()}/>,
        );

        expect(screen.getByText('Unable to join channel')).toBeVisible();
        expect(screen.getByText('Channel access is restricted by user attribute values. Only users with the matching attribute values can join the channel.')).toBeVisible();
        expect(screen.getByRole('button', {name: 'Okay'})).toBeVisible();
        expect(screen.queryByRole('button', {name: 'Cancel'})).not.toBeInTheDocument();
    });

    test('closes when Okay is clicked', async () => {
        const onExited = jest.fn();
        renderWithContext(
            <JoinChannelRejectedModal onExited={onExited}/>,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Okay'}));

        await waitFor(() => {
            expect(onExited).toHaveBeenCalledTimes(1);
        });
    });

    test('closes when the Close button is clicked', async () => {
        const onExited = jest.fn();
        renderWithContext(
            <JoinChannelRejectedModal onExited={onExited}/>,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Close'}));

        await waitFor(() => {
            expect(onExited).toHaveBeenCalledTimes(1);
        });
    });

    test('is a dialog named by its title', () => {
        renderWithContext(
            <JoinChannelRejectedModal onExited={jest.fn()}/>,
        );

        expect(screen.getByRole('dialog', {name: 'Unable to join channel'})).toBeVisible();
    });
});
