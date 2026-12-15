// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import ChannelAccessRulesConfirmModal from './channel_access_rules_confirm_modal';

describe('ChannelAccessRulesConfirmModal', () => {
    const baseProps = {
        show: true,
        onHide: jest.fn(),
        onConfirm: jest.fn(),
        channelName: 'Test Channel',
        channelId: 'channel1',
        teamId: 'team1',
        usersToAdd: ['user1', 'user2'],
        usersToRemove: ['user3'],
    };

    test('says channel for a channel', () => {
        renderWithContext(<ChannelAccessRulesConfirmModal {...baseProps}/>);

        expect(screen.getByText(/to the channel and remove/)).toBeInTheDocument();
    });

    test('says board rather than channel for a board', () => {
        renderWithContext(
            <ChannelAccessRulesConfirmModal
                {...baseProps}
                channelKind='board'
            />,
        );

        expect(screen.getByText(/to the board and remove/)).toHaveTextContent('Applying these access rules will add 2 users to the board and remove 1 current board member.');
        expect(screen.queryByText(/to the channel and remove/)).not.toBeInTheDocument();
    });

    describe('searching the user list', () => {
        const john = TestHelper.getUserMock({id: 'user1', username: 'john.smith', first_name: 'John', last_name: 'Smith'});
        const jane = TestHelper.getUserMock({id: 'user2', username: 'jane.doe', first_name: 'Jane', last_name: 'Doe'});
        const bob = TestHelper.getUserMock({id: 'user3', username: 'bob.jones', first_name: 'Bob', last_name: 'Jones'});
        const unaffected = TestHelper.getUserMock({id: 'user4', username: 'johnny.unaffected', first_name: 'John', last_name: 'Smithers'});

        beforeAll(() => {
            Client4.setUrl('http://localhost:8065');
            window.HTMLElement.prototype.scrollTo = jest.fn();
        });

        beforeEach(() => {
            nock(Client4.getBaseRoute()).
                post('/users/ids', ['user1', 'user2']).
                reply(200, [john, jane]);
            nock(Client4.getBaseRoute()).
                post('/users/ids', ['user3']).
                reply(200, [bob]);
        });

        afterEach(() => {
            nock.cleanAll();
        });

        async function openUserList() {
            renderWithContext(<ChannelAccessRulesConfirmModal {...baseProps}/>);

            await userEvent.click(screen.getByRole('button', {name: 'View users'}));
            await screen.findByText('@john.smith');
            expect(screen.getByText('@jane.doe')).toBeInTheDocument();
        }

        function search(term: string) {
            fireEvent.input(screen.getByRole('textbox', {name: 'Search users'}), {target: {value: term}});
        }

        test('searches team members outside the channel on the server and keeps only users the rules add', async () => {
            const searchRequest = nock(Client4.getBaseRoute()).
                post('/users/search', {term: 'John Smith', team_id: 'team1', not_in_channel_id: 'channel1', allow_inactive: true, limit: 1000}).
                reply(200, [john, unaffected]);

            await openUserList();
            search('John Smith');

            await waitFor(() => expect(screen.queryByText('@jane.doe')).not.toBeInTheDocument());
            expect(searchRequest.isDone()).toBe(true);
            expect(screen.getByText('@john.smith')).toBeInTheDocument();
            expect(screen.queryByText('@johnny.unaffected')).not.toBeInTheDocument();
        });

        test('searches current channel members on the server for the restricted tab', async () => {
            const searchRequest = nock(Client4.getBaseRoute()).
                post('/users/search', {term: 'Bob Jones', in_channel_id: 'channel1', allow_inactive: true, limit: 1000}).
                reply(200, [bob]);

            await openUserList();
            await userEvent.click(screen.getByRole('button', {name: 'Restricted (1)'}));
            await screen.findByText('@bob.jones');

            search('Bob Jones');

            await waitFor(() => expect(searchRequest.isDone()).toBe(true));
            expect(screen.getByText('@bob.jones')).toBeInTheDocument();
        });

        test('keeps the search box when nothing matches so the search can be cleared', async () => {
            nock(Client4.getBaseRoute()).
                post('/users/search', (body) => body.term === 'nobody').
                reply(200, []);

            await openUserList();
            search('nobody');

            expect(await screen.findByText('No users found')).toBeInTheDocument();
            expect(screen.getByRole('textbox', {name: 'Search users'})).toBeInTheDocument();

            search('');

            expect(await screen.findByText('@john.smith')).toBeInTheDocument();
            expect(screen.getByText('@jane.doe')).toBeInTheDocument();
        });

        test('starts each tab without the previous tab\'s search', async () => {
            nock(Client4.getBaseRoute()).
                post('/users/search', (body) => body.term === 'nobody').
                reply(200, []);

            await openUserList();
            search('nobody');
            await screen.findByText('No users found');

            await userEvent.click(screen.getByRole('button', {name: 'Restricted (1)'}));

            expect(await screen.findByText('@bob.jones')).toBeInTheDocument();
            expect(screen.getByRole('textbox', {name: 'Search users'})).toHaveValue('');
        });

        test('keeps the search when the selected tab is clicked', async () => {
            nock(Client4.getBaseRoute()).
                post('/users/search', (body) => body.term === 'nobody').
                reply(200, []);

            await openUserList();
            search('nobody');
            await screen.findByText('No users found');

            await userEvent.click(screen.getByRole('button', {name: 'Allowed (2)'}));

            expect(screen.getByText('No users found')).toBeInTheDocument();
            expect(screen.queryByText('@john.smith')).not.toBeInTheDocument();
            expect(screen.getByRole('textbox', {name: 'Search users'})).toHaveValue('nobody');
        });
    });
});
