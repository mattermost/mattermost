// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserPropertyField} from '@mattermost/types/properties_user';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import SelectType from './user_properties_type_menu';

describe('UserPropertyTypeMenu', () => {
    const baseField: UserPropertyField = {
        id: 'test-id',
        name: 'Test Field',
        type: 'text' as const,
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
            visibility: 'when_set' as const,
            value_type: '',
        },
    };

    const updateField = jest.fn();

    const renderComponent = (field: UserPropertyField = baseField, rankEnabled = false) => {
        return renderWithContext(
            <SelectType
                field={field}
                updateField={updateField}
            />,
            {
                entities: {
                    general: {
                        config: {
                            FeatureFlagPropertyFieldRank: rankEnabled ? 'true' : 'false',
                        },
                    },
                },
            },
        );
    };

    it('renders with correct current type', () => {
        renderComponent();

        // The menu button should show the current type
        expect(screen.getByText('Text')).toBeInTheDocument();
    });

    it('renders legacy text field with no value_type in attrs', () => {
        const legacyField = {
            ...baseField,
            type: 'text' as const,
            attrs: {
                sort_order: 0,
            },
        };

        renderComponent(legacyField as UserPropertyField);

        // The menu button should show the current type
        expect(screen.getByText('Text')).toBeInTheDocument();
    });

    it('disables menu button when field is marked for deletion', () => {
        const deletedField = {
            ...baseField,
            delete_at: 123456789,
        };

        renderComponent(deletedField);

        // Find button and verify it's disabled
        const menuButton = screen.getByTestId('fieldTypeSelectorMenuButton');
        expect(menuButton).toBeDisabled();
    });

    it('disables menu button when the field is linked to a template', () => {
        renderComponent({...baseField, linked_field_id: 'template-field-id'});

        expect(screen.getByTestId('fieldTypeSelectorMenuButton')).toBeDisabled();
    });

    it('changes field type when a new type is selected', async () => {
        renderComponent();

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        // Click to select Phone type
        await userEvent.click(screen.getByText('Phone'));

        // Verify the field was updated with the new type
        expect(updateField).toHaveBeenCalledWith({
            ...baseField,
            type: 'text',
            attrs: {
                ...baseField.attrs,
                value_type: 'phone',
            },
        });
    });

    it('filters options when searching', async () => {
        renderComponent();

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        // Type in the filter input
        const filterInput = screen.getByRole('textbox', {name: 'Attribute type'});
        await userEvent.clear(filterInput);
        await userEvent.type(filterInput, 'multi');

        // Should only see Multi-select now
        expect(screen.getByText('Multi-select')).toBeInTheDocument();
        expect(screen.getAllByRole('menuitemradio')).toHaveLength(1);
    });

    it('disables non-supported options when ldap-linked', async () => {
        renderComponent({...baseField, attrs: {...baseField.attrs, ldap: 'ldapPropName'}});

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        // Non-text should be disabled
        expect(screen.getByRole('menuitemradio', {name: 'Phone'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'URL'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Multi-select'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toHaveAttribute('aria-disabled', 'true');
    });

    it('disables non-supported options when saml-linked', async () => {
        renderComponent({...baseField, attrs: {...baseField.attrs, saml: 'samlPropName'}});

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        // Non-text should be disabled
        expect(screen.getByRole('menuitemradio', {name: 'Phone'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'URL'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Multi-select'})).toHaveAttribute('aria-disabled', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toHaveAttribute('aria-disabled', 'true');
    });

    it('shows check icon for current type', async () => {
        const selectField = {
            ...baseField,
            type: 'select' as const,
            attrs: {
                ...baseField.attrs,
                value_type: '' as const,
            },
        };

        renderComponent(selectField);

        // Open the menu
        await userEvent.click(screen.getByText('Select'));

        // All options should be visible, but Select should have a check
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toHaveAttribute('aria-checked', 'true');
        expect(screen.getByRole('menuitemradio', {name: 'Text'})).toHaveAttribute('aria-checked', 'false');
    });

    it('hides the Rank type when the PropertyFieldRank feature flag is off', async () => {
        renderComponent(baseField, false);

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        // Other types remain available, but Rank is gated out
        expect(screen.getByRole('menuitemradio', {name: 'Select'})).toBeInTheDocument();
        expect(screen.queryByRole('menuitemradio', {name: 'Rank'})).not.toBeInTheDocument();
    });

    it('shows the Rank type when the PropertyFieldRank feature flag is on', async () => {
        renderComponent(baseField, true);

        // Open the menu
        await userEvent.click(screen.getByText('Text'));

        expect(screen.getByRole('menuitemradio', {name: 'Rank'})).toBeInTheDocument();
    });

    it('names a graph field by its own type and locks the menu', () => {
        // A graph field's options form a hierarchy only the API can build, so
        // the type is displayed and never changed here. Without its own
        // descriptor the field would be mislabelled "Text".
        renderComponent({...baseField, type: 'graph'});

        expect(screen.getByText('Hierarchical')).toBeInTheDocument();
        expect(screen.getByTestId('fieldTypeSelectorMenuButton')).toBeDisabled();
    });

    it('never offers Graph as a type to convert to', async () => {
        renderComponent(baseField, true);

        await userEvent.click(screen.getByText('Text'));

        expect(screen.queryByRole('menuitemradio', {name: 'Hierarchical'})).not.toBeInTheDocument();
    });
});
