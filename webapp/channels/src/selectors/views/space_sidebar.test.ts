// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import {Preferences} from 'mattermost-redux/constants';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {Preferences as WebappPreferences} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import * as ChannelSidebar from './channel_sidebar';
import * as Selectors from './space_sidebar';

function makeChannel(id: string, overrides: Partial<Channel> = {}): Channel {
    return TestHelper.getChannelMock({id, name: id, display_name: id, team_id: 'team1', space_id: '', delete_at: 0, last_post_at: 0, ...overrides});
}

function makeSummary(id: string, overrides: Partial<SpaceSummary> = {}): SpaceSummary {
    return {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: true, ...overrides};
}

describe('space sidebar selectors', () => {
    const memberSpace = makeChannel('memberSpace', {display_name: 'Member space'});
    const memberChildB = makeChannel('memberChildB', {display_name: 'B child', space_id: 'memberSpace'});
    const memberChildA = makeChannel('memberChildA', {display_name: 'A child', space_id: 'memberSpace'});
    const otherChild = makeChannel('otherChild', {display_name: 'Child of a space I am not in', space_id: 'outsideSpace'});
    const plainChannel = makeChannel('plainChannel', {display_name: 'Plain'});
    const archivedSpaceChild = makeChannel('archivedSpaceChild', {display_name: 'Child of an archived space', space_id: 'archivedSpace'});
    const emptyPublicSpace = makeChannel('emptyPublicSpace');

    const channelsCategory = {
        id: 'channelsCategory',
        team_id: 'team1',
        type: 'channels',
        collapsed: false,
        channel_ids: [plainChannel.id, memberSpace.id, memberChildA.id, memberChildB.id, otherChild.id, archivedSpaceChild.id],
    };

    const summaries = [
        makeSummary('outsideSpace', {display_name: 'Outside space', is_member: false, type: 'P'}),
        makeSummary('memberSpace', {display_name: 'Member space'}),
        makeSummary('emptyPublicSpace', {is_member: false}),
    ];

    const baseState = {
        entities: {
            channels: {
                channels: {memberSpace, memberChildB, memberChildA, otherChild, plainChannel, archivedSpaceChild, emptyPublicSpace},
                channelsInTeam: {
                    team1: new Set(['memberSpace', 'memberChildB', 'memberChildA', 'otherChild', 'plainChannel', 'archivedSpaceChild', 'emptyPublicSpace']),
                },
                currentChannelId: 'plainChannel',
                messageCounts: {
                    memberSpace: {total: 10},
                    memberChildA: {total: 10},
                    memberChildB: {total: 10},
                    otherChild: {total: 10},
                    plainChannel: {total: 10},
                    archivedSpaceChild: {total: 10},
                },
                myMembers: {
                    memberSpace: {notify_props: {}, mention_count: 0, msg_count: 10},
                    memberChildA: {notify_props: {}, mention_count: 0, msg_count: 10},
                    memberChildB: {notify_props: {}, mention_count: 0, msg_count: 10},
                    otherChild: {notify_props: {}, mention_count: 0, msg_count: 10},
                    plainChannel: {notify_props: {}, mention_count: 0, msg_count: 10},
                    archivedSpaceChild: {notify_props: {}, mention_count: 0, msg_count: 10},
                },
            },
            channelCategories: {
                byId: {channelsCategory},
                orderByTeam: {team1: [channelsCategory.id]},
            },
            general: {
                config: {FeatureFlagSpaces: 'true'},
            },
            posts: {
                postsInChannel: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'false'},
                },
            },
            spaces: {
                byTeam: {team1: summaries},
            },
            teams: {
                currentTeamId: 'team1',
            },
            users: {
                currentUserId: 'user1',
                profiles: {user1: {id: 'user1', locale: 'en'}},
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

    function withMemberCounts(channelId: string, counts: {msg_count: number; mention_count?: number}) {
        return mergeObjects(baseState, {
            entities: {
                channels: {
                    myMembers: {[channelId]: {mention_count: 0, ...counts}},
                },
            },
        }) as GlobalState;
    }

    describe('getSidebarSpaceGroups', () => {
        test('lists member spaces and spaces the user is only in through a child, sorted by name', () => {
            const groups = Selectors.getSidebarSpaceGroups(baseState);

            expect(groups.map((group) => group.space.id)).toEqual(['memberSpace', 'outsideSpace']);
        });

        test('gives a member space its channel and its children sorted by display name', () => {
            const [group] = Selectors.getSidebarSpaceGroups(baseState);

            expect(group.isMember).toBe(true);
            expect(group.channel).toBe(memberSpace);
            expect(group.children.map((child) => child.id)).toEqual(['memberChildA', 'memberChildB']);
        });

        test('marks a space the user is not in as such and gives it no channel to open', () => {
            const group = Selectors.getSidebarSpaceGroups(baseState)[1];

            expect(group.space.display_name).toBe('Outside space');
            expect(group.isMember).toBe(false);
            expect(group.channel).toBeUndefined();
            expect(group.children.map((child) => child.id)).toEqual(['otherChild']);
        });

        test('leaves out a space the user can see but has no channels in', () => {
            const ids = Selectors.getSidebarSpaceGroups(baseState).map((group) => group.space.id);

            expect(ids).not.toContain('emptyPublicSpace');
        });

        test('is empty when the feature is off', () => {
            const state = mergeObjects(baseState, {entities: {general: {config: {FeatureFlagSpaces: 'false'}}}}) as GlobalState;

            expect(Selectors.getSidebarSpaceGroups(state)).toEqual([]);
        });
    });

    describe('getVisibleSpaceGroups', () => {
        const groups = () => Selectors.getSidebarSpaceGroups(baseState);

        test('shows everything while the section is open', () => {
            const visible = Selectors.getVisibleSpaceGroups(groups(), false, 'plainChannel', new Set(), false);

            expect(visible.map(({group}) => group.space.id)).toEqual(['memberSpace', 'outsideSpace']);
            expect(visible[0].visibleChildren.map((child) => child.id)).toEqual(['memberChildA', 'memberChildB']);
        });

        test('collapsed, keeps only the current channel and unread channels', () => {
            const visible = Selectors.getVisibleSpaceGroups(groups(), true, 'memberChildB', new Set(['otherChild']), false);

            expect(visible.map(({group}) => group.space.id)).toEqual(['memberSpace', 'outsideSpace']);
            expect(visible[0].visibleChildren.map((child) => child.id)).toEqual(['memberChildB']);
            expect(visible[1].visibleChildren.map((child) => child.id)).toEqual(['otherChild']);
        });

        test('collapsed, hides unread channels when the user chose to', () => {
            const visible = Selectors.getVisibleSpaceGroups(groups(), true, 'plainChannel', new Set(['otherChild']), true);

            expect(visible).toEqual([]);
        });

        test('collapsed, shows the space itself while it is the current channel', () => {
            const visible = Selectors.getVisibleSpaceGroups(groups(), true, 'memberSpace', new Set(), false);

            expect(visible.map(({group}) => group.space.id)).toEqual(['memberSpace']);
            expect(visible[0].visibleChildren).toEqual([]);
        });
    });

    describe('getSpaceUnreadState', () => {
        test('adds up the unread state of the space and its children', () => {
            let state = withMemberCounts('memberChildA', {msg_count: 8, mention_count: 2});
            state = mergeObjects(state, {entities: {channels: {myMembers: {memberChildB: {msg_count: 9, mention_count: 1}}}}}) as GlobalState;

            const result = Selectors.getSpaceUnreadState(state, ['memberSpace', 'memberChildA', 'memberChildB']);

            expect(result).toEqual({showUnread: true, mentions: 3, hasUrgent: false});
        });

        test('is quiet when nothing in it is unread', () => {
            expect(Selectors.getSpaceUnreadState(baseState, ['memberSpace', 'memberChildA'])).toEqual({showUnread: false, mentions: 0, hasUrgent: false});
        });
    });

    describe('sidebar order', () => {
        test('puts each space before its children, ahead of the categories, and keeps them out of the categories', () => {
            const ids = ChannelSidebar.getChannelsInCategoryOrder(baseState).map((channel) => channel.id);

            expect(ids).toEqual(['memberSpace', 'memberChildA', 'memberChildB', 'otherChild', 'plainChannel', 'archivedSpaceChild']);
        });

        test('uses the same order for keyboard navigation', () => {
            const ids = ChannelSidebar.getDisplayedChannels(baseState).map((channel) => channel.id);

            expect(ids).toEqual(['memberSpace', 'memberChildA', 'memberChildB', 'otherChild', 'plainChannel', 'archivedSpaceChild']);
        });

        test('keeps a space and its children in the order when the section is collapsed, if they are current or unread', () => {
            let state = mergeObjects(baseState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(WebappPreferences.CATEGORY_SIDEBAR_SETTINGS, WebappPreferences.SPACES_SECTION_COLLAPSED)]: {value: 'true'},
                        },
                    },
                },
            }) as GlobalState;
            state = mergeObjects(state, {entities: {channels: {myMembers: {memberChildB: {msg_count: 5}}}}}) as GlobalState;

            const ids = ChannelSidebar.getChannelsInCategoryOrder(state).map((channel) => channel.id);

            expect(ids).toEqual(['memberSpace', 'memberChildB', 'plainChannel', 'archivedSpaceChild']);
        });

        test('does not move unread space channels into the Unreads category', () => {
            const state = mergeObjects(withMemberCounts('memberChildA', {msg_count: 5}), {
                entities: {
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                        },
                    },
                },
            }) as GlobalState;

            expect(ChannelSidebar.getUnreadChannels(state).map((channel) => channel.id)).not.toContain('memberChildA');
        });

        test('lists unread space channels in the flat list of the unread filter', () => {
            const state = mergeObjects(withMemberCounts('memberChildA', {msg_count: 5}), {
                views: {channelSidebar: {unreadFilterEnabled: true}},
            }) as GlobalState;

            expect(ChannelSidebar.getUnreadChannels(state).map((channel) => channel.id)).toContain('memberChildA');
        });
    });
});
