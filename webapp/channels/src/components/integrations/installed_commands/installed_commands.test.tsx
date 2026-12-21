// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import type {Command} from '@mattermost/types/integrations';

import InstalledCommands from 'components/integrations/installed_commands/installed_commands';

import {renderWithContext, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/integrations/delete_integration_link', () => {
    const ReactMock = require('react');
    return {
        __esModule: true,
        default: (props: {onDelete: () => void}) => ReactMock.createElement('button', {onClick: props.onDelete}, 'Delete'),
    };
});

describe('components/integrations/InstalledCommands', () => {
    const team = TestHelper.getTeamMock({id: 'team_id', name: 'test'});
    const user = TestHelper.getUserMock({id: 'user_id'});

    const makeCommand = (n: number): Command => TestHelper.getCommandMock({
        id: `command${n}`,
        team_id: team.id,
        creator_id: user.id,
        display_name: `Command ${String(n).padStart(3, '0')}`,
        description: '',
        trigger: `trigger${n}`,
    });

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

    const defaultProps = {
        team,
        user,
        users: {[user.id]: user},
        commands: [makeCommand(2), makeCommand(1)],
        loading: false,
        loadError: 'none' as const,
        canManageOthersSlashCommands: true,
        actions: {
            regenCommandToken: jest.fn(),
            deleteCommand: jest.fn(),
        },
    };

    test('lists the commands sorted by name', () => {
        renderWithContext(<InstalledCommands {...defaultProps}/>, initialState);

        const names = screen.getAllByText(/^Command \d+$/).map((el) => el.textContent);
        expect(names).toEqual(['Command 001', 'Command 002']);
        expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
    });

    test('calls regenCommandToken and deleteCommand for the clicked command', async () => {
        const regenCommandToken = jest.fn();
        const deleteCommand = jest.fn();
        renderWithContext(
            <InstalledCommands
                {...defaultProps}
                actions={{regenCommandToken, deleteCommand}}
            />,
            initialState,
        );

        await userEvent.click(screen.getAllByRole('button', {name: 'Regenerate Token'})[0]);
        expect(regenCommandToken).toHaveBeenCalledWith('command1');

        await userEvent.click(screen.getAllByRole('button', {name: 'Delete'})[1]);
        expect(deleteCommand).toHaveBeenCalledWith('command2');
    });

    test('shows the empty state when the team has no commands', () => {
        renderWithContext(
            <InstalledCommands
                {...defaultProps}
                commands={[]}
            />,
            initialState,
        );

        expect(screen.getByText('No commands found')).toBeInTheDocument();
    });

    test('shows only the error, not the empty state, when the commands could not be loaded', () => {
        renderWithContext(
            <InstalledCommands
                {...defaultProps}
                commands={[]}
                loadError='full'
            />,
            initialState,
        );

        expect(screen.getByText('Slash commands could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        expect(screen.queryByText('No commands found')).not.toBeInTheDocument();
    });

    describe('with more than 50 commands', () => {
        const manyCommands = Array.from({length: 120}, (_, i) => makeCommand(120 - i));

        test('pages the list 50 at a time', async () => {
            renderWithContext(
                <InstalledCommands
                    {...defaultProps}
                    commands={manyCommands}
                />,
                initialState,
            );

            expect(screen.getByText('1 - 50 of 120')).toBeInTheDocument();
            expect(screen.getByText('Command 001')).toBeInTheDocument();
            expect(screen.getByText('Command 050')).toBeInTheDocument();
            expect(screen.queryByText('Command 051')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Previous page'})).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            expect(screen.getByText('51 - 100 of 120')).toBeInTheDocument();
            expect(screen.getByText('Command 051')).toBeInTheDocument();
            expect(screen.queryByText('Command 050')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            expect(screen.getByText('101 - 120 of 120')).toBeInTheDocument();
            expect(screen.getByText('Command 120')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Previous page'}));
            expect(screen.getByText('51 - 100 of 120')).toBeInTheDocument();
        });

        test('search covers every command and starts again at page 1', async () => {
            renderWithContext(
                <InstalledCommands
                    {...defaultProps}
                    commands={manyCommands}
                />,
                initialState,
            );

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            expect(screen.getByText('51 - 100 of 120')).toBeInTheDocument();

            await userEvent.type(screen.getByPlaceholderText('Search Slash Commands'), 'command 11');

            expect(screen.getByText('1 - 10 of 10')).toBeInTheDocument();
            expect(screen.getByText('Command 110')).toBeInTheDocument();
            expect(screen.getByText('Command 119')).toBeInTheDocument();
            expect(screen.queryByText('Command 001')).not.toBeInTheDocument();
        });
    });
});
