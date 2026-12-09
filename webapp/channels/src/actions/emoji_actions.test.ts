// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {SystemEmoji} from '@mattermost/types/emojis';

import * as PreferenceActions from 'mattermost-redux/actions/preferences';

import * as EmojiActions from 'actions/emoji_actions';
import {getRecentEmojisData, getEmojiMap} from 'selectors/emojis';

import mockStore from 'tests/test_store';
import type EmojiMap from 'utils/emoji_map';

const currentUserId = 'current_user_id';
const initialState = {
    entities: {
        users: {
            currentUserId,
        },
    },
};

// The actions under test only ever call EmojiMap.get, so a plain Map stands in for one.
function mockEmojiMap(emojis: Array<[string, Partial<SystemEmoji>]>): EmojiMap {
    return new Map(emojis) as unknown as EmojiMap;
}

jest.mock('selectors/emojis', () => ({
    getRecentEmojisData: jest.fn(),
    getEmojiMap: jest.fn(),
}));

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: (...args: unknown[]) => ({type: 'RECEIVED_PREFERENCES', args}),
}));

describe('Actions.Emojis', () => {
    let store: ReturnType<typeof mockStore>;
    beforeEach(async () => {
        store = await mockStore(initialState);
    });

    test('Emoji alias is stored in recent emojis', async () => {
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return [];
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([['grinning', {short_name: 'grinning'}]]);
        });

        const expectedActions = [
            {
                type: 'RECEIVED_PREFERENCES',
                args: [
                    'current_user_id',
                    [
                        {
                            category: 'recent_emojis',
                            name: 'current_user_id',
                            user_id: 'current_user_id',
                            value: JSON.stringify([
                                {
                                    name: 'grinning',
                                    usageCount: 1,
                                },
                            ]),
                        },
                    ],
                ],
            },
        ];

        await store.dispatch(EmojiActions.addRecentEmoji('grinning'));
        expect(store.getActions()).toEqual(expectedActions);
    });

    test('First alias is stored in recent emojis even if second alias used', async () => {
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return [];
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([['thumbsup', {short_name: '+1'}]]);
        });

        const expectedActions = [
            {
                type: 'RECEIVED_PREFERENCES',
                args: [
                    'current_user_id',
                    [
                        {
                            category: 'recent_emojis',
                            name: 'current_user_id',
                            user_id: 'current_user_id',
                            value: JSON.stringify([
                                {
                                    name: '+1',
                                    usageCount: 1,
                                },
                            ]),
                        },
                    ],
                ],
            },
        ];

        await store.dispatch(EmojiActions.addRecentEmoji('thumbsup'));
        expect(store.getActions()).toEqual(expectedActions);
    });

    test('Invalid emoji are not stored in recents', async () => {
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return [];
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([['smile', {short_name: 'smile'}]]);
        });

        const savePreferencesSpy = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(() => {
            return {date: true} as unknown as ReturnType<typeof PreferenceActions.savePreferences>;
        });

        await store.dispatch(EmojiActions.addRecentEmoji('gamgamstyle'));
        expect(savePreferencesSpy).not.toHaveBeenCalled();
    });

    test('Emoji already present in recent should be bumped on the top', async () => {
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return [
                {name: 'smile', usageCount: 1},
                {name: 'grinning', usageCount: 1},
                {name: 'shell', usageCount: 1},
                {name: 'ladder', usageCount: 1},
            ];
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([['grinning', {short_name: 'grinning'}]]);
        });

        const expectedActions = [
            {
                type: 'RECEIVED_PREFERENCES',
                args: [
                    'current_user_id',
                    [
                        {
                            category: 'recent_emojis',
                            name: 'current_user_id',
                            user_id: 'current_user_id',
                            value: JSON.stringify([
                                {name: 'smile', usageCount: 1},
                                {name: 'shell', usageCount: 1},
                                {name: 'ladder', usageCount: 1},
                                {name: 'grinning', usageCount: 2},
                            ]),
                        },
                    ],
                ],
            },
        ];

        await store.dispatch(EmojiActions.addRecentEmoji('grinning'));
        expect(store.getActions()).toEqual(expectedActions);
    });

    test('Recent list lenght should always be of size less than or equal to max_recent_size', async () => {
        const recentEmojisList = [
            {name: 'smile', usageCount: 1},
            {name: 'grinning', usageCount: 1},
            {name: 'shell', usageCount: 1},
            {name: 'ladder', usageCount: 1},
            {name: '1', usageCount: 1},
            {name: '2', usageCount: 1},
            {name: '3', usageCount: 1},
            {name: '4', usageCount: 1},
            {name: '5', usageCount: 1},
            {name: '6', usageCount: 1},
            {name: '7', usageCount: 1},
            {name: '8', usageCount: 1},
            {name: '9', usageCount: 1},
            {name: '10', usageCount: 1},
            {name: '11', usageCount: 1},
            {name: '12', usageCount: 1},
            {name: '13', usageCount: 1},
            {name: '14', usageCount: 1},
            {name: '15', usageCount: 1},
            {name: '16', usageCount: 1},
            {name: '17', usageCount: 1},
            {name: '18', usageCount: 1},
            {name: '19', usageCount: 1},
            {name: '20', usageCount: 1},
            {name: '21', usageCount: 1},
            {name: '22', usageCount: 1},
            {name: '23', usageCount: 1},
        ];
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return recentEmojisList;
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([['accept', {short_name: 'accept'}]]);
        });

        const expectedActions = [
            {
                type: 'RECEIVED_PREFERENCES',
                args: [
                    'current_user_id',
                    [
                        {
                            category: 'recent_emojis',
                            name: 'current_user_id',
                            user_id: 'current_user_id',
                            value: JSON.stringify([
                                {name: 'grinning', usageCount: 1},
                                {name: 'shell', usageCount: 1},
                                {name: 'ladder', usageCount: 1},
                                {name: '1', usageCount: 1},
                                {name: '2', usageCount: 1},
                                {name: '3', usageCount: 1},
                                {name: '4', usageCount: 1},
                                {name: '5', usageCount: 1},
                                {name: '6', usageCount: 1},
                                {name: '7', usageCount: 1},
                                {name: '8', usageCount: 1},
                                {name: '9', usageCount: 1},
                                {name: '10', usageCount: 1},
                                {name: '11', usageCount: 1},
                                {name: '12', usageCount: 1},
                                {name: '13', usageCount: 1},
                                {name: '14', usageCount: 1},
                                {name: '15', usageCount: 1},
                                {name: '16', usageCount: 1},
                                {name: '17', usageCount: 1},
                                {name: '18', usageCount: 1},
                                {name: '19', usageCount: 1},
                                {name: '20', usageCount: 1},
                                {name: '21', usageCount: 1},
                                {name: '22', usageCount: 1},
                                {name: '23', usageCount: 1},
                                {name: 'accept', usageCount: 1},
                            ]),
                        },
                    ],
                ],
            },
        ];

        await store.dispatch(EmojiActions.addRecentEmoji('accept'));
        expect(store.getActions()).toEqual(expectedActions);
    });

    test('Should add multiple emojis to recent emojis at once', async () => {
        const recentEmojisList = [
            {name: 'trumpet', usageCount: 1},
            {name: 'balloon', usageCount: 3},
            {name: 'taco', usageCount: 4},
        ];
        jest.mocked(getRecentEmojisData).mockImplementation(() => {
            return recentEmojisList;
        });

        jest.mocked(getEmojiMap).mockImplementation(() => {
            return mockEmojiMap([
                ['accept', {short_name: 'accept'}],
                ['balloon', {short_name: 'balloon'}],
                ['grinning', {short_name: 'grinning'}],
                ['taco', {short_name: 'taco'}],
                ['trumpet', {short_name: 'trumpet'}],
            ]);
        });

        const expectedActions = [
            {
                type: 'RECEIVED_PREFERENCES',
                args: [
                    'current_user_id',
                    [
                        {
                            category: 'recent_emojis',
                            name: 'current_user_id',
                            user_id: 'current_user_id',
                            value: JSON.stringify([
                                {name: 'trumpet', usageCount: 1},
                                {name: 'grinning', usageCount: 1},
                                {name: 'accept', usageCount: 2},
                                {name: 'taco', usageCount: 4},
                                {name: 'balloon', usageCount: 5},
                            ]),
                        },
                    ],
                ],
            },
        ];

        await store.dispatch(EmojiActions.addRecentEmojis(['balloon', 'grinning', 'accept', 'balloon', 'accept']));
        expect(store.getActions()).toEqual(expectedActions);
    });
});
