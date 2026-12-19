// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import type {OutgoingOAuthConnection} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';

import {Client4} from 'mattermost-redux/client';
import {Permissions} from 'mattermost-redux/constants';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import InstalledOutgoingOAuthConnections from './installed_outgoing_oauth_connections';

Client4.setUrl('http://localhost:8065');

const team = TestHelper.getTeamMock({id: 'team_id', name: 'team-name'}) as Team;
const userId = 'user_id';

const initialState = {
    entities: {
        general: {config: {EnableOutgoingOAuthConnections: 'true'}},
        users: {
            currentUserId: userId,
            profiles: {[userId]: TestHelper.getUserMock({id: userId, roles: 'system_user system_admin'})},
        },
        teams: {currentTeamId: team.id, teams: {[team.id]: team}},
        roles: {roles: {system_admin: {permissions: [Permissions.MANAGE_OUTGOING_OAUTH_CONNECTIONS]}}},
    },
};

const makeConnections = (count: number): OutgoingOAuthConnection[] => Array.from({length: count}, (_, i) => {
    const number = String(i + 1).padStart(3, '0');
    return {
        id: `connection${number}`,
        name: `Connection ${number}`,
        creator_id: userId,
        create_at: 1,
        update_at: 1,
        client_id: `client${number}`,
        client_secret: '',
        oauth_token_url: 'https://example.com/token',
        grant_type: 'client_credentials',
        audiences: [`https://audience${number}.example.com`],
    };
});

// Serves connections the way the server does: up to `limit` (at most 100) connections with IDs after `from_id`,
// ignoring page and per_page. Fails the requests whose zero-based index is listed in failRequests.
// The page loads one request at a time, so each reply answers the query matched just before it.
function serveConnections(connections: OutgoingOAuthConnection[], failRequests: number[] = []) {
    const requests: Array<Record<string, string>> = [];
    nock(Client4.getBaseRoute()).
        get('/oauth/outgoing_connections').
        query((query) => {
            requests.push(query as Record<string, string>);
            return true;
        }).
        times(10).
        reply(() => {
            const index = requests.length - 1;
            const query = requests[index];
            if (failRequests.includes(index)) {
                return [500, {message: 'failed'}];
            }

            const limit = Number(query.limit || 10);
            if (limit < 1 || limit > 100) {
                return [400, {message: 'Invalid input parameters.'}];
            }

            const fromId = query.from_id || '';
            return [200, connections.filter((connection) => connection.id > fromId).slice(0, limit)];
        });
    return requests;
}

describe('components/integrations/outgoing_oauth_connections/InstalledOutgoingOAuthConnections', () => {
    afterEach(() => {
        nock.cleanAll();
    });

    const renderPage = () => renderWithContext(<InstalledOutgoingOAuthConnections team={team}/>, initialState);

    describe('with more than 100 connections', () => {
        const connections = makeConnections(101);

        test('loads every connection and pages the list 50 at a time', async () => {
            const requests = serveConnections(connections);
            renderPage();

            expect(await screen.findByText('1 - 50 of 101')).toBeInTheDocument();
            expect(requests).toEqual([
                {team_id: team.id, from_id: '', limit: '100'},
                {team_id: team.id, from_id: 'connection100', limit: '100'},
            ]);
            expect(screen.getByText('Connection 001')).toBeInTheDocument();
            expect(screen.getByText('Connection 050')).toBeInTheDocument();
            expect(screen.queryByText('Connection 051')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));

            expect(screen.getByText('101 - 101 of 101')).toBeInTheDocument();
            expect(screen.getByText('Connection 101')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();
        });

        test('search finds a connection past the first 100 and starts again at page 1', async () => {
            serveConnections(connections);
            renderPage();
            await screen.findByText('1 - 50 of 101');

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            await userEvent.type(screen.getByPlaceholderText('Search Outgoing OAuth Connections'), 'connection 10');

            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
            expect(screen.getByText('Connection 100')).toBeInTheDocument();
            expect(screen.getByText('Connection 101')).toBeInTheDocument();
        });

        test('warns that the list may be incomplete when a later page fails', async () => {
            serveConnections(connections, [1]);
            renderPage();

            expect(await screen.findByText('Some outgoing OAuth connections could not be loaded, so this list may be incomplete. Refresh the page to try again.')).toBeInTheDocument();
            expect(screen.getByText('1 - 50 of 100')).toBeInTheDocument();
        });
    });

    test('shows only the error, not the empty state, when nothing could be loaded', async () => {
        serveConnections(makeConnections(5), [0]);
        renderPage();

        expect(await screen.findByText('Outgoing OAuth connections could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        expect(screen.queryByText('No Outgoing OAuth Connections found')).not.toBeInTheDocument();
    });

    test('shows the empty state when there are no connections', async () => {
        serveConnections([]);
        renderPage();

        expect(await screen.findByText('No Outgoing OAuth Connections found')).toBeInTheDocument();
    });
});
