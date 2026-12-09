// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {ChannelBookmark} from '@mattermost/types/channel_bookmarks';

import type {UploadFile} from 'actions/file_actions';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import ChannelBookmarkCreateModal from './channel_bookmarks_create_modal';
import {MAX_BOOKMARK_TITLE_LENGTH} from './utils';

// Stands in for the XMLHttpRequest upload, storing the file info the server would return.
jest.mock('actions/file_actions', () => ({
    uploadFile:
        ({file, channelId, rootId, clientId, onSuccess}: UploadFile) =>
        (dispatch: (action: unknown) => void) => {
            const {FileTypes: mockFileTypes} = jest.requireActual('mattermost-redux/action_types');
            const fileInfo = {id: 'uploaded_file_id', name: file.name, extension: 'txt', size: file.size, mime_type: file.type};
            dispatch({type: mockFileTypes.RECEIVED_UPLOAD_FILES, data: [{...fileInfo, clientId}], channelId, rootId});
            onSuccess({file_infos: [fileInfo], client_ids: [clientId]}, channelId, rootId);
            return {abort: jest.fn()};
        },
}));

const initialState = {
    entities: {
        general: {
            config: {EnableFileAttachments: 'true', EnableMobileFileUpload: 'true', MaxFileSize: '104857600'},
        },
    },
};

describe('ChannelBookmarkCreateModal', () => {
    const originalFetch = global.fetch;

    beforeEach(() => {
        global.fetch = jest.fn().mockResolvedValue({});
    });

    afterEach(() => {
        global.fetch = originalFetch;
    });

    const baseProps = {
        channelId: 'channel_id',
        onExited: jest.fn(),
        onHide: jest.fn(),
    };

    test('shortens a title auto-filled from a long link to the limit before saving', async () => {
        const onConfirm = jest.fn().mockResolvedValue({data: true});
        const path = 'a'.repeat(MAX_BOOKMARK_TITLE_LENGTH);

        renderWithContext(
            <ChannelBookmarkCreateModal
                {...baseProps}
                bookmarkType='link'
                onConfirm={onConfirm}
            />,
            initialState,
        );

        await userEvent.click(screen.getByTestId('linkInput'));
        await userEvent.paste(`https://example.com/${path}`);

        const expectedTitle = `example.com/${path}`.slice(0, MAX_BOOKMARK_TITLE_LENGTH);
        await waitFor(() => expect(screen.getByTestId('titleInput')).toHaveValue(expectedTitle));

        await userEvent.click(screen.getByRole('button', {name: 'Add bookmark'}));

        await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
        expect(onConfirm.mock.calls[0][0].display_name).toBe(expectedTitle);
        expect(onConfirm.mock.calls[0][0].link_url).toBe(`https://example.com/${path}`);
        expect(baseProps.onHide).toHaveBeenCalled();
    });

    test('counts a multi-byte character at the limit as one character', async () => {
        const onConfirm = jest.fn().mockResolvedValue({data: true});
        const host = 'example.com/';
        const filler = 'a'.repeat(MAX_BOOKMARK_TITLE_LENGTH - host.length - 1);

        renderWithContext(
            <ChannelBookmarkCreateModal
                {...baseProps}
                bookmarkType='link'
                onConfirm={onConfirm}
            />,
            initialState,
        );

        await userEvent.click(screen.getByTestId('linkInput'));
        await userEvent.paste(`https://${host}${filler}😀tail`);

        const expectedTitle = `${host}${filler}😀`;
        await waitFor(() => expect(screen.getByTestId('titleInput')).toHaveValue(expectedTitle));

        await userEvent.click(screen.getByRole('button', {name: 'Add bookmark'}));

        await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
        const sent = onConfirm.mock.calls[0][0].display_name;
        expect(sent).toBe(expectedTitle);
        expect(Array.from(sent)).toHaveLength(MAX_BOOKMARK_TITLE_LENGTH);
    });

    test('shortens the title when the link of an existing bookmark is changed to a long link', async () => {
        const onConfirm = jest.fn().mockResolvedValue({data: true});
        const bookmark = {
            id: 'bookmark_id',
            channel_id: 'channel_id',
            type: 'link',
            display_name: 'Short title',
            link_url: 'https://example.com',
        } as ChannelBookmark;
        const longLink = `https://example.com/${'b'.repeat(MAX_BOOKMARK_TITLE_LENGTH)}`;

        renderWithContext(
            <ChannelBookmarkCreateModal
                {...baseProps}
                bookmark={bookmark}
                onConfirm={onConfirm}
            />,
            initialState,
        );

        await userEvent.clear(screen.getByTestId('linkInput'));
        await userEvent.paste(longLink);

        const expectedTitle = longLink.replace('https://', '').slice(0, MAX_BOOKMARK_TITLE_LENGTH);
        await waitFor(() => expect(screen.getByTestId('titleInput')).toHaveValue(expectedTitle));

        await userEvent.click(screen.getByRole('button', {name: 'Save bookmark'}));

        await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
        expect(onConfirm.mock.calls[0][0].display_name).toBe(expectedTitle);
        expect(onConfirm.mock.calls[0][0].link_url).toBe(longLink);
    });

    test('shortens a title auto-filled from a long file name before saving', async () => {
        const onConfirm = jest.fn().mockResolvedValue({data: true});
        const fileName = `${'f'.repeat(MAX_BOOKMARK_TITLE_LENGTH + 10)}.txt`;
        const file = new File(['content'], fileName, {type: 'text/plain'});

        renderWithContext(
            <ChannelBookmarkCreateModal
                {...baseProps}
                bookmarkType='file'
                file={file}
                onConfirm={onConfirm}
            />,
            initialState,
        );

        const expectedTitle = fileName.slice(0, MAX_BOOKMARK_TITLE_LENGTH);
        await waitFor(() => expect(screen.getByTestId('titleInput')).toHaveValue(expectedTitle));

        await userEvent.click(screen.getByRole('button', {name: 'Add bookmark'}));

        await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
        expect(onConfirm.mock.calls[0][0].display_name).toBe(expectedTitle);
        expect(onConfirm.mock.calls[0][0].file_id).toBe('uploaded_file_id');
    });
});
