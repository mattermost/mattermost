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
            expect(screen.getByText('Default role for new members')).toBeInTheDocument();
            expect(screen.getByText('Applies to people who join or are added later. Existing members are unchanged.')).toBeInTheDocument();
        });

        test('is shown for a private channel', () => {
            renderControl(makeChannel({type: 'P'}));

            expect(screen.getByTestId('defaultMemberRole')).toBeInTheDocument();
        });

        test('is hidden without manage_channel_roles', () => {
            mockCanManageChannelRoles = false;
            renderControl();

            expect(screen.queryByTestId('defaultMemberRole')).not.toBeInTheDocument();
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
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledTimes(1);
            });
            expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_user_restriction: 'read_only'});
        });

        test('choosing Read-only for guests patches default_guest_restriction', async () => {
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledTimes(1);
            });
            expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_guest_restriction: 'read_only'});
        });

        test('choosing Member turns the member default off', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only', default_guest_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Member'}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_user_restriction: ''});
            });
        });

        test('choosing Guest turns the guest default off', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only', default_guest_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Guest'}));

            await waitFor(() => {
                expect(mockedPatchChannel).toHaveBeenCalledWith('channel_id', {default_guest_restriction: ''});
            });
        });

        test('choosing the current option does not patch the channel', async () => {
            renderControl(makeChannel({default_user_restriction: 'read_only'}));

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));

            expect(mockedPatchChannel).not.toHaveBeenCalled();
        });

        test('shows the server error inline when the patch fails', async () => {
            mockedPatchChannel.mockReturnValue(() => Promise.resolve({error: {message: 'Not allowed to do that'}}));
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));

            expect(await screen.findByRole('alert')).toHaveTextContent('Not allowed to do that');
        });

        test('clears the error on the next successful change', async () => {
            mockedPatchChannel.mockReturnValueOnce(() => Promise.resolve({error: {message: 'Not allowed to do that'}}));
            renderControl();

            await userEvent.click(screen.getByRole('button', {name: membersButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));
            expect(await screen.findByRole('alert')).toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: guestsButtonName}));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Read-only'}));

            await waitFor(() => {
                expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            });
        });
    });
});
