// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelCategory} from '@mattermost/types/channel_categories';

import {Preferences} from 'mattermost-redux/constants';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {Preferences as WebappPreferences} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import * as Selectors from './channel_sidebar';

describe('isUnreadFilterEnabled', () => {
    const preferenceKey = getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION);

    const baseState = {
        entities: {
            general: {
                config: {},
            },
            preferences: {
                myPreferences: {
                    [preferenceKey]: {value: 'false'},
                },
            },
        },
        views: {
            channelSidebar: {
                unreadFilterEnabled: false,
            },
        },
    } as GlobalState;

    test('should return false when filter is disabled', () => {
        const state = baseState;

        expect(Selectors.isUnreadFilterEnabled(state)).toBe(false);
    });

    test('should return true when filter is enabled and unreads aren\'t separate', () => {
        const state = mergeObjects(baseState, {
            views: {
                channelSidebar: {
                    unreadFilterEnabled: true,
                },
            },
        });

        expect(Selectors.isUnreadFilterEnabled(state)).toBe(true);
    });

    test('should return false when unreads are separate', () => {
        const state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [preferenceKey]: {value: 'true'},
                    },
                },
            },
            views: {
                channelSidebar: {
                    unreadFilterEnabled: true,
                },
            },
        });

        expect(Selectors.isUnreadFilterEnabled(state)).toBe(false);
    });
});

describe('getUnreadChannels', () => {
    const currentChannel = TestHelper.getChannelMock({id: 'currentChannel', delete_at: 0, last_post_at: 0});
    const readChannel = {id: 'readChannel', delete_at: 0, last_post_at: 300};
    const unreadChannel1 = {id: 'unreadChannel1', delete_at: 0, last_post_at: 100};
    const unreadChannel2 = {id: 'unreadChannel2', delete_at: 0, last_post_at: 200};

    const baseState = {
        entities: {
            channels: {
                channels: {
                    currentChannel,
                    readChannel,
                    unreadChannel1,
                    unreadChannel2,
                },
                channelsInTeam: {
                    team1: new Set(['unreadChannel1', 'unreadChannel2', 'readChannel']),
                },
                currentChannelId: 'currentChannel',
                messageCounts: {
                    currentChannel: {total: 0},
                    readChannel: {total: 10},
                    unreadChannel1: {total: 10},
                    unreadChannel2: {total: 10},
                },
                myMembers: {
                    currentChannel: {notify_props: {}, mention_count: 0, msg_count: 0},
                    readChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    unreadChannel1: {notify_props: {}, mention_count: 0, msg_count: 8},
                    unreadChannel2: {notify_props: {}, mention_count: 0, msg_count: 8},
                },
            },
            posts: {
                postsInChannel: {},
            },
            teams: {
                currentTeamId: 'team1',
            },
            general: {
                config: {},
            },
            preferences: {
                myPreferences: {},
            },
        },
        views: {
            channel: {
                lastUnreadChannel: {
                    id: 'currentChannel',
                    hadMentions: false,
                },
            },
            channelSidebar: {
                unreadFilterEnabled: true,
            },
        },
    } as unknown as GlobalState;

    test('should return channels sorted by recency', () => {
        expect(Selectors.getUnreadChannels(baseState)).toEqual([unreadChannel2, unreadChannel1, currentChannel]);
    });

    test('should return channels with mentions before those without', () => {
        let state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    myMembers: {
                        ...baseState.entities.channels.myMembers,
                        unreadChannel1: {notify_props: {}, mention_count: 2, msg_count: 8},
                    },
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel1, unreadChannel2, currentChannel]);

        state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    myMembers: {
                        ...baseState.entities.channels.myMembers,
                        unreadChannel1: {notify_props: {}, mention_count: 2, msg_count: 8},
                        unreadChannel2: {notify_props: {}, mention_count: 1, msg_count: 8},
                    },
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel2, unreadChannel1, currentChannel]);
    });

    test('with the unread filter enabled, should always return the current channel, even if it is not unread', () => {
        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    currentChannelId: 'readChannel',
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
            views: {
                ...baseState.views,
                channel: {
                    ...baseState.views.channel,
                    lastUnreadChannel: {
                        id: 'readChannel',
                        hasMentions: true,
                    },
                },
                channelSidebar: {
                    ...baseState.views.channelSidebar,
                    unreadFilterEnabled: true,
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([readChannel, unreadChannel2, unreadChannel1]);
    });

    test('with the unread filter enabled, should leave out a current channel from outside the product rail\'s section', () => {
        // The rail shows Boards, and only the unread channels are boards; the read current channel isn't one.
        const boardKind = {id: 'board-kind', pluginId: 'boards', kind: 'board', matcher: (_state: unknown, channel: {id: string}) => channel.id.startsWith('unread')};
        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    currentChannelId: 'readChannel',
                },
                general: {
                    ...baseState.entities.general,
                    config: {FeatureFlagProductRail: 'true'},
                },
            },
            plugins: {components: {ChannelKind: [boardKind]}},
            views: {
                ...baseState.views,
                channelSidebar: {
                    ...baseState.views.channelSidebar,
                    unreadFilterEnabled: true,
                },
                productRail: {section: 'boards', lastPathByTeam: {}, lastPathsLoaded: false},
                browser: {windowSize: 'desktopView'},
            },
        } as unknown as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel2, unreadChannel1]);
    });

    test('with the unreads category enabled, should only return the current channel if it is lastUnreadChannel', () => {
        let state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    currentChannelId: 'readChannel',
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
            views: {
                ...baseState.views,
                channel: {
                    ...baseState.views.channel,
                    lastUnreadChannel: null,
                },
                channelSidebar: {
                    ...baseState.views.channelSidebar,
                    unreadFilterEnabled: false,
                },
            },
        } as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel2, unreadChannel1]);

        state = {
            ...state,
            views: {
                ...state.views,

                // A `...state.views.channels` spread here was a typo for `channel` and always
                // undefined, so this replaces views.channel rather than extending it.
                channel: {
                    lastUnreadChannel: {
                        id: 'readChannel',
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([readChannel, unreadChannel2, unreadChannel1]);
    });

    test('should look at lastUnreadChannel to determine if the current channel had mentions before it was read', () => {
        let state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    currentChannelId: 'readChannel',
                    myMembers: {
                        ...baseState.entities.channels.myMembers,
                        unreadChannel1: {notify_props: {}, mention_count: 2, msg_count: 8},
                    },
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
            views: {
                ...baseState.views,
                channel: {
                    ...baseState.views.channel,
                    lastUnreadChannel: {
                        id: 'readChannel',
                        hadMentions: false,
                    },
                },
            },
        } as unknown as GlobalState;

        // readChannel previously had no mentions, so it should be sorted with the non-mentions
        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel1, readChannel, unreadChannel2]);

        state = {
            ...state,
            views: {
                ...state.views,
                channel: {
                    ...state.views.channel,
                    lastUnreadChannel: {
                        id: 'readChannel',
                        hadMentions: true,
                    },
                },
            },
        } as GlobalState;

        // readChannel previously had a mention, so it should be sorted with the mentions
        expect(Selectors.getUnreadChannels(state)).toEqual([readChannel, unreadChannel1, unreadChannel2]);
    });

    test('should sort muted channels last', () => {
        let state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    myMembers: {
                        ...baseState.entities.channels.myMembers,
                        unreadChannel2: {notify_props: {mark_unread: 'all'}, msg_count: 10, mention_count: 2},
                    },
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
        } as unknown as GlobalState;

        // No channels are muted
        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel2, unreadChannel1, currentChannel]);

        state = {
            ...state,
            entities: {
                ...state.entities,
                channels: {
                    ...state.entities.channels,
                    myMembers: {
                        ...state.entities.channels.myMembers,
                        unreadChannel2: {notify_props: {mark_unread: 'mention'}, msg_count: 10, mention_count: 2},
                    },
                },
                general: {
                    ...baseState.entities.general,
                },
                preferences: {
                    ...baseState.entities.preferences,
                },
            },
        } as unknown as GlobalState;

        // unreadChannel2 is muted and has a mention
        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel1, currentChannel, unreadChannel2]);
    });

    test('should not show archived channels unless they are the current channel', () => {
        const archivedChannel = {id: 'archivedChannel', delete_at: 1, last_post_at: 400};

        let state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channels: {
                    ...baseState.entities.channels,
                    channels: {
                        ...baseState.entities.channels.channels,
                        archivedChannel,
                    },
                    channelsInTeam: {
                        ...baseState.entities.channels.channelsInTeam,
                        team1: new Set([
                            ...baseState.entities.channels.channelsInTeam.team1,
                            'archivedChannel',
                        ]),
                    },
                    messageCounts: {
                        ...baseState.entities.channels.messageCounts,
                        archivedChannel: {total: 10},
                    },
                    myMembers: {
                        ...baseState.entities.channels.myMembers,
                        archivedChannel: {notify_props: {}, mention_count: 0, msg_count: 0},
                    },
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([unreadChannel2, unreadChannel1, currentChannel]);

        state = {
            ...state,
            entities: {
                ...state.entities,
                channels: {
                    ...state.entities.channels,
                    currentChannelId: 'archivedChannel',
                },
            },
            views: {
                ...state.views,
                channel: {
                    ...state.views.channel,
                    lastUnreadChannel: null,
                },
            },
        } as GlobalState;

        expect(Selectors.getUnreadChannels(state)).toEqual([archivedChannel, unreadChannel2, unreadChannel1]);
    });
});

describe('getDisplayedChannels', () => {
    const currentChannel = TestHelper.getChannelMock({id: 'currentChannel', delete_at: 0, last_post_at: 0});
    const readChannel = {id: 'readChannel', delete_at: 0, last_post_at: 300};
    const unreadChannel1 = {id: 'unreadChannel1', delete_at: 0, last_post_at: 100};
    const unreadChannel2 = {id: 'unreadChannel2', delete_at: 0, last_post_at: 200};

    const category1 = {id: 'category1', team_id: 'team1', channel_ids: [currentChannel.id, unreadChannel1.id]};
    const category2 = {id: 'category2', team_id: 'team1', channel_ids: [readChannel.id, unreadChannel2.id]};

    const baseState = {
        entities: {
            channels: {
                channels: {
                    currentChannel,
                    readChannel,
                    unreadChannel1,
                    unreadChannel2,
                },
                channelsInTeam: {
                    team1: new Set(['unreadChannel1', 'unreadChannel2', 'readChannel']),
                },
                currentChannelId: 'currentChannel',
                messageCounts: {
                    currentChannel: {total: 0},
                    readChannel: {total: 10},
                    unreadChannel1: {total: 10},
                    unreadChannel2: {total: 10},
                },
                myMembers: {
                    currentChannel: {notify_props: {}, mention_count: 0, msg_count: 0},
                    readChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    unreadChannel1: {notify_props: {}, mention_count: 0, msg_count: 8},
                    unreadChannel2: {notify_props: {}, mention_count: 0, msg_count: 8},
                },
            },
            channelCategories: {
                byId: {
                    category1,
                    category2,
                },
                orderByTeam: {
                    team1: [category1.id, category2.id],
                },
            },
            general: {
                config: {
                    ExperimentalGroupUnreadChannels: 'true',
                },
            },
            posts: {
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'false'},
                },
            },
            teams: {
                currentTeamId: 'team1',
            },
            users: {
                profiles: {},
            },
        },
        storage: {
            storage: {},
        },
        views: {
            channel: {
                lastUnreadChannel: null,
            },
            channelSidebar: {
                unreadFilterEnabled: false,
            },
        },
    } as unknown as GlobalState;

    test('should return channels in the order that they appear in each category', () => {
        const state = baseState;

        expect(Selectors.getDisplayedChannels(state)).toEqual([
            currentChannel,
            unreadChannel1,
            readChannel,
            unreadChannel2,
        ]);
    });

    test('with unread filter enabled, should not return read channels', () => {
        const state = {
            ...baseState,
            views: {
                ...baseState.views,
                channelSidebar: {
                    unreadFilterEnabled: true,
                },
            },
        } as GlobalState;

        expect(Selectors.getDisplayedChannels(state)).toEqual([
            unreadChannel2,
            unreadChannel1,
            currentChannel,
        ]);
    });

    test('with unreads section enabled, should have unread channels first', () => {
        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,

                // A `...baseState.preferences` spread here was a typo for `baseState.entities
                // .preferences` and always undefined, so only myPreferences is set.
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.getDisplayedChannels(state)).toEqual([
            unreadChannel2,
            unreadChannel1,
            currentChannel,
            readChannel,
        ]);
    });

    describe('memoization', () => {
        test('should return the same result when called with the same state', () => {
            expect(Selectors.getDisplayedChannels(baseState)).toBe(Selectors.getDisplayedChannels(baseState));
        });

        test('should return the same result when called with identical state', () => {
            const modifiedState = {...baseState};

            expect(Selectors.getDisplayedChannels(baseState)).toBe(Selectors.getDisplayedChannels(modifiedState));
        });

        test('should return the same result when called with unrelated state changing', () => {
            const modifiedState = {
                ...baseState,
                entities: {
                    ...baseState.entities,
                    users: {
                        ...baseState.entities.users,
                        profiles: {
                            someUser: {id: 'someUser'},
                        },
                    },
                },
            } as unknown as GlobalState;

            expect(Selectors.getDisplayedChannels(baseState)).toBe(Selectors.getDisplayedChannels(modifiedState));
        });

        test('should return a new result when the unreads section is enabled', () => {
            const modifiedState = {
                ...baseState,
                entities: {
                    ...baseState.entities,

                    // Same no-op `...baseState.preferences` typo as above.
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                        },
                    },
                },
            } as GlobalState;

            expect(Selectors.getDisplayedChannels(baseState)).not.toBe(Selectors.getDisplayedChannels(modifiedState));
            expect(Selectors.getDisplayedChannels(modifiedState)).toBe(Selectors.getDisplayedChannels(modifiedState));
        });
    });
});

describe('getChannelsInCategoryOrder with a collapsed category', () => {
    const currentChannel = TestHelper.getChannelMock({id: 'currentChannel', delete_at: 0, last_post_at: 0});
    const readChannel = {id: 'readChannel', delete_at: 0, last_post_at: 300};
    const unreadChannel = {id: 'unreadChannel', delete_at: 0, last_post_at: 100};
    const mutedMentionChannel = {id: 'mutedMentionChannel', delete_at: 0, last_post_at: 200};
    const otherReadChannel = {id: 'otherReadChannel', delete_at: 0, last_post_at: 400};
    const otherUnreadChannel = {id: 'otherUnreadChannel', delete_at: 0, last_post_at: 500};

    const noisyCategory = {
        id: 'noisyCategory',
        team_id: 'team1',
        collapsed: true,
        channel_ids: [currentChannel.id, readChannel.id, unreadChannel.id, mutedMentionChannel.id],
    };
    const openCategory = {
        id: 'openCategory',
        team_id: 'team1',
        collapsed: false,
        channel_ids: [otherReadChannel.id, otherUnreadChannel.id],
    };

    const collapseCategoryWithUnreadsKey = getPreferenceKey(WebappPreferences.CATEGORY_DISPLAY_SETTINGS, WebappPreferences.COLLAPSE_CATEGORY_WITH_UNREADS);

    const baseState = {
        entities: {
            channels: {
                channels: {
                    currentChannel,
                    readChannel,
                    unreadChannel,
                    mutedMentionChannel,
                    otherReadChannel,
                    otherUnreadChannel,
                },
                channelsInTeam: {
                    team1: new Set(['currentChannel', 'readChannel', 'unreadChannel', 'mutedMentionChannel', 'otherReadChannel', 'otherUnreadChannel']),
                },
                currentChannelId: 'currentChannel',
                messageCounts: {
                    currentChannel: {total: 0},
                    readChannel: {total: 10},
                    unreadChannel: {total: 10},
                    mutedMentionChannel: {total: 10},
                    otherReadChannel: {total: 10},
                    otherUnreadChannel: {total: 10},
                },
                myMembers: {
                    currentChannel: {notify_props: {}, mention_count: 0, msg_count: 0},
                    readChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    unreadChannel: {notify_props: {}, mention_count: 0, msg_count: 8},
                    mutedMentionChannel: {notify_props: {mark_unread: 'mention'}, mention_count: 2, msg_count: 8},
                    otherReadChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    otherUnreadChannel: {notify_props: {}, mention_count: 0, msg_count: 8},
                },
            },
            channelCategories: {
                byId: {
                    noisyCategory,
                    openCategory,
                },
                orderByTeam: {
                    team1: [noisyCategory.id, openCategory.id],
                },
            },
            general: {
                config: {},
            },
            posts: {
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'false'},
                },
            },
            teams: {
                currentTeamId: 'team1',
            },
            users: {
                profiles: {},
            },
        },
        storage: {
            storage: {},
        },
        views: {
            channel: {
                lastUnreadChannel: null,
            },
            channelSidebar: {
                unreadFilterEnabled: false,
            },
        },
    } as unknown as GlobalState;

    const enabledState = mergeObjects(baseState, {
        entities: {
            preferences: {
                myPreferences: {
                    [collapseCategoryWithUnreadsKey]: {value: 'true'},
                },
            },
        },
    }) as GlobalState;

    test('should read a missing preference as false', () => {
        expect(Selectors.shouldCollapseCategoryWithUnreads(baseState)).toBe(false);
        expect(Selectors.shouldCollapseCategoryWithUnreads(enabledState)).toBe(true);
    });

    test('with the setting off, should keep unread channels and the current channel in a collapsed category', () => {
        expect(Selectors.getChannelsInCategoryOrder(baseState)).toEqual([
            currentChannel,
            unreadChannel,
            mutedMentionChannel,
            otherReadChannel,
            otherUnreadChannel,
        ]);
    });

    test('with the setting on, should hide unread channels and muted channels with mentions in a collapsed category', () => {
        expect(Selectors.getChannelsInCategoryOrder(enabledState)).toEqual([
            currentChannel,
            otherReadChannel,
            otherUnreadChannel,
        ]);
    });

    test('with the setting on, should keep every channel in an open category', () => {
        const state = mergeObjects(enabledState, {
            entities: {
                channelCategories: {
                    byId: {
                        noisyCategory: {collapsed: false},
                    },
                },
            },
        }) as GlobalState;

        expect(Selectors.getChannelsInCategoryOrder(state)).toEqual([
            currentChannel,
            readChannel,
            unreadChannel,
            mutedMentionChannel,
            otherReadChannel,
            otherUnreadChannel,
        ]);
    });

    test('with the setting on, should leave hidden channels out of the displayed channels', () => {
        expect(Selectors.getDisplayedChannels(enabledState)).toEqual([
            currentChannel,
            otherReadChannel,
            otherUnreadChannel,
        ]);
    });

    test('with the unread filter enabled, should include unread channels hidden by a collapsed category', () => {
        const state = mergeObjects(enabledState, {
            views: {
                channelSidebar: {
                    unreadFilterEnabled: true,
                },
            },
        }) as GlobalState;

        expect(Selectors.getDisplayedChannels(state)).toEqual([
            otherUnreadChannel,
            unreadChannel,
            currentChannel,
            mutedMentionChannel,
        ]);
    });
});

describe('makeGetFilteredChannelIdsForCategory', () => {
    const currentChannel = TestHelper.getChannelMock({id: 'currentChannel', delete_at: 0, last_post_at: 0});
    const readChannel = {id: 'readChannel', delete_at: 0, last_post_at: 300};
    const unreadChannel1 = {id: 'unreadChannel1', delete_at: 0, last_post_at: 100};
    const unreadChannel2 = {id: 'unreadChannel2', delete_at: 0, last_post_at: 200};

    const baseState = {
        entities: {
            channels: {
                channels: {
                    currentChannel,
                    readChannel,
                    unreadChannel1,
                    unreadChannel2,
                },
                channelsInTeam: {
                    team1: new Set(['unreadChannel1', 'unreadChannel2', 'readChannel']),
                },
                currentChannelId: 'currentChannel',
                messageCounts: {
                    currentChannel: {total: 0},
                    readChannel: {total: 10},
                    unreadChannel1: {total: 10},
                    unreadChannel2: {total: 10},
                },
                myMembers: {
                    currentChannel: {notify_props: {}, mention_count: 0, msg_count: 0},
                    readChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    unreadChannel1: {notify_props: {}, mention_count: 0, msg_count: 8},
                    unreadChannel2: {notify_props: {}, mention_count: 0, msg_count: 8},
                },
            },
            general: {
                config: {
                    ExperimentalGroupUnreadChannels: 'true',
                },
            },
            posts: {
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'false'},
                },
            },
            teams: {
                currentTeamId: 'team1',
            },
            users: {
                profiles: {},
            },
        },
        views: {
            channel: {
                lastUnreadChannel: null,
            },
        },
    } as unknown as GlobalState;

    test('should only include channels in the given category', () => {
        const category1 = {id: 'category1', team_id: 'team1', channel_ids: [currentChannel.id, unreadChannel1.id]} as ChannelCategory;
        const category2 = {id: 'category2', team_id: 'team1', channel_ids: [readChannel.id, unreadChannel2.id]} as ChannelCategory;

        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channelCategories: {
                    ...baseState.entities.channelCategories,
                    byId: {
                        category1,
                        category2,
                    },
                    orderByTeam: {
                        team1: [category1, category2],
                    },
                },
            },
        } as unknown as GlobalState;

        const getFilteredChannelIdsForCategory = Selectors.makeGetFilteredChannelIdsForCategory();

        expect(getFilteredChannelIdsForCategory(state, category1)).toEqual([currentChannel.id, unreadChannel1.id]);
        expect(getFilteredChannelIdsForCategory(state, category2)).toEqual([readChannel.id, unreadChannel2.id]);
    });

    test('with the unreads category enabled, should not include unread channels', () => {
        const category1 = {id: 'category1', team_id: 'team1', channel_ids: [currentChannel.id, readChannel.id, unreadChannel1.id, unreadChannel2.id]} as ChannelCategory;

        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channelCategories: {
                    ...baseState.entities.channelCategories,
                    byId: {
                        category1,
                    },
                    orderByTeam: {
                        team1: [category1],
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                    },
                },
            },
        } as unknown as GlobalState;

        const getFilteredChannelIdsForCategory = Selectors.makeGetFilteredChannelIdsForCategory();

        expect(getFilteredChannelIdsForCategory(state, category1)).toEqual([currentChannel.id, readChannel.id]);
    });

    test('with the unreads category enabled, should not include the current channel if it was previously unread', () => {
        const category1 = {id: 'category1', team_id: 'team1', channel_ids: [currentChannel.id, readChannel.id, unreadChannel1.id, unreadChannel2.id]} as ChannelCategory;

        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                channelCategories: {
                    ...baseState.entities.channelCategories,
                    byId: {
                        category1,
                    },
                    orderByTeam: {
                        team1: [category1],
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                    },
                },
            },
            views: {
                ...baseState.views,
                channel: {
                    ...baseState.views.channel,
                    lastUnreadChannel: {
                        id: currentChannel.id,
                    },
                },
            },
        } as unknown as GlobalState;

        const getFilteredChannelIdsForCategory = Selectors.makeGetFilteredChannelIdsForCategory();

        expect(getFilteredChannelIdsForCategory(state, category1)).toEqual([readChannel.id]);
    });
});

describe('canManageSpaceMembership', () => {
    const state = {
        entities: {
            general: {config: {}, license: {}},
            users: {
                currentUserId: 'user1',
                profiles: {user1: {id: 'user1', roles: 'system_user'}},
            },
            roles: {
                roles: {
                    system_user: {permissions: ['manage_public_channel_properties']},
                    private_manager: {permissions: ['manage_private_channel_properties']},
                },
            },
            channels: {
                channels: {
                    openChannel: TestHelper.getChannelMock({id: 'openChannel', team_id: 'team1', type: 'O'}),
                    privateChannel: TestHelper.getChannelMock({id: 'privateChannel', team_id: 'team1', type: 'P'}),
                    dmChannel: TestHelper.getChannelMock({id: 'dmChannel', team_id: '', type: 'D'}),
                },
                myMembers: {
                    openChannel: {channel_id: 'openChannel', user_id: 'user1', roles: ''},
                    privateChannel: {channel_id: 'privateChannel', user_id: 'user1', roles: 'private_manager'},
                    dmChannel: {channel_id: 'dmChannel', user_id: 'user1', roles: ''},
                },
                roles: {
                    privateChannel: new Set(['private_manager']),
                },
            },
            teams: {currentTeamId: 'team1', myMembers: {}},
            spaces: {summariesById: {}},
        },
    } as unknown as GlobalState;

    test.each([
        ['an open channel, with the permission to manage open channels', 'openChannel', true],
        ['a private channel, with the permission to manage private channels', 'privateChannel', true],
        ['a direct message, which can not be managed', 'dmChannel', false],
        ['a channel that is not known', 'nothing', false],
    ])('%s', (_name, channelId, expected) => {
        expect(Selectors.canManageSpaceMembership(state, channelId)).toBe(expected);
    });

    test('a channel of a type the user has no permission for', () => {
        const withoutPermissions = mergeObjects(state, {
            entities: {roles: {roles: {system_user: {permissions: []}}}},
        });

        expect(Selectors.canManageSpaceMembership(withoutPermissions, 'openChannel')).toBe(false);
    });
});
