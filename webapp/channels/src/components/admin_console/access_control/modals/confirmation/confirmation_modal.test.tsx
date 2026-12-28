// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import PolicyConfirmationModal from './confirmation_modal';

function renderModal() {
    const onConfirm = jest.fn();

    renderWithContext(
        <PolicyConfirmationModal
            autoAdd={true}
            onExited={jest.fn()}
            onConfirm={onConfirm}
            channelsAffected={2}
        />,
    );

    return {onConfirm};
}

describe('PolicyConfirmationModal', () => {
    test('applies the policy immediately by default', async () => {
        const {onConfirm} = renderModal();

        expect(screen.getByRole('checkbox', {name: 'Enforce policy immediately'})).toBeChecked();
        expect(screen.getByText('Are you sure you want to save and apply the membership policy?')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Apply policy'}));

        expect(onConfirm).toHaveBeenCalledWith(true);
    });

    test('only saves the policy when "Enforce policy immediately" is unchecked', async () => {
        const {onConfirm} = renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: 'Enforce policy immediately'}));

        expect(screen.getByRole('checkbox', {name: 'Enforce policy immediately'})).not.toBeChecked();
        expect(screen.getByText('Are you sure you want to save this membership policy?')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Apply policy'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Save policy'}));

        expect(onConfirm).toHaveBeenCalledWith(false);
    });
});
