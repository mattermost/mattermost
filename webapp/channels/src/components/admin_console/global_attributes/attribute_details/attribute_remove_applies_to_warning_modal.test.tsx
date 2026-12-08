// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {waitFor} from '@testing-library/react';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import ConfirmRemoveAppliesToModal from './attribute_remove_applies_to_warning_modal';

describe('ConfirmRemoveAppliesToModal', () => {
    const targets = [
        {resourceType: 'user' as const, fieldId: 'user-field'},
        {resourceType: 'post' as const, fieldId: 'post-field'},
    ];

    it('keeps confirm disabled until each count settles, then names the numbers', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockImplementation(async (_group, objectType) => {
            if (objectType === 'user') {
                return {count: 3};
            }
            return {count: 0};
        });

        const onConfirm = jest.fn();
        renderWithContext(
            <ConfirmRemoveAppliesToModal
                targets={targets}
                onConfirm={onConfirm}
                onCancel={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        const confirm = screen.getByRole('button', {name: /remove and save/i});
        expect(confirm).toBeDisabled();

        expect(await screen.findByText(/permanently delete 3 stored values on Users/i)).toBeInTheDocument();
        expect(screen.getByText(/no stored values were found on Posts when this dialog opened/i)).toBeInTheDocument();
        await waitFor(() => expect(confirm).toBeEnabled());

        await userEvent.click(confirm);
        expect(onConfirm).toHaveBeenCalledTimes(1);
    });

    it('falls back to a generic warning for a count that fails', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockRejectedValue(new Error('nope'));

        renderWithContext(
            <ConfirmRemoveAppliesToModal
                targets={[{resourceType: 'channel', fieldId: 'channel-field'}]}
                onConfirm={jest.fn()}
                onCancel={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        expect(await screen.findByText(/every value stored for this attribute on Channels/i)).toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('button', {name: /remove and save/i})).toBeEnabled());
    });
});
