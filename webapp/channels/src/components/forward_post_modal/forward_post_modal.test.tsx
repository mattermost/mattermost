// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useRef} from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import ForwardPostModal from '.';

// Stands in for the async channel picker: shows which channel types it was limited to, and those
// of its first render, which the real one builds its Recent list from. It lets the test pick a DM
// with someone the user hasn't messaged yet, or an existing one.
function MockChannelSelect({validChannelTypes, onSelect}: {validChannelTypes?: string[]; onSelect: (option: unknown) => void}) {
    const initial = useRef(validChannelTypes);
    return (
        <div>
            <span data-testid='valid-channel-types'>{validChannelTypes ? validChannelTypes.join(',') : 'all'}</span>
            <span data-testid='initial-channel-types'>{initial.current ? initial.current.join(',') : 'all'}</span>
            <button onClick={() => onSelect({value: 'other_user', label: 'other_user', details: {id: 'other_user', type: 'D', userId: 'other_user'}})}>
                {'pick dm'}
            </button>
            <button onClick={() => onSelect({value: 'dm_id', label: 'other_user', details: {id: 'dm_id', type: 'D', userId: 'other_user'}})}>
                {'pick existing dm'}
            </button>
            <button onClick={() => onSelect({value: 'gm_id', label: 'gm', details: {id: 'gm_id', type: 'G', team_id: ''}})}>
                {'pick gm'}
            </button>
        </div>
    );
}
jest.mock('./forward_post_channel_select', () => ({
    __esModule: true,
    default: (props: {validChannelTypes?: string[]; onSelect: (option: unknown) => void}) => <MockChannelSelect {...props}/>,
    makeSelectedChannelOption: jest.fn(),
}));
jest.mock('./forward_post_comment_input', () => () => null);
jest.mock('components/post_view/post_message_preview', () => () => null);

describe('components/forward_post_modal', () => {
    const channel = TestHelper.getChannelMock({id: 'channel_id', type: 'O', team_id: 'team_id'});
    const post = TestHelper.getPostMock({id: 'post_id', channel_id: channel.id});

    function makeState(dmGmWriteAllowed: boolean): DeepPartial<GlobalState> {
        return {
            entities: {
                general: {config: {FeatureFlagPermissionPolicies: 'true'}},
                channels: {channels: {[channel.id]: channel}},
                teams: {currentTeamId: 'team_id', teams: {team_id: TestHelper.getTeamMock({id: 'team_id'})}},
                users: {currentUserId: 'current_user_id', profiles: {current_user_id: TestHelper.getUserMock({id: 'current_user_id'})}},
                renderPermissions: {byResource: {permission: {'': {dm_gm_write_access: {allowed: dmGmWriteAllowed, evaluated: true, generation: 1}}}}},
            },
        };
    }

    it('should offer only channels as targets while dm_gm_write_access denies', async () => {
        renderWithContext(<ForwardPostModal post={post}/>, makeState(false));

        expect(screen.getByTestId('valid-channel-types')).toHaveTextContent('O,P');

        await userEvent.click(screen.getByText('pick dm'));
        expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled();
    });

    it('should offer conversations as targets while dm_gm_write_access allows', async () => {
        renderWithContext(<ForwardPostModal post={post}/>, makeState(true));

        expect(screen.getByTestId('valid-channel-types')).toHaveTextContent('all');

        await userEvent.click(screen.getByText('pick dm'));
        expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
    });

    it('should not offer forwarding to an existing DM whose other member a Write rule denies', async () => {
        const dm = TestHelper.getChannelMock({id: 'dm_id', type: 'D', team_id: '', name: 'current_user_id__other_user'});
        renderWithContext(<ForwardPostModal post={post}/>, {
            entities: {
                ...makeState(true).entities,
                channels: {channels: {[channel.id]: channel, [dm.id]: dm}},
                renderPermissions: {byResource: {permission: {
                    '': {dm_gm_write_access: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1}},
                    [dm.id]: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 1}},
                }}},
            },
        });

        await userEvent.click(screen.getByText('pick existing dm'));
        expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled();
    });

    describe('while a rule about the members decides', () => {
        const gm = TestHelper.getChannelMock({id: 'gm_id', type: 'G', team_id: '', name: 'gm_name'});
        const dm = TestHelper.getChannelMock({id: 'dm_id', type: 'D', team_id: '', name: 'current_user_id__other_user'});
        const sessionDependsOnMembers = {
            dm_gm_start: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1},
            dm_gm_read_access: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1},
            dm_gm_write_access: {allowed: true, evaluated: true, depends_on_other_users: true, generation: 1},
        };

        // The user's role grants create_post, so only the policy decides.
        function makeMembersState(decisions: Record<string, Record<string, {allowed: boolean; evaluated: boolean; generation: number}>>): DeepPartial<GlobalState> {
            return {
                entities: {
                    ...makeState(true).entities,
                    channels: {channels: {[channel.id]: channel, [gm.id]: gm, [dm.id]: dm}},
                    users: {currentUserId: 'current_user_id', profiles: {current_user_id: TestHelper.getUserMock({id: 'current_user_id', roles: 'system_user'})}},
                    roles: {roles: {system_user: TestHelper.getRoleMock({name: 'system_user', permissions: ['create_post']})}},
                    renderPermissions: {byResource: {permission: {'': sessionDependsOnMembers, ...decisions}}},
                },
            };
        }

        afterEach(() => {
            jest.restoreAllMocks();
        });

        it('should forward to a GM the user may write in', async () => {
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({[gm.id]: {dm_gm_write_access: {allowed: true, evaluated: true, generation: 1}}}));

            await userEvent.click(screen.getByText('pick gm'));
            expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
        });

        it('should not forward to a GM whose members a Write rule denies', async () => {
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({[gm.id]: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 1}}}));

            await userEvent.click(screen.getByText('pick gm'));
            expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled();
            expect(screen.getByRole('alert')).toHaveTextContent('You can\'t forward messages to this conversation.');
        });

        it('should ask for the Write decision of a GM picked', async () => {
            const search = jest.spyOn(Client4, 'searchAccessControlDecisionActions').mockResolvedValue({
                decisions: {dm_gm_write_access: {allowed: false, evaluated: true}},
            } as any);
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({}));

            await userEvent.click(screen.getByText('pick gm'));

            expect(search).toHaveBeenCalledWith('permission', '', ['dm_gm_write_access'], {channel_id: gm.id});
            await waitFor(() => expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled());
        });

        it('should ask whether a person found by search can be messaged, and refuse once denied', async () => {
            const search = jest.spyOn(Client4, 'searchAccessControlDecisionActions').mockImplementation(async (_type, _id, actions = []) => ({
                decisions: {[actions[0]]: {allowed: actions[0] !== 'dm_gm_start', evaluated: true}},
            } as any));
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({}));

            await userEvent.click(screen.getByText('pick dm'));

            expect(search).toHaveBeenCalledWith('permission', '', ['dm_gm_start'], {other_user_ids: ['other_user']});
            expect(search).toHaveBeenCalledWith('permission', '', ['dm_gm_read_access'], {other_user_ids: ['other_user']});
            expect(search).toHaveBeenCalledWith('permission', '', ['dm_gm_write_access'], {other_user_ids: ['other_user']});
            await waitFor(() => expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled());
            expect(screen.getByRole('alert')).toHaveTextContent('You can\'t start a conversation with this person.');
        });

        it('should forward to a person a rule allows', async () => {
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({
                'users:other_user': {
                    dm_gm_start: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_read_access: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_write_access: {allowed: true, evaluated: true, generation: 1},
                },
            }));

            await userEvent.click(screen.getByText('pick dm'));
            expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
        });

        it('should not forward to a person a Write rule denies, though a DM with them could be started', async () => {
            renderWithContext(<ForwardPostModal post={post}/>, makeMembersState({
                'users:other_user': {
                    dm_gm_start: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_read_access: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_write_access: {allowed: false, evaluated: true, generation: 1},
                },
            }));

            await userEvent.click(screen.getByText('pick dm'));
            expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled();
            expect(screen.getByRole('alert')).toHaveTextContent('You can\'t forward messages to this conversation.');
        });

        it('should show why, and not forward, when the DM can\'t be created', async () => {
            jest.spyOn(Client4, 'createDirectChannel').mockRejectedValue(new Error('the server refused'));
            const createPost = jest.spyOn(Client4, 'createPost');
            const state = makeMembersState({
                'users:other_user': {
                    dm_gm_start: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_read_access: {allowed: true, evaluated: true, generation: 1},
                    dm_gm_write_access: {allowed: true, evaluated: true, generation: 1},
                },
            });

            // No DM with the person yet, so forwarding has to create one.
            state.entities!.channels = {channels: {[channel.id]: channel}};
            renderWithContext(<ForwardPostModal post={post}/>, state);

            await userEvent.click(screen.getByText('pick dm'));
            await userEvent.click(screen.getByRole('button', {name: 'Forward'}));

            expect(await screen.findByText('the server refused')).toBeInTheDocument();
            expect(createPost).not.toHaveBeenCalled();

            // The failure doesn't lock Forward: it can be retried, and another pick clears it.
            expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
            await userEvent.click(screen.getByText('pick gm'));
            expect(screen.queryByText('the server refused')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
        });

        it('should not forward a DM post back into a DM whose other member a Write rule denies', () => {
            const dmPost = TestHelper.getPostMock({id: 'dm_post_id', channel_id: dm.id});
            renderWithContext(<ForwardPostModal post={dmPost}/>, makeMembersState({[dm.id]: {dm_gm_write_access: {allowed: false, evaluated: true, generation: 1}}}));

            expect(screen.getByRole('button', {name: 'Forward'})).toBeDisabled();
            expect(screen.getByRole('alert')).toHaveTextContent('You can\'t forward messages to this conversation.');
        });

        it('should forward a DM post back into a DM the user may write in', () => {
            const dmPost = TestHelper.getPostMock({id: 'dm_post_id', channel_id: dm.id});
            renderWithContext(<ForwardPostModal post={dmPost}/>, makeMembersState({[dm.id]: {dm_gm_write_access: {allowed: true, evaluated: true, generation: 1}}}));

            expect(screen.getByRole('button', {name: 'Forward'})).toBeEnabled();
        });
    });

    it('should rebuild the channel picker when dm_gm_write_access changes while open', () => {
        const {updateStoreState} = renderWithContext(<ForwardPostModal post={post}/>, makeState(false));
        expect(screen.getByTestId('initial-channel-types')).toHaveTextContent('O,P');

        updateStoreState({entities: {renderPermissions: {byResource: {permission: {'': {dm_gm_write_access: {allowed: true, evaluated: true, generation: 2}}}}}}});

        expect(screen.getByTestId('initial-channel-types')).toHaveTextContent('all');
    });
});
