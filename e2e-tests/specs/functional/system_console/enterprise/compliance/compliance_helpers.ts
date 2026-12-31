// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {execFileSync} from 'child_process';
import fs from 'fs';
import os from 'os';
import path from 'path';

import type {Client4} from '@mattermost/client';
import type {Post} from '@mattermost/types/posts';
import type {Locator} from '@playwright/test';

import {
    expect,
    getFileFromAsset,
    getRandomId,
    makeTokenClient,
    patchConfigWithRestore,
} from '@mattermost/playwright-lib';
import type {ComplianceExport, ExportFormat, PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

export const EXPORT_IMAGE = 'mattermost-icon_128x128.png';

export async function expectExportedMessagesCount(
    complianceExport: ComplianceExport,
    firstRow: Locator,
    count: number,
) {
    const message = count === 1 ? '1 message exported.' : `${count} messages exported.`;
    await expect(complianceExport.jobTable.cells(firstRow).nth(4)).toHaveText(message, {timeout: 30000});
}

/**
 * Opens the compliance page, runs one export and verifies the newest job holds the given number of messages. The
 * details of a finished job appear a moment after its status, so they are awaited before they are compared.
 */
export async function exportAndExpectMessagesCount(complianceExport: ComplianceExport, count: number) {
    await complianceExport.goto();
    const firstRow = await complianceExport.runExport();
    await expectExportedMessagesCount(complianceExport, firstRow, count);
}

/**
 * Common setup of the compliance export specs: licensed server, the export enabled in the given format with downloads
 * on, a team, a user and a logged-in admin. The settings are patched through the config API, so the returned
 * `restoreConfig` puts back everything the spec changed, including the enabled switch.
 */
export async function setupComplianceExport(
    pw: PlaywrightExtended,
    {format = 'csv', config = {}}: {format?: ExportFormat; config?: Record<string, Record<string, unknown>>} = {},
) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, user, team} = await pw.initSetup();
    const restoreConfig = await patchConfigWithRestore(adminClient, {
        MessageExportSettings: {EnableExport: true, ExportFormat: format, DownloadExportResults: true},
        ...config,
    });

    try {
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const {channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);

        return {
            adminClient,
            adminUser,
            user,
            team,
            townSquare,
            channelsPage,
            systemConsolePage,
            complianceExport: systemConsolePage.complianceExport,
            restoreConfig,
        };
    } catch (error) {
        await restoreConfig();
        throw error;
    }
}

/** Posts a message so there is something to export, then runs the export once so later exports only hold new posts. */
export async function doInitialExport(complianceExport: ComplianceExport, adminClient: Client4, channelId: string) {
    await adminClient.createPost({channel_id: channelId, message: 'hello'});
    await complianceExport.goto();
    await complianceExport.runExport();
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

/**
 * The newest post a user wrote in the channel. System posts (a late "joined the channel" message, say) are skipped:
 * they are never exported, so editing or deleting one would leave an export with nothing new.
 */
async function newestUserPostId(adminClient: Client4, channelId: string) {
    const posts = await adminClient.getPosts(channelId, 0, 20);
    const id = posts.order.find((postId) => !posts.posts[postId].type);
    if (!id) {
        throw new Error(`Channel ${channelId} has no post written by a user`);
    }
    return id;
}

/** Edits the newest user post of the channel. */
export async function editLastPost(adminClient: Client4, channelId: string, message: string) {
    await adminClient.patchPost({id: await newestUserPostId(adminClient, channelId), message});
}

/** Deletes the newest user post of the channel. */
export async function deleteLastPost(adminClient: Client4, channelId: string) {
    await adminClient.deletePost(await newestUserPostId(adminClient, channelId));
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
export async function downloadAndUnzipExportFile(systemConsolePage: SystemConsolePage, firstRow: Locator) {
    const href = await systemConsolePage.complianceExport.jobTable.downloadLink(firstRow).getAttribute('href');
    expect(href).toBeTruthy();

    const response = await systemConsolePage.page.request.get(href!);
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
