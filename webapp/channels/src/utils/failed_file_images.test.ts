// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    NOT_FOUND_TTL_MS,
    OTHER_FAILURE_TTL_MS,
    forgetFailedFileImages,
    getFailedFileImageStatus,
    rememberFailedFileImage,
    rememberFailedImageLoad,
} from './failed_file_images';

describe('failed_file_images', () => {
    const previewUrl = '/api/v4/files/photo/preview';
    let now: number;

    beforeEach(() => {
        forgetFailedFileImages();
        now = 1_000_000;
        jest.spyOn(Date, 'now').mockImplementation(() => now);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('returns nothing for an image that has not failed', () => {
        expect(getFailedFileImageStatus(previewUrl)).toBeUndefined();
    });

    test('remembers a missing image until the not-found expiry', () => {
        rememberFailedFileImage(previewUrl, 404);

        now += NOT_FOUND_TTL_MS - 1;
        expect(getFailedFileImageStatus(previewUrl)).toBe(404);

        now += 1;
        expect(getFailedFileImageStatus(previewUrl)).toBeUndefined();
    });

    test.each([
        ['a server error', 500, 500],
        ['a failure with no status', undefined, 0],
    ])('expires %s quickly so a temporary problem is retried', (_, status, expectedStatus) => {
        rememberFailedFileImage(previewUrl, status);
        expect(getFailedFileImageStatus(previewUrl)).toBe(expectedStatus);

        now += OTHER_FAILURE_TTL_MS;
        expect(getFailedFileImageStatus(previewUrl)).toBeUndefined();
    });

    test('a later failure replaces an earlier one', () => {
        rememberFailedFileImage(previewUrl);
        rememberFailedFileImage(previewUrl, 404);

        now += OTHER_FAILURE_TTL_MS;
        expect(getFailedFileImageStatus(previewUrl)).toBe(404);
    });

    test('drops the oldest entry once it holds 1000 images', () => {
        for (let i = 0; i <= 1000; i++) {
            rememberFailedFileImage(`/api/v4/files/file${i}/preview`, 404);
        }

        expect(getFailedFileImageStatus('/api/v4/files/file0/preview')).toBeUndefined();
        expect(getFailedFileImageStatus('/api/v4/files/file1/preview')).toBe(404);
        expect(getFailedFileImageStatus('/api/v4/files/file1000/preview')).toBe(404);
    });

    describe('rememberFailedImageLoad', () => {
        const originalFetch = global.fetch;
        let mockFetch: jest.Mock;

        const flushPromises = () => new Promise((resolve) => setTimeout(resolve, 0));

        beforeEach(() => {
            mockFetch = jest.fn();
            global.fetch = mockFetch;
        });

        afterEach(() => {
            global.fetch = originalFetch;
        });

        test('remembers an image the server reports missing as a 404', async () => {
            mockFetch.mockResolvedValue({ok: false, status: 404} as Response);

            rememberFailedImageLoad(previewUrl);
            expect(getFailedFileImageStatus(previewUrl)).toBe(0);
            expect(mockFetch).toHaveBeenCalledWith(previewUrl, expect.objectContaining({method: 'HEAD'}));

            await flushPromises();
            now += OTHER_FAILURE_TTL_MS;
            expect(getFailedFileImageStatus(previewUrl)).toBe(404);
        });

        test.each([
            ['the image loads when checked', () => Promise.resolve({ok: true, status: 200} as Response)],
            ['the check fails', () => Promise.reject(new Error('offline'))],
        ])('keeps the short expiry when %s', async (_, check) => {
            mockFetch.mockImplementation(check);

            rememberFailedImageLoad(previewUrl);
            await flushPromises();
            expect(getFailedFileImageStatus(previewUrl)).toBe(0);

            now += OTHER_FAILURE_TTL_MS;
            expect(getFailedFileImageStatus(previewUrl)).toBeUndefined();
        });

        test('checks the status only once while the failure is remembered', async () => {
            mockFetch.mockResolvedValue({ok: false, status: 404} as Response);

            rememberFailedImageLoad(previewUrl);
            rememberFailedImageLoad(previewUrl);
            await flushPromises();

            expect(mockFetch).toHaveBeenCalledTimes(1);
        });
    });
});
