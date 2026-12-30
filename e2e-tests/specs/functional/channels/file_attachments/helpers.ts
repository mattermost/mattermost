// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import type {Locator, Page} from '@playwright/test';
import type {UserProfile} from '@mattermost/types/users';

import {assetPath, escapeRegExp, expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4} from '@mattermost/playwright-lib';

/**
 * A file from the asset folder to attach, optionally uploaded under a different name.
 */
export type AttachableFile = string | {file: string; name: string; mimeType?: string};

/**
 * The file preview modal that opens when clicking on a file thumbnail.
 */
export function getFilePreviewModal(page: Page) {
    const container = page.locator('.file-preview-modal.modal');

    return {
        container,
        header: container.locator('.file-preview-modal-header'),
        content: container.locator('.file-preview-modal__content'),
        fileName: container.locator('.file-preview-modal__file-name'),
        downloadLink: container.locator('.file-preview-modal-main-actions__download'),
        publicLinkButton: container.locator('[aria-label="Get a public link"], [aria-label="Public link copied"]'),
        previousButton: container.locator('.file_preview_modal_main_nav__prev'),
        nextButton: container.locator('.file_preview_modal_main_nav__next'),
        closeButton: container.getByRole('button', {name: 'Close'}),
        async toBeVisible() {
            await expect(container).toBeVisible();
        },
        async close() {
            await container.getByRole('button', {name: 'Close'}).click();
            await expect(container).not.toBeVisible();
        },
    };
}

/**
 * Locates the thumbnail of a posted file by its file name. Gallery tiles keep the original casing of the file name
 * in `data-file-name`, while the legacy thumbnail has a lowercased aria-label.
 */
export function getFileThumbnail(scope: Locator, fileName: string): Locator {
    return scope
        .locator(`[data-testid="media-gallery-tile"][data-file-name="${fileName}" i]`)
        .or(scope.getByLabel(`file thumbnail ${fileName.toLowerCase()}`))
        .first();
}

/**
 * Attaches the given files to the center post textbox without posting, and waits for the upload to complete.
 * @param channelsPage The channels page
 * @param files Files from the asset folder, optionally renamed on upload
 */
export async function attachFiles(channelsPage: ChannelsPage, files: AttachableFile[]) {
    const postCreate = channelsPage.centerView.postCreate;
    const names = files.map((file) => path.basename(typeof file === 'string' ? file : file.name));
    const payload = files.map((file) => {
        if (typeof file === 'string') {
            return path.join(assetPath, file);
        }

        return {
            name: file.name,
            mimeType: file.mimeType ?? 'application/octet-stream',
            buffer: fs.readFileSync(path.join(assetPath, file.file)),
        };
    });

    const uploads = channelsPage.page.waitForResponse(
        (response) =>
            response.url().includes('/api/v4/files') &&
            response.request().method() === 'POST' &&
            response.status() >= 200 &&
            response.status() < 300,
    );
    await postCreate.container.locator('input[type="file"]').setInputFiles(payload);
    await uploads;

    // * Verify every file is previewed and no upload is still in progress
    await postCreate.waitUntilFilePreviewContains(names);
    await expect(postCreate.container.locator('.post-image__uploadingTxt')).toHaveCount(0);
}

/**
 * Verifies a file URL can be downloaded and carries the expected content disposition for the given file name.
 * @param page The page whose session is used for the request
 * @param fileUrl The (possibly relative) URL of the file
 * @param fileName The file name expected in the content disposition
 * @param httpContext 'attachment' to download or 'inline' to open in the browser
 */
export async function expectFileDownloadable(
    page: Page,
    fileUrl: string,
    fileName: string,
    httpContext: 'attachment' | 'inline',
) {
    const response = await page.request.get(new URL(fileUrl, page.url()).toString());

    // * Verify the link can be downloaded
    expect(response.status()).toBe(200);

    // * Verify the content disposition is appropriate for opening in a tab or saving locally, with the file name
    expect(response.headers()['content-disposition']).toBe(
        `${httpContext};filename="${fileName}"; filename*=UTF-8''${fileName}`,
    );
}

/**
 * Sets the message display mode ('clean' for standard, 'compact') of a user.
 */
export async function setMessageDisplay(client: PlaywrightClient4, user: UserProfile, mode: 'clean' | 'compact') {
    await client.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: mode},
    ]);
}

/**
 * Enables link previews and expands image previews for a user.
 */
export async function enableExpandedLinkPreviews(client: PlaywrightClient4, user: UserProfile) {
    await client.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'link_previews', value: 'true'},
        {user_id: user.id, category: 'display_settings', name: 'collapse_previews', value: 'false'},
    ]);
}

/**
 * Posts the attached files with an empty message by clicking the send button.
 */
export async function postAttachedFiles(channelsPage: ChannelsPage) {
    await channelsPage.centerView.postCreate.sendMessage();
    await expect(channelsPage.centerView.postCreate.filePreview).not.toBeVisible();
}

/**
 * Verifies two numbers are within the given distance of each other.
 */
export function expectCloseTo(actual: number | undefined, expected: number, distance = 1) {
    expect(actual).toBeDefined();
    expect(Math.abs((actual as number) - expected)).toBeLessThanOrEqual(distance);
}

/**
 * Verifies a rendered image keeps its proportions and shows at its natural size, or scaled down to fit a narrower
 * viewport, but never scaled up. The exact size depends on the viewport of the machine, so no pixel value is asserted.
 */
export function expectNaturalOrScaledDown(
    box: {width: number; height: number} | null | undefined,
    natural: {width: number; height: number},
    minScale = 0.9,
) {
    expect(box).toBeTruthy();
    const scale = (box?.width ?? 0) / natural.width;
    expect(scale).toBeGreaterThanOrEqual(minScale);
    expect(scale).toBeLessThanOrEqual(1.01);
    expectCloseTo((box?.height ?? 0) / natural.height, scale, 0.02);
}

/**
 * Matches the src of an external image: the link itself while the image proxy is off (the e2e default), or the link
 * routed through the image endpoint once the proxy is on.
 */
export function proxiedImageSrc(link: string) {
    const encoded = escapeRegExp(encodeURIComponent(link));

    return new RegExp(`^${escapeRegExp(link)}$|/api/v4/image\\?url=${encoded}$`);
}

export type FileToPreview = {
    /** Path of the file in the asset folder. */
    file: string;
    /** Name the file is uploaded under. */
    name: string;
    mimeType: string;
};

/**
 * Posts a message, then posts the file in a second post, opens the preview of the file and returns the preview modal.
 */
export async function postFileAndOpenPreview(channelsPage: ChannelsPage, {file, name, mimeType}: FileToPreview) {
    // # Post any message
    await channelsPage.postMessage(name);

    // # Post the file in the center channel
    await attachFiles(channelsPage, [{file, name, mimeType}]);
    await postAttachedFiles(channelsPage);

    // # Open the file preview
    const post = await channelsPage.getLastPost();
    await getFileThumbnail(post.container, name).click();

    // * Verify the preview modal opens
    const modal = getFilePreviewModal(channelsPage.page);
    await modal.toBeVisible();

    return modal;
}

/**
 * Verifies the download button of the open preview modal has the file name and can be downloaded, then closes the modal.
 */
export async function expectPreviewDownloadAndClose(channelsPage: ChannelsPage, name: string) {
    const modal = getFilePreviewModal(channelsPage.page);

    // * Verify the download button exists, with the right file name
    await expect(modal.downloadLink).toHaveAttribute('download', name);
    const href = await modal.downloadLink.getAttribute('href');
    await expectFileDownloadable(channelsPage.page, href as string, name, 'attachment');

    // # Close the modal
    await modal.close();
}
