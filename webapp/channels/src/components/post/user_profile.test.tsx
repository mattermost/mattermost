// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PostType} from '@mattermost/types/posts';
import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import UserProfile from 'components/user_profile';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import Constants, {Locations} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import PostUserProfile from './user_profile';

jest.mock('@mattermost/client', () => ({
    ...jest.requireActual('@mattermost/client'),
    Client4: class MockClient4 extends jest.requireActual('@mattermost/client').Client4 {
        getUserCustomProfileAttributesValues = jest.fn();
    },
}));

describe('PostUserProfile guest tag', () => {
    const guestUser = TestHelper.getUserMock({
        id: 'guest_user_id',
        username: 'zendesk',
        roles: 'system_guest',
    });

    const baseState: Partial<GlobalState> = {
        entities: {
            users: {
                profiles: {
                    [guestUser.id]: guestUser,
                },
            },
        },
    } as unknown as Partial<GlobalState>;

    const baseProps = {
        isBot: false,
        isSystemMessage: false,
        isMobileView: false,
        location: Locations.CENTER,
    };

    const webhookPost = TestHelper.getPostMock({user_id: guestUser.id, props: {from_webhook: 'true'}});
    const normalPost = TestHelper.getPostMock({user_id: guestUser.id});

    const renderProfile = (props: Partial<React.ComponentProps<typeof PostUserProfile>>) => renderWithContext(
        <PostUserProfile
            {...baseProps}
            {...props}
            post={props.post ?? normalPost}
        />,
        baseState,
    );

    describe('shows the GUEST tag for non-bot, non-webhook guest authors', () => {
        test('in the default layout', () => {
            renderProfile({post: normalPost});
            expect(screen.getByText('GUEST')).toBeInTheDocument();
        });

        test('in the compact layout', () => {
            renderProfile({post: normalPost, compactDisplay: true});
            expect(screen.getByText('GUEST')).toBeInTheDocument();
        });

        test('in the mobile layout', () => {
            renderProfile({post: normalPost, isMobileView: true});
            expect(screen.getByText('GUEST')).toBeInTheDocument();
        });

        test('for consecutive posts', () => {
            renderProfile({post: normalPost, isConsecutivePost: true});
            expect(screen.getByText('GUEST')).toBeInTheDocument();
        });
    });

    describe('hides the GUEST tag for webhook posts authored by a guest', () => {
        test('in the default layout (and still shows the BOT tag)', () => {
            renderProfile({post: webhookPost});
            expect(screen.queryByText('GUEST')).not.toBeInTheDocument();
            expect(screen.getByText('BOT')).toBeInTheDocument();
        });

        test('in the compact layout', () => {
            renderProfile({post: webhookPost, compactDisplay: true});
            expect(screen.queryByText('GUEST')).not.toBeInTheDocument();
        });

        test('in the mobile layout', () => {
            renderProfile({post: webhookPost, isMobileView: true});
            expect(screen.queryByText('GUEST')).not.toBeInTheDocument();
        });

        test('for consecutive posts', () => {
            renderProfile({post: webhookPost, isConsecutivePost: true});
            expect(screen.queryByText('GUEST')).not.toBeInTheDocument();
        });
    });

    describe('hides the GUEST tag for bot posts authored by a guest', () => {
        const botGuestUser = TestHelper.getUserMock({
            id: 'guest_user_id',
            username: 'zendesk',
            roles: 'system_guest',
            is_bot: true,
        });
        const botState: Partial<GlobalState> = {
            entities: {
                users: {
                    profiles: {
                        [botGuestUser.id]: botGuestUser,
                    },
                },
            },
        } as unknown as Partial<GlobalState>;

        test('hides GUEST while still rendering the BOT tag', () => {
            renderWithContext(
                <PostUserProfile
                    {...baseProps}
                    isBot={true}
                    post={normalPost}
                />,
                botState,
            );
            expect(screen.queryByText('GUEST')).not.toBeInTheDocument();
            expect(screen.getByText('BOT')).toBeInTheDocument();
        });
    });
});

describe('PostUserProfile bot attributes in the username popover', () => {
    const bot = TestHelper.getUserMock({
        id: 'bot_user_id',
        username: 'deploybot',
        is_bot: true,
        bot_description: 'bot description',
    });
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});

    const state: DeepPartial<GlobalState> = {
        entities: {
            users: {
                profiles: {
                    [bot.id]: bot,
                    [currentUser.id]: currentUser,
                },
                currentUserId: currentUser.id,
            },
            general: {
                license: {
                    IsLicensed: 'true',
                    SkuShortName: 'enterprise',
                },
                customProfileAttributes: {
                    clearance: {id: 'clearance', name: 'Clearance', type: 'text'},
                },
            },
        },
    };

    const baseProps = {
        isBot: true,
        isSystemMessage: false,
        isMobileView: false,
        location: Locations.CENTER,
    };

    beforeEach(() => {
        (Client4.getUserCustomProfileAttributesValues as jest.Mock).mockImplementation(async () => ({
            clearance: 'Top Secret',
        }));
    });

    test('should neither fetch nor display attributes for a bot-authored webhook post without overrides', async () => {
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                post={TestHelper.getPostMock({user_id: bot.id, props: {from_webhook: 'true'}})}
            />,
            state,
        );

        await userEvent.click(screen.getByRole('button', {name: 'deploybot'}));

        expect(await screen.findByText('bot description')).toBeInTheDocument();
        expect(screen.queryByText('Clearance')).not.toBeInTheDocument();
        expect(screen.queryByText('Top Secret')).not.toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).not.toHaveBeenCalled();
    });

    test('should display attributes for a non-webhook bot post', async () => {
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                post={TestHelper.getPostMock({user_id: bot.id})}
            />,
            state,
        );

        await userEvent.click(screen.getByRole('button', {name: 'deploybot'}));

        expect(await screen.findByText('Top Secret')).toBeInTheDocument();
        expect(screen.getByText('Clearance')).toBeInTheDocument();
        expect(Client4.getUserCustomProfileAttributesValues).toHaveBeenCalledWith(bot.id);
    });
});

describe('PostUserProfile BOT tag size', () => {
    const botUser = TestHelper.getUserMock({id: 'bot_user_id', username: 'bot', is_bot: true});
    const state = {
        entities: {
            users: {
                profiles: {
                    [botUser.id]: botUser,
                },
            },
        },
    } as unknown as Partial<GlobalState>;
    const baseProps = {
        isSystemMessage: false,
        isMobileView: false,
        location: Locations.CENTER,
    };

    test('a bot account in the post header gets the 18px BOT tag', () => {
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                isBot={true}
                post={TestHelper.getPostMock({user_id: botUser.id})}
            />,
            state,
        );

        const tag = screen.getByText('BOT').parentElement;
        expect(tag).toHaveClass('Tag--xs-plus');
        expect(tag).not.toHaveClass('Tag--xs');
    });

    test('the BOT tag of a webhook post from a user account gets the 18px size', () => {
        const user = TestHelper.getUserMock({id: 'webhook_user_id', username: 'hooker'});
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                isBot={false}
                post={TestHelper.getPostMock({user_id: user.id, props: {from_webhook: 'true'}})}
            />,
            {entities: {users: {profiles: {[user.id]: user}}}} as unknown as Partial<GlobalState>,
        );

        expect(screen.getByText('BOT').parentElement).toHaveClass('Tag--xs-plus');
    });

    test('the same bot rendered outside the post header keeps the default BOT tag size', () => {
        renderWithContext(<UserProfile userId={botUser.id}/>, state);

        const tag = screen.getByText('BOT').parentElement;
        expect(tag).toHaveClass('Tag--xs');
        expect(tag).not.toHaveClass('Tag--xs-plus');
    });

    const guestUser = TestHelper.getUserMock({id: 'guest_user_id', username: 'visitor', roles: 'system_guest'});
    const guestState = {entities: {users: {profiles: {[guestUser.id]: guestUser}}}} as unknown as Partial<GlobalState>;

    test('a guest author in the post header gets the 18px GUEST tag', () => {
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                isBot={false}
                post={TestHelper.getPostMock({user_id: guestUser.id})}
            />,
            guestState,
        );

        const tag = screen.getByText('GUEST').parentElement;
        expect(tag).toHaveClass('Tag--xs-plus');
        expect(tag).not.toHaveClass('Tag--xs');
    });

    test('the same guest rendered outside the post header keeps the default GUEST tag size', () => {
        renderWithContext(<UserProfile userId={guestUser.id}/>, guestState);

        const tag = screen.getByText('GUEST').parentElement;
        expect(tag).toHaveClass('Tag--xs');
        expect(tag).not.toHaveClass('Tag--xs-plus');
    });

    test('the AUTOMATIC REPLY tag of an auto-responder post gets the 18px size', () => {
        const user = TestHelper.getUserMock({id: 'away_user_id', username: 'away'});
        renderWithContext(
            <PostUserProfile
                {...baseProps}
                isBot={false}
                post={TestHelper.getPostMock({user_id: user.id, type: Constants.AUTO_RESPONDER as PostType})}
            />,
            {entities: {users: {profiles: {[user.id]: user}}}} as unknown as Partial<GlobalState>,
        );

        const tag = screen.getByText('AUTOMATIC REPLY').parentElement;
        expect(tag).toHaveClass('Tag--xs-plus');
        expect(tag).not.toHaveClass('Tag--xs');
    });
});
