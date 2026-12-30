// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {General} from 'mattermost-redux/constants';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';
import {RHSStates} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import {BlockRenderer} from './block_renderer';

jest.mock('utils/browser_history', () => ({
    getHistory: jest.fn(() => ({push: jest.fn()})),
}));

describe('BlockRenderer formatted text clicks', () => {
    const team = TestHelper.getTeamMock({id: 'team-id', name: 'team-name', delete_at: 0});
    const townSquare = TestHelper.getChannelMock({id: 'town-square-id', team_id: team.id, name: 'town-square', display_name: 'Town Square', type: General.OPEN_CHANNEL});
    const offTopic = TestHelper.getChannelMock({id: 'off-topic-id', team_id: team.id, name: 'off-topic', display_name: 'Off-Topic', type: General.OPEN_CHANNEL});
    const user = TestHelper.getUserMock({id: 'user-id'});
    const targetPost = TestHelper.getPostMock({id: 'targetpostid', channel_id: townSquare.id, root_id: ''});

    const initialState = {
        entities: {
            general: {config: {}},
            users: {currentUserId: user.id, profiles: {[user.id]: user}},
            teams: {
                currentTeamId: team.id,
                teams: {[team.id]: team},
                myMembers: {[team.id]: TestHelper.getTeamMembershipMock({team_id: team.id, user_id: user.id})},
            },
            channels: {
                currentChannelId: offTopic.id,
                channels: {[townSquare.id]: townSquare, [offTopic.id]: offTopic},
                channelsInTeam: {[team.id]: new Set([townSquare.id, offTopic.id])},
                myMembers: {
                    [townSquare.id]: TestHelper.getChannelMembershipMock({channel_id: townSquare.id, user_id: user.id}),
                    [offTopic.id]: TestHelper.getChannelMembershipMock({channel_id: offTopic.id, user_id: user.id}),
                },
            },
            posts: {posts: {[targetPost.id]: targetPost}},
        },
    };

    const renderBlocks = (text: string) => renderWithContext(
        <BlockRenderer
            blocks={[{type: 'text', text}]}
            postId='attachment-post'
            onAction={jest.fn()}
        />,
        initialState,
    );

    let push: jest.Mock;

    beforeEach(() => {
        push = jest.fn();
        jest.mocked(getHistory).mockReturnValue({push} as unknown as ReturnType<typeof getHistory>);
    });

    test.each([
        ['channel link', `${window.location.origin}/team-name/channels/town-square`, '/team-name/channels/town-square'],
        ['permalink', `${window.location.origin}/team-name/pl/targetpostid`, '/team-name/pl/targetpostid'],
    ])('navigates in-app when a %s is clicked', async (_, url, expectedPath) => {
        renderBlocks(`See ${url}`);

        const link = screen.getByRole('link', {name: url});
        expect(link).toHaveAttribute('data-link', expectedPath);

        const notCanceled = link.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));

        expect(notCanceled).toBe(false);
        await waitFor(() => expect(push).toHaveBeenCalledWith(expectedPath));
    });

    test('navigates in-app to the current team channel when a ~channel mention is clicked', () => {
        renderBlocks('Talk in ~off-topic');

        const mention = screen.getByRole('link', {name: '~Off-Topic'});
        const notCanceled = mention.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));

        expect(notCanceled).toBe(false);
        expect(push).toHaveBeenCalledWith('/team-name/channels/off-topic');
    });

    test('searches for the hashtag when a #hashtag is clicked', () => {
        const {store} = renderBlocks('Tagged #release');

        const hashtag = screen.getByRole('link', {name: '#release'});
        const notCanceled = hashtag.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));

        expect(notCanceled).toBe(false);
        expect(store.getState().views.rhs.searchTerms).toBe('#release');
        expect(store.getState().views.rhs.rhsState).toBe(RHSStates.SEARCH);
    });
});
