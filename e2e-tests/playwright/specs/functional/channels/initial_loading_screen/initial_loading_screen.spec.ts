// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const MAX_ROOT_HTML_BYTES = 10 * 1024;
const ONE_YEAR_MAX_AGE = 'max-age=31556926';

/**
 * @objective Verify root.html stays small and the loading screen texture is loaded from a long-cached static file instead of being inlined.
 */
test(
    'MM-73237 loads the loading screen texture from a cached static file, not root.html',
    {tag: '@initial_loading_screen'},
    async ({page}) => {
        // # Hold back the app's code so the initial loading screen stays up
        await page.route('**/static/**/*.js', (route) => route.abort());

        // # Open the app
        const rootResponse = await page.goto('/');
        expect(rootResponse).not.toBeNull();

        // * root.html no longer carries the illustration
        const rootHtml = await rootResponse!.body();
        expect(rootHtml.length).toBeLessThan(MAX_ROOT_HTML_BYTES);

        // * The loading screen shows the texture, masked from a content-hashed file under /static/files/
        const texture = page.locator('#initialPageLoadingScreen .LoadingScreen__background-texture');
        await expect(texture).toBeVisible();
        const maskImage = await texture.evaluate((element) => {
            const style = getComputedStyle(element);
            return style.maskImage || style.getPropertyValue('-webkit-mask-image');
        });
        const textureUrl = maskImage.match(/url\("?([^")]+)"?\)/)?.[1];
        expect(textureUrl).toMatch(/\/static\/files\/[0-9a-f]+\.svg$/);

        // * The texture file is served as an SVG with a one-year cache lifetime
        const textureResponse = await page.request.get(textureUrl!);
        expect(textureResponse.status()).toBe(200);
        expect(textureResponse.headers()['content-type']).toContain('image/svg+xml');
        expect(textureResponse.headers()['cache-control']).toContain(ONE_YEAR_MAX_AGE);
        expect(await textureResponse.text()).toContain('<path');
    },
);
