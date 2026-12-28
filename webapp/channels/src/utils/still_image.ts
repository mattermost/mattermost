// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Browsers can't pause an animated image, so a paused GIF or custom emoji is shown as a still copy of its
// first frame instead. Drawing an image that isn't part of the page onto a canvas draws the first frame,
// which the HTML spec calls the default image of the animation.

// The still images are data URLs, so dropping one from the cache never breaks an element that still uses it.
const MAX_CACHED_STILL_IMAGES = 200;

// A null value means that no still image can be made, for example because another origin doesn't allow CORS.
const stillImageUrls = new Map<string, string | null>();
const pendingStillImageUrls = new Map<string, Promise<string | null>>();

export function getCachedStillImageUrl(src: string): string | null | undefined {
    if (!stillImageUrls.has(src)) {
        return undefined;
    }

    // Move the entry to the end so that the least recently used image is dropped first.
    const stillImageUrl = stillImageUrls.get(src)!;
    stillImageUrls.delete(src);
    stillImageUrls.set(src, stillImageUrl);

    return stillImageUrl;
}

export function loadStillImageUrl(src: string): Promise<string | null> {
    const cached = getCachedStillImageUrl(src);
    if (cached !== undefined) {
        return Promise.resolve(cached);
    }

    let pending = pendingStillImageUrls.get(src);
    if (!pending) {
        pending = createStillImageUrl(src).then((stillImageUrl) => {
            pendingStillImageUrls.delete(src);
            cacheStillImageUrl(src, stillImageUrl);
            return stillImageUrl;
        });
        pendingStillImageUrls.set(src, pending);
    }

    return pending;
}

export function clearStillImageCache() {
    stillImageUrls.clear();
    pendingStillImageUrls.clear();
}

function cacheStillImageUrl(src: string, stillImageUrl: string | null) {
    stillImageUrls.set(src, stillImageUrl);

    if (stillImageUrls.size > MAX_CACHED_STILL_IMAGES) {
        const oldest = stillImageUrls.keys().next().value;
        if (oldest !== undefined) {
            stillImageUrls.delete(oldest);
        }
    }
}

function createStillImageUrl(src: string): Promise<string | null> {
    return new Promise((resolve) => {
        const image = new Image();

        // The canvas can only be read when the image is from the same origin or allowed by CORS. Same origin
        // requests still send cookies with this setting.
        image.crossOrigin = 'anonymous';

        image.onload = () => {
            try {
                const canvas = document.createElement('canvas');
                canvas.width = image.naturalWidth;
                canvas.height = image.naturalHeight;

                const context = canvas.getContext('2d');
                if (!context || !canvas.width || !canvas.height) {
                    resolve(null);
                    return;
                }

                context.drawImage(image, 0, 0);
                resolve(canvas.toDataURL('image/png'));
            } catch {
                resolve(null);
            }
        };
        image.onerror = () => resolve(null);

        image.src = src;
    });
}
