// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import {createMemoryHistory} from 'history';
import React from 'react';

import CommandsContainer from 'components/integrations/commands_container/commands_container';

import {renderWithContext} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

describe('components/integrations/CommandsContainer', () => {
    const team = TestHelper.getTeamMock({id: 'team_id', name: 'test'});
    const user = TestHelper.getUserMock({id: 'user_id'});
    const command = TestHelper.getCommandMock({id: 'command1', team_id: team.id, creator_id: user.id, display_name: 'My Command'});

    const initialState = {
        entities: {
            general: {
                config: {},
            },
            users: {
                currentUserId: user.id,
            },
        },
    };

    const renderInstalled = (loadCommandsAndProfilesForTeam: jest.Mock) => renderWithContext(
        <CommandsContainer
            team={team}
            user={user}
            users={{[user.id]: user}}
            commands={[command]}
            match={{url: '/test/integrations/commands'}}
            actions={{loadCommandsAndProfilesForTeam}}
            enableCommands={true}
        />,
        initialState,
        {history: createMemoryHistory({initialEntries: ['/test/integrations/commands/installed']})},
    );

    test('loads the team commands once and lists them', async () => {
        const load = jest.fn().mockResolvedValue({data: [command]});
        renderInstalled(load);

        expect(await screen.findByText('My Command')).toBeInTheDocument();
        expect(load).toHaveBeenCalledTimes(1);
        expect(load).toHaveBeenCalledWith(team.id);
        expect(screen.queryByText('Slash commands could not be loaded. Refresh the page to try again.')).not.toBeInTheDocument();
    });

    test('shows the load-error banner when the commands could not be loaded', async () => {
        renderInstalled(jest.fn().mockResolvedValue({error: {message: 'failed'}}));

        expect(await screen.findByText('Slash commands could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
    });
});
