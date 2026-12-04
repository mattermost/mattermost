// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {spaceChannelsState} from 'utils/channel_kind_test_utils';

import Header from './header';

describe('components/channel_members_rhs/Header', () => {
    const channel = {id: 'channel1', team_id: 'team1', display_name: 'Roadmap'} as Channel;
    const props = {channel, canGoBack: false, onClose: jest.fn(), goBack: jest.fn()};

    test('titles the panel Members for a channel', () => {
        renderWithContext(<Header {...props}/>);

        expect(screen.getByRole('heading', {name: /^Members/})).toBeInTheDocument();
        expect(screen.queryByText('Space members')).not.toBeInTheDocument();
    });

    test('titles the panel Space members for a space', () => {
        renderWithContext(
            <Header {...props}/>,
            spaceChannelsState('team1', 'channel1'),
        );

        expect(screen.getByText('Space members')).toBeInTheDocument();
        expect(screen.getByText('Roadmap')).toBeInTheDocument();
    });
});
