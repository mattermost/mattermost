// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen, waitFor} from '@testing-library/react';
import React from 'react';

import type {IncomingWebhook} from '@mattermost/types/integrations';

import InstalledIncomingWebhooks from 'components/integrations/installed_incoming_webhooks/installed_incoming_webhooks';

import {renderWithContext, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/integrations/delete_integration_link', () => {
    const ReactMock = require('react');
    return {
        __esModule: true,
        default: (props: {onDelete: () => void}) => ReactMock.createElement('button', {onClick: props.onDelete}, 'Delete'),
    };
});

describe('components/integrations/InstalledIncomingWebhooks', () => {
    const team = TestHelper.getTeamMock({id: 'teamId', name: 'test'});
    const user = TestHelper.getUserMock({id: 'userId'});
    const channel = TestHelper.getChannelMock({
        id: 'channelId',
        display_name: 'Town Square',
    });

    const hookAlpha: IncomingWebhook = TestHelper.getIncomingWebhookMock({
        id: 'hook-alpha',
        display_name: 'Alpha Webhook',
        channel_id: 'channelId',
        team_id: 'teamId',
        user_id: 'userId',
    });
    const hookCharlie: IncomingWebhook = TestHelper.getIncomingWebhookMock({
        id: 'hook-charlie',
        display_name: 'Charlie Webhook',
        channel_id: 'channelId',
        team_id: 'teamId',
        user_id: 'userId',
    });
    const hookBravo: IncomingWebhook = TestHelper.getIncomingWebhookMock({
        id: 'hook-bravo',
        display_name: 'Bravo Webhook',
        channel_id: 'channelId',
        team_id: 'teamId',
        user_id: 'userId',
    });

    const initialState = {
        entities: {
            general: {config: {}},
            users: {currentUserId: 'userId'},
        },
    };

    const defaultProps = {
        team,
        user,
        incomingHooks: [hookAlpha, hookCharlie, hookBravo],
        channels: {channelId: channel},
        users: {userId: user},
        canManageOthersWebhooks: true,
        enableIncomingWebhooks: true,
        actions: {
            removeIncomingHook: jest.fn(),
            loadIncomingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({data: [hookAlpha, hookCharlie, hookBravo]}),
        },
    };

    test('renders webhooks sorted alphabetically by display name', async () => {
        renderWithContext(
            <InstalledIncomingWebhooks
                {...defaultProps}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getByText('Alpha Webhook')).toBeInTheDocument();
        });

        const items = screen.getAllByText(/Webhook/);
        const names = items.map((el) => el.textContent);

        const alphaIdx = names.findIndex((n) => n?.includes('Alpha'));
        const bravoIdx = names.findIndex((n) => n?.includes('Bravo'));
        const charlieIdx = names.findIndex((n) => n?.includes('Charlie'));

        expect(alphaIdx).toBeLessThan(bravoIdx);
        expect(bravoIdx).toBeLessThan(charlieIdx);
    });

    test('does not mutate the incomingHooks prop array when sorting', async () => {
        const hooks: IncomingWebhook[] = [hookAlpha, hookCharlie, hookBravo];
        const originalOrder = hooks.map((h) => h.id);

        const props = {...defaultProps, incomingHooks: hooks};

        renderWithContext(
            <InstalledIncomingWebhooks
                {...props}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getByText('Alpha Webhook')).toBeInTheDocument();
        });

        // The original array passed as prop must not be mutated by the sort
        expect(hooks.map((h) => h.id)).toEqual(originalOrder);
    });

    test('compares hooks with missing display_name symmetrically using channel name fallback', async () => {
        const noNameHook: IncomingWebhook = TestHelper.getIncomingWebhookMock({
            id: 'hook-no-name',
            display_name: '',
            channel_id: 'channelId',
            team_id: 'teamId',
            user_id: 'userId',
        });
        const namedHook: IncomingWebhook = TestHelper.getIncomingWebhookMock({
            id: 'hook-named',
            display_name: 'Zeta Webhook',
            channel_id: 'channelId',
            team_id: 'teamId',
            user_id: 'userId',
        });

        // channel display_name is "Town Square" which sorts before "Zeta Webhook"
        const props = {
            ...defaultProps,
            incomingHooks: [namedHook, noNameHook],
        };

        renderWithContext(
            <InstalledIncomingWebhooks
                {...props}
            />,
            initialState,
        );

        await waitFor(() => {
            expect(screen.getByText('Zeta Webhook')).toBeInTheDocument();
        });

        const townSquareEl = screen.getByText('Town Square');
        const zetaEl = screen.getByText('Zeta Webhook');

        expect(townSquareEl).toBeInTheDocument();
        expect(zetaEl).toBeInTheDocument();

        // Verify DOM order: Town Square (channel fallback) should appear before Zeta Webhook
        const position = townSquareEl.compareDocumentPosition(zetaEl);
        expect(position & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    test('removes the webhook whose Delete is clicked', async () => {
        const removeIncomingHook = jest.fn();
        renderWithContext(
            <InstalledIncomingWebhooks
                {...defaultProps}
                actions={{...defaultProps.actions, removeIncomingHook}}
            />,
            initialState,
        );

        await screen.findByText('Alpha Webhook');
        await userEvent.click(screen.getAllByRole('button', {name: 'Delete'})[1]);

        expect(removeIncomingHook).toHaveBeenCalledTimes(1);
        expect(removeIncomingHook).toHaveBeenCalledWith(hookBravo.id);
    });

    test('shows only the error, not the empty state, when nothing could be loaded', async () => {
        renderWithContext(
            <InstalledIncomingWebhooks
                {...defaultProps}
                incomingHooks={[]}
                actions={{...defaultProps.actions, loadIncomingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({error: {message: 'failed'}})}}
            />,
            initialState,
        );

        expect(await screen.findByText('Incoming webhooks could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        expect(screen.queryByText('No incoming webhooks found')).not.toBeInTheDocument();
    });

    test('shows the empty state when the team has no incoming webhooks', async () => {
        renderWithContext(
            <InstalledIncomingWebhooks
                {...defaultProps}
                incomingHooks={[]}
                actions={{...defaultProps.actions, loadIncomingHooksAndProfilesForTeam: jest.fn().mockResolvedValue({data: []})}}
            />,
            initialState,
        );

        expect(await screen.findByText('No incoming webhooks found')).toBeInTheDocument();
    });

    describe('with more than 200 webhooks', () => {
        const manyWebhooks = Array.from({length: 201}, (_, i) => TestHelper.getIncomingWebhookMock({
            id: `hook${i + 1}`,
            display_name: `Webhook ${String(i + 1).padStart(3, '0')}`,
            channel_id: 'channelId',
            team_id: 'teamId',
            user_id: 'userId',
        }));

        // Serves the webhooks the way the server does, at most perPage at a time.
        const serverPages = (failPages: number[] = []) => jest.fn(async (_teamId: string, page: number, perPage: number) => {
            if (failPages.includes(page)) {
                return {error: {message: 'failed'}};
            }
            return {data: manyWebhooks.slice(page * perPage, (page + 1) * perPage)};
        });

        const renderPage = (loadIncomingHooksAndProfilesForTeam: ReturnType<typeof serverPages>) => renderWithContext(
            <InstalledIncomingWebhooks
                {...defaultProps}
                incomingHooks={manyWebhooks}
                actions={{...defaultProps.actions, loadIncomingHooksAndProfilesForTeam}}
            />,
            initialState,
        );

        test('loads every server page and pages the list 50 at a time', async () => {
            const load = serverPages();
            renderPage(load);

            expect(await screen.findByText('1 - 50 of 201')).toBeInTheDocument();
            expect(load.mock.calls).toEqual([['teamId', 0, 200], ['teamId', 1, 200]]);
            expect(screen.getByText('Webhook 001')).toBeInTheDocument();
            expect(screen.getByText('Webhook 050')).toBeInTheDocument();
            expect(screen.queryByText('Webhook 051')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Previous page'})).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            expect(screen.getByText('51 - 100 of 201')).toBeInTheDocument();
            expect(screen.getByText('Webhook 051')).toBeInTheDocument();
            expect(screen.queryByText('Webhook 001')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Previous page'}));
            expect(screen.getByText('1 - 50 of 201')).toBeInTheDocument();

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
            await userEvent.type(screen.getByPlaceholderText('Search Incoming Webhooks'), 'webhook 20');

            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
            expect(screen.getByText('Webhook 200')).toBeInTheDocument();
            expect(screen.getByText('Webhook 201')).toBeInTheDocument();
        });

        test('warns that the list may be incomplete when a later page fails', async () => {
            renderPage(serverPages([1]));

            expect(await screen.findByText('Some incoming webhooks could not be loaded, so this list may be incomplete. Refresh the page to try again.')).toBeInTheDocument();
        });

        test('shows an error when the first page fails', async () => {
            renderPage(serverPages([0]));

            expect(await screen.findByText('Incoming webhooks could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        });
    });
});
