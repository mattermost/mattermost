// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import Constants from 'utils/constants';

import AppCommandProvider from './app_provider';

let mockResolveSuggestions: (suggestions: unknown[]) => void;

jest.mock('mattermost-redux/selectors/entities/apps', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/apps'),
    appsEnabled: () => true,
}));

jest.mock('./app_command_parser/app_command_parser', () => ({
    AppCommandParser: class {
        isAppCommand() {
            return true;
        }

        getSuggestions() {
            return new Promise((resolve) => {
                mockResolveSuggestions = resolve;
            });
        }

        setChannelContext() {}
    },
}));

describe('AppCommandProvider', () => {
    beforeEach(() => {
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    const requestSuggestions = (provider: AppCommandProvider, resultCallback: jest.Mock) => {
        expect(provider.handlePretextChanged('/app ', resultCallback)).toBe(true);
        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
    };

    test('returns suggestions once the server responds', async () => {
        const provider = new AppCommandProvider({teamId: 'team', channelId: 'channel'});
        const resultCallback = jest.fn();

        requestSuggestions(provider, resultCallback);
        mockResolveSuggestions([{Complete: 'app run', Suggestion: 'run'}]);
        await Promise.resolve();

        expect(resultCallback).toHaveBeenCalledWith(expect.objectContaining({matchedPretext: '/app '}));
    });

    test('drops a response that arrives after the request was cancelled', async () => {
        const provider = new AppCommandProvider({teamId: 'team', channelId: 'channel'});
        const resultCallback = jest.fn();

        requestSuggestions(provider, resultCallback);
        provider.cancelServerRequest();
        mockResolveSuggestions([{Complete: 'app run', Suggestion: 'run'}]);
        await Promise.resolve();

        expect(resultCallback).not.toHaveBeenCalled();
    });
});
