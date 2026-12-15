// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Post} from '@mattermost/types/posts';

import {PostTypes as PostActionTypes} from 'mattermost-redux/action_types';

import FilePreviewModal from 'components/file_preview_modal';

import {act, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {PostTypes} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

jest.mock('react-bootstrap', () => {
    const Modal = ({children, show}: {children: React.ReactNode; show: boolean}) => (show ? <div data-testid='file-preview-modal'>{children}</div> : null);
    Modal.Body = ({children}: {children: React.ReactNode}) => <div>{children}</div>;
    Modal.Title = ({children}: {children: React.ReactNode}) => <div>{children}</div>;
    return {Modal};
});

// The real preview downloads the file; this one reports its content as soon as it mounts
jest.mock('components/code_preview', () => ({
    __esModule: true,
    default: ({getContent}: {getContent: (text: string) => void}) => {
        jest.requireActual('react').useEffect(() => getContent('API_KEY=secret'), []);
        return <div>{'API_KEY=secret'}</div>;
    },
    hasSupportedLanguage: () => true,
    canToggleMarkdownPreview: () => false,
}));

describe('FilePreviewModal with Burn-on-Read posts', () => {
    const sender = TestHelper.getUserMock({id: 'sender_id', username: 'sender'});
    const recipient = TestHelper.getUserMock({id: 'recipient_id', username: 'recipient'});
    const channel = TestHelper.getChannelMock({id: 'channel_id'});
    const fileInfo = TestHelper.getFileInfoMock({id: 'file_id', name: 'secret.txt', extension: 'txt', post_id: 'post_id'});

    beforeAll(async () => {
        // The container loads the modal lazily
        await import('./file_preview_modal');
    });

    const makePost = (overrides: Partial<Post> = {}) => TestHelper.getPostMock({
        id: 'post_id',
        channel_id: channel.id,
        user_id: sender.id,
        type: PostTypes.BURN_ON_READ,
        file_ids: [fileInfo.id],
        metadata: {expire_at: Date.now() + 60000} as Post['metadata'],
        ...overrides,
    });

    const renderPreview = (post: Post, currentUserId: string) => renderWithContext(
        <FilePreviewModal
            postId={post.id}
            fileInfos={[fileInfo]}
            startIndex={0}
            onExited={jest.fn()}
        />,
        {
            entities: {
                general: {config: {EnablePublicLink: 'false', EnableFileDownloads: 'true'}},
                users: {
                    currentUserId,
                    profiles: {[sender.id]: sender, [recipient.id]: recipient},
                },
                channels: {channels: {[channel.id]: channel}},
                posts: {posts: {[post.id]: post}},
            },
        },
    );

    const copyButton = () => screen.queryByRole('button', {name: /^Copy (text|code)$/});

    test('should not offer to copy a text attachment of a revealed post to its recipient', async () => {
        renderPreview(makePost(), recipient.id);

        expect(await screen.findByText('API_KEY=secret')).toBeInTheDocument();
        expect(copyButton()).not.toBeInTheDocument();
    });

    test('should offer to copy a text attachment of a Burn-on-Read post to its sender', async () => {
        renderPreview(makePost(), sender.id);

        await waitFor(() => expect(copyButton()).toBeInTheDocument());
    });

    test('should offer to copy a text attachment of a regular post', async () => {
        renderPreview(makePost({type: '', metadata: {} as Post['metadata']}), recipient.id);

        await waitFor(() => expect(copyButton()).toBeInTheDocument());
    });

    test.each([
        ['expires or is burned', PostActionTypes.POST_REMOVED],
        ['is deleted', PostActionTypes.POST_DELETED],
    ])('should close when the Burn-on-Read post %s', async (_, actionType) => {
        const post = makePost();
        const {store} = renderPreview(post, recipient.id);
        expect(await screen.findByText('API_KEY=secret')).toBeInTheDocument();

        act(() => {
            store.dispatch({type: actionType, data: post});
        });

        expect(screen.queryByTestId('file-preview-modal')).not.toBeInTheDocument();
        expect(screen.queryByText('API_KEY=secret')).not.toBeInTheDocument();
    });

    test('should stay open when a regular post is deleted', async () => {
        const post = makePost({type: '', metadata: {} as Post['metadata']});
        const {store} = renderPreview(post, recipient.id);
        expect(await screen.findByText('API_KEY=secret')).toBeInTheDocument();

        act(() => {
            store.dispatch({type: PostActionTypes.POST_DELETED, data: post});
        });

        expect(screen.getByTestId('file-preview-modal')).toBeInTheDocument();
    });
});
