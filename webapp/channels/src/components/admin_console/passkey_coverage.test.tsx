// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import PasskeyCoverage from './passkey_coverage';

const stateWithRoles = (roles: string) => ({
    entities: {
        users: {
            currentUserId: 'u1',
            profiles: {u1: {id: 'u1', roles}},
        },
    },
});
const adminState = stateWithRoles('system_admin system_user');
const props = {id: 'PasskeyCoverage', label: 'Passkey coverage:', helpText: 'Counts active users.'};

describe('PasskeyCoverage', () => {
    beforeEach(() => {
        jest.spyOn(Client4, 'getPasskeyCoverage').mockResolvedValue({users: 1234, users_without_passkey: 56});
        jest.spyOn(Client4, 'startPasskeyCoverageExport').mockResolvedValue({status: 'OK'});
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('shows how many active users have no passkey', async () => {
        renderWithContext(<PasskeyCoverage {...props}/>, adminState);

        expect(await screen.findByText("56 of 1,234 active users haven't added a passkey.")).toBeInTheDocument();
    });

    test('shows why the count could not be loaded', async () => {
        jest.mocked(Client4.getPasskeyCoverage).mockRejectedValue(new Error('boom'));
        renderWithContext(<PasskeyCoverage {...props}/>, adminState);

        expect(await screen.findByText('Unable to load passkey coverage: boom')).toBeInTheDocument();
    });

    test('starts an export and says where the file will arrive', async () => {
        renderWithContext(<PasskeyCoverage {...props}/>, adminState);

        await userEvent.click(screen.getByRole('button', {name: 'Export all users'}));

        expect(Client4.startPasskeyCoverageExport).toHaveBeenCalledTimes(1);
        expect(await screen.findByText(/Export started\. When it is ready, the System bot sends you the CSV file/)).toBeInTheDocument();
    });

    test('says an export is already running instead of showing the server error', async () => {
        jest.mocked(Client4.startPasskeyCoverageExport).mockRejectedValue({message: 'Job already exists for this user and date range.', server_error_id: 'app.report.start_users_batch_export.job_exists'});
        renderWithContext(<PasskeyCoverage {...props}/>, adminState);

        await userEvent.click(screen.getByRole('button', {name: 'Export all users'}));

        expect(await screen.findByText(/An export is already in progress/)).toBeInTheDocument();
        expect(screen.queryByText(/Job already exists/)).not.toBeInTheDocument();
    });

    test('shows other export failures', async () => {
        jest.mocked(Client4.startPasskeyCoverageExport).mockRejectedValue({message: 'boom', server_error_id: 'other'});
        renderWithContext(<PasskeyCoverage {...props}/>, adminState);

        await userEvent.click(screen.getByRole('button', {name: 'Export all users'}));

        expect(await screen.findByText('Unable to start the export: boom')).toBeInTheDocument();
    });

    test('renders nothing and asks nothing for an admin who is not a system admin', () => {
        const {container} = renderWithContext(<PasskeyCoverage {...props}/>, stateWithRoles('system_user_manager system_user'));

        expect(container).toBeEmptyDOMElement();
        expect(Client4.getPasskeyCoverage).not.toHaveBeenCalled();
    });
});
