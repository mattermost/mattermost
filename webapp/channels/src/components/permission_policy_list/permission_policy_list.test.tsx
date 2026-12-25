// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {AVAILABLE_ROLES} from 'components/admin_console/permission_policies/roles';

import {fireEvent, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import PermissionPolicyList, {type PermissionPolicyListItem} from './permission_policy_list';

describe('components/permission_policy_list/PermissionPolicyList', () => {
    const items: PermissionPolicyListItem[] = [
        {id: 'p1', name: 'Engineers read', role: 'system_user', actions: ['channel_read_access', 'upload_file_attachment']},
        {id: 'p2', name: 'Bots upload', role: 'system_bot', actions: ['upload_file_attachment', 'upload_file_attachment']},
        {id: 'p3', name: 'No role', actions: []},
    ];

    const baseProps = () => ({
        items,
        roles: AVAILABLE_ROLES,
        loading: false,
        term: '',
        onSearch: jest.fn(),
        searchErrored: false,
        startCount: 1,
        endCount: 3,
        total: 12,
        nextPage: jest.fn(),
        previousPage: jest.fn(),
        onEdit: jest.fn(),
        onDelete: jest.fn(),
    });

    // DataGrid sizes its columns from the container width on mount, which is 0 in
    // JSDOM; the next render with new columns shows them all, as the page's fetch does.
    const renderList = (ui: React.ReactElement) => {
        const utils = renderWithContext(ui);
        utils.rerender(React.cloneElement(ui));
        return utils;
    };

    const getRow = (name: string) => screen.getByText(name).closest('.DataGrid_row') as HTMLElement;

    test('renders the rows it is given with role and permission labels', () => {
        renderList(<PermissionPolicyList {...baseProps()}/>);

        expect(screen.getByText('Name')).toBeInTheDocument();
        expect(screen.getByText('Role')).toBeInTheDocument();
        expect(screen.getByText('Permissions')).toBeInTheDocument();

        expect(within(getRow('Engineers read')).getByText('Members')).toBeInTheDocument();
        expect(within(getRow('Engineers read')).getByText('Channel Read Access, Upload Files')).toBeInTheDocument();
        expect(within(getRow('Bots upload')).getByText('Bot accounts')).toBeInTheDocument();
        expect(within(getRow('Bots upload')).getByText('Upload Files')).toBeInTheDocument();
        expect(within(getRow('No role')).getAllByText('None')).toHaveLength(2);
    });

    test('labels roles from the roles it is given', () => {
        const props = baseProps();
        renderList(
            <PermissionPolicyList
                {...props}
                items={[{id: 't1', name: 'Admins', role: 'team_admin', actions: []}]}
                roles={[{value: 'team_admin', label: {id: 'test.team_admin', defaultMessage: 'Team administrators'}, description: {id: 'test.d', defaultMessage: 'd'}}]}
            />,
        );

        expect(within(getRow('Admins')).getByText('Team administrators')).toBeInTheDocument();
    });

    test('shows the empty text when there are no rows', () => {
        renderList(
            <PermissionPolicyList
                {...baseProps()}
                items={[]}
                total={0}
            />,
        );

        expect(screen.getByText('No permission policies found')).toBeInTheDocument();
    });

    test('shows the error text when the search failed', () => {
        renderList(
            <PermissionPolicyList
                {...baseProps()}
                items={[]}
                searchErrored={true}
            />,
        );

        expect(screen.getByText('Something went wrong. Try again')).toBeInTheDocument();
    });

    test('passes the search term to onSearch', async () => {
        const props = baseProps();
        renderList(<PermissionPolicyList {...props}/>);

        fireEvent.change(screen.getByTestId('searchInput'), {target: {value: 'eng'}});

        expect(props.onSearch).toHaveBeenLastCalledWith('eng');
    });

    test('pages forward and back through the callbacks', async () => {
        const props = baseProps();
        renderList(
            <PermissionPolicyList
                {...props}
                startCount={11}
                endCount={12}
            />,
        );

        expect(screen.getByText(/11 - 12 of 12/)).toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Previous page'}));
        expect(props.previousPage).toHaveBeenCalledTimes(1);
        expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();
    });

    test('row click and the row menu Edit call onEdit; Delete calls onDelete', async () => {
        const props = baseProps();
        renderList(<PermissionPolicyList {...props}/>);

        await userEvent.click(screen.getByText('Engineers read'));
        expect(props.onEdit).toHaveBeenLastCalledWith('p1');

        await userEvent.click(document.getElementById('policy-menu-p2')!);
        await userEvent.click(document.getElementById('policy-menu-edit-p2')!);
        await waitFor(() => expect(props.onEdit).toHaveBeenLastCalledWith('p2'));

        await userEvent.click(document.getElementById('policy-menu-p2')!);
        await userEvent.click(document.getElementById('policy-menu-delete-p2')!);
        await waitFor(() => expect(props.onDelete).toHaveBeenCalledWith('p2'));
    });
});
