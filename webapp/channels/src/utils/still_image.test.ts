// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {clearStillImageCache, FAILED_STILL_IMAGE_RETRY_DELAY, getCachedStillImageUrl, loadStillImageUrl} from './still_image';

// jsdom doesn't load images, so the tests fire the load and error events themselves.
let images: HTMLImageElement[] = [];

function FakeImage() {
    const image = document.createElement('img');
    Object.defineProperty(image, 'naturalWidth', {value: 32});
    Object.defineProperty(image, 'naturalHeight', {value: 24});
    images.push(image);
    return image;
}

describe('utils/still_image', () => {
    const OriginalImage = window.Image;

    beforeEach(() => {
        images = [];
        window.Image = FakeImage as unknown as typeof Image;
        clearStillImageCache();
    });

    afterAll(() => {
        window.Image = OriginalImage;
    });

    test('should draw the first frame on a canvas and return it as a data URL', async () => {
        const drawImage = jest.spyOn(CanvasRenderingContext2D.prototype, 'drawImage');

        const promise = loadStillImageUrl('http://localhost:8065/api/v4/emoji/abc/image');

        expect(images).toHaveLength(1);
        const image = images[0];
        expect(image.crossOrigin).toBe('anonymous');
        expect(image.src).toBe('http://localhost:8065/api/v4/emoji/abc/image');

        image.onload!(new Event('load'));

        const url = await promise;
        expect(url).toMatch(/^data:image\/png/);
        expect(drawImage).toHaveBeenCalledWith(image, 0, 0);
        expect(getCachedStillImageUrl('http://localhost:8065/api/v4/emoji/abc/image')).toBe(url);

        drawImage.mockRestore();
    });

    test('should load each image only once', async () => {
        const first = loadStillImageUrl('http://localhost:8065/image.gif');
        const second = loadStillImageUrl('http://localhost:8065/image.gif');

        expect(images).toHaveLength(1);

        images[0].onload!(new Event('load'));
        expect(await first).toBe(await second);

        await loadStillImageUrl('http://localhost:8065/image.gif');
        expect(images).toHaveLength(1);
    });

    test('should return null when the image fails to load', async () => {
        const promise = loadStillImageUrl('https://example.com/no-cors.gif');

        images[0].onerror!(new Event('error'));

        expect(await promise).toBeNull();
        expect(getCachedStillImageUrl('https://example.com/no-cors.gif')).toBeNull();
    });

    test('should try a failed image again after a while', async () => {
        const now = jest.spyOn(Date, 'now').mockReturnValue(1000);

        const failed = loadStillImageUrl('https://example.com/offline.gif');
        images[0].onerror!(new Event('error'));
        expect(await failed).toBeNull();

        // Within the retry delay, the failure is returned without a new request.
        expect(await loadStillImageUrl('https://example.com/offline.gif')).toBeNull();
        expect(images).toHaveLength(1);

        now.mockReturnValue(1000 + FAILED_STILL_IMAGE_RETRY_DELAY);
        expect(getCachedStillImageUrl('https://example.com/offline.gif')).toBeUndefined();

        const retried = loadStillImageUrl('https://example.com/offline.gif');
        expect(images).toHaveLength(2);
        images[1].onload!(new Event('load'));
        expect(await retried).toMatch(/^data:image\/png/);

        now.mockRestore();
    });

    test('should return null when the canvas can not be read', async () => {
        const toDataURL = jest.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockImplementation(() => {
            throw new DOMException('The canvas has been tainted', 'SecurityError');
        });

        const promise = loadStillImageUrl('https://example.com/tainted.gif');
        images[0].onload!(new Event('load'));

        expect(await promise).toBeNull();

        toDataURL.mockRestore();
    });

    test('should return undefined for an image that was never loaded', () => {
        expect(getCachedStillImageUrl('https://example.com/unknown.gif')).toBeUndefined();
    });
});
