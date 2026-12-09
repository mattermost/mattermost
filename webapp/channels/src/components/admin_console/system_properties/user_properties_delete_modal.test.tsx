// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserPropertyField} from '@mattermost/types/properties_user';

import {openModal} from 'actions/views/modals';

import {renderHookWithContext, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';
import {getUserPropertyFieldLabel} from 'utils/properties';

import RemoveUserPropertyFieldModal, {useUserPropertyFieldDelete} from './user_properties_delete_modal';

jest.mock('actions/views/modals', () => ({
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));

describe('RemoveUserPropertyFieldModal', () => {
    const onConfirm = jest.fn();
    const onCancel = jest.fn();
    const onExited = jest.fn();

    it('renders with the correct field name', () => {
        renderWithContext(
            <RemoveUserPropertyFieldModal
                name='Test Field'
                onConfirm={onConfirm}
                onCancel={onCancel}
                onExited={onExited}
            />,
        );

        expect(screen.getByText('Delete Test Field attribute')).toBeInTheDocument();
        expect(screen.getByText('Deleting this attribute will remove all user-defined values associated with it.')).toBeInTheDocument();
        expect(screen.getByText('Delete')).toBeInTheDocument();
    });

    it('calls onConfirm when confirm button is clicked', async () => {
        renderWithContext(
            <RemoveUserPropertyFieldModal
                name='Test Field'
                onConfirm={onConfirm}
                onCancel={onCancel}
                onExited={onExited}
            />,
        );

        await userEvent.click(screen.getByText('Delete'));
        expect(onConfirm).toHaveBeenCalledTimes(1);
    });

    it('calls onCancel when cancel button is clicked', async () => {
        renderWithContext(
            <RemoveUserPropertyFieldModal
                name='Test Field'
                onConfirm={onConfirm}
                onCancel={onCancel}
                onExited={onExited}
            />,
        );

        await userEvent.click(screen.getByText('Cancel'));
        expect(onCancel).toHaveBeenCalledTimes(1);
    });
});

describe('useUserPropertyFieldDelete', () => {
    const baseField: UserPropertyField = {
        id: 'test-id',
        name: 'Test Field',
        type: 'text',
        group_id: 'custom_profile_attributes',
        create_at: 1736541716295,
        delete_at: 0,
        update_at: 0,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: '',
        object_type: '',
        attrs: {
            sort_order: 0,
            visibility: 'when_set',
            value_type: '',
        },
    };

    it('calls openModal with correct params when promptDelete is called', () => {
        const {result} = renderHookWithContext(() => useUserPropertyFieldDelete());

        result.current.promptDelete(baseField);

        expect(openModal).toHaveBeenCalledWith({
            modalId: ModalIdentifiers.USER_PROPERTY_FIELD_DELETE,
            dialogType: RemoveUserPropertyFieldModal,
            dialogProps: {
                name: getUserPropertyFieldLabel(baseField),
                onConfirm: expect.any(Function),
                isOrphaned: false,
                sourcePluginId: undefined,
            },
        });
    });

    it('passes display_name as the modal name when set', () => {
        const {result} = renderHookWithContext(() => useUserPropertyFieldDelete());
        const fieldWithDisplayName = {
            ...baseField,
            name: 'department',
            attrs: {...baseField.attrs, display_name: 'Department Head'},
        };

        result.current.promptDelete(fieldWithDisplayName);

        expect(openModal).toHaveBeenCalledWith(
            expect.objectContaining({
                dialogProps: expect.objectContaining({
                    name: 'Department Head',
                }),
            }),
        );
    });

    it('returns a promise that resolves when onConfirm is called', async () => {
        const {result} = renderHookWithContext(() => useUserPropertyFieldDelete());

        // Create a mock implementation that immediately calls the onConfirm callback
        (openModal as jest.Mock).mockImplementationOnce(({dialogProps}) => {
            dialogProps.onConfirm();
            return {type: 'MOCK_OPEN_MODAL'};
        });

        const promise = result.current.promptDelete(baseField);

        await expect(promise).resolves.toBe(true);
    });
});
