// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {ChannelType} from '@mattermost/types/channels';

import LeaveChannelModal from 'components/leave_channel_modal/leave_channel_modal';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {boardChannelsState, spaceChannelsState} from 'utils/channel_kind_test_utils';

describe('components/LeaveChannelModal', () => {
    const channels = {
        'channel-1': {
            id: 'channel-1',
            name: 'test-channel-1',
            display_name: 'Test Channel 1',
            type: ('P' as ChannelType),
            team_id: 'team-1',
            header: '',
            purpose: '',
            creator_id: '',
            scheme_id: '',
            group_constrained: false,
            create_at: 0,
            update_at: 0,
            delete_at: 0,
            last_post_at: 0,
            last_root_post_at: 0,
        },
        'channel-2': {
            id: 'channel-2',
            name: 'test-channel-2',
            display_name: 'Test Channel 2',
            team_id: 'team-1',
            type: ('P' as ChannelType),
            header: '',
            purpose: '',
            creator_id: '',
            scheme_id: '',
            group_constrained: false,
            create_at: 0,
            update_at: 0,
            delete_at: 0,
            last_post_at: 0,
            last_root_post_at: 0,
        },
        'town-square': {
            id: 'town-square-id',
            name: 'town-square',
            display_name: 'Town Square',
            type: ('O' as ChannelType),
            team_id: 'team-1',
            header: '',
            purpose: '',
            creator_id: '',
            scheme_id: '',
            group_constrained: false,
            create_at: 0,
            update_at: 0,
            delete_at: 0,
            last_post_at: 0,
            last_root_post_at: 0,
        },
    };

    test('should fail to leave channel', async () => {
        const props = {
            channel: channels['channel-1'],
            actions: {
                leaveChannel: jest.fn().mockImplementation(() => {
                    const error = {
                        message: 'error leaving channel',
                    };

                    return Promise.resolve({error});
                }),
            },
            onExited: jest.fn(),
            callback: jest.fn(),
        };
        renderWithContext(
            <LeaveChannelModal
                {...props}
            />,
        );

        // Click the confirm button
        await userEvent.click(screen.getByRole('button', {name: 'Yes, leave channel'}));

        await waitFor(() => {
            expect(props.actions.leaveChannel).toHaveBeenCalledTimes(1);
        });
        expect(props.callback).toHaveBeenCalledTimes(0);
    });

    test('should render policy variant for a policy enforced public channel and offer Mute instead', async () => {
        const policyChannel = {
            ...channels['town-square'],
            policy_enforced: true,
        };

        const muteChannel = jest.fn().mockResolvedValue({data: true});
        const leaveChannel = jest.fn().mockResolvedValue({data: true});

        renderWithContext(
            <LeaveChannelModal
                channel={policyChannel}
                currentUserId={'user-1'}
                isMuted={false}
                onExited={jest.fn()}
                actions={{
                    leaveChannel,
                    muteChannel,
                }}
            />,
        );

        expect(screen.getByText("You're part of this channel's membership policy. If you leave, you will not be automatically re-added.")).toBeInTheDocument();
        expect(screen.getByText('To stay a member without notifications, you can mute this channel instead.')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Mute instead'}));

        await waitFor(() => {
            expect(muteChannel).toHaveBeenCalledTimes(1);
        });
        expect(muteChannel).toHaveBeenCalledWith('user-1', policyChannel.id);
        expect(leaveChannel).not.toHaveBeenCalled();
    });

    test('should keep modal open when Mute instead fails', async () => {
        const policyChannel = {
            ...channels['town-square'],
            policy_enforced: true,
        };

        const muteChannel = jest.fn().mockResolvedValue({error: {message: 'mute failed'}});
        const leaveChannel = jest.fn().mockResolvedValue({data: true});
        const onExited = jest.fn();

        renderWithContext(
            <LeaveChannelModal
                channel={policyChannel}
                currentUserId={'user-1'}
                isMuted={false}
                onExited={onExited}
                actions={{
                    leaveChannel,
                    muteChannel,
                }}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Mute instead'}));

        await waitFor(() => {
            expect(muteChannel).toHaveBeenCalledTimes(1);
        });

        // Modal stays open on failure so the user can retry or choose to leave instead.
        expect(screen.getByRole('button', {name: 'Mute instead'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Leave channel'})).toBeInTheDocument();
        expect(onExited).not.toHaveBeenCalled();
    });

    test('should hide mute hint when channel is already muted', async () => {
        const policyChannel = {
            ...channels['town-square'],
            policy_enforced: true,
        };

        const muteChannel = jest.fn();
        const leaveChannel = jest.fn().mockResolvedValue({data: true});

        renderWithContext(
            <LeaveChannelModal
                channel={policyChannel}
                currentUserId={'user-1'}
                isMuted={true}
                onExited={jest.fn()}
                actions={{
                    leaveChannel,
                    muteChannel,
                }}
            />,
        );

        expect(screen.queryByText('To stay a member without notifications, you can mute this channel instead.')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Mute instead'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Leave channel'}));

        await waitFor(() => {
            expect(leaveChannel).toHaveBeenCalledTimes(1);
        });
        expect(muteChannel).not.toHaveBeenCalled();
    });

    test('says board for a private board', () => {
        renderWithContext(
            <LeaveChannelModal
                channel={channels['channel-1']}
                onExited={jest.fn()}
                actions={{leaveChannel: jest.fn()}}
            />,
            boardChannelsState('channel-1'),
        );

        expect(screen.getByText(/Leave Private Board/)).toBeInTheDocument();
        expect(screen.getByText(/Are you sure you wish to leave the private board/)).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Yes, leave board'})).toBeInTheDocument();
        expect(screen.queryByText(/Leave Private Channel/)).not.toBeInTheDocument();
        expect(screen.queryByText(/private channel/)).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Yes, leave channel'})).not.toBeInTheDocument();
    });

    test('says board for a public board', () => {
        renderWithContext(
            <LeaveChannelModal
                channel={channels['town-square']}
                onExited={jest.fn()}
                actions={{leaveChannel: jest.fn()}}
            />,
            boardChannelsState('town-square-id'),
        );

        expect(screen.getByText(/Leave Board/)).toBeInTheDocument();
        expect(screen.getByText(/Are you sure you wish to leave the board/)).toBeInTheDocument();
        expect(screen.queryByText(/channel/i)).not.toBeInTheDocument();
    });

    test('says space for a private space', () => {
        renderWithContext(
            <LeaveChannelModal
                channel={channels['channel-1']}
                onExited={jest.fn()}
                actions={{leaveChannel: jest.fn()}}
            />,
            spaceChannelsState('team-1', 'channel-1'),
        );

        expect(screen.getByText(/Leave private space/)).toBeInTheDocument();
        expect(screen.getByText(/Are you sure you wish to leave the private space/)).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Yes, leave space'})).toBeInTheDocument();
        expect(screen.queryByText(/private channel/i)).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Yes, leave channel'})).not.toBeInTheDocument();
    });

    test('says space for a public space', () => {
        renderWithContext(
            <LeaveChannelModal
                channel={channels['town-square']}
                onExited={jest.fn()}
                actions={{leaveChannel: jest.fn()}}
            />,
            spaceChannelsState('team-1', 'town-square-id'),
        );

        expect(screen.getByText(/Leave space/)).toBeInTheDocument();
        expect(screen.queryByText(/channel/i)).not.toBeInTheDocument();
    });

    test('says board for a policy enforced public board', () => {
        renderWithContext(
            <LeaveChannelModal
                channel={{...channels['town-square'], policy_enforced: true}}
                currentUserId={'user-1'}
                isMuted={false}
                onExited={jest.fn()}
                actions={{
                    leaveChannel: jest.fn(),
                    muteChannel: jest.fn(),
                }}
            />,
            boardChannelsState('town-square-id'),
        );

        expect(screen.getByText('Leave Town Square board')).toBeInTheDocument();
        expect(screen.getByText("You're part of this board's membership policy. If you leave, you will not be automatically re-added.")).toBeInTheDocument();
        expect(screen.getByText('To stay a member without notifications, you can mute this board instead.')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Leave board'})).toBeInTheDocument();
        expect(screen.queryByText(/channel/i)).not.toBeInTheDocument();
    });
});
