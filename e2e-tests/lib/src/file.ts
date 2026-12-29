// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';
import fs from 'node:fs';

import type {Locator} from '@playwright/test';
import mime from 'mime-types';

import {resolvePlaywrightPath} from './util';

const commonAssetPath = path.resolve(__dirname, 'asset');
export const assetPath = resolvePlaywrightPath('asset');

type AvailableFilename = 'mattermost-icon_128x128.png';

/**
 * Reads file data and creates a File object.
 * @param filePath - The path to the file.
 * @returns A File object containing the file data.
 * @throws If the file does not exist.
 */
export function getFileData(filePath: string): File {
    if (!fs.existsSync(filePath)) {
        throw new Error(`File not found at path: ${filePath}`);
    }

    const mimeType = mime.lookup(filePath) || undefined;
    const fileName = path.basename(filePath);
    const fileBuffer = fs.readFileSync(filePath);

    return new File([fileBuffer], fileName, {type: mimeType});
}

/**
 * Reads file data and creates a Blob object.
 * @param filePath - The path to the file.
 * @returns A Blob object containing the file data.
 * @throws If the file does not exist.
 */
export function getBlobData(filePath: string): Blob {
    if (!fs.existsSync(filePath)) {
        throw new Error(`File not found at path: ${filePath}`);
    }

    const mimeType = mime.lookup(filePath) || undefined;
    const fileBuffer = fs.readFileSync(filePath);

    return new Blob([fileBuffer], {type: mimeType});
}

/**
 * Reads file data from the "asset" directory and creates a File object.
 * @param filename - The name of the file in the "asset" directory.
 * @returns An object containing a File object
 */
export function getFileFromAsset(filename: string) {
    const filePath = path.join(assetPath, filename);

    return getFileData(filePath);
}

/**
 * Reads file data from the "asset" directory and creates a Blob object.
 * @param filename - The name of the file in the "asset" directory.
 * @returns An object containing a Blob object
 */
export function getBlobFromAsset(filename: string) {
    const filePath = path.join(assetPath, filename);

    return getBlobData(filePath);
}

/**
 * Reads file data from the lib "asset" directory and creates a File object.
 * @param filename - The name of the file in the "asset" directory.
 * @returns An object containing a File object
 */
export function getFileFromCommonAsset(filename: AvailableFilename) {
    const filePath = path.join(commonAssetPath, filename);

    return getFileData(filePath);
}

/**
 * Reads file data from the lib "asset" directory and creates a Blob object.
 * @param filename - The name of the file in the "asset" directory.
 * @returns An object containing a Blob object
 */
export function getBlobFromCommonAsset(filename: AvailableFilename) {
    const filePath = path.join(commonAssetPath, filename);

    return getBlobData(filePath);
}

function readAssetAsBase64(fileName: string) {
    return fs.readFileSync(path.join(assetPath, fileName)).toString('base64');
}

/** Drags a file from the asset folder over the target and drops it there. */
export async function dropAssetFile(target: Locator, fileName: string, mimeType: string) {
    const dataTransfer = await target.page().evaluateHandle(
        ({base64, name, type}) => {
            const bytes = Uint8Array.from(atob(base64), (char) => char.charCodeAt(0));
            const transfer = new DataTransfer();
            transfer.items.add(new File([bytes], name, {type}));
            return transfer;
        },
        {base64: readAssetAsBase64(fileName), name: fileName, type: mimeType},
    );

    await target.dispatchEvent('dragenter', {dataTransfer});
    await target.dispatchEvent('drop', {dataTransfer});
}

/** Pastes a file from the asset folder into the target, as if it was copied to the clipboard. */
export async function pasteAssetFile(target: Locator, fileName: string, mimeType: string) {
    await target.focus();
    await target.evaluate(
        (element, {base64, name, type}) => {
            const bytes = Uint8Array.from(atob(base64), (char) => char.charCodeAt(0));
            const transfer = new DataTransfer();
            transfer.items.add(new File([bytes], name, {type}));
            element.dispatchEvent(
                new ClipboardEvent('paste', {clipboardData: transfer, bubbles: true, cancelable: true}),
            );
        },
        {base64: readAssetAsBase64(fileName), name: fileName, type: mimeType},
    );
}
