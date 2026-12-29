// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {execFileSync} from 'child_process';
import fs from 'fs';
import os from 'os';
import path from 'path';

import type {Client4} from '@mattermost/client';
import type {Post} from '@mattermost/types/posts';
import type {Page} from '@playwright/test';

import {
    expect,
    getFileFromAsset,
    getRandomId,
    makeTokenClient,
    patchConfigWithRestore,
    type PlaywrightExtended,
} from '@mattermost/playwright-lib';

import {newestJobRowText} from './data_retention_helpers';

export const EXPORT_IMAGE = 'mattermost-icon_128x128.png';

const FIVE_MINUTES = 5 * 60 * 1000;
const TWO_MINUTES = 2 * 60 * 1000;

export type ExportFormat = 'csv' | 'actiance';

export async function gotoCompliancePage(page: Page) {
    await page.goto('/admin_console/compliance/export');
    await expect(page.locator('.admin-console__header')).toContainText('Compliance Export', {timeout: TWO_MINUTES});
}

/** Enables compliance export in the given format and saves the settings. */
export async function enableComplianceExport(page: Page, format: ExportFormat = 'csv') {
    await expect(page.getByText('Enable Compliance Export:')).toBeVisible();
    await expect(page.getByText('Compliance Export Time:')).toBeVisible();
    await expect(page.getByText('Export Format:')).toBeVisible();

    // Toggle off and on again, so the dependent fields are (re)enabled
    await page.getByTestId('enableComplianceExportfalse').check();
    await page.getByTestId('enableComplianceExporttrue').check();

    await page.getByTestId('exportFormatdropdown').selectOption(format);

    const saveButton = page.locator('#saveSetting');
    await expect(saveButton).toBeEnabled();
    await saveButton.click();
    await expect(saveButton).toHaveText('Save');
}

export function exportJobRows(page: Page) {
    return page.locator('.job-table__table tbody tr');
}

/** Runs a compliance export job and waits until it finished successfully. Returns the newest job row. */
export async function exportCompliance(page: Page) {
    const previousRow = await newestJobRowText(page);

    await page.getByRole('button', {name: /run compliance export job now/i}).click();

    const firstRow = exportJobRows(page).first();
    if (previousRow) {
        await expect(firstRow).not.toHaveText(previousRow, {timeout: FIVE_MINUTES});
    }
    await expect(firstRow.locator('td').first()).toHaveText('Success', {timeout: FIVE_MINUTES});

    return firstRow;
}

/** Opens the compliance page, optionally enables the export, and runs it. */
/**
 * Runs the export until the newest job has a file to download. A job that started right after a post
 * was created can finish with no messages; exports are incremental, so the next job picks the post up.
 */
export async function exportUntilFileAvailable(page: Page) {
    let firstRow = exportJobRows(page).first();
    await expect(async () => {
        firstRow = await exportCompliance(page);
        await expect(firstRow.getByRole('link', {name: 'Download'})).toBeVisible({timeout: 2000});
    }).toPass({timeout: FIVE_MINUTES});
    return firstRow;
}

export async function goToComplianceAndExport(page: Page, format?: ExportFormat) {
    await gotoCompliancePage(page);
    if (format) {
        await enableComplianceExport(page, format);
    }
    return exportCompliance(page);
}

export async function expectExportedMessagesCount(firstRow: ReturnType<typeof exportJobRows>, count: number) {
    const message = count === 1 ? '1 message exported.' : `${count} messages exported.`;
    await expect(firstRow.locator('td').nth(4)).toHaveText(message);
}

/**
 * Common setup of the compliance export specs: licensed server, CSV export with downloads enabled,
 * a team, a user and a logged-in admin that did an initial export so later exports only hold new posts.
 */
export async function setupComplianceExport(
    pw: PlaywrightExtended,
    extraConfig: Record<string, Record<string, unknown>> = {},
) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, user, team} = await pw.initSetup();
    const restoreConfig = await patchConfigWithRestore(adminClient, {
        MessageExportSettings: {ExportFormat: 'csv', DownloadExportResults: true},
        ...extraConfig,
    });

    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const {page} = await pw.testBrowser.login(adminUser);

    return {adminClient, adminUser, user, team, townSquare, page, restoreConfig};
}

/** Posts a message so there is something to export, then enables the export and runs it once. */
export async function doInitialExport(page: Page, adminClient: Client4, channelId: string) {
    await adminClient.createPost({channel_id: channelId, message: 'hello'});
    await gotoCompliancePage(page);
    await enableComplianceExport(page);
    await exportCompliance(page);
}

/** Posts a message with the test image attached. */
export async function postImage(adminClient: Client4, channelId: string) {
    const file = getFileFromAsset(EXPORT_IMAGE);
    const formData = new FormData();
    formData.set('channel_id', channelId);
    formData.set('client_ids', getRandomId());
    formData.set('files', file, EXPORT_IMAGE);

    const {file_infos: fileInfos} = await adminClient.uploadFile(formData);
    return adminClient.createPost({
        channel_id: channelId,
        message: `file uploaded-${EXPORT_IMAGE}`,
        file_ids: [fileInfos[0].id],
    });
}

/** Edits the newest post of the channel. */
export async function editLastPost(adminClient: Client4, channelId: string, message: string) {
    const posts = await adminClient.getPosts(channelId, 0, 1);
    await adminClient.patchPost({id: posts.order[0], message});
}

/** Deletes the newest post of the channel. */
export async function deleteLastPost(adminClient: Client4, channelId: string) {
    const posts = await adminClient.getPosts(channelId, 0, 1);
    await adminClient.deletePost(posts.order[0]);
}

function findFiles(folder: string, pattern: RegExp): string[] {
    const found: string[] = [];
    for (const entry of fs.readdirSync(folder, {withFileTypes: true})) {
        const fullPath = path.join(folder, entry.name);
        if (entry.isDirectory()) {
            found.push(...findFiles(fullPath, pattern));
        } else if (pattern.test(entry.name)) {
            found.push(fullPath);
        }
    }
    return found;
}

/** Downloads the export of a job row, verifies it is a zip and unzips it (and the nested csv_export.zip). */
export async function downloadAndUnzipExportFile(page: Page, firstRow: ReturnType<typeof exportJobRows>) {
    const href = await firstRow.getByRole('link', {name: 'Download'}).getAttribute('href');
    expect(href).toBeTruthy();

    const response = await page.request.get(href!);
    expect(response.status()).toBe(200);
    expect(response.headers()['content-type']).toBe('application/zip');

    const targetFolder = fs.mkdtempSync(path.join(os.tmpdir(), 'compliance-export-'));
    const zipFile = path.join(targetFolder, 'export.zip');
    fs.writeFileSync(zipFile, await response.body());
    execFileSync('unzip', ['-o', '-q', zipFile, '-d', targetFolder]);

    // The export zip nests the format's own zip (e.g. csv_export.zip) and can place files in subfolders
    const unzipped = new Set([zipFile]);
    for (let pass = 0; pass < 3; pass++) {
        const nested = findFiles(targetFolder, /\.zip$/).filter((file) => !unzipped.has(file));
        if (nested.length === 0) {
            break;
        }
        for (const file of nested) {
            unzipped.add(file);
            execFileSync('unzip', ['-o', '-q', file, '-d', targetFolder]);
        }
    }

    return {
        targetFolder,
        readFile: (name: string) => {
            const found = findFiles(targetFolder, /./).find((file) => path.basename(file) === name);
            if (!found) {
                throw new Error(`${name} not found in the export: ${findFiles(targetFolder, /./).join(', ')}`);
            }
            return fs.readFileSync(found, 'utf8');
        },
        findFiles: (pattern: RegExp) => findFiles(targetFolder, pattern),
        cleanup: () => fs.rmSync(targetFolder, {recursive: true, force: true}),
    };
}

/** Creates a post authenticated with a user access token, e.g. one that is posted by a bot. */
export async function createPostWithToken(token: string, post: Partial<Post> & Pick<Post, 'channel_id' | 'message'>) {
    await makeTokenClient(token).createPost(post as Post);
}
