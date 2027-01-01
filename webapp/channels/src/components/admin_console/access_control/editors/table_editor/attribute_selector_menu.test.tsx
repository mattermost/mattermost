// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserPropertyField} from '@mattermost/types/properties_user';

import {renderWithContext, screen, fireEvent, userEvent} from 'tests/react_testing_utils';

import AttributeSelectorMenu from './attribute_selector_menu';

// Real groups carry UUIDs distinct from their names, and session attributes are
// identified by their `session` object type rather than the group id.
const CPA_GROUP_UUID = 'custom_profile_attributes';
const SESSION_GROUP_UUID = 'session_attributes';

const userField: UserPropertyField = {
    id: 'f1',
    name: 'department',
    type: 'text',
    group_id: CPA_GROUP_UUID,
    target_id: '',
    target_type: '',
    object_type: 'user',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        managed: 'admin',
        display_name: 'Department',
    },
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
};

const ownerManagedField: UserPropertyField = {
    id: 'f3',
    name: 'clearance',
    type: 'text',
    group_id: CPA_GROUP_UUID,
    target_id: '',
    target_type: '',
    object_type: 'user',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        display_name: 'Clearance',
        owners: [{id: 'com.example.plugin', type: 'plugin', scopes: []}],
    },
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
};

const sessionField = {
    id: 'f2',
    name: 'ip_address',
    type: 'text',
    group_id: SESSION_GROUP_UUID,
    target_id: '',
    target_type: 'system',
    object_type: 'session',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        display_name: 'IP address',
        platforms: ['desktop', 'mobile'],
    },
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
} as unknown as UserPropertyField;

const allPlatformsSessionField = {
    ...sessionField,
    id: 'f4',
    name: 'client_type',
    attrs: {
        ...sessionField.attrs,
        display_name: 'Client type',
        platforms: ['desktop', 'mobile', 'browser'],
    },
} as unknown as UserPropertyField;

const boolOptions = [{id: 'true', name: 'true'}, {id: 'false', name: 'false'}];

const makeNativeField = (
    name: string,
    displayName: string,
    type: UserPropertyField['type'],
    operators: string[],
    extraAttrs: Partial<UserPropertyField['attrs']> = {},
): UserPropertyField => ({
    id: `native_user_attribute_${name}`,
    name,
    type,
    group_id: CPA_GROUP_UUID,
    target_id: '',
    target_type: 'system',
    object_type: 'user',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        native: true,
        display_name: displayName,
        operators,
        ...extraAttrs,
    },
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
});

const nativeEmail = makeNativeField('email', 'Email', 'text', ['==', '!=', 'in', 'contains', 'startsWith', 'endsWith']);
const nativeVerified = makeNativeField('verified', 'Email verified', 'select', ['==', '!='], {options: boolOptions});
const nativeIsBot = makeNativeField('isbot', 'Bot account', 'select', ['==', '!='], {options: boolOptions});
const nativeCreateAt = makeNativeField('createat', 'Account created', 'text', ['youngerThanDays']);
const nativeFields = [nativeEmail, nativeVerified, nativeIsBot, nativeCreateAt];

const menuItem = (field: UserPropertyField) => document.getElementById(`attribute-${field.id}`);

describe('AttributeSelectorMenu', () => {
    const baseProps = {
        currentAttribute: '',
        disabled: false,
        onChange: jest.fn(),
        menuId: 'attributeMenu',
        buttonId: 'attributeButton',
        enableUserManagedAttributes: false,
    };

    afterEach(() => {
        jest.clearAllMocks();
    });

    test('renders a Session attributes section with the session option when both groups are present', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[userField, sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.getByText('Session attributes')).toBeInTheDocument();
        expect(screen.getByText('Department')).toBeInTheDocument();
        expect(screen.getByText('IP address')).toBeInTheDocument();
    });

    test('keeps the session option selectable even when user-managed attributes are disabled', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                enableUserManagedAttributes={false}
                availableAttributes={[userField, sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        const sessionItem = document.getElementById('attribute-f2');
        expect(sessionItem).toBeInTheDocument();
        expect(sessionItem).not.toHaveClass('Mui-disabled');
        expect(sessionItem).not.toHaveAttribute('aria-disabled', 'true');

        fireEvent.click(sessionItem as HTMLElement);
        expect(baseProps.onChange).toHaveBeenCalledWith('f2', 'user');
    });

    test('keeps an owner-managed option selectable even when user-managed attributes are disabled', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                enableUserManagedAttributes={false}
                availableAttributes={[ownerManagedField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        const ownerItem = document.getElementById('attribute-f3');
        expect(ownerItem).toBeInTheDocument();
        expect(ownerItem).not.toHaveClass('Mui-disabled');
        expect(ownerItem).not.toHaveAttribute('aria-disabled', 'true');

        fireEvent.click(ownerItem as HTMLElement);
        expect(baseProps.onChange).toHaveBeenCalledWith('f3', 'user');
    });

    test('does not render the Session attributes header when no session attributes are present', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[userField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.queryByText('Session attributes')).not.toBeInTheDocument();
        expect(screen.getByText('Department')).toBeInTheDocument();
    });

    test('applies the search filter across both groups', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[userField, sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        const search = screen.getByRole('textbox');
        fireEvent.change(search, {target: {value: 'ip'}});

        expect(screen.getByText('Session attributes')).toBeInTheDocument();
        expect(screen.getByText('IP address')).toBeInTheDocument();
        expect(screen.queryByText('Department')).not.toBeInTheDocument();
    });

    test('does not render a leading separator when search filters out all user options but keeps a session option', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[userField, sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        const search = screen.getByRole('textbox');
        fireEvent.change(search, {target: {value: 'ip'}});

        expect(document.querySelector('.MuiDivider-root')).not.toBeInTheDocument();
        expect(screen.getByText('Session attributes')).toBeInTheDocument();
        expect(screen.getByText('IP address')).toBeInTheDocument();
        expect(screen.queryByText('Department')).not.toBeInTheDocument();
    });

    test('renders the separator only when both user and session options are present', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[userField, sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(document.querySelector('.MuiDivider-root')).toBeInTheDocument();
    });

    // The button label must live in a dedicated element so the CSS can
    // ellipsis-truncate long attribute names instead of overflowing the
    // Attribute column into the Operator column.
    test('renders the selected attribute label inside a truncatable container', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                currentAttribute='department'
                availableAttributes={[userField]}
            />,
        );

        const label = screen.getByTestId('attributeSelectorMenuButton').querySelector('.field-selector-menu-button__label');
        expect(label).toBeInTheDocument();
        expect(label).toHaveTextContent('Department');
    });

    test('labels each platform icon so its client context is identifiable', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[allPlatformsSessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.getByLabelText('Desktop')).toBeInTheDocument();
        expect(screen.getByLabelText('Mobile')).toBeInTheDocument();
        expect(screen.getByLabelText('Browser')).toBeInTheDocument();
    });

    test('only labels the platforms advertised by the session attribute', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[sessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.getByLabelText('Desktop')).toBeInTheDocument();
        expect(screen.getByLabelText('Mobile')).toBeInTheDocument();
        expect(screen.queryByLabelText('Browser')).not.toBeInTheDocument();
    });

    test('ignores platforms it has no icon for while still labelling known ones', () => {
        const unknownPlatformField = {
            ...allPlatformsSessionField,
            id: 'f5',
            name: 'legacy_client',
            attrs: {
                ...allPlatformsSessionField.attrs,
                display_name: 'Legacy client',
                platforms: ['tablet', 'browser'],
            },
        } as unknown as UserPropertyField;

        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[unknownPlatformField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.getByLabelText('Browser')).toBeInTheDocument();

        const legacyItem = document.getElementById('attribute-f5') as HTMLElement;
        expect(legacyItem.querySelectorAll('.attribute-selector-platform-icon')).toHaveLength(1);
    });

    test.each([
        ['desktop', 'Desktop'],
        ['mobile', 'Mobile'],
        ['browser', 'Browser'],
    ])('reveals the %s platform tooltip on hover', async (_platform, tooltipText) => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                availableAttributes={[allPlatformsSessionField]}
            />,
        );

        fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();

        // The icon carries the accessible label; its parent span is the tooltip's
        // hover reference, so the hover must target that span rather than the icon.
        const iconReference = screen.getByLabelText(tooltipText).parentElement as HTMLElement;
        await userEvent.hover(iconReference);

        // The open menu marks the rest of the DOM aria-hidden, which includes the
        // tooltip portal, so the tooltip is queried with hidden:true.
        const tooltip = await screen.findByRole('tooltip', {hidden: true}, {timeout: 2000});
        expect(tooltip).toHaveTextContent(tooltipText);
    });

    describe('selectableAttributes', () => {
        const openMenu = () => fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));

        test('lists only the selectable subset', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    availableAttributes={nativeFields}
                    selectableAttributes={[nativeCreateAt]}
                />,
            );

            openMenu();

            expect(screen.getByText('Built-in attributes')).toBeInTheDocument();
            expect(menuItem(nativeCreateAt)).toBeInTheDocument();
            expect(menuItem(nativeEmail)).toBeNull();
            expect(menuItem(nativeVerified)).toBeNull();
            expect(menuItem(nativeIsBot)).toBeNull();
        });

        test('keeps the display label of a current value outside the subset', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    currentAttribute='email'
                    availableAttributes={nativeFields}
                    selectableAttributes={[nativeCreateAt]}
                />,
            );

            const label = screen.getByTestId('attributeSelectorMenuButton').querySelector('.field-selector-menu-button__label');
            expect(label).toHaveTextContent('Email');

            openMenu();

            expect(menuItem(nativeEmail)).toBeNull();
            expect(menuItem(nativeCreateAt)).toBeInTheDocument();
        });

        test('lets the user switch from a current value outside the subset to a listed one', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    currentAttribute='email'
                    availableAttributes={nativeFields}
                    selectableAttributes={[nativeCreateAt]}
                />,
            );

            openMenu();
            fireEvent.click(menuItem(nativeCreateAt) as HTMLElement);

            expect(baseProps.onChange).toHaveBeenCalledWith(nativeCreateAt.id, 'user');
        });

        test('an empty subset lists no attributes but keeps the search box', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    availableAttributes={[userField, ...nativeFields]}
                    selectableAttributes={[]}
                />,
            );

            openMenu();

            expect(screen.getByRole('textbox')).toBeInTheDocument();
            expect(screen.queryByText('Built-in attributes')).not.toBeInTheDocument();
            expect(screen.queryByText('Custom attributes')).not.toBeInTheDocument();
            expect(screen.queryAllByRole('menuitemradio')).toHaveLength(0);
        });

        test('search filters within the subset', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    availableAttributes={[userField, nativeEmail, nativeCreateAt]}
                    selectableAttributes={[userField, nativeCreateAt]}
                />,
            );

            openMenu();
            fireEvent.change(screen.getByRole('textbox'), {target: {value: 'e'}});

            expect(screen.getByText('Department')).toBeInTheDocument();
            expect(screen.getByText('Account created')).toBeInTheDocument();
            expect(menuItem(nativeEmail)).toBeNull();
        });

        test('search that matches only an unlisted attribute shows nothing', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    availableAttributes={nativeFields}
                    selectableAttributes={[nativeCreateAt]}
                />,
            );

            openMenu();
            fireEvent.change(screen.getByRole('textbox'), {target: {value: 'bot'}});

            expect(screen.queryAllByRole('menuitemradio')).toHaveLength(0);
            expect(screen.queryByText('Built-in attributes')).not.toBeInTheDocument();
        });

        test('lists every available attribute when the prop is omitted', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    availableAttributes={nativeFields}
                />,
            );

            openMenu();

            for (const field of nativeFields) {
                expect(menuItem(field)).toBeInTheDocument();
            }
        });
    });
    describe('the selected attribute', () => {
        const chip = () => screen.getByTestId('attributeSelectorMenuButton').querySelector('.value-selector-menu-button__target-label');

        test('shows a recipient attribute as the same chip the value side uses', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    currentAttribute='department'
                    currentParty='recipient'
                    availableAttributes={[userField]}
                />,
            );

            expect(chip()).toHaveTextContent('Recipient: Department');
        });

        test('shows the user\'s own attribute as plain text', () => {
            renderWithContext(
                <AttributeSelectorMenu
                    {...baseProps}
                    currentAttribute='department'
                    availableAttributes={[userField]}
                />,
            );

            expect(chip()).toBeNull();
            expect(screen.getByTestId('attributeSelectorMenuButton')).toHaveTextContent('Department');
        });
    });
});

describe('AttributeSelectorMenu recipient group', () => {
    const baseProps = {
        currentAttribute: '',
        disabled: false,
        onChange: jest.fn(),
        menuId: 'attributeMenu',
        buttonId: 'attributeButton',
        enableUserManagedAttributes: false,
        availableAttributes: [userField],
        recipientAttributes: [userField],
    };
    const openMenu = () => fireEvent.click(screen.getByTestId('attributeSelectorMenuButton'));
    const search = (value: string) => fireEvent.change(screen.getByRole('textbox'), {target: {value}});

    test('puts Recipient under a Direct and group messages heading, as a step with a chevron', () => {
        renderWithContext(<AttributeSelectorMenu {...baseProps}/>);
        openMenu();

        expect(screen.getByText('Direct and group messages')).toBeInTheDocument();
        const recipient = document.getElementById('attribute-recipient')!;
        expect(recipient).toHaveTextContent('Recipient');
        expect(recipient.querySelectorAll('svg')).toHaveLength(2);
    });

    test('lists recipient matches flat while searching, named with the party', () => {
        renderWithContext(<AttributeSelectorMenu {...baseProps}/>);
        openMenu();
        search('depart');

        expect(document.getElementById('attribute-recipient')).toBeNull();
        expect(document.getElementById(`recipient-attribute-${userField.id}`)).toHaveTextContent('Recipient: Department');
        expect(document.getElementById(`attribute-${userField.id}`)).toHaveTextContent('Department');
    });

    test('searching "recipient" lists every recipient attribute', () => {
        renderWithContext(<AttributeSelectorMenu {...baseProps}/>);
        openMenu();
        search('recip');

        expect(document.getElementById(`recipient-attribute-${userField.id}`)).toBeInTheDocument();
        expect(document.getElementById(`attribute-${userField.id}`)).toBeNull();
    });

    test('an unavailable Recipient follows the search like the items above it', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                recipientUnavailableReason='Recipient attributes only work with the direct and group message permissions'
            />,
        );
        openMenu();
        expect(document.getElementById('attribute-recipient-unavailable')).toBeInTheDocument();

        search('zzz');
        expect(document.getElementById('attribute-recipient-unavailable')).toBeNull();
        expect(screen.queryByText('Direct and group messages')).not.toBeInTheDocument();

        search('depart');
        expect(document.getElementById('attribute-recipient-unavailable')).toBeInTheDocument();
    });

    test('has no recipient group when recipient attributes are off', () => {
        renderWithContext(
            <AttributeSelectorMenu
                {...baseProps}
                recipientAttributes={undefined}
            />,
        );
        openMenu();

        expect(screen.queryByText('Direct and group messages')).not.toBeInTheDocument();
        expect(document.getElementById('attribute-recipient')).toBeNull();
    });
});
