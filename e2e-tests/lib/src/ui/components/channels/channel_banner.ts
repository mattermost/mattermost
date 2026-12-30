// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {hexToRgb} from '@/util';

/**
 * The channel banner shown above the center channel and above a thread in the RHS.
 */
export default class ChannelBanner {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    async toHaveTextAndColor(text: string, backgroundColor: string) {
        await expect(this.container).toBeVisible();

        const actualText = await this.container.textContent();
        expect(actualText).toBe(text);

        const actualBackgroundColor = await this.container.evaluate((el) => {
            return window.getComputedStyle(el).getPropertyValue('background-color');
        });

        expect(actualBackgroundColor).toBe(hexToRgb(backgroundColor));
    }

    async notToBeVisible() {
        await expect(this.container).not.toBeVisible();
    }

    async toHaveTextNotClipped() {
        const bannerText = this.container.getByTestId('channel_banner_text');
        await expect(bannerText).toBeVisible();
        await this.assertElementContainedInBanner(bannerText);
    }

    async toHaveBoldText(text: string) {
        const boldText = await this.container.locator('strong');
        expect(boldText).toBeVisible();

        const actualText = await boldText.textContent();
        expect(actualText).toBe(text);
    }

    async toHaveItalicText(text: string) {
        const italicText = await this.container.locator('em');
        expect(italicText).toBeVisible();

        const actualText = await italicText.textContent();
        expect(actualText).toBe(text);
    }

    async toHaveStrikethroughText(text: string) {
        const strikethroughText = await this.container.locator('del');
        expect(strikethroughText).toBeVisible();

        const actualText = await strikethroughText.textContent();
        expect(actualText).toBe(text);
    }

    async toHaveEmoticon() {
        const emoji = this.container.getByTestId(/^postEmoji\./).first();
        await expect(emoji).toBeVisible();

        const backgroundImage = await emoji.evaluate((el) => {
            return window.getComputedStyle(el).getPropertyValue('background-image');
        });

        expect(backgroundImage).not.toBe('none');
    }

    async toHaveImageEmojiSize(expectedSizePx: number) {
        const emoji = this.container.getByTestId(/^postEmoji\./).first();
        await expect(emoji).toBeVisible();

        const {width, height} = await emoji.evaluate((el) => {
            const styles = window.getComputedStyle(el);
            return {
                width: styles.getPropertyValue('width'),
                height: styles.getPropertyValue('height'),
            };
        });

        expect(width).toBe(`${expectedSizePx}px`);
        expect(height).toBe(`${expectedSizePx}px`);

        await this.assertElementContainedInBanner(emoji);
    }

    async toHaveUnicodeEmojiSize(expectedSizePx: number) {
        const emoji = this.container.getByTestId('channel-banner-unicode-emoji').first();
        await expect(emoji).toBeVisible();

        const fontSize = await emoji.evaluate((el) => {
            return window.getComputedStyle(el).getPropertyValue('font-size');
        });

        expect(fontSize).toBe(`${expectedSizePx}px`);

        await this.assertElementContainedInBanner(emoji);
    }

    /**
     * Asserts that the given element's bounding box lies fully within the channel
     * banner's content area (banner bounds minus computed padding).
     *
     * Uses getBoundingClientRect() coordinates, which are NOT clipped by parent
     * overflow — so if an element protrudes into or beyond the padding zone it will
     * be visually clipped by `overflow: hidden` on the text container, and this
     * assertion will catch that.
     *
     * A small epsilon is applied to each boundary to avoid flaky failures caused
     * by sub-pixel rounding differences in layout engines.
     */
    private async assertElementContainedInBanner(element: Locator) {
        const EPSILON = 0.5;

        const bannerBox = await this.container.boundingBox();
        const elementBox = await element.boundingBox();

        expect(bannerBox).not.toBeNull();
        expect(elementBox).not.toBeNull();

        const banner = bannerBox!;
        const el = elementBox!;

        const {paddingTop, paddingBottom, paddingLeft, paddingRight} = await this.container.evaluate((node) => {
            const styles = window.getComputedStyle(node);
            return {
                paddingTop: parseFloat(styles.paddingTop),
                paddingBottom: parseFloat(styles.paddingBottom),
                paddingLeft: parseFloat(styles.paddingLeft),
                paddingRight: parseFloat(styles.paddingRight),
            };
        });

        expect(el.y).toBeGreaterThanOrEqual(banner.y + paddingTop - EPSILON);
        expect(el.y + el.height).toBeLessThanOrEqual(banner.y + banner.height - paddingBottom + EPSILON);
        expect(el.x).toBeGreaterThanOrEqual(banner.x + paddingLeft - EPSILON);
        expect(el.x + el.width).toBeLessThanOrEqual(banner.x + banner.width - paddingRight + EPSILON);
    }
}
