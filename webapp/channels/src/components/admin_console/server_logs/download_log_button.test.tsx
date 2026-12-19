// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Permissions} from 'mattermost-redux/constants';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import DownloadLogButton from './download_log_button';

// An admin whose role grants the given permissions
function stateWithPermissions(permissions: string[]) {
    return {
        entities: {
            users: {
                currentUserId: 'admin',
                profiles: {admin: TestHelper.getUserMock({id: 'admin', roles: 'system_user custom_log_reader'})},
            },
            roles: {
                roles: {
                    system_user: TestHelper.getRoleMock({name: 'system_user', permissions: []}),
                    custom_log_reader: TestHelper.getRoleMock({name: 'custom_log_reader', permissions}),
                },
            },
        },
    };
}

const logReader = stateWithPermissions(['get_logs']);
const systemManager = stateWithPermissions(['get_logs', Permissions.MANAGE_SYSTEM]);

describe('components/admin_console/server_logs/DownloadLogButton', () => {
    test('should link to the complete log file without filters', async () => {
        renderWithContext(
            <DownloadLogButton
                url='/api/v4/logs/download'
                filtered={false}
                location='test'
            />,
            logReader,
        );

        const link = screen.getByRole('link', {name: 'Download log file'});
        expect(link).toHaveAttribute('href', '/api/v4/logs/download');

        await userEvent.hover(link);
        await waitFor(() => expect(screen.getByText('The complete log file, as it is on the server')).toBeInTheDocument());
    });

    test('should say a filtered download is filtered, and name the node in a cluster', async () => {
        renderWithContext(
            <DownloadLogButton
                url='/api/v4/logs/download?server_name=node-b&log_levels=error'
                filtered={true}
                node='node-b'
                location='test'
            />,
            logReader,
        );

        const link = screen.getByRole('link', {name: 'Download filtered log'});
        expect(link).toHaveAttribute('href', '/api/v4/logs/download?server_name=node-b&log_levels=error');

        await userEvent.hover(link);
        await waitFor(() => expect(screen.getByText('Every entry in the log file of node-b that matches the filters, not only the ones shown')).toBeInTheDocument());
    });

    test('should name the node of a complete log file in a cluster', async () => {
        renderWithContext(
            <DownloadLogButton
                url='/api/v4/logs/download?server_name=node-a'
                filtered={false}
                node='node-a'
                location='test'
            />,
            logReader,
        );

        await userEvent.hover(screen.getByRole('link', {name: 'Download log file'}));
        await waitFor(() => expect(screen.getByText('The complete log file of node-a, as it is on the server')).toBeInTheDocument());
    });

    describe('without a URL, while every node of a cluster is shown', () => {
        test('should be disabled and ask for a node', async () => {
            renderWithContext(
                <DownloadLogButton
                    url={null}
                    filtered={false}
                    location='test'
                />,
                logReader,
            );

            const button = screen.getByRole('button', {name: 'Download log file'});
            expect(button).toBeDisabled();
            expect(screen.queryByRole('link')).not.toBeInTheDocument();

            // The disabled button gets no hover, so the reason is on a focusable wrapper
            await userEvent.tab();
            await waitFor(() => expect(screen.getByText('Select a node to download its log.')).toBeInTheDocument());
            expect(screen.queryByText(/Support Packet/)).not.toBeInTheDocument();
        });

        test('should point admins who can generate a Support Packet to it', async () => {
            renderWithContext(
                <DownloadLogButton
                    url={null}
                    filtered={true}
                    location='test'
                />,
                systemManager,
            );

            expect(screen.getByRole('button', {name: 'Download filtered log'})).toBeDisabled();

            await userEvent.hover(screen.getByRole('button', {name: 'Download filtered log'}).parentElement!);
            await waitFor(() => expect(screen.getByText('Select a node to download its log. The Support Packet includes the logs of every node.')).toBeInTheDocument());
        });
    });
});
