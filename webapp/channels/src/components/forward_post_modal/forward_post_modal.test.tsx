// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useRef} from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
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

    it('should rebuild the channel picker when dm_gm_write_access changes while open', () => {
        const {updateStoreState} = renderWithContext(<ForwardPostModal post={post}/>, makeState(false));
        expect(screen.getByTestId('initial-channel-types')).toHaveTextContent('O,P');

        updateStoreState({entities: {renderPermissions: {byResource: {permission: {'': {dm_gm_write_access: {allowed: true, evaluated: true, generation: 2}}}}}}});

        expect(screen.getByTestId('initial-channel-types')).toHaveTextContent('all');
    });
});
