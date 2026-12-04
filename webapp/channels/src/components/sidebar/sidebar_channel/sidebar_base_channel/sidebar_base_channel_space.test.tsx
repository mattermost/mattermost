// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import SidebarBaseChannel from 'components/sidebar/sidebar_channel/sidebar_base_channel/sidebar_base_channel';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/sidebar/sidebar_channel/sidebar_channel_link', () => {
    return ({label, link, icon, ariaLabelPrefix}: {label: string; link: string; icon: React.ReactNode; ariaLabelPrefix?: string}) => (
        <a
            href={link}
            aria-label={`${label} ${ariaLabelPrefix}`.toLowerCase()}
        >
            {icon}
            {label}
        </a>
    );
});

describe('components/sidebar/sidebar_channel/sidebar_base_channel for a space', () => {
    const actions = {
        leaveChannel: jest.fn(),
        openModal: jest.fn(),
    };

    const state = {
        entities: {
            general: {config: {FeatureFlagSpaces: 'true'}},
            teams: {currentTeamId: 'team1'},
            spaces: {
                byTeam: {
                    team1: [{id: 'space1', team_id: 'team1', name: 'incident', display_name: 'Incident response', type: 'O' as const, purpose: '', is_member: true}],
                },
            },
        },
    };

    test('links to the space URL and shows the space icon', () => {
        const {container} = renderWithContext(
            <SidebarBaseChannel
                channel={TestHelper.getChannelMock({id: 'space1', name: 'incident', display_name: 'Incident response', type: 'O'})}
                currentTeamName='team_name'
                actions={actions}
            />,
            state,
        );

        expect(screen.getByRole('link', {name: 'incident response space'})).toHaveAttribute('href', '/team_name/spaces/incident');
        expect(container.querySelector('.icon-layers-outline')).toBeInTheDocument();
        expect(container.querySelector('.icon-globe')).not.toBeInTheDocument();
    });

    test('keeps linking a channel that is not a space to its channel URL', () => {
        renderWithContext(
            <SidebarBaseChannel
                channel={TestHelper.getChannelMock({id: 'channel1', name: 'town-square', display_name: 'Town square', type: 'O'})}
                currentTeamName='team_name'
                actions={actions}
            />,
            state,
        );

        expect(screen.getByRole('link', {name: 'town square public channel'})).toHaveAttribute('href', '/team_name/channels/town-square');
    });
});
