// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {BOR_TAG, createSecondUser, setupBorTest} from './support';

const SHORTCUT_BLUR_CLASS = 'bor-shortcut-blurred';

// The deterrents pick their behaviour from the OS: the Cmd/Win+Shift blur on macOS and Windows,
// the PrintScreen warning on Windows and Linux. Pinning it keeps the spec independent of the runner.
async function emulatePlatform(page: Page, platform: 'macOS' | 'Linux') {
    await page.addInitScript((p) => {
        Object.defineProperty(Navigator.prototype, 'userAgentData', {
            configurable: true,
            get: () => ({platform: p}),
        });
    }, platform);
}

// Returns true when something on the page cancelled the context menu.
async function isContextMenuBlocked(locator: Locator) {
    return locator.evaluate(
        (el) => !el.dispatchEvent(new MouseEvent('contextmenu', {bubbles: true, cancelable: true})),
    );
}

async function hasShortcutBlur(page: Page) {
    return page.evaluate((cls) => document.body.classList.contains(cls), SHORTCUT_BLUR_CLASS);
}

async function holdScreenshotModifiers(page: Page) {
    await page.keyboard.down('Meta');
    await page.keyboard.down('Shift');
}

async function releaseScreenshotModifiers(page: Page) {
    await page.keyboard.up('Shift');
    await page.keyboard.up('Meta');
}

/**
 * Sender posts a BoR message in a DM; the receiver opens the DM on the given platform and reveals it.
 */
async function setupRevealedBorPost(
    pw: PlaywrightExtended,
    {platform, files}: {platform: 'macOS' | 'Linux'; files?: string[]},
) {
    // Long enough that no test races the burn timer.
    const {
        user: sender,
        userClient: senderClient,
        team,
        adminClient,
    } = await setupBorTest(pw, {durationSeconds: 600, maxTTLSeconds: 900});
    const receiver = await createSecondUser(pw, adminClient, team);
    const dm = await adminClient.createDirectChannel([sender.id, receiver.id]);

    const {channelsPage: senderPage} = await pw.testBrowser.login(sender);
    await senderPage.goto(team.name, `@${receiver.username}`);
    await senderPage.toBeVisible();
    await senderPage.centerView.postCreate.toggleBurnOnRead();
    const message = `Confidential ${pw.random.id()}`;
    await senderPage.centerView.postCreate.postMessage(message, files);

    const {channelsPage: receiverPage} = await pw.testBrowser.login(receiver);
    await emulatePlatform(receiverPage.page, platform);
    await receiverPage.goto(team.name, `@${sender.username}`);
    await receiverPage.toBeVisible();

    const borPost = await receiverPage.getLastPost();
    await borPost.concealedPlaceholder.clickToReveal();
    await borPost.concealedPlaceholder.waitForReveal();
    await expect(borPost.body).toContainText(message);

    return {senderClient, sender, dm, team, senderPage, receiverPage, borPost};
}

test.describe('Burn-on-Read security deterrents', () => {
    test('MM-68019_1 deterrents apply to the recipient of a revealed message only', {tag: [BOR_TAG]}, async ({pw}) => {
        const {senderPage, borPost} = await setupRevealedBorPost(pw, {platform: 'Linux'});

        // * Recipient's revealed post is protected and its text cannot be selected
        await expect(borPost.container).toHaveClass(/post--burn-on-read-revealed/);
        await expect(borPost.container).toHaveCSS('user-select', 'none');

        // * Sender's own copy of the post is not protected
        const senderPost = await senderPage.getLastPost();
        await expect(senderPost.container).not.toHaveClass(/post--burn-on-read-revealed/);
        expect(await isContextMenuBlocked(senderPost.body)).toBe(false);

        // * The recipient's post blocks right-click on its body
        expect(await isContextMenuBlocked(borPost.body)).toBe(true);
    });

    test('MM-68019_2 right-click is blocked on the post content only', {tag: [BOR_TAG]}, async ({pw}) => {
        const {receiverPage, borPost} = await setupRevealedBorPost(pw, {platform: 'Linux'});

        // * Right-click is blocked on the revealed post content
        expect(await isContextMenuBlocked(borPost.body)).toBe(true);

        // * Right-click still works on the rest of the post and the rest of the app
        expect(await isContextMenuBlocked(borPost.container.locator('.post__header'))).toBe(false);
        expect(await isContextMenuBlocked(receiverPage.centerView.postCreate.input)).toBe(false);
    });

    test('MM-68019_3 Cmd+Shift blurs the content on macOS without a warning', {tag: [BOR_TAG]}, async ({pw}) => {
        const {receiverPage} = await setupRevealedBorPost(pw, {platform: 'macOS'});
        const page = receiverPage.page;

        // # Hold the screenshot modifiers
        await holdScreenshotModifiers(page);

        // * Content is blurred and no warning is shown
        await expect.poll(() => hasShortcutBlur(page)).toBe(true);
        await expect(page.getByText('Screenshot detected')).not.toBeVisible();

        // # Release them and move the mouse, as the user does after a cancelled capture
        await releaseScreenshotModifiers(page);
        await page.mouse.move(200, 200);
        await page.mouse.move(220, 220);

        // * Blur is gone
        await expect.poll(() => hasShortcutBlur(page)).toBe(false);

        // # Any other key after Cmd+Shift (an ordinary shortcut) clears the blur
        await holdScreenshotModifiers(page);
        await expect.poll(() => hasShortcutBlur(page)).toBe(true);
        await page.keyboard.press('KeyY');
        await releaseScreenshotModifiers(page);

        // * Blur is gone and no warning was shown
        await expect.poll(() => hasShortcutBlur(page)).toBe(false);
        await expect(page.getByText('Screenshot detected')).not.toBeVisible();
    });

    test('MM-68019_4 PrintScreen shows the warning, which Esc and Enter close', {tag: [BOR_TAG]}, async ({pw}) => {
        const {receiverPage} = await setupRevealedBorPost(pw, {platform: 'Linux'});
        const page = receiverPage.page;
        const warning = page.getByText('Screenshot detected');

        // # Press PrintScreen
        await page.keyboard.press('PrintScreen');

        // * Warning is shown with the updated copy
        await expect(warning).toBeVisible();
        await expect(page.getByText(/may violate your organization's data handling policy/)).toBeVisible();

        // # Close with Esc
        await page.keyboard.press('Escape');
        await expect(warning).not.toBeVisible();

        // # Press PrintScreen again after the throttle window, then close with Enter
        await page.waitForTimeout(2100);
        await page.keyboard.press('PrintScreen');
        await expect(warning).toBeVisible();
        await page.keyboard.press('Enter');
        await expect(warning).not.toBeVisible();

        // * Linux has no shortcut blur
        await holdScreenshotModifiers(page);
        expect(await hasShortcutBlur(page)).toBe(false);
        await releaseScreenshotModifiers(page);
    });

    test(
        'MM-68019_5 deterrents are off while the revealed post is scrolled out of view',
        {tag: [BOR_TAG]},
        async ({pw}) => {
            const {senderClient, dm, receiverPage, borPost} = await setupRevealedBorPost(pw, {platform: 'Linux'});
            const page = receiverPage.page;
            const warning = page.getByText('Screenshot detected');

            // # Push the revealed post out of view with newer messages
            for (let i = 0; i < 40; i++) {
                await senderClient.createPost({channel_id: dm.id, message: `Filler ${i}\n\nline\n\nline`});
            }
            await expect(page.getByText('Filler 39', {exact: true})).toBeVisible();
            await expect(borPost.container).not.toBeInViewport();

            // * PrintScreen does not warn
            await page.keyboard.press('PrintScreen');
            await page.waitForTimeout(500);
            await expect(warning).not.toBeVisible();

            // # Scroll the post back into view
            await borPost.container.scrollIntoViewIfNeeded();
            await expect(borPost.container).toBeInViewport();

            // * PrintScreen warns again
            await page.waitForTimeout(2100);
            await page.keyboard.press('PrintScreen');
            await expect(warning).toBeVisible();
            await page.keyboard.press('Escape');
        },
    );

    test('MM-68019_6 previewing a revealed attachment is protected', {tag: [BOR_TAG]}, async ({pw}) => {
        const fileName = 'sample_text_file.txt';
        const {receiverPage, borPost} = await setupRevealedBorPost(pw, {platform: 'Linux', files: [fileName]});
        const page = receiverPage.page;

        // # Open the attachment preview
        await borPost.getFileAttachmentThumbnail(fileName).click();
        const preview = page.locator('.modal-dialog.file-preview-modal');
        await expect(preview).toBeVisible();

        // * Preview carries the protected class and blocks right-click
        await expect(preview).toHaveClass(/file-preview-modal--burn-on-read/);
        expect(await isContextMenuBlocked(page.locator('.file-preview-modal__body'))).toBe(true);

        // * PrintScreen warns while the preview is open
        await page.keyboard.press('PrintScreen');
        await expect(page.getByText('Screenshot detected')).toBeVisible();
    });

    test('MM-68019_7 previewing a regular attachment is not protected', {tag: [BOR_TAG]}, async ({pw}) => {
        const fileName = 'sample_text_file.txt';
        const {senderPage, receiverPage, sender, team} = await setupRevealedBorPost(pw, {platform: 'Linux'});

        // # Sender posts a regular message with the same file
        if (await senderPage.centerView.postCreate.isBurnOnReadEnabled()) {
            await senderPage.centerView.postCreate.toggleBurnOnRead();
        }
        await senderPage.centerView.postCreate.postMessage(`Regular ${pw.random.id()}`, [fileName]);

        // # Receiver opens its preview
        await receiverPage.goto(team.name, `@${sender.username}`);
        const regularPost = await receiverPage.getLastPost();
        await regularPost.getFileAttachmentThumbnail(fileName).click();
        const preview = receiverPage.page.locator('.modal-dialog.file-preview-modal');
        await expect(preview).toBeVisible();

        // * No protection on a regular attachment
        await expect(preview).not.toHaveClass(/file-preview-modal--burn-on-read/);
        expect(await isContextMenuBlocked(receiverPage.page.locator('.file-preview-modal__body'))).toBe(false);
    });
});
