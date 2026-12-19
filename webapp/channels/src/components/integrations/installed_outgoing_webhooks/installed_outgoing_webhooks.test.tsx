// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen, waitFor} from '@testing-library/react';
import React from 'react';

import type {OutgoingWebhook} from '@mattermost/types/integrations';

import InstalledOutgoingWebhooks from 'components/integrations/installed_outgoing_webhooks/installed_outgoing_webhooks';

import {renderWithContext, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/integrations/delete_integration_link', () => {
    const ReactMock = require('react');
    return {
        __esModule: true,
        default: (props: {onDelete: () => void}) => ReactMock.createElement('button', {onClick: props.onDelete}, 'Delete'),
    };
});

describe('components/integrations/InstalledOutgoingWebhooks', () => {
    const teamId = 'testteamid';
    const team = TestHelper.getTeamMock({
        id: teamId,
        name: 'test',
    });
    const user = TestHelper.getUserMock({
        first_name: 'sudheer',
        id: 'zaktnt8bpbgu8mb6ez9k64r7sa',
        roles: 'system_admin system_user',
        username: 'sudheerdev',
    });
    const channel = TestHelper.getChannelMock({
        id: 'mdpzfpfcxi85zkkqkzkch4b85h',
        name: 'town-square',
        display_name: 'town-square',
    });
    const outgoingWebhooks = [
        {
            callback_urls: ['http://adsfdasd.com'],
            channel_id: 'mdpzfpfcxi85zkkqkzkch4b85h',
            content_type: 'application/x-www-form-urlencoded',
            create_at: 1508327769020,
            creator_id: 'zaktnt8bpbgu8mb6ez9k64r7sa',
            delete_at: 0,
            description: 'build status',
            display_name: '',
            id: '7h88x419ubbyuxzs7dfwtgkfgr',
            team_id: 'eatxocwc3bg9ffo9xyybnj4omr',
            token: 'xoxz1z7c3tgi9xhrfudn638q9r',
            trigger_when: 0,
            trigger_words: ['build'],
            0: 'asdf',
            update_at: 1508329149618,
        } as unknown as OutgoingWebhook,
        {
            callback_urls: ['http://adsfdasd.com'],
            channel_id: 'mdpzfpfcxi85zkkqkzkch4b85h',
            content_type: 'application/x-www-form-urlencoded',
            create_at: 1508327769020,
            creator_id: 'zaktnt8bpbgu8mb6ez9k64r7sa',
            delete_at: 0,
            description: 'test',
            display_name: '',
            id: '7h88x419ubbyuxzs7dfwtgkffr',
            team_id: 'eatxocwc3bg9ffo9xyybnj4omr',
            token: 'xoxz1z7c3tgi9xhrfudn638q9r',
            trigger_when: 0,
            trigger_words: ['test'],
            0: 'asdf',
            update_at: 1508329149618,
        } as unknown as OutgoingWebhook,
    ];

    const initialState = {
        entities: {
            general: {
                config: {},
            },
            users: {
                currentUserId: 'currentUserId',
            },
        },
    };

    const defaultProps = {
        outgoingWebhooks,
        teamId,
        team,
        user,
        users: {zaktnt8bpbgu8mb6ez9k64r7sa: user},
        channels: {mdpzfpfcxi85zkkqkzkch4b85h: channel},
        actions: {
            removeOutgoingHook: jest.fn(),
            loadOutgoingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({data: outgoingWebhooks}),
            regenOutgoingHookToken: jest.fn(),
        },
        enableOutgoingWebhooks: true,
        canManageOthersWebhooks: true,
    };

    test('should render', async () => {
        renderWithContext(
            <InstalledOutgoingWebhooks
                {...defaultProps}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getByText('build status')).toBeInTheDocument();
        });
    });

    test('should call regenOutgoingHookToken function', async () => {
        const regenOutgoingHookToken = jest.fn();
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                regenOutgoingHookToken,
            },
        };

        renderWithContext(
            <InstalledOutgoingWebhooks
                {...props}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getAllByRole('button', {name: 'Regenerate Token'})).toHaveLength(2);
        });

        await userEvent.click(screen.getAllByRole('button', {name: 'Regenerate Token'})[0]);
        expect(regenOutgoingHookToken).toHaveBeenCalledTimes(1);
        expect(regenOutgoingHookToken).toHaveBeenCalledWith(outgoingWebhooks[0].id);
    });

    test('should call removeOutgoingHook function', async () => {
        const removeOutgoingHook = jest.fn();
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                removeOutgoingHook,
            },
        };

        renderWithContext(
            <InstalledOutgoingWebhooks
                {...props}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getAllByRole('button', {name: 'Delete'})).toHaveLength(2);
        });

        await userEvent.click(screen.getAllByRole('button', {name: 'Delete'})[1]);
        expect(removeOutgoingHook).toHaveBeenCalledTimes(1);
        expect(removeOutgoingHook).toHaveBeenCalledWith(outgoingWebhooks[1].id);
    });

    test('shows only the error, not the empty state, when nothing could be loaded', async () => {
        renderWithContext(
            <InstalledOutgoingWebhooks
                {...defaultProps}
                outgoingWebhooks={[]}
                actions={{...defaultProps.actions, loadOutgoingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({error: {message: 'failed'}})}}
            />,
            initialState,
        );

        expect(await screen.findByText('Outgoing webhooks could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        expect(screen.queryByText('No outgoing webhooks found')).not.toBeInTheDocument();
    });

    test('shows the empty state when the team has no outgoing webhooks', async () => {
        renderWithContext(
            <InstalledOutgoingWebhooks
                {...defaultProps}
                outgoingWebhooks={[]}
                actions={{...defaultProps.actions, loadOutgoingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({data: []})}}
            />,
            initialState,
        );

        expect(await screen.findByText('No outgoing webhooks found')).toBeInTheDocument();
    });

    describe('with more than 200 webhooks', () => {
        const manyWebhooks = Array.from({length: 201}, (_, i) => ({
            ...outgoingWebhooks[0],
            id: `hook${i + 1}`,
            display_name: `Webhook ${String(i + 1).padStart(3, '0')}`,
        }));

        // Serves the webhooks the way the server does, at most perPage at a time.
        const serverPages = (failPages: number[] = []) => jest.fn(async (_teamId: string, page: number, perPage: number) => {
            if (failPages.includes(page)) {
                return {error: {message: 'failed'}};
            }
            return {data: manyWebhooks.slice(page * perPage, (page + 1) * perPage)};
        });

        const renderPage = (loadOutgoingHooksAndProfilesForTeam: ReturnType<typeof serverPages>) => renderWithContext(
            <InstalledOutgoingWebhooks
                {...defaultProps}
                outgoingWebhooks={manyWebhooks}
                actions={{...defaultProps.actions, loadOutgoingHooksAndProfilesForTeam}}
            />,
            initialState,
        );

        test('loads every server page and pages the list 50 at a time', async () => {
            const load = serverPages();
            renderPage(load);

            expect(await screen.findByText('1 - 50 of 201')).toBeInTheDocument();
            expect(load.mock.calls).toEqual([[teamId, 0, 200], [teamId, 1, 200]]);
            expect(screen.getByText('Webhook 001')).toBeInTheDocument();
            expect(screen.getByText('Webhook 050')).toBeInTheDocument();
            expect(screen.queryByText('Webhook 051')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Previous page'})).toBeDisabled();

            for (let i = 0; i < 4; i++) {
                // eslint-disable-next-line no-await-in-loop
                await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            }

            expect(screen.getByText('201 - 201 of 201')).toBeInTheDocument();
            expect(screen.getByText('Webhook 201')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();
        });

        test('search finds a webhook past the first 200 and starts again at page 1', async () => {
            renderPage(serverPages());
            await screen.findByText('1 - 50 of 201');

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            await userEvent.type(screen.getByPlaceholderText('Search Outgoing Webhooks'), 'webhook 20');

            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
            expect(screen.getByText('Webhook 200')).toBeInTheDocument();
            expect(screen.getByText('Webhook 201')).toBeInTheDocument();
        });

        test('warns that the list may be incomplete when a later page fails', async () => {
            renderPage(serverPages([1]));

            expect(await screen.findByText('Some outgoing webhooks could not be loaded, so this list may be incomplete. Refresh the page to try again.')).toBeInTheDocument();
        });

        test('shows an error when the first page fails', async () => {
            renderPage(serverPages([0]));

            expect(await screen.findByText('Outgoing webhooks could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        });
    });
});
