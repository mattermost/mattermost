// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import SidebarSpaces from './sidebar_spaces';

jest.mock('../sidebar_channel', () => ({channelId, isCategoryCollapsed}: {channelId: string; isCategoryCollapsed: boolean}) => (
    <li
        data-testid={`child-${channelId}`}
        data-section-collapsed={String(isCategoryCollapsed)}
    >
        <a href={`/team-name/channels/${channelId}`}>{channelId}</a>
    </li>
));

function makeChannel(id: string, displayName: string, spaceId = '') {
    return TestHelper.getChannelMock({id, name: id, display_name: displayName, team_id: 'team1', space_id: spaceId, delete_at: 0});
}

function makeState(overrides: DeepPartial<GlobalState> = {}): DeepPartial<GlobalState> {
    const space = makeChannel('space1', 'Incident response');
    const child = makeChannel('child1', 'War room', 'space1');
    const outsideChild = makeChannel('child2', 'Postmortems', 'space2');

    const base: DeepPartial<GlobalState> = {
        entities: {
            general: {config: {FeatureFlagSpaces: 'true'}},
            teams: {
                currentTeamId: 'team1',
                teams: {team1: TestHelper.getTeamMock({id: 'team1', name: 'team-name'})},
            },
            users: {currentUserId: 'user1', profiles: {user1: TestHelper.getUserMock({id: 'user1', locale: 'en'})}},
            channels: {
                currentChannelId: 'child1',
                channels: {space1: space, child1: child, child2: outsideChild},
                messageCounts: {space1: {total: 10}, child1: {total: 10}, child2: {total: 10}},
                myMembers: {
                    space1: {channel_id: 'space1', user_id: 'user1', notify_props: {}, mention_count: 0, msg_count: 10},
                    child1: {channel_id: 'child1', user_id: 'user1', notify_props: {}, mention_count: 0, msg_count: 10},
                    child2: {channel_id: 'child2', user_id: 'user1', notify_props: {}, mention_count: 3, msg_count: 7},
                },
            },
            spaces: {
                byTeam: {
                    team1: [
                        {id: 'space1', team_id: 'team1', name: 'space1', display_name: 'Incident response', type: 'O', purpose: '', is_member: true},
                        {id: 'space2', team_id: 'team1', name: 'space2', display_name: 'Security reviews', type: 'P', purpose: '', is_member: false},
                    ],
                },
            },
        },
    };

    return {...base, ...overrides, entities: {...base.entities, ...overrides.entities}};
}

describe('components/sidebar/sidebar_spaces', () => {
    const setChannelRef = jest.fn();

    beforeEach(() => {
        jest.spyOn(Client4, 'savePreferences').mockResolvedValue({status: 'OK'});
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('renders nothing when there are no spaces to show', () => {
        const state = makeState({entities: {spaces: {byTeam: {team1: []}}}});

        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, state);

        expect(screen.queryByTestId('sidebarSpaces')).not.toBeInTheDocument();
    });

    test('renders nothing when the feature is off', () => {
        const state = makeState({entities: {general: {config: {FeatureFlagSpaces: 'false'}}}});

        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, state);

        expect(screen.queryByTestId('sidebarSpaces')).not.toBeInTheDocument();
    });

    test('hands the row element to setChannelRef and takes it back when the row unmounts', () => {
        const refs = jest.fn();
        const {unmount} = renderWithContext(<SidebarSpaces setChannelRef={refs}/>, makeState());

        expect(refs).toHaveBeenCalledWith('space1', expect.any(HTMLElement));

        refs.mockClear();
        unmount();

        expect(refs).toHaveBeenCalledWith('space1', null);
    });

    test('renders a member space as a link to its space URL with its children beneath it', () => {
        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        expect(screen.getByRole('button', {name: 'SPACES'})).toHaveAttribute('aria-expanded', 'true');

        const link = screen.getByRole('link', {name: /Incident response/});
        expect(link).toHaveAttribute('href', '/team-name/spaces/space1');
        expect(screen.getByTestId('child-child1')).toBeInTheDocument();
    });

    test('renders a space the user is not in as a header that is not a link and is disabled', () => {
        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        expect(screen.queryByRole('link', {name: /Security reviews/})).not.toBeInTheDocument();

        const header = screen.getByText('Security reviews').closest('[aria-disabled="true"]');
        expect(header).toBeInTheDocument();
        expect(header).not.toHaveAttribute('href');
        expect(header).not.toHaveAttribute('tabindex');
        expect(header).toHaveAccessibleDescription('You\'re not a member of this space');
    });

    test('keeps the children of a space the user is not in reachable', () => {
        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        expect(screen.getByRole('link', {name: 'child2'})).toBeInTheDocument();
    });

    test('shows the mentions of the children on the row of a space the user is not in', () => {
        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        const header = screen.getByText('Security reviews').closest('[aria-disabled="true"]');
        expect(header).toHaveTextContent('3');
    });

    test('marks the space as the current page only while it is the current channel', () => {
        const {unmount} = renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        expect(screen.getByRole('link', {name: /Incident response/})).not.toHaveAttribute('aria-current');
        unmount();

        renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState({entities: {channels: {currentChannelId: 'space1'}}}));

        expect(screen.getByRole('link', {name: /Incident response/})).toHaveAttribute('aria-current', 'page');
    });

    test('toggles the section and passes the collapsed state to the children', async () => {
        const {store} = renderWithContext(<SidebarSpaces setChannelRef={setChannelRef}/>, makeState());

        expect(screen.getByTestId('child-child1')).toHaveAttribute('data-section-collapsed', 'false');

        await userEvent.click(screen.getByRole('button', {name: 'SPACES'}));

        expect(screen.getByRole('button', {name: 'SPACES'})).toHaveAttribute('aria-expanded', 'false');
        expect(screen.getByTestId('child-child1')).toHaveAttribute('data-section-collapsed', 'true');
        expect(store.getState().entities.preferences.myPreferences['sidebar_settings--spaces_section_collapsed'].value).toBe('true');
    });
});
