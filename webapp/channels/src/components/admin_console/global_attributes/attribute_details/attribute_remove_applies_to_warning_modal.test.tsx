// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {waitFor} from '@testing-library/react';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import ConfirmRemoveAppliesToModal from './attribute_remove_applies_to_warning_modal';

import {
    clearAttributeFieldValueCountCache,
    refreshAttributeFieldValueCount,
} from '../value_count_cache';

describe('ConfirmRemoveAppliesToModal', () => {
    beforeEach(() => {
        clearAttributeFieldValueCountCache();
    });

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

    it('opens with warm cached counts enabled, then refreshes', async () => {
        const countSpy = jest.spyOn(Client4, 'getPropertyFieldValueCount').mockImplementation(async (_group, objectType) => {
            if (objectType === 'user') {
                return {count: 3};
            }
            return {count: 0};
        });
        await refreshAttributeFieldValueCount('user', 'user-field');
        await refreshAttributeFieldValueCount('post', 'post-field');

        let resolveUser: (value: {count: number}) => void = () => {};
        let resolvePost: (value: {count: number}) => void = () => {};
        countSpy.mockImplementation((_group, objectType) => {
            if (objectType === 'user') {
                return new Promise((resolve) => {
                    resolveUser = resolve;
                });
            }
            return new Promise((resolve) => {
                resolvePost = resolve;
            });
        });

        renderWithContext(
            <ConfirmRemoveAppliesToModal
                targets={targets}
                onConfirm={jest.fn()}
                onCancel={jest.fn()}
                onExited={jest.fn()}
            />,
        );

        const confirm = screen.getByRole('button', {name: /remove and save/i});
        expect(confirm).toBeEnabled();
        expect(screen.getByText(/permanently delete 3 stored values on Users/i)).toBeInTheDocument();
        expect(screen.getByText(/no stored values were found on Posts when this dialog opened/i)).toBeInTheDocument();

        resolveUser({count: 9});
        resolvePost({count: 1});
        expect(await screen.findByText(/permanently delete 9 stored values on Users/i)).toBeInTheDocument();
        expect(screen.getByText(/permanently delete 1 stored value on Posts/i)).toBeInTheDocument();
        expect(confirm).toBeEnabled();
    });
});
