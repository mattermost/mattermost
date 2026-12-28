// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from '@mattermost/types/store';

import {getRemoteNamesForChannel, getRemotesForChannel} from '../shared_channels';

describe('shared_channels selectors', () => {
    const channelId = 'channel1';
    const remotes = [
        {
            name: 'remote1',
            display_name: 'Remote 1',
            create_at: 123,
            last_ping_at: 456,
            delete_at: 0,
        },
        {
            name: 'remote2',
            display_name: 'Remote 2',
            create_at: 789,
            last_ping_at: 101,
            delete_at: 0,
        },
    ];

    const state = {
        entities: {
            sharedChannels: {
                remotes: {
                    [channelId]: remotes,
                },
            },
        },
    };

    test('getRemoteNamesForChannel should return display names from remotes', () => {
        const result = getRemoteNamesForChannel(state as any, channelId);
        expect(result).toEqual(['Remote 1', 'Remote 2']);
    });

    test('getRemoteNamesForChannel should return empty array when no remotes exist', () => {
        const result = getRemoteNamesForChannel(state as any, 'nonexistent_channel');
        expect(result).toEqual([]);
    });

    function makeState(remotesByChannel: Record<string, typeof remotes>, typing = {}) {
        return {entities: {sharedChannels: {remotes: remotesByChannel}, typing}} as unknown as GlobalState;
    }

    test('getRemoteNamesForChannel should return the same array across unrelated state changes', () => {
        const before = makeState({[channelId]: remotes});
        const after = makeState({[channelId]: remotes}, {other_channel: {user1: 1}});

        expect(getRemoteNamesForChannel(after, channelId)).toBe(getRemoteNamesForChannel(before, channelId));
        expect(getRemoteNamesForChannel(after, 'nonexistent_channel')).toBe(getRemoteNamesForChannel(before, 'nonexistent_channel'));
    });

    test('getRemoteNamesForChannel should keep a separate result for each channel', () => {
        const twoChannels = makeState({
            [channelId]: remotes,
            channel2: [{...remotes[0], display_name: 'Remote 3'}],
        });

        const first = getRemoteNamesForChannel(twoChannels, channelId);
        expect(getRemoteNamesForChannel(twoChannels, 'channel2')).toEqual(['Remote 3']);
        expect(getRemoteNamesForChannel(twoChannels, channelId)).toBe(first);
    });

    test('getRemoteNamesForChannel should return the new names when the channel remotes change', () => {
        const first = getRemoteNamesForChannel(makeState({[channelId]: remotes}), channelId);
        const updated = getRemoteNamesForChannel(makeState({[channelId]: [{...remotes[0], display_name: 'Renamed remote'}]}), channelId);

        expect(updated).not.toBe(first);
        expect(updated).toEqual(['Renamed remote']);
    });

    test('getRemotesForChannel should return all remote info', () => {
        const result = getRemotesForChannel(state as any, channelId);
        expect(result).toEqual(remotes);
    });

    test('getRemotesForChannel should return undefined when no remotes exist', () => {
        const result = getRemotesForChannel(state as any, 'nonexistent_channel');
        expect(result).toEqual(undefined);
    });
});
