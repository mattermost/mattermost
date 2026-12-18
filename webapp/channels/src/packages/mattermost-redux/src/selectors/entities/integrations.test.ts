// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepFreezeAndThrowOnMutation from 'mattermost-redux/utils/deep_freeze';

import {getAllCommands, getAutocompleteCommandsList, getCommandsInCurrentTeam, getFilteredIncomingHooks, getOutgoingHooksInCurrentTeam} from './integrations';

import TestHelper from '../../../test/test_helper';

describe('Selectors.Integrations', () => {
    TestHelper.initBasic();

    const team1 = TestHelper.fakeTeamWithId();
    const team2 = TestHelper.fakeTeamWithId();

    const hook1 = TestHelper.fakeOutgoingHookWithId(team1.id);
    const hook2 = TestHelper.fakeOutgoingHookWithId(team1.id);
    const hook3 = TestHelper.fakeOutgoingHookWithId(team2.id);

    const hooks = {[hook1.id]: hook1, [hook2.id]: hook2, [hook3.id]: hook3};

    const incomingHook1 = {...TestHelper.testIncomingHook(), team_id: team1.id};
    const incomingHook2 = {...TestHelper.testIncomingHook(), team_id: team2.id};
    const incomingHooks = {[incomingHook1.id]: incomingHook1, [incomingHook2.id]: incomingHook2};

    const command1 = {...TestHelper.testCommand(team1.id), id: TestHelper.generateId(), auto_complete: false};
    const command2 = {...TestHelper.testCommand(team2.id), id: TestHelper.generateId()};
    const command3 = TestHelper.testCommand(team1.id);
    const command4 = TestHelper.testCommand(team2.id);

    const commands = {[command1.id]: command1, [command2.id]: command2};
    const systemCommands = {[command3.trigger]: command3, [command4.trigger]: command4};

    const testState = deepFreezeAndThrowOnMutation({
        entities: {
            teams: {
                currentTeamId: team1.id,
            },
            integrations: {
                incomingHooks,
                outgoingHooks: hooks,
                commands,
                systemCommands,
            },
        },
    });

    it('should return outgoing hooks in current team', () => {
        const hooksInCurrentTeam1 = [hook1, hook2];
        expect(getOutgoingHooksInCurrentTeam(testState)).toEqual(hooksInCurrentTeam1);
    });

    it('should return the same outgoing hooks array until the hooks or the current team change', () => {
        const hooksInTeam1 = getOutgoingHooksInCurrentTeam(testState);
        const unrelatedChange = {...testState, entities: {...testState.entities, integrations: {...testState.entities.integrations, commands: {}}}};
        expect(getOutgoingHooksInCurrentTeam(unrelatedChange)).toBe(hooksInTeam1);

        const otherTeam = {...testState, entities: {...testState.entities, teams: {currentTeamId: team2.id}}};
        expect(getOutgoingHooksInCurrentTeam(otherTeam)).toEqual([hook3]);
    });

    it('should return the same incoming hooks array until the hooks or the current team change', () => {
        const hooksInTeam1 = getFilteredIncomingHooks(testState);
        expect(hooksInTeam1).toEqual([incomingHook1]);

        const unrelatedChange = {...testState, entities: {...testState.entities, integrations: {...testState.entities.integrations, commands: {}}}};
        expect(getFilteredIncomingHooks(unrelatedChange)).toBe(hooksInTeam1);

        const otherTeam = {...testState, entities: {...testState.entities, teams: {currentTeamId: team2.id}}};
        expect(getFilteredIncomingHooks(otherTeam)).toEqual([incomingHook2]);
    });

    it('should return the same custom commands array until the commands or the current team change', () => {
        const commandsInTeam1 = getCommandsInCurrentTeam(testState);
        expect(commandsInTeam1).toEqual([command1]);

        const unrelatedChange = {...testState, entities: {...testState.entities, integrations: {...testState.entities.integrations, outgoingHooks: {}}}};
        expect(getCommandsInCurrentTeam(unrelatedChange)).toBe(commandsInTeam1);

        const otherTeam = {...testState, entities: {...testState.entities, teams: {currentTeamId: team2.id}}};
        expect(getCommandsInCurrentTeam(otherTeam)).toEqual([command2]);
    });

    it('should get all commands', () => {
        const commandsInState = {...commands, ...systemCommands};
        expect(getAllCommands(testState)).toEqual(commandsInState);
    });

    it('should get all autocomplete commands by teamId', () => {
        const autocompleteCommandsForTeam = [command3];
        expect(getAutocompleteCommandsList(testState)).toEqual(autocompleteCommandsForTeam);
    });

    TestHelper.tearDown();
});
