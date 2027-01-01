// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Post, PostType} from '@mattermost/types/posts';

import {PostTypes} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import {mapStateToProps} from './index';

describe('components/file_preview_modal/mapStateToProps', () => {
    const state = {
        entities: {
            general: {config: {}},
            users: {currentUserId: 'current_user_id'},
            posts: {posts: {}},
        },
        views: {browser: {windowSize: ''}},
        plugins: {components: {FilePreview: []}},
    } as unknown as GlobalState;

    const borPost = (overrides: Partial<Post> = {}) => TestHelper.getPostMock({
        type: PostTypes.BURN_ON_READ as PostType,
        user_id: 'sender_id',
        metadata: {expire_at: Date.now() + 60000} as Post['metadata'],
        ...overrides,
    });

    test('should protect the preview of a revealed BoR post for a recipient', () => {
        expect(mapStateToProps(state, {post: borPost()}).isRevealedBurnOnRead).toBe(true);
    });

    test('should not protect the preview for the sender', () => {
        expect(mapStateToProps(state, {post: borPost({user_id: 'current_user_id'})}).isRevealedBurnOnRead).toBe(false);
    });

    test('should not protect the preview of a BoR post that has not been revealed', () => {
        expect(mapStateToProps(state, {post: borPost({metadata: {} as Post['metadata']})}).isRevealedBurnOnRead).toBe(false);
    });

    test('should not protect the preview of a regular post', () => {
        const post = TestHelper.getPostMock({user_id: 'sender_id', metadata: {expire_at: Date.now() + 60000} as Post['metadata']});
        expect(mapStateToProps(state, {post}).isRevealedBurnOnRead).toBe(false);
    });
});
