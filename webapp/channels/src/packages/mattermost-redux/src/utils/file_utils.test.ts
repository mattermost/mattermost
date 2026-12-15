// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {FileInfo} from '@mattermost/types/files';

import {Client4} from 'mattermost-redux/client';
import * as FileUtils from 'mattermost-redux/utils/file_utils';

import TestHelper from '../../test/test_helper';

describe('FileUtils', () => {
    const serverUrl = Client4.getUrl();
    beforeEach(() => {
        Client4.setUrl('localhost');
    });

    afterEach(() => {
        Client4.setUrl(serverUrl);
    });

    it('getFileUrl', () => {
        expect(FileUtils.getFileUrl('id1')).toEqual('localhost/api/v4/files/id1');
        expect(FileUtils.getFileUrl('id2')).toEqual('localhost/api/v4/files/id2');
    });

    it('getFileDownloadUrl', () => {
        expect(FileUtils.getFileDownloadUrl('id1')).toEqual('localhost/api/v4/files/id1?download=1');
        expect(FileUtils.getFileDownloadUrl('id2')).toEqual('localhost/api/v4/files/id2?download=1');
    });

    it('getFileThumbnailUrl', () => {
        expect(FileUtils.getFileThumbnailUrl('id1')).toEqual('localhost/api/v4/files/id1/thumbnail');
        expect(FileUtils.getFileThumbnailUrl('id2')).toEqual('localhost/api/v4/files/id2/thumbnail');
    });

    it('getFilePreviewUrl', () => {
        expect(FileUtils.getFilePreviewUrl('id1')).toEqual('localhost/api/v4/files/id1/preview');
        expect(FileUtils.getFilePreviewUrl('id2')).toEqual('localhost/api/v4/files/id2/preview');
    });

    describe('isEmptyImage', () => {
        test.each<[string, Partial<FileInfo>, boolean]>([
            ['a zero-byte PNG', {extension: 'png', size: 0}, true],
            ['a zero-byte WebP', {extension: 'webp', size: 0}, true],
            ['a zero-byte image with an uppercase extension', {extension: 'JPG', size: 0}, true],
            ['an image the server stored no dimensions for, such as a 16-bit BMP', {extension: 'bmp', has_preview_image: false, width: 0, height: 0, size: 1234}, false],
            ['an animated GIF with no generated preview', {extension: 'gif', has_preview_image: false, width: 200, height: 150, size: 25802}, false],
            ['an image with a generated preview', {extension: 'png', has_preview_image: true, width: 300, height: 200, size: 656}, false],
            ['a zero-byte SVG', {extension: 'svg', size: 0}, false],
            ['a zero-byte non-image file', {extension: 'pdf', size: 0}, false],
        ])('%s', (_, fileInfo, expected) => {
            expect(FileUtils.isEmptyImage(TestHelper.getFileInfoMock(fileInfo))).toBe(expected);
        });
    });

    it('getFileMiniPreviewUrl', () => {
        expect(FileUtils.getFileMiniPreviewUrl(TestHelper.getFileInfoMock({}))).toEqual(undefined);
        expect(FileUtils.getFileMiniPreviewUrl(TestHelper.getFileInfoMock({mime_type: 'mime_type', mini_preview: 'mini_preview'}))).toEqual('data:mime_type;base64,mini_preview');
    });

    it('sortFileInfos', () => {
        const testCases = [
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                ],
            },
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                ],
            },
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                    TestHelper.getFileInfoMock({name: 'ccc', create_at: 300}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                    TestHelper.getFileInfoMock({name: 'ccc', create_at: 300}),
                ],
            },
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'ccc', create_at: 300}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({name: 'bbb', create_at: 200}),
                    TestHelper.getFileInfoMock({name: 'ccc', create_at: 300}),
                ],
            },
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({id: '1', name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({id: '2', name: 'aaa', create_at: 200}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({id: '1', name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({id: '2', name: 'aaa', create_at: 200}),
                ],
            },
            {
                inputFileInfos: [
                    TestHelper.getFileInfoMock({id: '2', name: 'aaa', create_at: 200}),
                    TestHelper.getFileInfoMock({id: '1', name: 'aaa', create_at: 100}),
                ],
                outputFileInfos: [
                    TestHelper.getFileInfoMock({id: '1', name: 'aaa', create_at: 100}),
                    TestHelper.getFileInfoMock({id: '2', name: 'aaa', create_at: 200}),
                ],
            },
        ];

        testCases.forEach((testCase) => {
            expect(FileUtils.sortFileInfos(testCase.inputFileInfos)).toEqual(testCase.outputFileInfos);
        });
    });
});
