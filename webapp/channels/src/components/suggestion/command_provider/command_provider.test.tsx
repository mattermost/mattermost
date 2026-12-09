// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as UserAgent from '@mattermost/shared/utils/user_agent';
import type {AutocompleteSuggestion} from '@mattermost/types/integrations';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';

import CommandProvider, {commandsGroup, CommandSuggestion} from './command_provider';

describe('CommandSuggestion', () => {
    const suggestion: AutocompleteSuggestion = {
        Suggestion: '/invite',
        Complete: '/invite',
        Hint: '@[username] ~[channel]',
        Description: 'Invite a user to a channel',
        IconData: '',
    };

    const baseProps = {
        id: 'test-suggestion',
        item: suggestion,
        isSelection: true,
        term: '/',
        matchedPretext: '',
        onClick: jest.fn(),
        onMouseMove: jest.fn(),
    };

    test('should render', () => {
        const {container} = renderWithContext(<CommandSuggestion {...baseProps} />);

        const titleElement = container.querySelector('.slash-command__title');
        expect(titleElement?.textContent).toEqual('invite @[username] ~[channel]');
    });
});

describe('CommandProvider', () => {
    describe('handlePretextChanged', () => {
        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        test('should only fetch command suggestions once typing pauses', () => {
            const f = Client4.getCommandAutocompleteSuggestionsList;
            const mockFunc = jest.fn().mockResolvedValue([]);
            Client4.getCommandAutocompleteSuggestionsList = mockFunc;

            const provider = new CommandProvider({
                teamId: 'current_team',
                channelId: 'current_channel',
                rootId: 'current_root',
            });

            provider.handlePretextChanged('/j', jest.fn());
            provider.handlePretextChanged('/ji', jest.fn());
            provider.handlePretextChanged('/jir', jest.fn());
            expect(mockFunc).not.toHaveBeenCalled();

            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
            expect(mockFunc).toHaveBeenCalledTimes(1);
            expect(mockFunc.mock.calls[0][0]).toBe('/jir');

            Client4.getCommandAutocompleteSuggestionsList = f;
        });

        test('should fetch command autocomplete results from the server', async () => {
            const f = Client4.getCommandAutocompleteSuggestionsList;

            const mockFunc = jest.fn().mockResolvedValue([
                {
                    Suggestion: 'issue',
                    Complete: 'jira issue',
                    Hint: 'hint',
                    IconData: 'icon_data',
                    Description: 'description',
                    type: 'commands',
                },
            ]);
            Client4.getCommandAutocompleteSuggestionsList = mockFunc;

            const provider = new CommandProvider({
                teamId: 'current_team',
                channelId: 'current_channel',
                rootId: 'current_root',
            });

            const callback = jest.fn();
            provider.handlePretextChanged('/jira issue', callback);
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
            await mockFunc();

            const expected = {
                matchedPretext: '/jira issue',
                groups: [
                    commandsGroup([
                        {
                            Complete: '/jira issue',
                            Suggestion: '/issue',
                            Hint: 'hint',
                            IconData: 'icon_data',
                            Description: 'description',
                            type: 'commands',
                        },
                    ]),
                ],
            };
            expect(callback).toHaveBeenCalledWith(expected);

            Client4.getCommandAutocompleteSuggestionsList = f;
        });

        test('should use the app command parser', async () => {
            const f = Client4.getCommandAutocompleteSuggestionsList;

            const mockFunc = jest.fn().mockResolvedValue([
                {
                    Suggestion: 'issue',
                    Complete: 'jira issue',
                    Hint: 'hint',
                    IconData: 'icon_data',
                    Description: 'description',
                    type: 'commands',
                },
            ]);
            Client4.getCommandAutocompleteSuggestionsList = mockFunc;

            const provider = new CommandProvider({
                teamId: 'current_team',
                channelId: 'current_channel',
                rootId: 'current_root',
            });

            const callback = jest.fn();
            provider.handlePretextChanged('/jira issue', callback);
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
            await mockFunc();

            const expected = {
                matchedPretext: '/jira issue',
                groups: [
                    commandsGroup([
                        {
                            Complete: '/jira issue',
                            Suggestion: '/issue',
                            Hint: 'hint',
                            IconData: 'icon_data',
                            Description: 'description',
                            type: 'commands',
                        },
                    ]),
                ],
            };
            expect(callback).toHaveBeenCalledWith(expected);

            Client4.getCommandAutocompleteSuggestionsList = f;
        });
    });
});

test('should forward pretext to handleWebapp unaltered (case-preserving)', () => {
    jest.useFakeTimers();
    const uaSpy = jest.spyOn(UserAgent, 'isMobile').mockReturnValue(false);

    const provider = new CommandProvider({
        teamId: 'current_team',
        channelId: 'current_channel',
        rootId: 'current_root',
    });

    const pretext = '/autolink set AbC Templ.';
    const cb = jest.fn();

    const webappSpy = jest.spyOn(provider as any, 'handleWebapp').mockImplementation(() => true);

    provider.handlePretextChanged(pretext, cb);
    jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);

    expect(webappSpy).toHaveBeenCalledTimes(1);
    expect(webappSpy.mock.calls[0][0]).toBe(pretext);

    webappSpy.mockRestore();
    uaSpy.mockRestore();
    jest.useRealTimers();
});

test('handleWebapp calls backend with command lowercased but args preserved', async () => {
    const original = Client4.getCommandAutocompleteSuggestionsList;
    const mock = jest.fn().mockResolvedValue([]);
    Client4.getCommandAutocompleteSuggestionsList = mock;

    const provider = new CommandProvider({
        teamId: 'current_team',
        channelId: 'current_channel',
        rootId: 'current_root',
    });

    const pretext = '/autolink set AbC Templ.';
    const cb = jest.fn();

    await (provider as any).handleWebapp(pretext, cb);

    expect(mock).toHaveBeenCalledTimes(1);

    const [argPretext, argTeamId, argOpts] = mock.mock.calls[0];

    const spaceIndex = pretext.indexOf(' ');
    const expected = spaceIndex === -1 ? pretext.toLowerCase() : pretext.slice(0, spaceIndex).toLowerCase() + pretext.slice(spaceIndex);

    expect(argPretext).toBe(expected);

    expect(argTeamId).toBe('current_team');

    expect(argOpts).toEqual(
        expect.objectContaining({
            channel_id: 'current_channel',
            root_id: 'current_root',
            team_id: 'current_team',
        }),
    );

    Client4.getCommandAutocompleteSuggestionsList = original;
});

test('handleWebapp keeps matchedPretext as original (UI case-preserving)', async () => {
    const original = Client4.getCommandAutocompleteSuggestionsList;
    Client4.getCommandAutocompleteSuggestionsList = jest.fn().mockResolvedValue([]);

    const provider = new CommandProvider({
        teamId: 'current_team',
        channelId: 'current_channel',
        rootId: 'current_root',
    });

    const pretext = '/autolink set AbC Templ.';
    const cb = jest.fn();

    provider.startNewRequest(pretext);
    await (provider as any).handleWebapp(pretext, cb);

    expect(cb).toHaveBeenCalledTimes(1);
    const arg = cb.mock.calls[0][0];
    expect(arg.matchedPretext).toBe(pretext);

    Client4.getCommandAutocompleteSuggestionsList = original;
});

test('should drop the results of an older command that arrive after those of a newer one', async () => {
    jest.useFakeTimers();
    const uaSpy = jest.spyOn(UserAgent, 'isMobile').mockReturnValue(false);
    const original = Client4.getCommandAutocompleteSuggestionsList;

    let resolveOlder: (value: AutocompleteSuggestion[]) => void = () => {};
    let resolveNewer: (value: AutocompleteSuggestion[]) => void = () => {};
    Client4.getCommandAutocompleteSuggestionsList = jest
        .fn()
        .mockReturnValueOnce(
            new Promise((resolve) => {
                resolveOlder = resolve;
            }),
        )
        .mockReturnValueOnce(
            new Promise((resolve) => {
                resolveNewer = resolve;
            }),
        );

    const provider = new CommandProvider({
        teamId: 'current_team',
        channelId: 'current_channel',
        rootId: 'current_root',
    });
    const cb = jest.fn();

    provider.handlePretextChanged('/ji', cb);
    jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
    provider.handlePretextChanged('/jira iss', cb);
    jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);

    resolveNewer([]);
    await Promise.resolve();
    resolveOlder([]);
    await Promise.resolve();

    expect(cb).toHaveBeenCalledTimes(1);
    expect(cb.mock.calls[0][0].matchedPretext).toBe('/jira iss');

    Client4.getCommandAutocompleteSuggestionsList = original;
    uaSpy.mockRestore();
    jest.useRealTimers();
});
