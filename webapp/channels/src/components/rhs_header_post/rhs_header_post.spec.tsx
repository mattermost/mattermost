// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {CollapsedThreads} from '@mattermost/types/config';

import {Preferences} from 'mattermost-redux/constants';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import RhsHeaderPost from './index';

describe('rhs_header_post', () => {
    let container: HTMLDivElement;

    beforeEach(() => {
        container = document.createElement('div');
        container.id = 'root-portal';
        document.body.appendChild(container);
    });

    afterEach(() => {
        document.body.removeChild<HTMLDivElement>(container);
    });
    const initialState = {
        entities: {
            users: {
                currentUserId: '12',
                profiles: {
                    12: {
                        username: 'jessica.hyde',
                        notify_props: {
                            mention_keys: 'jessicahyde,Jessica Hyde',
                            channel: 'true' as const,
                        },
                    },
                },
            },
            teams: {
                teams: {},
                currentTeamId: '22',
            },
            general: {
                config: {
                    FeatureFlagCollapsedThreads: 'true',
                    CollapsedThreads: CollapsedThreads.DEFAULT_OFF,
                },
            },
            preferences: {
                myPreferences: {
                    [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.COLLAPSED_REPLY_THREADS}`]: {
                        value: 'on',
                    },
                },
            },
            posts: {
                posts: {
                    42: TestHelper.getPostMock({
                        id: '42',
                        message: 'where is @jessica.hyde?',
                    }),
                    43: TestHelper.getPostMock({
                        id: '43',
                        message: 'not a mention',
                    }),
                    44: TestHelper.getPostMock({
                        id: '44',
                        message: '@channel please read',
                    }),
                },
            },
            threads: {
                threads: {
                    42: {
                        id: '42',
                        reply_count: 0,
                        is_following: null as any,
                    },
                    43: {
                        id: '43',
                        reply_count: 0,
                        is_following: null as any,
                    },
                    44: {
                        id: '44',
                        reply_count: 0,
                        is_following: null as any,
                    },
                },
            },
        },
        views: {
            rhs: {
                isSidebarExpanded: false,
            },
            browser: {
                windowSize: WindowSizes.DESKTOP_VIEW,
            },
        },
    };

    const baseProps = {
        channel: TestHelper.getChannelMock(),
        currentChannelId: '32',
        rootPostId: '42',
        showMentions: jest.fn(),
        showFlaggedPosts: jest.fn(),
        showPinnedPosts: jest.fn(),
        closeRightHandSide: jest.fn(),
        toggleRhsExpanded: jest.fn(),
        setThreadFollow: jest.fn(),
    };

    test('should not crash when no root', () => {
        renderWithContext(
            <RhsHeaderPost
                {...baseProps}
                rootPostId='41'
            />, initialState);
        expect(screen.getByRole('button', {name: 'Follow'})).toBeInTheDocument();
    });

    test('should not show following when no replies and not mentioned', () => {
        renderWithContext(
            <RhsHeaderPost
                {...baseProps}
                rootPostId='43'
            />, initialState);
        expect(screen.getByRole('button', {name: 'Follow'})).toBeInTheDocument();
    });

    test('should show following when no replies but user is  mentioned', () => {
        renderWithContext(
            <RhsHeaderPost
                {...baseProps}
                rootPostId='42'
            />, initialState);
        expect(screen.getByRole('button', {name: 'Following'})).toBeInTheDocument();
    });

    test('should show following when no replies but the message uses @channel', () => {
        renderWithContext(
            <RhsHeaderPost
                {...baseProps}
                rootPostId='44'
            />, initialState);
        expect(screen.getByRole('button', {name: 'Following'})).toBeInTheDocument();
    });

    test('should not show following for @channel when the user turned off following threads on channel-wide mentions', () => {
        const state = {
            ...initialState,
            entities: {
                ...initialState.entities,
                users: {
                    ...initialState.entities.users,
                    profiles: {
                        12: {
                            ...initialState.entities.users.profiles[12],
                            notify_props: {
                                ...initialState.entities.users.profiles[12].notify_props,
                                channel_mention_auto_follow_threads: 'false' as const,
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <RhsHeaderPost
                {...baseProps}
                rootPostId='44'
            />, state);
        expect(screen.getByRole('button', {name: 'Follow'})).toBeInTheDocument();
    });
});
