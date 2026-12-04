// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel, ChannelType} from '@mattermost/types/channels';

import {patchChannel} from 'mattermost-redux/actions/channels';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import DefaultMemberRole from './default_member_role';

jest.mock('mattermost-redux/actions/channels', () => ({
    ...jest.requireActual('mattermost-redux/actions/channels'),
    patchChannel: jest.fn(),
}));

let mockCanManageChannelRoles = true;
jest.mock('mattermost-redux/selectors/entities/roles', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/roles'),
    haveIChannelPermission: (_state: unknown, _teamId: string, _channelId: string, permission: string) => {
        return permission === 'manage_channel_roles' && mockCanManageChannelRoles;
    },
}));

const mockedPatchChannel = patchChannel as jest.Mock;

const membersButtonName = /Default role for new members/;
const guestsButtonName = /Default role for new guests/;
const optionName = (label: string) => new RegExp(`^${label}\\b`);

describe('components/channel_members_rhs/DefaultMemberRole', () => {
    const makeChannel = (overrides: Partial<Channel> = {}) => ({
        id: 'channel_id',
        name: 'channel-name',
        display_name: 'Channel Name',
        type: 'O' as ChannelType,
        team_id: 'team_id',
        ...overrides,
    }) as Channel;

    const stateWithFlag = (enabled: boolean) => {
        const config: Record<string, string> = {FeatureFlagReadOnlyChannelMembers: enabled ? 'true' : 'false'};
        return {entities: {general: {config}}};
    };

    const renderControl = (channel: Channel = makeChannel(), flagEnabled = true) => {
        return renderWithContext(<DefaultMemberRole channel={channel}/>, stateWithFlag(flagEnabled));
    };

    beforeEach(() => {
        mockCanManageChannelRoles = true;
        mockedPatchChannel.mockReset();
        mockedPatchChannel.mockReturnValue(() => Promise.resolve({data: {}}));
    });

    describe('visibility', () => {
        test('is shown for a public channel with the feature flag on and manage_channel_roles', () => {
            renderControl();

            expect(screen.getByTestId('defaultMemberRole')).toBeInTheDocument();
            expect(screen.getByRole('heading', {name: 'When people join'})).toBeInTheDocument();
            expect(screen.getByText('New members')).toBeInTheDocument();
            expect(screen.getByText('Joining, added or rejoining')).toBeInTheDocument();
            expect(screen.getByText('New guests')).toBeInTheDocument();
            expect(screen.getByText('Guest accounts added to this channel')).toBeInTheDocument();
        });

        test('is shown for a private channel', () => {
            renderControl(makeChannel({type: 'P'}));

            expect(screen.getByTestId('defaultMemberRole')).toBeInTheDocument();
        });

        test('shows the current roles as plain text without manage_channel_roles', () => {
            mockCanManageChannelRoles = false;
            renderControl(makeChannel({default_user_restriction: 'commenter'}));

            expect(screen.getByTestId('defaultMemberRole')).toBeInTheDocument();
            expect(screen.queryByRole('button')).not.toBeInTheDocument();
            expect(screen.getByTestId('defaultRoleValue-default_user_restriction')).toHaveTextContent('Commenter');
            expect(screen.getByTestId('defaultRoleValue-default_guest_restriction')).toHaveTextContent('Guest');
        });

        test('is hidden when the feature flag is off', () => {
            renderControl(makeChannel(), false);

            expect(screen.queryByTestId('defaultMemberRole')).not.toBeInTheDocument();
        });

        test.each([
            ['DM', 'D'],
            ['GM', 'G'],
        ])('is hidden for a %s channel', (_, type) => {
            renderControl(makeChannel({type: type as ChannelType}));

            expect(screen.queryByTestId('defaultMemberRole')).not.toBeInTheDocument();
        });
    });

    describe('current values', () => {
        test('shows Member and Guest when neither default is read-only', () => {
            renderControl();

            expect(screen.getByRole('button', {name: 'Default role for new members: Member'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Default role for new guests: Guest'})).toBeInTheDocument();
        });

        test('shows Read-only for the defaults that are on', () => {
            renderControl(makeChannel({default_user_restriction: 'read_only', default_guest_restriction: ''}));

            expect(screen.getByRole('button', {name: 'Default role for new members: Read-only'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Default role for new guests: Guest'})).toBeInTheDocument();
        });

        test('follows the channel when it changes in the store', () => {
            const {rerender} = renderControl();
            expect(screen.getByRole('button', {name: 'Default role for new guests: Guest'})).toBeInTheDocument();

            rerender(<DefaultMemberRole channel={makeChannel({default_guest_restriction: 'read_only'})}/>);
            expect(screen.getByRole('button', {name: 'Default role for new guests: Read-only'})).toBeInTheDocument();
        });
    });

    describe('changing a default', () => {
        test('choosing Read-only for members patches default_user_restriction', async () => {
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledTimes(1);
            });
            expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_user_restriction: 'read_only'});
        });

        test('choosing Read-only for guests patches default_guest_restriction', async () => {
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledTimes(1);
            });
            expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_guest_restriction: 'read_only'});
        });

        test('choosing Commenter for members patches default_user_restriction', async () => {
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Commenter')}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_user_restriction: 'commenter'});
            });
        });

        test('lists every role with a hint and checks the current one', async () => {
            renderControl(makeChannel({default_guest_restriction: 'commenter'}));

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));

            const options = screen.getAllByRole('menuitemradio');
            expect(options.map((option) => option.getAttribute('data-testid'))).toEqual([
                'channelRoleOption-guest',
                'channelRoleOption-commenter',
                'channelRoleOption-read_only',
            ]);
            expect(options.map((option) => option.getAttribute('aria-checked'))).toEqual(['false', 'true', 'false']);
            expect(screen.getByText('New guests can post')).toBeInTheDocument();
            expect(screen.getByText('New people can reply in threads but not start posts')).toBeInTheDocument();
            expect(screen.getByText('New people can read but not post')).toBeInTheDocument();
        });

        test('choosing Member turns the member default off', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only', default_guest_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Member')}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_user_restriction: ''});
            });
        });

        test('choosing Guest turns the guest default off', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only', default_guest_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Guest')}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_guest_restriction: ''});
            });
        });

        test('choosing the current option does not patch the channel', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));

            expect(mockedPatchChannel).not.toHaveBeenCalled();
        });

        test('shows the server error inline when the patch fails', async () => {
            mockedPatchChannel.mockReturnValue(() => Promise.resolve({error: {message: 'Not allowed to do that'}}));
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));

            expect(await screen.findByRole('alert')).toHaveTextContent('Not allowed to do that');
        });

        test('keeps the menu open on error and clears it when the retry succeeds', async () => {
            mockedPatchChannel.mockReturnValueOnce(() => Promise.resolve({error: {message: 'Not allowed to do that'}}));
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));
            expect(await screen.findByRole('alert')).toBeInTheDocument();

            expect(screen.getByRole('menu')).toBeInTheDocument();

            await userEvent.click(screen.getByRole('menuitemradio', {name: optionName('Read-only')}));

            await waitFor(() => {
                expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            });
            expect(mockedPatchChannel).toHaveBeenCalledTimes(2);
        });
    });
});
