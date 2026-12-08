// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

jest.mock('mattermost-redux/selectors/entities/channels', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/channels'),
    getMyChannels: jest.fn(() => []),
    getMyChannelMemberships: jest.fn(() => {}),
}));

jest.mock('stores/redux_store');

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import {getMyChannelMemberships, getMyChannels} from 'mattermost-redux/selectors/entities/channels';

import store from 'stores/redux_store';

import {renderWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';

import ChannelMentionProvider, {ChannelMentionSuggestion} from './channel_mention_provider';

describe('ChannelMentionProvider.handlePretextChanged', () => {
    const autocompleteChannels = jest.fn();
    const resultsCallback = jest.fn();

    const noSpacesState = {entities: {general: {config: {}}, spaces: {byTeam: {}}}};

    let provider: ChannelMentionProvider;
    beforeEach(() => {
        jest.mocked(store.getState).mockReturnValue(noSpacesState as unknown as ReturnType<typeof store.getState>);
        jest.useFakeTimers();
        provider = new ChannelMentionProvider(autocompleteChannels, false);
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('should show local results on every keystroke but only search the server once typing pauses', () => {
        provider.handlePretextChanged('~t', resultsCallback);
        provider.handlePretextChanged('~to', resultsCallback);
        provider.handlePretextChanged('~tow', resultsCallback);

        expect(resultsCallback).toHaveBeenCalledTimes(3);
        expect(resultsCallback).toHaveBeenLastCalledWith(expect.objectContaining({matchedPretext: '~tow'}));
        expect(autocompleteChannels).not.toHaveBeenCalled();

        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS - 1);
        expect(autocompleteChannels).not.toHaveBeenCalled();

        jest.advanceTimersByTime(1);
        expect(autocompleteChannels).toHaveBeenCalledTimes(1);
        expect(autocompleteChannels).toHaveBeenCalledWith('tow', expect.anything(), expect.anything());
    });

    test('should still show server results when trailing whitespace is typed before the search runs', () => {
        (getMyChannelMemberships as jest.Mock).mockReturnValueOnce({});
        autocompleteChannels.mockImplementationOnce((prefix, success) => {
            success([{id: 'remote', type: 'O', delete_at: 0, name: 'town-hall', display_name: 'Town Hall'} as Channel]);
        });

        provider.handlePretextChanged('~town', resultsCallback);
        provider.handlePretextChanged('~town ', resultsCallback);
        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);

        expect(autocompleteChannels).toHaveBeenCalledTimes(1);
        expect(autocompleteChannels).toHaveBeenCalledWith('town', expect.anything(), expect.anything());
        expect(resultsCallback).toHaveBeenCalledTimes(3);
        expect(resultsCallback).toHaveBeenLastCalledWith(expect.objectContaining({
            matchedPretext: '~town ',
            groups: expect.arrayContaining([
                expect.objectContaining({key: 'moreChannels', items: [expect.objectContaining({id: 'remote'})]}),
            ]),
        }));
    });

    test('should keep showing the other channels the last search found while the next search waits', () => {
        const townHall = {id: 'remote', type: 'O', delete_at: 0, name: 'town-hall', display_name: 'Town Hall'} as Channel;
        (getMyChannelMemberships as jest.Mock).mockReturnValueOnce({});
        autocompleteChannels.mockImplementationOnce((prefix, success) => success([townHall]));
        const moreChannels = (callIndex: number) => resultsCallback.mock.calls[callIndex][0].groups.find((group: {key: string}) => group.key === 'moreChannels').items;

        provider.handlePretextChanged('~tow', resultsCallback);
        jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);
        expect(moreChannels(1)).toEqual([townHall]);

        provider.handlePretextChanged('~town', resultsCallback);
        expect(moreChannels(2)).toEqual([townHall]);

        provider.handlePretextChanged('~towx', resultsCallback);
        expect(moreChannels(3)).toEqual([{loading: true}]);
    });

    test('should report the current text as matched when only trailing whitespace is typed', () => {
        provider.handlePretextChanged('/join ~town', resultsCallback);
        const typed = resultsCallback.mock.calls[0][0];

        provider.handlePretextChanged('/join ~town ', resultsCallback);

        expect(autocompleteChannels).not.toHaveBeenCalled();
        expect(resultsCallback).toHaveBeenCalledTimes(2);
        expect(resultsCallback).toHaveBeenLastCalledWith({...typed, matchedPretext: '~town '});
    });

    test('should not show suggestions again for a channel mention that was just completed', () => {
        provider.handlePretextChanged('/join ~town-square', resultsCallback);
        provider.handleCompleteWord('~town-square');
        resultsCallback.mockClear();

        expect(provider.handlePretextChanged('/join ~town-square ', resultsCallback)).toBe(false);
        expect(resultsCallback).not.toHaveBeenCalled();
    });

    describe('spaces', () => {
        const makeChannel = (id: string, name: string) => ({id, name, display_name: name, type: 'O', delete_at: 0, team_id: 'team1'}) as Channel;
        const roadmapChannel = makeChannel('channel1', 'roadmap-channel');
        const roadmapSpace = makeChannel('space1', 'roadmap-space');
        const withSpace = {
            entities: {
                general: {config: {FeatureFlagSpaces: 'true'}},
                spaces: {byTeam: {team1: [{id: 'space1', team_id: 'team1', name: 'roadmap-space', display_name: 'roadmap-space'}]}},
            },
        };

        const offeredNames = () => resultsCallback.mock.calls.
            flatMap(([results]) => results.groups.flatMap((group: {items: Channel[]}) => group.items)).
            map((item: Channel) => item.name);

        beforeEach(() => {
            jest.mocked(store.getState).mockReturnValue(withSpace as unknown as ReturnType<typeof store.getState>);
            resultsCallback.mockReset();
            autocompleteChannels.mockReset();
        });

        test('does not offer a space among the channels the user is in', () => {
            jest.mocked(getMyChannels).mockReturnValue([roadmapChannel, roadmapSpace]);

            provider.handlePretextChanged('~roadmap', resultsCallback);

            expect(offeredNames()).toContain('roadmap-channel');
            expect(offeredNames()).not.toContain('roadmap-space');
        });

        test('does not offer a space the server returns', () => {
            jest.mocked(getMyChannels).mockReturnValue([]);
            jest.mocked(getMyChannelMemberships).mockReturnValue({space1: {}, channel1: {}} as unknown as ReturnType<typeof getMyChannelMemberships>);
            autocompleteChannels.mockImplementationOnce((prefix, success) => {
                success([roadmapChannel, roadmapSpace]);
            });

            provider.handlePretextChanged('~roadmap', resultsCallback);
            jest.advanceTimersByTime(Constants.SEARCH_TIMEOUT_MILLISECONDS);

            expect(offeredNames()).toContain('roadmap-channel');
            expect(offeredNames()).not.toContain('roadmap-space');
        });
    });

    describe('basic cases', () => {
        test('should not match empty string', () => {
            const matched = provider.handlePretextChanged('', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should not match plain text', () => {
            const matched = provider.handlePretextChanged('this is a test', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should match a partial channel\'s name', () => {
            const matched = provider.handlePretextChanged('~town-sq', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town-sq', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should match a channel\'s name', () => {
            const matched = provider.handlePretextChanged('~town-square', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town-square', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should match a channel\'s partial display name', () => {
            const matched = provider.handlePretextChanged('~Town Sq', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town sq', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should match a channel\'s display name', () => {
            const matched = provider.handlePretextChanged('~Town Square', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town square', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should match part of the text', () => {
            const matched = provider.handlePretextChanged('this is ~town-squ', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town-squ', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should only match at the end of the text', () => {
            const matched = provider.handlePretextChanged('this is ~town-square, not ~off-topic', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('off-topic', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('should lower case search term', () => {
            const matched = provider.handlePretextChanged('this is ~town    SQUARE  ', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('town    square  ', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });
    });

    describe('strikethrough text', () => {
        test('should not match the start of strikethrough text', () => {
            const matched = provider.handlePretextChanged('~~', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should not match the middle of strikethrough text', () => {
            const matched = provider.handlePretextChanged('~~town square', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should not match the end of strikethrough text', () => {
            const matched = provider.handlePretextChanged('~~this is a test~~', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });
    });

    describe('matching text after completing a result', () => {
        test('should not continue to match a link that was just completed', () => {
            provider.handleCompleteWord('~town-square');

            const matched = provider.handlePretextChanged('This is ~town-square', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should not continue to match a link that was completed, even after typing more text', () => {
            provider.handleCompleteWord('~town-square');

            const matched = provider.handlePretextChanged('This is ~town-square and a test', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();
        });

        test('should start matching input again after another link is started', () => {
            provider.handleCompleteWord('~town-square');

            const matched = provider.handlePretextChanged('This is ~town-square and not ~off', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('off', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });
    });

    test('should not continue to match after receiving no results until another possible link starts', () => {
        autocompleteChannels.mockImplementationOnce((prefix, success) => {
            success([]);
        });

        let matched = provider.handlePretextChanged('This is ~no-results', resultsCallback);
        jest.runOnlyPendingTimers();

        expect(matched).toBe(true);
        expect(autocompleteChannels).toHaveBeenCalledWith('no-results', expect.anything(), expect.anything());
        expect(resultsCallback).toHaveBeenCalledTimes(2);

        autocompleteChannels.mockReset();
        resultsCallback.mockReset();

        matched = provider.handlePretextChanged('This is ~no-results in a test', resultsCallback);
        jest.runOnlyPendingTimers();

        expect(matched).toBe(false);
        expect(autocompleteChannels).not.toHaveBeenCalled();
        expect(resultsCallback).not.toHaveBeenCalled();

        matched = provider.handlePretextChanged('This is ~no-results in a test using ~town', resultsCallback);
        jest.runOnlyPendingTimers();

        expect(matched).toBe(true);
        expect(autocompleteChannels).toHaveBeenCalledWith('town', expect.anything(), expect.anything());
        expect(resultsCallback).toHaveBeenCalled();
    });

    describe('delayed autocomplete', () => {
        test('with the setting enabled, should not match a link shorter than the minimum length', () => {
            provider.setProps({delayChannelAutocomplete: true});

            let matched = provider.handlePretextChanged('~', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();

            matched = provider.handlePretextChanged('~t', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(false);
            expect(autocompleteChannels).not.toHaveBeenCalled();
            expect(resultsCallback).not.toHaveBeenCalled();

            matched = provider.handlePretextChanged('~to', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('to', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });

        test('with the setting disabled, should match a link shorter than the minimum length', () => {
            provider.setProps({delayChannelAutocomplete: false});

            const matched = provider.handlePretextChanged('~', resultsCallback);
            jest.runOnlyPendingTimers();

            expect(matched).toBe(true);
            expect(autocompleteChannels).toHaveBeenCalledWith('', expect.anything(), expect.anything());
            expect(resultsCallback).toHaveBeenCalled();
        });
    });
});

describe('ChannelMentionSuggestion', () => {
    const baseProps = {
        id: 'test-suggestion',
        item: {
            id: 'channel1',
            type: 'O',
            delete_at: 0,
            display_name: 'Test Channel',
            name: 'test-channel',
        } as Channel,
        isSelection: false,
        term: '~test',
        matchedPretext: '~test',
        onClick: jest.fn(),
        onMouseMove: jest.fn(),
    };

    function makeState(overrides: any[] = []) {
        return {plugins: {components: {ChannelIconOverride: overrides}}} as any;
    }

    test('should render override icon when matcher matches', () => {
        const {container} = renderWithContext(
            <ChannelMentionSuggestion
                ref={null}
                {...baseProps}
            />,
            makeState([{id: '1', pluginId: 'mbe', matcher: () => true, iconName: 'shield-outline'}]),
        );

        const icon = container.querySelector('i');
        expect(icon).toHaveClass('icon', 'icon-shield-outline');
        expect(icon).not.toHaveClass('icon-globe');
    });

    test('should render fallback globe icon when matcher returns false', () => {
        const {container} = renderWithContext(
            <ChannelMentionSuggestion
                ref={null}
                {...baseProps}
            />,
            makeState([{id: '1', pluginId: 'mbe', matcher: () => false, iconName: 'shield-outline'}]),
        );

        const icon = container.querySelector('i');
        expect(icon).toHaveClass('icon', 'icon-globe');
    });

    test('should announce "Public channel" for open channel', () => {
        const {container} = renderWithContext(
            <ChannelMentionSuggestion
                ref={null}
                {...baseProps}
            />,
            makeState(),
        );

        const span = container.querySelector('.suggestion-list__icon');
        expect(span).toHaveAttribute('aria-label', 'Public channel');
    });

    test('should announce "Private channel" for private channel', () => {
        const props = {...baseProps, item: {...baseProps.item, type: 'P' as const}};
        const {container} = renderWithContext(
            <ChannelMentionSuggestion
                ref={null}
                {...props}
            />,
            makeState(),
        );

        const span = container.querySelector('.suggestion-list__icon');
        expect(span).toHaveAttribute('aria-label', 'Private channel');
    });

    test('should announce "Archived channel" for archived channel', () => {
        const props = {...baseProps, item: {...baseProps.item, delete_at: 1234}};
        const {container} = renderWithContext(
            <ChannelMentionSuggestion
                ref={null}
                {...props}
            />,
            makeState(),
        );

        const span = container.querySelector('.suggestion-list__icon');
        expect(span).toHaveAttribute('aria-label', 'Archived channel');
    });
});
