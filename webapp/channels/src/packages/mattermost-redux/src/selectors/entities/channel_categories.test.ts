// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelCategoryType} from '@mattermost/types/channel_categories';
import {CategorySorting} from '@mattermost/types/channel_categories';
import type {GlobalState} from '@mattermost/types/store';

import {General, Preferences} from 'mattermost-redux/constants';
import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';
import {MarkUnread} from 'mattermost-redux/constants/channels';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import * as Selectors from './channel_categories';

import mergeObjects from '../../../test/merge_objects';
import TestHelper from '../../../test/test_helper';

const ch = TestHelper.getChannelMock;

describe('getCategoryInTeamByType', () => {
    const favoritesCategory1 = {id: 'favoritesCategory1', team_id: 'team1', type: CategoryTypes.FAVORITES};
    const channelsCategory1 = {id: 'channelsCategory1', team_id: 'team1', type: CategoryTypes.CHANNELS};
    const directMessagesCategory1 = {id: 'directMessagesCategory1', team_id: 'team1', type: CategoryTypes.DIRECT_MESSAGES};
    const channelsCategory2 = {id: 'channelsCategory2', team_id: 'team2', type: CategoryTypes.CHANNELS};

    const state = {
        entities: {
            channelCategories: {
                byId: {
                    channelsCategory1,
                    channelsCategory2,
                    directMessagesCategory1,
                    favoritesCategory1,
                },
            },
        },
    } as unknown as GlobalState;

    test('should return categories from each team', () => {
        expect(Selectors.getCategoryInTeamByType(state, 'team1', CategoryTypes.FAVORITES)).toBe(favoritesCategory1);
        expect(Selectors.getCategoryInTeamByType(state, 'team1', CategoryTypes.CHANNELS)).toBe(channelsCategory1);
        expect(Selectors.getCategoryInTeamByType(state, 'team1', CategoryTypes.DIRECT_MESSAGES)).toBe(directMessagesCategory1);

        expect(Selectors.getCategoryInTeamByType(state, 'team2', CategoryTypes.CHANNELS)).toBe(channelsCategory2);
    });

    test('should return null for a team that does not exist', () => {
        expect(Selectors.getCategoryInTeamByType(state, 'team3', CategoryTypes.CHANNELS)).toBeUndefined();
    });

    test('should return null for a category that does not exist', () => {
        expect(Selectors.getCategoryInTeamByType(state, 'team2', CategoryTypes.FAVORITES)).toBeUndefined();
    });
});

describe('getCategoryInTeamWithChannel', () => {
    const category1 = {id: 'category1', team_id: 'team1', channel_ids: ['channel1', 'channel2']};
    const category2 = {id: 'category2', team_id: 'team1', channel_ids: ['dmChannel1']};
    const category3 = {id: 'category3', team_id: 'team2', channel_ids: ['dmChannel1']};

    const state = {
        entities: {
            channelCategories: {
                byId: {
                    category1,
                    category2,
                    category3,
                },
            },
        },
    } as unknown as GlobalState;

    test('should return the category containing a given channel', () => {
        expect(Selectors.getCategoryInTeamWithChannel(state, 'team1', 'channel1')).toBe(category1);
        expect(Selectors.getCategoryInTeamWithChannel(state, 'team1', 'channel2')).toBe(category1);
    });

    test('should return the category on the correct team for a cross-team channel', () => {
        expect(Selectors.getCategoryInTeamWithChannel(state, 'team1', 'dmChannel1')).toBe(category2);
        expect(Selectors.getCategoryInTeamWithChannel(state, 'team2', 'dmChannel1')).toBe(category3);
    });
});

describe('makeGetNonManagedCategoriesForTeam', () => {
    const category1 = {id: 'category1', display_name: 'Category One', type: CategoryTypes.CUSTOM};
    const category2 = {id: 'category2', display_name: 'Category Two', type: CategoryTypes.CUSTOM};

    const state = {
        entities: {
            channelCategories: {
                byId: {
                    category1,
                    category2,
                },
                orderByTeam: {
                    team1: [category2.id, category1.id],
                },
            },
        },
    } as unknown as GlobalState;

    test('should return categories for team in order', () => {
        const getCategoriesForTeam = Selectors.makeGetNonManagedCategoriesForTeam();

        expect(getCategoriesForTeam(state, 'team1')).toEqual([
            state.entities.channelCategories.byId.category2,
            state.entities.channelCategories.byId.category1,
        ]);
    });

    test('should memoize properly', () => {
        const getCategoriesForTeam = Selectors.makeGetNonManagedCategoriesForTeam();

        const result = getCategoriesForTeam(state, 'team1');

        // Repeat calls should return the same array
        expect(getCategoriesForTeam(state, 'team1')).toBe(result);

        // Calls to a difference instance of the selector won't return the same array
        expect(result).not.toBe(Selectors.makeGetNonManagedCategoriesForTeam()(state, 'team1'));

        // Calls with different arguments won't return the same array
        expect(getCategoriesForTeam(state, 'team2')).not.toBe(result);

        // Calls after different argumetns won't return the same array
        expect(getCategoriesForTeam(state, 'team1')).not.toBe(result);
    });
});

describe('makeFilterAutoclosedDMs', () => {
    const currentUser = {id: 'currentUser'};

    const tigerKing = {id: 'tigerKing'};
    const bojackHorseman = {id: 'bojackHorseman'};
    const jeffWinger = {id: 'jeffWinger'};

    const baseState = {
        entities: {
            channels: {
                currentChannelId: 'channel1',
                messageCounts: {},
                myMembers: {
                    channel2: {
                        channel_id: 'channel2',
                        last_viewed_at: 0,
                    },
                    channel1: {},
                    channel3: {},
                },
            },
            general: {
                config: {},
            },
            posts: {
                posts: {},
                postsInChannel: {
                    channel1: [],
                },
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '0'},
                },
            },
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    currentUser,
                    tigerKing,
                    bojackHorseman,
                    jeffWinger,
                },
            },
        },
    };

    test('Should always show an unread channel', () => {
        const filterAutoclosedDMs = Selectors.makeFilterAutoclosedDMs();

        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL});
        const gmChannel2 = ch({id: 'gmChannel2', type: General.GM_CHANNEL});

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    messageCounts: {
                        gmChannel1: {total: 5},
                        gmChannel2: {total: 0},
                    },
                    myMembers: {
                        gmChannel1: {msg_count: 1, notify_props: {mark_unread: MarkUnread.ALL}},
                        gmChannel2: {msg_count: 0, notify_props: {mark_unread: MarkUnread.ALL}},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '1'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [gmChannel1, gmChannel2], CategoryTypes.DIRECT_MESSAGES)).toEqual([gmChannel1]);
    });

    test('Should always show the current channel', () => {
        const filterAutoclosedDMs = Selectors.makeFilterAutoclosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${jeffWinger.id}`});
        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL});

        let state = mergeObjects(baseState, {
            entities: {
                channels: {
                    currentChannelId: dmChannel1.id,
                    myMembers: {
                        [gmChannel1.id]: {last_viewed_at: 1000},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '1'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [dmChannel1, gmChannel1], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel1]);

        state = mergeObjects(baseState, {
            entities: {
                channels: {
                    currentChannelId: gmChannel1.id,
                    myMembers: {
                        [dmChannel1.id]: {last_viewed_at: 1000},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '1'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [gmChannel1, dmChannel1], CategoryTypes.DIRECT_MESSAGES)).toEqual([gmChannel1]);
    });

    describe('Should always show the exact number of channels specified by the user', () => {
        const filterAutoclosedDMs = Selectors.makeFilterAutoclosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${tigerKing.id}`});
        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL, name: 'WhatsApp'});
        const gmChannel2 = ch({id: 'gmChannel2', type: General.GM_CHANNEL, name: 'Telegram'});
        const dmChannel2 = ch({id: 'dmChannel2', type: General.DM_CHANNEL, name: `${currentUser.id}__${bojackHorseman.id}`});
        const dmChannel3 = ch({id: 'dmChannel3', type: General.DM_CHANNEL, name: `${currentUser.id}__${jeffWinger.id}`});

        test('User specified 5 DMs to be shown', () => {
            const state = mergeObjects(baseState, {
                entities: {
                    channels: {
                        currentChannelId: dmChannel1.id,
                        myMembers: {
                            [dmChannel1.id]: {last_viewed_at: 1000},
                            [dmChannel2.id]: {last_viewed_at: 500},
                            [dmChannel3.id]: {last_viewed_at: 0},
                        },
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '5'},
                        },
                    },
                },
            });

            expect(filterAutoclosedDMs(state, [dmChannel1, gmChannel1, gmChannel2, dmChannel2, dmChannel3], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel1, gmChannel1, gmChannel2, dmChannel2, dmChannel3]);
        });

        test('User specified 2 DMs to be shown', () => {
            const state = mergeObjects(baseState, {
                entities: {
                    channels: {
                        currentChannelId: dmChannel1.id,
                        myMembers: {
                            [dmChannel1.id]: {last_viewed_at: 1000},
                            [dmChannel2.id]: {last_viewed_at: 500},
                            [dmChannel3.id]: {last_viewed_at: 0},
                        },
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '2'},
                        },
                    },
                },
            });

            expect(filterAutoclosedDMs(state, [dmChannel1, gmChannel1, gmChannel2, dmChannel2, dmChannel3], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel1, dmChannel2]);
        });
    });

    test('should consider approximate view time and open time preferences for most recently viewed channel', () => {
        const filterAutoclosedDMs = Selectors.makeFilterAutoclosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${tigerKing.id}`});
        const dmChannel2 = ch({id: 'dmChannel2', type: General.DM_CHANNEL, name: `${currentUser.id}__${bojackHorseman.id}`});
        const dmChannel3 = ch({id: 'dmChannel3', type: General.DM_CHANNEL, name: `${currentUser.id}__${jeffWinger.id}`});

        let state = mergeObjects(baseState, {
            entities: {
                channels: {
                    channels: {
                        dmChannel1,
                        dmChannel2,
                        dmChannel3,
                    },
                    myMembers: {
                        [dmChannel1.id]: {last_viewed_at: 1000},
                        [dmChannel2.id]: {last_viewed_at: 500},
                        [dmChannel3.id]: {last_viewed_at: 0},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '2'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [dmChannel1, dmChannel2, dmChannel3], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel1, dmChannel2]);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_CHANNEL_OPEN_TIME, dmChannel3.id)]: {value: '3000'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [dmChannel1, dmChannel2, dmChannel3], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel1, dmChannel3]);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_CHANNEL_APPROXIMATE_VIEW_TIME, dmChannel2.id)]: {value: '2000'},
                    },
                },
            },
        });

        expect(filterAutoclosedDMs(state, [dmChannel1, dmChannel2, dmChannel3], CategoryTypes.DIRECT_MESSAGES)).toEqual([dmChannel2, dmChannel3]);
    });
});

describe('makeFilterManuallyClosedDMs', () => {
    const currentUser = {id: 'currentUser'};
    const otherUser1 = {id: 'otherUser1'};
    const otherUser2 = {id: 'otherUser2'};

    const baseState = {
        entities: {
            general: {
                config: {},
            },
            channels: {
                messageCounts: {},
                myMembers: {},
            },
            preferences: {
                myPreferences: {},
            },
            users: {
                currentUserId: currentUser.id,
            },
        },
    } as unknown as GlobalState;

    test('should filter DMs based on preferences', () => {
        const filterManuallyClosedDMs = Selectors.makeFilterManuallyClosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${otherUser1.id}`});
        const dmChannel2 = ch({id: 'dmChannel2', type: General.DM_CHANNEL, name: `${currentUser.id}__${otherUser2.id}`});

        const state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'false'},
                        [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser2.id)]: {value: 'true'},
                    },
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [dmChannel1, dmChannel2])).toMatchObject([dmChannel2]);
    });

    test('should filter GMs based on preferences', () => {
        const filterManuallyClosedDMs = Selectors.makeFilterManuallyClosedDMs();

        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL});
        const gmChannel2 = ch({id: 'gmChannel2', type: General.GM_CHANNEL});

        const state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel1.id)]: {value: 'true'},
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel2.id)]: {value: 'false'},
                    },
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [gmChannel1, gmChannel2])).toMatchObject([gmChannel1]);
    });

    test('should show unread DMs and GMs, regardless of preferences', () => {
        const filterManuallyClosedDMs = Selectors.makeFilterManuallyClosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${otherUser1.id}`});
        const dmChannel2 = ch({id: 'dmChannel2', type: General.DM_CHANNEL, name: `${currentUser.id}__${otherUser2.id}`});
        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL});
        const gmChannel2 = ch({id: 'gmChannel2', type: General.GM_CHANNEL});

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    messageCounts: {
                        dmChannel1: {total: 1},
                        dmChannel2: {total: 0},
                        gmChannel1: {total: 1},
                        gmChannel2: {total: 0},
                    },
                    myMembers: {
                        dmChannel1: {msg_count: 0},
                        dmChannel2: {msg_count: 0},
                        gmChannel1: {msg_count: 0},
                        gmChannel2: {msg_count: 0},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'false'},
                        [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser2.id)]: {value: 'false'},
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel1.id)]: {value: 'false'},
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel2.id)]: {value: 'false'},
                    },
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [dmChannel1, dmChannel2, gmChannel1, gmChannel2])).toEqual([dmChannel1, gmChannel1]);
    });

    test('should show the current channel, regardless of preferences', () => {
        const filterManuallyClosedDMs = Selectors.makeFilterManuallyClosedDMs();

        const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, name: `${currentUser.id}__${otherUser1.id}`});
        const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL});

        let state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'false'},
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel1.id)]: {value: 'false'},
                    },
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [dmChannel1, gmChannel1])).toEqual([]);

        state = mergeObjects(baseState, {
            entities: {
                channels: {
                    currentChannelId: dmChannel1.id,
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [dmChannel1, gmChannel1])).toEqual([dmChannel1]);

        state = mergeObjects(baseState, {
            entities: {
                channels: {
                    currentChannelId: gmChannel1.id,
                },
            },
        });

        expect(filterManuallyClosedDMs(state, [dmChannel1, gmChannel1])).toEqual([gmChannel1]);
    });

    test('should not filter other channels', () => {
        const filterManuallyClosedDMs = Selectors.makeFilterManuallyClosedDMs();

        const channel1 = ch({id: 'channel1', type: General.OPEN_CHANNEL});
        const channel2 = ch({id: 'channel2', type: General.PRIVATE_CHANNEL});

        const state = baseState;

        const channels = [channel1, channel2];

        expect(filterManuallyClosedDMs(state, channels)).toBe(channels);
    });
});

describe('makeSortChannelsByName', () => {
    const currentUser = {id: 'currentUser', locale: 'en'};

    const baseState = {
        entities: {
            channels: {
                myMembers: {},
            },
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    currentUser,
                },
            },
            general: {
                config: {},
            },
            preferences: {
                myPreferences: {},
            },
        },
    } as unknown as GlobalState;

    test('should sort channels by display name', () => {
        const sortChannelsByName = Selectors.makeSortChannelsByName();

        const channel1 = ch({id: 'channel1', display_name: 'Carrot'});
        const channel2 = ch({id: 'channel2', display_name: 'Apple'});
        const channel3 = ch({id: 'channel3', display_name: 'Banana'});
        const channels = [channel1, channel2, channel3];

        expect(sortChannelsByName(baseState, channels)).toEqual([channel2, channel3, channel1]);
    });

    test('should sort channels by display name with numbers', () => {
        const sortChannelsByName = Selectors.makeSortChannelsByName();

        const channel1 = ch({id: 'channel1', display_name: 'Channel 10'});
        const channel2 = ch({id: 'channel2', display_name: 'Channel 1'});
        const channel3 = ch({id: 'channel3', display_name: 'Channel 11'});
        const channel4 = ch({id: 'channel4', display_name: 'Channel 1a'});
        const channels = [channel1, channel2, channel3, channel4];

        expect(sortChannelsByName(baseState, channels)).toEqual([channel2, channel4, channel1, channel3]);
    });

    test('should sort muted channels last', () => {
        const sortChannelsByName = Selectors.makeSortChannelsByName();

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    myMembers: {
                        channel1: {notify_props: {mark_unread: MarkUnread.MENTION}},
                        channel3: {notify_props: {mark_unread: MarkUnread.MENTION}},
                        channel4: {notify_props: {mark_unread: MarkUnread.ALL}},
                    },
                },
            },
        });

        const channel1 = ch({id: 'channel1', display_name: 'Carrot'});
        const channel2 = ch({id: 'channel2', display_name: 'Apple'});
        const channel3 = ch({id: 'channel3', display_name: 'Banana'});
        const channel4 = ch({id: 'channel4', display_name: 'Dragonfruit'});
        const channels = [channel1, channel2, channel3, channel4];

        expect(sortChannelsByName(state, channels)).toEqual([channel2, channel4, channel3, channel1]);
    });
});

describe('makeSortChannelsByNameWithDMs', () => {
    const currentUser = {id: 'currentUser', username: 'currentUser', first_name: 'Current', last_name: 'User', locale: 'en'};
    const otherUser1 = {id: 'otherUser1', username: 'otherUser1', first_name: 'Other', last_name: 'User', locale: 'en'};
    const otherUser2 = {id: 'otherUser2', username: 'otherUser2', first_name: 'Another', last_name: 'User', locale: 'en'};

    const channel1 = ch({id: 'channel1', type: General.OPEN_CHANNEL, display_name: 'Zebra'});
    const channel2 = ch({id: 'channel2', type: General.PRIVATE_CHANNEL, display_name: 'Aardvark'});
    const channel3 = ch({id: 'channel3', type: General.OPEN_CHANNEL, display_name: 'Bear'});
    const dmChannel1 = ch({id: 'dmChannel1', type: General.DM_CHANNEL, display_name: '', name: `${currentUser.id}__${otherUser1.id}`});
    const dmChannel2 = ch({id: 'dmChannel2', type: General.DM_CHANNEL, display_name: '', name: `${otherUser2.id}__${currentUser.id}`});
    const gmChannel1 = ch({id: 'gmChannel1', type: General.GM_CHANNEL, display_name: `${currentUser.username}, ${otherUser1.username}, ${otherUser2.username}`, name: 'gmChannel1'});

    const baseState = {
        entities: {
            channels: {
                myMembers: {},
            },
            general: {
                config: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.NAME_NAME_FORMAT)]: {value: Preferences.DISPLAY_PREFER_FULL_NAME},
                },
            },
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    currentUser,
                    otherUser1,
                    otherUser2,
                },
            },
        },
    } as unknown as GlobalState;

    test('should sort regular channels by display name', () => {
        const sortChannelsByNameWithDMs = Selectors.makeSortChannelsByNameWithDMs();

        expect(sortChannelsByNameWithDMs(baseState, [
            channel1,
            channel2,
            channel3,
        ])).toMatchObject([
            channel2, // Aardvark
            channel3, // Bear
            channel1, // Zebra
        ]);
    });

    test('should sort DM channels by the display name of the other user', () => {
        const sortChannelsByNameWithDMs = Selectors.makeSortChannelsByNameWithDMs();

        expect(sortChannelsByNameWithDMs(baseState, [
            channel1,
            channel2,
            channel3,
            dmChannel1,
            dmChannel2,
        ])).toMatchObject([
            channel2, // Aardvark
            dmChannel2, // Another User
            channel3, // Bear
            dmChannel1, // Other User
            channel1, // Zebra
        ]);
    });

    test('should sort GM channels by the display name of the other users', () => {
        const sortChannelsByNameWithDMs = Selectors.makeSortChannelsByNameWithDMs();

        let state = baseState;

        expect(sortChannelsByNameWithDMs(state, [
            channel1,
            channel2,
            channel3,
            gmChannel1,
        ])).toMatchObject([
            channel2, // Aardvark
            gmChannel1, // Another User, Other User
            channel3, // Bear
            channel1, // Zebra
        ]);

        state = mergeObjects(state, {
            entities: {
                users: {
                    currentUserId: otherUser2.id,
                },
            },
        });

        expect(sortChannelsByNameWithDMs(state, [
            channel1,
            channel2,
            channel3,
            gmChannel1,
        ])).toMatchObject([
            channel2, // Aardvark
            channel3, // Bear
            gmChannel1, // Current User, Other User
            channel1, // Zebra
        ]);
    });

    test('should sort muted channels last', () => {
        const sortChannelsByNameWithDMs = Selectors.makeSortChannelsByNameWithDMs();

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    myMembers: {
                        channel3: {notify_props: {mark_unread: MarkUnread.MENTION}},
                        dmChannel1: {notify_props: {mark_unread: MarkUnread.MENTION}},
                        dmChannel2: {notify_props: {mark_unread: MarkUnread.ALL}},
                        gmChannel1: {notify_props: {mark_unread: MarkUnread.MENTION}},
                    },
                },
            },
        });

        expect(sortChannelsByNameWithDMs(state, [
            channel1,
            channel2,
            channel3,
            dmChannel1,
            dmChannel2,
            gmChannel1,
        ])).toMatchObject([
            channel2, // Aardvark
            dmChannel2, // Another User
            channel1, // Zebra
            gmChannel1, // Another User, Other User (Muted)
            channel3, // Bear (Muted)
            dmChannel1, // Other User (Muted)
        ]);
    });
});

describe('makeSortChannelsByRecency', () => {
    const channel1 = ch({id: 'channel1', display_name: 'Apple', last_post_at: 1000, last_root_post_at: 3000, create_at: 0});
    const channel2 = ch({id: 'channel2', display_name: 'Banana', last_post_at: 2000, last_root_post_at: 1000, create_at: 0});
    const channel3 = ch({id: 'channel3', display_name: 'Zucchini', last_post_at: 3000, last_root_post_at: 2000, create_at: 0});

    const baseState = {
        entities: {
            posts: {
                posts: {},
                postsInChannel: {},
            },
            general: {
                config: {
                    CollapsedThreads: 'default_off',
                },
            },
            preferences: {
                myPreferences: {},
            },
        },
    } as unknown as GlobalState;

    test('should sort channels by their last_post_at when no posts are loaded', () => {
        const sortChannelsByRecency = Selectors.makeSortChannelsByRecency();

        const state = baseState;

        expect(sortChannelsByRecency(state, [channel1, channel2, channel3])).toMatchObject([channel3, channel2, channel1]);
        expect(sortChannelsByRecency(state, [channel3, channel2, channel1])).toMatchObject([channel3, channel2, channel1]);
    });

    test('should sort channels by their last_post_at when no posts are loaded and CRT in enabled', () => {
        const sortChannelsByRecency = Selectors.makeSortChannelsByRecency();

        const state = {
            ...baseState,
            entities: {
                ...baseState.entities,
                preferences: {
                    myPreferences: {
                        [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.COLLAPSED_REPLY_THREADS}`]: {
                            value: 'on',
                        },
                    },
                },
            },
        } as unknown as GlobalState;

        expect(sortChannelsByRecency(state, [channel3, channel2, channel1])).toMatchObject([channel1, channel3, channel2]);
        expect(sortChannelsByRecency(state, [channel1, channel3, channel2])).toMatchObject([channel1, channel3, channel2]);
    });
});

describe('makeGetChannelIdsForCategory', () => {
    const currentUser = {id: 'currentUser', username: 'currentUser', first_name: 'Current', last_name: 'User', locale: 'en'};
    const otherUser1 = {id: 'otherUser1', username: 'otherUser1', first_name: 'Other', last_name: 'User', locale: 'en'};
    const otherUser2 = {id: 'otherUser2', username: 'otherUser2', first_name: 'Another', last_name: 'User', locale: 'en'};

    const channel1 = {id: 'channel1', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Zebra', delete_at: 0, create_at: 0};
    const channel2 = {id: 'channel2', type: General.PRIVATE_CHANNEL, team_id: 'team1', display_name: 'Aardvark', delete_at: 0, create_at: 0};
    const channel3 = {id: 'channel3', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Bear', delete_at: 0, create_at: 0};
    const dmChannel1 = {id: 'dmChannel1', type: General.DM_CHANNEL, team_id: '', display_name: '', name: `${currentUser.id}__${otherUser1.id}`, delete_at: 0, last_post_at: 2000, create_at: 0};
    const dmChannel2 = {id: 'dmChannel2', type: General.DM_CHANNEL, team_id: '', display_name: '', name: `${otherUser2.id}__${currentUser.id}`, delete_at: 0, create_at: 0};
    const gmChannel1 = {id: 'gmChannel1', type: General.GM_CHANNEL, team_id: '', display_name: `${currentUser.username}, ${otherUser1.username}, ${otherUser2.username}`, name: 'gmChannel1', delete_at: 0, create_at: 0};

    const baseState = {
        entities: {
            channels: {
                channels: {
                    channel1,
                    channel2,
                    channel3,
                    dmChannel1,
                    dmChannel2,
                    gmChannel1,
                },
                messageCounts: {},
                myMembers: {
                    [channel1.id]: {},
                    [channel2.id]: {},
                    [channel3.id]: {},
                    [dmChannel1.id]: {},
                    [dmChannel2.id]: {},
                    [gmChannel1.id]: {},
                },
            },
            general: {
                config: {},
            },
            posts: {
                posts: {},
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.NAME_NAME_FORMAT)]: {value: Preferences.DISPLAY_PREFER_FULL_NAME},
                    [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'true'},
                    [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser2.id)]: {value: 'true'},
                    [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel1.id)]: {value: 'true'},
                },
            },
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    currentUser,
                    otherUser1,
                    otherUser2,
                },
            },
        },
    } as unknown as GlobalState;

    test('should return sorted and filtered channels for favorites category', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const favoritesCategory = {
            id: 'favoritesCategory',
            team_id: 'team1',
            display_name: CategoryTypes.FAVORITES,
            type: CategoryTypes.FAVORITES,
            sorting: CategorySorting.Default,
            channel_ids: [dmChannel2.id, channel1.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        expect(getChannelIdsForCategory(baseState, favoritesCategory)).toMatchObject([dmChannel2.id, channel1.id]);
    });

    test('should return sorted and filtered channels for channels category with manual sorting', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const publicCategory = {
            id: 'publicCategory',
            team_id: 'team1',
            display_name: 'Public Channels',
            type: CategoryTypes.PUBLIC,
            sorting: CategorySorting.Manual,
            channel_ids: [channel3.id, channel2.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        expect(getChannelIdsForCategory(baseState, publicCategory)).toMatchObject([channel3.id, channel2.id]);
    });

    test('should return sorted and filtered channels for channels category with alphabetical sorting', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const publicCategory = {
            id: 'publicCategory',
            team_id: 'team1',
            display_name: 'Public Channels',
            type: CategoryTypes.PUBLIC,
            sorting: CategorySorting.Alphabetical,
            channel_ids: [channel3.id, channel2.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        expect(getChannelIdsForCategory(baseState, publicCategory)).toMatchObject([channel2.id, channel3.id]);
    });

    test('should return sorted and filtered channels for channels category with alphabetical sorting and a muted channel', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    myMembers: {
                        [channel2.id]: {notify_props: {mark_unread: MarkUnread.MENTION}},
                    },
                },
            },
        });

        const publicCategory = {
            id: 'publicCategory',
            team_id: 'team1',
            display_name: 'Public Channels',
            type: CategoryTypes.PUBLIC,
            sorting: CategorySorting.Alphabetical,
            channel_ids: [channel2.id, channel3.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        expect(getChannelIdsForCategory(state, publicCategory)).toMatchObject([channel3.id, channel2.id]);
    });

    test('should return sorted and filtered channels for direct messages category with alphabetical sorting', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '2'},
                    },
                },
            },
        });

        const directMessagesCategory = {
            id: 'directMessagesCategory',
            team_id: 'team1',
            display_name: 'Direct Messages',
            type: CategoryTypes.DIRECT_MESSAGES,
            sorting: CategorySorting.Alphabetical,
            channel_ids: [gmChannel1.id, dmChannel1.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        expect(getChannelIdsForCategory(state, directMessagesCategory)).toMatchObject([gmChannel1.id, dmChannel1.id]);
    });

    test('should return sorted and filtered channels for direct messages category with recency sorting', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

        const otherUser3 = {id: 'otherUser3', username: 'otherUser3', first_name: 'Third', last_name: 'User', locale: 'en'};
        const gmChannel2 = {id: 'gmChannel2', type: General.GM_CHANNEL, team_id: '', display_name: `${currentUser.username}, ${otherUser1.username}, ${otherUser3.username}`, name: 'gmChannel2', delete_at: 0, last_post_at: 2000, create_at: 0};

        const directMessagesCategory = {
            id: 'directMessagesCategory',
            team_id: 'team1',
            display_name: 'Direct Messages',
            type: CategoryTypes.DIRECT_MESSAGES,
            sorting: CategorySorting.Recency,
            channel_ids: [gmChannel1.id, dmChannel1.id, gmChannel2.id],
            user_id: '',
            muted: false,
            collapsed: false,
        };

        const state = mergeObjects(baseState, {
            entities: {
                channels: {
                    channels: {
                        dmChannel1: {last_post_at: 3000},
                        gmChannel1: {last_post_at: 1000},
                        gmChannel2,
                    },
                    myMembers: {
                        [gmChannel2.id]: {},
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '3'},
                        [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel2.id)]: {value: 'true'},
                    },
                },
                users: {
                    profiles: {
                        otherUser3,
                    },
                },
            },
        });

        expect(getChannelIdsForCategory(state, directMessagesCategory)).toMatchObject(['dmChannel1', 'gmChannel2', 'gmChannel1']);
    });

    describe('memoization', () => {
        test('should return the same result when called twice with the same category', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const favoritesCategory = {
                id: 'favoritesCategory',
                team_id: 'team1',
                display_name: CategoryTypes.FAVORITES,
                type: CategoryTypes.FAVORITES,
                sorting: CategorySorting.Default,
                channel_ids: [dmChannel1.id, channel1.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            const originalResult = getChannelIdsForCategory(baseState, favoritesCategory);

            expect(getChannelIdsForCategory(baseState, favoritesCategory)).toBe(originalResult);
        });

        test('should return a different result when called twice with a different category', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const favoritesCategory = {
                id: 'favoritesCategory',
                team_id: 'team1',
                display_name: CategoryTypes.FAVORITES,
                type: CategoryTypes.FAVORITES,
                sorting: CategorySorting.Default,
                channel_ids: [dmChannel1.id, channel1.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };
            const publicCategory = {
                id: 'publicCategory',
                team_id: 'team1',
                display_name: 'Public Channels',
                type: CategoryTypes.PUBLIC,
                sorting: CategorySorting.Manual,
                channel_ids: [channel3.id, channel2.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            const originalResult = getChannelIdsForCategory(baseState, favoritesCategory);

            expect(getChannelIdsForCategory(baseState, publicCategory)).not.toBe(originalResult);
        });

        test('should return a different result when called with a different sorting method', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const favoritesCategory = {
                id: 'favoritesCategory',
                team_id: 'team1',
                display_name: CategoryTypes.FAVORITES,
                type: CategoryTypes.FAVORITES,
                sorting: CategorySorting.Default,
                channel_ids: [dmChannel1.id, dmChannel2.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            const originalResult = getChannelIdsForCategory(baseState, favoritesCategory);

            expect(getChannelIdsForCategory(baseState, {
                ...favoritesCategory,
                sorting: CategorySorting.Recency,
            })).not.toBe(originalResult);
        });

        test('should return the same result when called with a different sorting method but only a single channel', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const favoritesCategory = {
                id: 'favoritesCategory',
                team_id: 'team1',
                display_name: CategoryTypes.FAVORITES,
                type: CategoryTypes.FAVORITES,
                sorting: CategorySorting.Default,
                channel_ids: [dmChannel2.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            const originalResult = getChannelIdsForCategory(baseState, favoritesCategory);

            expect(getChannelIdsForCategory(baseState, {
                ...favoritesCategory,
                sorting: CategorySorting.Alphabetical,
            })).toBe(originalResult);
            expect(getChannelIdsForCategory(baseState, {
                ...favoritesCategory,
                sorting: CategorySorting.Recency,
            })).toBe(originalResult);
        });

        test('should return a new result when DM category limit changes', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            let state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '2'},
                        },
                    },
                },
            });

            const directMessagesCategory = {
                id: 'directMessagesCategory',
                team_id: 'team1',
                display_name: 'Direct Messages',
                type: CategoryTypes.DIRECT_MESSAGES,
                sorting: CategorySorting.Alphabetical,
                channel_ids: [gmChannel1.id, dmChannel1.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            const originalResult = getChannelIdsForCategory(state, directMessagesCategory);

            state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '1'},
                        },
                    },
                },
            });

            expect(getChannelIdsForCategory(state, directMessagesCategory)).not.toBe(originalResult);
        });

        test('should return a different result for DMs only when a name change causes an order change', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const directMessagesCategory = {
                id: 'directMessagesCategory',
                team_id: 'team1',
                display_name: 'Direct Messages',
                type: CategoryTypes.DIRECT_MESSAGES,
                sorting: CategorySorting.Alphabetical,
                channel_ids: [dmChannel1.id, dmChannel2.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            // otherUser2 (Another User), otherUser1 (Other User)
            let result = getChannelIdsForCategory(baseState, directMessagesCategory);
            expect(result).toEqual([dmChannel2.id, dmChannel1.id]);

            let previousResult = result;
            let state = mergeObjects(baseState, {
                entities: {
                    users: {
                        profiles: {
                            otherUser2: {...otherUser2, first_name: 'User', last_name: 'User'},
                        },
                    },
                },
            });

            // otherUser1 (Other User), otherUser2 (User User)
            result = getChannelIdsForCategory(state, directMessagesCategory);
            expect(result).toEqual([dmChannel1.id, dmChannel2.id]);
            expect(result).not.toBe(previousResult);

            previousResult = result;
            state = mergeObjects(state, {
                entities: {
                    users: {
                        profiles: {
                            otherUser1: {...otherUser1, first_name: 'Zoo', last_name: 'User'},
                        },
                    },
                },
            });

            // otherUser2 (User User), otherUser1 (Zoo User)
            result = getChannelIdsForCategory(state, directMessagesCategory);
            expect(result).toEqual([dmChannel2.id, dmChannel1.id]);
            expect(result).not.toBe(previousResult);

            previousResult = result;
            state = mergeObjects(state, {
                entities: {
                    users: {
                        profiles: {
                            otherUser2: {...otherUser2, first_name: 'Some', last_name: 'User'},
                        },
                    },
                },
            });

            // otherUser2 (Some User), otherUser1 (Zoo User)
            result = getChannelIdsForCategory(state, directMessagesCategory);
            expect(result).toEqual([dmChannel2.id, dmChannel1.id]);
            expect(result).toBe(previousResult);
        });

        test('should return a different result for alphabetically sorted DMs when the display name setting causes an order change', () => {
            const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();

            const directMessagesCategory = {
                id: 'directMessagesCategory',
                team_id: 'team1',
                display_name: 'Direct Messages',
                type: CategoryTypes.DIRECT_MESSAGES,
                sorting: CategorySorting.Alphabetical,
                channel_ids: [dmChannel1.id, dmChannel2.id],
                user_id: '',
                muted: false,
                collapsed: false,
            };

            // otherUser2 (Another User), otherUser1 (Other User)
            const originalResult = getChannelIdsForCategory(baseState, directMessagesCategory);
            expect(originalResult).toEqual([dmChannel2.id, dmChannel1.id]);

            const state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.NAME_NAME_FORMAT)]: {value: Preferences.DISPLAY_PREFER_USERNAME},
                        },
                    },
                },
            });

            // otherUser1, otherUser2
            const result = getChannelIdsForCategory(state, directMessagesCategory);
            expect(result).toEqual([dmChannel1.id, dmChannel2.id]);
            expect(result).not.toBe(originalResult);
        });
    });
});

describe('makeGetChannelsByCategory', () => {
    const currentUser = {id: 'currentUser', username: 'currentUser', first_name: 'Current', last_name: 'User', locale: 'en'};
    const otherUser1 = {id: 'otherUser1', username: 'otherUser1', first_name: 'Other', last_name: 'User', locale: 'en'};
    const otherUser2 = {id: 'otherUser2', username: 'otherUser2', first_name: 'Another', last_name: 'User', locale: 'en'};

    const channel1 = {id: 'channel1', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Zebra', delete_at: 0};
    const channel2 = {id: 'channel2', type: General.PRIVATE_CHANNEL, team_id: 'team1', display_name: 'Aardvark', delete_at: 0};
    const channel3 = {id: 'channel3', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Bear', delete_at: 0};
    const dmChannel1 = {id: 'dmChannel1', type: General.DM_CHANNEL, team_id: '', display_name: '', name: `${currentUser.id}__${otherUser1.id}`, delete_at: 0, last_post_at: 2000};
    const dmChannel2 = {id: 'dmChannel2', type: General.DM_CHANNEL, team_id: '', display_name: '', name: `${otherUser2.id}__${currentUser.id}`, delete_at: 0};
    const gmChannel1 = {id: 'gmChannel1', type: General.GM_CHANNEL, team_id: '', display_name: `${currentUser.username}, ${otherUser1.username}, ${otherUser2.username}`, name: 'gmChannel1', delete_at: 0, last_post_at: 1000};

    const favoritesCategory = {
        id: 'favoritesCategory',
        team_id: 'team1',
        display_name: CategoryTypes.FAVORITES,
        type: CategoryTypes.FAVORITES,
        sorting: CategorySorting.Alphabetical,
        channel_ids: [channel1.id, dmChannel2.id],
        user_id: '',
        muted: false,
        collapsed: false,
    };
    const channelsCategory = {
        id: 'channelsCategory',
        team_id: 'team1',
        display_name: 'Channels',
        type: CategoryTypes.CHANNELS,
        sorting: CategorySorting.Default,
        channel_ids: [channel2.id, channel3.id],
        user_id: '',
        muted: false,
        collapsed: false,
    };
    const directMessagesCategory = {
        id: 'directMessagesCategory',
        team_id: 'team1',
        display_name: 'Direct Messages',
        type: CategoryTypes.DIRECT_MESSAGES,
        sorting: CategorySorting.Recency,
        channel_ids: [dmChannel1.id, gmChannel1.id],
        user_id: '',
        muted: false,
        collapsed: false,
    };

    const baseState = {
        entities: {
            channelCategories: {
                byId: {
                    favoritesCategory,
                    channelsCategory,
                    directMessagesCategory,
                },
                orderByTeam: {
                    team1: [
                        favoritesCategory.id,
                        channelsCategory.id,
                        directMessagesCategory.id,
                    ],
                },
            },
            channels: {
                channels: {
                    channel1,
                    channel2,
                    channel3,
                    dmChannel1,
                    dmChannel2,
                    gmChannel1,
                },
                messageCounts: {},
                myMembers: {
                    [channel1.id]: {},
                    [channel2.id]: {},
                    [channel3.id]: {},
                    [dmChannel1.id]: {},
                    [dmChannel2.id]: {},
                    [gmChannel1.id]: {},
                },
            },
            general: {
                config: {},
            },
            posts: {
                posts: {},
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.NAME_NAME_FORMAT)]: {value: Preferences.DISPLAY_PREFER_FULL_NAME},
                    [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'true'},
                    [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser2.id)]: {value: 'true'},
                    [getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, gmChannel1.id)]: {value: 'true'},
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '3'},
                },
            },
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    currentUser,
                    otherUser1,
                    otherUser2,
                },
            },
        },
    } as unknown as GlobalState;

    test('should return channels for all categories', () => {
        const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

        const state = mergeObjects(baseState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.LIMIT_VISIBLE_DMS_GMS)]: {value: '2'},
                    },
                },
            },
        });
        const result = getChannelsByCategory(state, 'team1');
        expect(result.favoritesCategory).toEqual([dmChannel2, channel1]);
        expect(result.channelsCategory).toEqual([channel2, channel3]);
        expect(result.directMessagesCategory).toEqual([dmChannel1, gmChannel1]);
    });

    describe('memoization', () => {
        test('should return the same object when called with the same state', () => {
            const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

            expect(getChannelsByCategory(baseState, 'team1')).toBe(getChannelsByCategory(baseState, 'team1'));
        });

        test('should return the same object when unrelated state changes', () => {
            const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

            const state = mergeObjects(baseState, {
                views: {
                    something: 7,
                },
            });

            const previousResult = getChannelsByCategory(baseState, 'team1');
            const result = getChannelsByCategory(state, 'team1');

            expect(result).toBe(previousResult);
        });

        test('should return the same object when other user state changes', () => {
            const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

            const state = mergeObjects(baseState, {
                entities: {
                    users: {
                        statuses: {
                            otherUser1: 'offline',
                        },
                    },
                },
            });

            const previousResult = getChannelsByCategory(baseState, 'team1');
            const result = getChannelsByCategory(state, 'team1');

            expect(result).toBe(previousResult);
        });

        test('should not return a new object when unrelated preferences change', () => {
            const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

            const state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey('abc', '123')]: {value: 'true'},
                        },
                    },
                },
            });

            const previousResult = getChannelsByCategory(baseState, 'team1');
            const result = getChannelsByCategory(state, 'team1');

            expect(result).toBe(previousResult);
        });

        test('should return a new object when a DM is closed', () => {
            const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

            const state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_DIRECT_CHANNEL_SHOW, otherUser1.id)]: {value: 'false'},
                        },
                    },
                },
            });

            const previousResult = getChannelsByCategory(baseState, 'team1');
            const result = getChannelsByCategory(state, 'team1');

            expect(result).not.toBe(previousResult);
            expect(result.favoritesCategory).toEqual(previousResult.favoritesCategory);
            expect(result.channelsCategory).toEqual(previousResult.channelsCategory);
            expect(result.directMessagesCategory).not.toEqual(previousResult.directMessagesCategory);
        });
    });
});

describe('isChannelInManagedCategory', () => {
    const state = {
        entities: {
            general: {
                config: {FeatureFlagManagedChannelCategories: 'true'},
            },
            channels: {
                channels: {
                    channel1: {id: 'channel1', team_id: 'team1'},
                    channel2: {id: 'channel2', team_id: 'team1'},
                    channel3: {id: 'channel3', team_id: 'team2'},
                },
            },
            channelCategories: {
                managedCategoryMappings: {
                    team1: {channel1: 'Operations'},
                },
            },
        },
    } as unknown as GlobalState;

    test('should return true for a channel in a managed category', () => {
        expect(Selectors.isChannelInManagedCategory(state, 'channel1')).toBe(true);
    });

    test('should return false for a channel not in a managed category', () => {
        expect(Selectors.isChannelInManagedCategory(state, 'channel2')).toBe(false);
    });

    test('should return false for a channel on a team with no mappings', () => {
        expect(Selectors.isChannelInManagedCategory(state, 'channel3')).toBe(false);
    });

    test('should return false for a nonexistent channel', () => {
        expect(Selectors.isChannelInManagedCategory(state, 'nonexistent')).toBe(false);
    });
});

describe('getChannelManagedCategoryName', () => {
    const state = {
        entities: {
            general: {
                config: {FeatureFlagManagedChannelCategories: 'true'},
            },
            channels: {
                channels: {
                    channel1: {id: 'channel1', team_id: 'team1'},
                    channel2: {id: 'channel2', team_id: 'team1'},
                },
            },
            channelCategories: {
                managedCategoryMappings: {
                    team1: {channel1: 'Operations'},
                },
            },
        },
    } as unknown as GlobalState;

    test('should return the category name for a mapped channel', () => {
        expect(Selectors.getChannelManagedCategoryName(state, 'channel1')).toBe('Operations');
    });

    test('should return undefined for an unmapped channel', () => {
        expect(Selectors.getChannelManagedCategoryName(state, 'channel2')).toBeUndefined();
    });

    test('should return undefined for a nonexistent channel', () => {
        expect(Selectors.getChannelManagedCategoryName(state, 'nonexistent')).toBeUndefined();
    });
});

describe('makeGetManagedCategoriesForTeam', () => {
    test('should return empty array when no managed mappings exist', () => {
        const getManagedCategoriesForTeam = Selectors.makeGetManagedCategoriesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    managedCategoryMappings: {},
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        } as unknown as GlobalState;

        expect(getManagedCategoriesForTeam(state, 'team1')).toEqual([]);
    });

    test('should build synthetic categories from mappings sorted alphabetically', () => {
        const getManagedCategoriesForTeam = Selectors.makeGetManagedCategoriesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    managedCategoryMappings: {
                        team1: {
                            channel1: 'Support',
                            channel2: 'Operations',
                            channel3: 'Support',
                        },
                        team2: {
                            channel4: 'Support',
                            channel5: 'Operations',
                            channel6: 'Support',
                        },
                    },
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        } as unknown as GlobalState;

        const result = getManagedCategoriesForTeam(state, 'team1');

        expect(result).toHaveLength(2);
        expect(result[0].display_name).toBe('Operations');
        expect(result[0].channel_ids).toEqual(['channel2']);

        expect(result[1].display_name).toBe('Support');
        expect(result[1].channel_ids).toEqual(['channel1', 'channel3']);
    });
});

describe('makeGetCategoriesForTeam (merged)', () => {
    const nonManagedCategory1 = {
        id: 'favorites1',
        team_id: 'team1',
        type: CategoryTypes.FAVORITES,
        display_name: 'Favorites',
        channel_ids: ['channel1', 'channel2', 'channel3'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };
    const nonManagedCategory2 = {
        id: 'channels1',
        team_id: 'team1',
        type: CategoryTypes.CHANNELS,
        display_name: 'Channels',
        channel_ids: ['channel4', 'channel5'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };

    test('should return only non-managed categories when no managed mappings exist', () => {
        const getCategoriesForTeam = Selectors.makeGetCategoriesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    byId: {favorites1: nonManagedCategory1, channels1: nonManagedCategory2},
                    orderByTeam: {team1: ['favorites1', 'channels1']},
                    managedCategoryMappings: {},
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        } as unknown as GlobalState;

        const result = getCategoriesForTeam(state, 'team1');
        expect(result).toEqual([nonManagedCategory1, nonManagedCategory2]);
    });

    test('should prepend managed categories and strip their channels from non-managed categories', () => {
        const getCategoriesForTeam = Selectors.makeGetCategoriesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    byId: {favorites1: nonManagedCategory1, channels1: nonManagedCategory2},
                    orderByTeam: {team1: ['favorites1', 'channels1']},
                    managedCategoryMappings: {
                        team1: {
                            channel2: 'Admin Ops',
                            channel4: 'Admin Ops',
                        },
                    },
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        } as unknown as GlobalState;

        const result = getCategoriesForTeam(state, 'team1');

        expect(result).toHaveLength(3);

        expect(result[0].type).toBe(CategoryTypes.MANAGED as ChannelCategoryType);
        expect(result[0].display_name).toBe('Admin Ops');
        expect(result[0].channel_ids).toEqual(['channel2', 'channel4']);

        expect(result[1].id).toBe('favorites1');
        expect(result[1].channel_ids).toEqual(['channel1', 'channel3']);

        expect(result[2].id).toBe('channels1');
        expect(result[2].channel_ids).toEqual(['channel5']);
    });

    test('should not modify non-managed categories when no channels overlap with managed categories', () => {
        const getCategoriesForTeam = Selectors.makeGetCategoriesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    byId: {favorites1: nonManagedCategory1, channels1: nonManagedCategory2},
                    orderByTeam: {team1: ['favorites1', 'channels1']},
                    managedCategoryMappings: {
                        team1: {
                            channel99: 'Isolated',
                        },
                    },
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        } as unknown as GlobalState;

        const result = getCategoriesForTeam(state, 'team1');

        expect(result).toHaveLength(3);
        expect(result[0].display_name).toBe('Isolated');
        expect(result[1].channel_ids).toEqual(nonManagedCategory1.channel_ids);
        expect(result[2].channel_ids).toEqual(nonManagedCategory2.channel_ids);
    });
});

describe('isChannelCategorySortingEnabled', () => {
    test('should return true when EnableChannelCategorySorting config is "true"', () => {
        const state = {
            entities: {
                general: {
                    config: {EnableChannelCategorySorting: 'true'},
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.isChannelCategorySortingEnabled(state)).toBe(true);
    });

    test('should return false when EnableChannelCategorySorting config is "false"', () => {
        const state = {
            entities: {
                general: {
                    config: {EnableChannelCategorySorting: 'false'},
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.isChannelCategorySortingEnabled(state)).toBe(false);
    });

    test('should return false when EnableChannelCategorySorting config is missing', () => {
        const state = {
            entities: {
                general: {
                    config: {},
                },
            },
        } as unknown as GlobalState;

        expect(Selectors.isChannelCategorySortingEnabled(state)).toBe(false);
    });
});

describe('makeGetSidebarCategoryNamesForTeam', () => {
    const customB = {
        id: 'customB',
        team_id: 'team1',
        type: CategoryTypes.CUSTOM,
        display_name: 'Bravo',
        channel_ids: ['channel1'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };
    const customA = {
        id: 'customA',
        team_id: 'team1',
        type: CategoryTypes.CUSTOM,
        display_name: 'Alpha',
        channel_ids: ['channel2'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };
    const favoritesCategory = {
        id: 'favorites1',
        team_id: 'team1',
        type: CategoryTypes.FAVORITES,
        display_name: 'Favorites',
        channel_ids: ['channel3'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };
    const channelsCategory = {
        id: 'channels1',
        team_id: 'team1',
        type: CategoryTypes.CHANNELS,
        display_name: 'Channels',
        channel_ids: ['channel4'],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };
    const dmCategory = {
        id: 'dm1',
        team_id: 'team1',
        type: CategoryTypes.DIRECT_MESSAGES,
        display_name: 'Direct Messages',
        channel_ids: [],
        sorting: CategorySorting.Default,
        user_id: 'user1',
        muted: false,
        collapsed: false,
    };

    test('should return only CUSTOM category names sorted alphabetically by locale', () => {
        const getSidebarCategoryNamesForTeam = Selectors.makeGetSidebarCategoryNamesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    byId: {
                        favorites1: favoritesCategory,
                        channels1: channelsCategory,
                        dm1: dmCategory,
                        customB,
                        customA,
                    },
                    orderByTeam: {team1: ['favorites1', 'customB', 'channels1', 'customA', 'dm1']},
                    managedCategoryMappings: {},
                },
                users: {
                    currentUserId: 'user1',
                    profiles: {},
                },
            },
        } as unknown as GlobalState;

        expect(getSidebarCategoryNamesForTeam(state, 'team1')).toEqual(['Alpha', 'Bravo']);
    });

    test('should include MANAGED categories and exclude FAVORITES/CHANNELS/DIRECT_MESSAGES', () => {
        const getSidebarCategoryNamesForTeam = Selectors.makeGetSidebarCategoryNamesForTeam();

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channels: {
                    channels: {
                        channel4: {id: 'channel4', team_id: 'team1'},
                    },
                },
                channelCategories: {
                    byId: {
                        favorites1: favoritesCategory,
                        channels1: channelsCategory,
                        dm1: dmCategory,
                        customA,
                    },
                    orderByTeam: {team1: ['favorites1', 'customA', 'channels1', 'dm1']},
                    managedCategoryMappings: {
                        team1: {
                            channel4: 'Operations',
                        },
                    },
                },
                users: {
                    currentUserId: 'user1',
                    profiles: {},
                },
            },
        } as unknown as GlobalState;

        expect(getSidebarCategoryNamesForTeam(state, 'team1')).toEqual(['Alpha', 'Operations']);
    });

    test('should deduplicate names that appear in both CUSTOM and MANAGED categories', () => {
        const getSidebarCategoryNamesForTeam = Selectors.makeGetSidebarCategoryNamesForTeam();

        const customAlpha = {
            ...customA,
            display_name: 'Operations',
        };

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channels: {
                    channels: {
                        channel4: {id: 'channel4', team_id: 'team1'},
                    },
                },
                channelCategories: {
                    byId: {
                        favorites1: favoritesCategory,
                        channels1: channelsCategory,
                        dm1: dmCategory,
                        customA: customAlpha,
                    },
                    orderByTeam: {team1: ['favorites1', 'customA', 'channels1', 'dm1']},
                    managedCategoryMappings: {
                        team1: {
                            channel4: 'Operations',
                        },
                    },
                },
                users: {
                    currentUserId: 'user1',
                    profiles: {},
                },
            },
        } as unknown as GlobalState;

        expect(getSidebarCategoryNamesForTeam(state, 'team1')).toEqual(['Operations']);
    });

    test('should sort numerically when locale is set on user', () => {
        const getSidebarCategoryNamesForTeam = Selectors.makeGetSidebarCategoryNamesForTeam();

        const cat10 = {...customA, id: 'cat10', display_name: 'Item 10'};
        const cat2 = {...customA, id: 'cat2', display_name: 'Item 2'};

        const state = {
            entities: {
                general: {
                    config: {FeatureFlagManagedChannelCategories: 'true'},
                },
                channelCategories: {
                    byId: {cat10, cat2},
                    orderByTeam: {team1: ['cat10', 'cat2']},
                    managedCategoryMappings: {},
                },
                users: {
                    currentUserId: 'user1',
                    profiles: {
                        user1: {id: 'user1', locale: 'en'},
                    },
                },
            },
        } as unknown as GlobalState;

        expect(getSidebarCategoryNamesForTeam(state, 'team1')).toEqual(['Item 2', 'Item 10']);
    });
});

describe('spaces and the channels of a category', () => {
    const currentUser = {id: 'currentUser', username: 'currentUser', first_name: 'Current', last_name: 'User', locale: 'en'};

    const space = {id: 'space1', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Space', delete_at: 0, create_at: 0, space_id: ''};
    const child = {id: 'child1', type: General.PRIVATE_CHANNEL, team_id: 'team1', display_name: 'Child', delete_at: 0, create_at: 0, space_id: 'space1'};
    const orphan = {id: 'orphan', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Orphan', delete_at: 0, create_at: 0, space_id: 'archivedSpace'};
    const plain = {id: 'plain', type: General.OPEN_CHANNEL, team_id: 'team1', display_name: 'Plain', delete_at: 0, create_at: 0, space_id: ''};

    const channelsCategory = {
        id: 'channelsCategory',
        team_id: 'team1',
        display_name: CategoryTypes.CHANNELS,
        type: CategoryTypes.CHANNELS,
        sorting: CategorySorting.Alphabetical,
        channel_ids: [space.id, child.id, orphan.id, plain.id],
        user_id: '',
        muted: false,
        collapsed: false,
    };

    type StateOptions = {
        flag?: string;
        summaries?: Array<{id: string; is_member?: boolean}>;
        categories?: Array<Partial<typeof channelsCategory>>;
        myMemberIds?: string[];
        channels?: Record<string, unknown>;
        currentChannelId?: string;
    };

    function makeState({
        flag = 'true',
        summaries = [{id: 'space1'}],
        categories = [channelsCategory],
        myMemberIds = ['space1', 'child1', 'orphan', 'plain'],
        channels = {space1: space, child1: child, orphan, plain},
        currentChannelId = '',
    }: StateOptions = {}) {
        return {
            entities: {
                channelCategories: {
                    byId: Object.fromEntries(categories.map((category) => [category.id, category])),
                    orderByTeam: {team1: categories.map((category) => category.id)},
                },
                channels: {
                    channels,
                    messageCounts: {},
                    myMembers: Object.fromEntries(myMemberIds.map((id) => [id, {}])),
                    currentChannelId,
                },
                general: {config: {FeatureFlagSpaces: flag}},
                posts: {posts: {}, postsInChannel: {}},
                preferences: {myPreferences: {}},
                spaces: {byTeam: {team1: summaries}},
                teams: {currentTeamId: 'team1'},
                users: {currentUserId: currentUser.id, profiles: {currentUser}},
            },
        } as unknown as GlobalState;
    }

    test.each([
        {
            name: 'a space stays in its category and its children leave it while the space is in the sidebar',
            options: {},
            expected: ['orphan', 'plain', 'space1'],
        },
        {
            name: 'children of a space with no summary stay in their category',
            options: {summaries: []},
            expected: ['child1', 'orphan', 'plain', 'space1'],
        },
        {
            name: 'nothing is removed when the feature is off',
            options: {flag: 'false'},
            expected: ['child1', 'orphan', 'plain', 'space1'],
        },
        {
            name: 'children stay when the user is not a member of the space',
            options: {summaries: [{id: 'space1', is_member: false}], myMemberIds: ['child1', 'orphan', 'plain']},
            expected: ['child1', 'orphan', 'plain', 'space1'],
        },
        {
            name: 'children leave when the summary says the user is a member',
            options: {summaries: [{id: 'space1', is_member: true}], myMemberIds: ['space1', 'child1', 'orphan', 'plain']},
            expected: ['orphan', 'plain', 'space1'],
        },
        {
            name: 'children stay when the space is in none of the categories',
            options: {categories: [{...channelsCategory, channel_ids: [child.id, orphan.id, plain.id]}]},
            expected: ['child1', 'orphan', 'plain'],
        },
        {
            name: 'children leave when the space is in a different category from them',
            options: {
                categories: [
                    {...channelsCategory, channel_ids: [child.id, orphan.id, plain.id]},
                    {...channelsCategory, id: 'spacesCategory', type: CategoryTypes.SPACES, channel_ids: [space.id]},
                ],
            },
            expected: ['orphan', 'plain'],
        },
        {
            name: 'children stay when the space is archived and is not the current channel',
            options: {channels: {space1: {...space, delete_at: 1}, child1: child, orphan, plain}},
            expected: ['child1', 'orphan', 'plain'],
        },
    ])('makeGetChannelIdsForCategory: $name', ({options, expected}) => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory();
        const state = makeState(options as StateOptions);

        const ids = getChannelIdsForCategory(state, getCategoryFrom(state, channelsCategory.id));

        expect(ids).toEqual(expected);
    });

    test('makeGetChannelIdsForCategory keeps the children of a space when asked to', () => {
        const getChannelIdsForCategory = Selectors.makeGetChannelIdsForCategory({keepSpaceChannels: true});

        const ids = getChannelIdsForCategory(makeState(), channelsCategory);

        expect(ids).toEqual(['child1', 'orphan', 'plain', 'space1']);
    });

    test('makeGetChannelsByCategory leaves the children out as well', () => {
        const getChannelsByCategory = Selectors.makeGetChannelsByCategory();

        const result = getChannelsByCategory(makeState(), 'team1');

        expect(result.channelsCategory.map((channel) => channel.id)).toEqual(['orphan', 'plain', 'space1']);
    });

    test('getSpaceIdsInSidebar lists the spaces the user is a member of that are in a category', () => {
        const state = makeState({
            summaries: [{id: 'space1'}, {id: 'otherSpace', is_member: false}],
            channels: {space1: space, otherSpace: {...space, id: 'otherSpace'}},
            categories: [{...channelsCategory, channel_ids: ['space1', 'otherSpace']}],
            myMemberIds: ['space1'],
        });

        expect(Selectors.getSpaceIdsInSidebar(state)).toEqual({space1: true});
    });

    test('getSpaceIdsInSidebar keeps the same object while nothing changes for it', () => {
        const first = Selectors.getSpaceIdsInSidebar(makeState());
        const second = Selectors.getSpaceIdsInSidebar(makeState({channels: {space1: space, child1: child, orphan, plain, extra: {...plain, id: 'extra'}}}));

        expect(second).toBe(first);
    });

    test('getSpaceIdsInSidebar keeps an archived space that is the current channel', () => {
        const state = makeState({channels: {space1: {...space, delete_at: 1}, child1: child}, currentChannelId: 'space1'});

        expect(Selectors.getSpaceIdsInSidebar(state)).toEqual({space1: true});
    });
});

function getCategoryFrom(state: GlobalState, categoryId: string) {
    return state.entities.channelCategories.byId[categoryId];
}
