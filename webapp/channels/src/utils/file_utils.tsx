// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import exif2css from 'exif2css';

import * as UserAgent from '@mattermost/shared/utils/user_agent';
import type {ClientConfig} from '@mattermost/types/config';
import type {FileInfo} from '@mattermost/types/files';

import Constants from 'utils/constants';

export const FileSizes = {
    Bit: 1,
    Byte: 1 * 8,
    Kilobyte: 1 * 8 * 1024,
    Megabyte: 1 * 8 * 1024 * 1024,
    Gigabyte: 1 * 8 * 1024 * 1024 * 1024,
};

export function canUploadFiles(config: Partial<ClientConfig>): boolean {
    const enableFileAttachments = isFileAttachmentsEnabled(config);
    const enableMobileFileUpload = isMobileFileUploadsEnabled(config);

    if (!enableFileAttachments) {
        return false;
    }

    if (UserAgent.isMobile()) {
        return enableMobileFileUpload;
    }

    return true;
}

export function isFileAttachmentsEnabled(config: Partial<ClientConfig>): boolean {
    return config.EnableFileAttachments === 'true';
}

export function isFileSearchEnabled(config: Partial<ClientConfig>): boolean {
    return config.EnableFileSearch === 'true';
}

export function canSearchFiles(config: Partial<ClientConfig>): boolean {
    return isFileAttachmentsEnabled(config) && isFileSearchEnabled(config);
}

export function isMobileFileUploadsEnabled(config: Partial<ClientConfig>): boolean {
    return config.EnableMobileFileUpload === 'true';
}

export function isPublicLinksEnabled(config: Partial<ClientConfig>): boolean {
    return config.EnablePublicLink === 'true';
}

// The server makes public links only for posted files and channel bookmark files (see
// getFileLink in api4/file.go); a file with no post, such as a dialog preview's, gets an error.
export function canGetPublicLink(fileInfo: FileInfo): boolean {
    return Boolean(fileInfo.post_id) || fileInfo.user_id === 'bookmark';
}

export function canDownloadFiles(config: Partial<ClientConfig>): boolean {
    if (UserAgent.isMobile()) {
        return config.EnableMobileFileDownload === 'true';
    }

    return true;
}

export function trimFilename(filename: string) {
    let trimmedFilename = filename;
    if (filename.length > Constants.MAX_FILENAME_LENGTH) {
        trimmedFilename = filename.substring(0, Math.min(Constants.MAX_FILENAME_LENGTH, filename.length)) + '...';
    }

    return trimmedFilename;
}

export function getFileTypeFromMime(mimetype: string) {
    const mimeTypeSplitBySlash = mimetype.split('/');
    const mimeTypePrefix = mimeTypeSplitBySlash[0];
    const mimeTypeSuffix = mimeTypeSplitBySlash[1];

    if (mimeTypePrefix === 'video') {
        return 'video';
    } else if (mimeTypePrefix === 'audio') {
        return 'audio';
    } else if (mimeTypePrefix === 'image') {
        return 'image';
    }

    if (mimeTypeSuffix) {
        if (mimeTypeSuffix === 'pdf') {
            return 'pdf';
        } else if (
            mimeTypeSuffix.includes('vnd.ms-excel') ||
            mimeTypeSuffix.includes('spreadsheetml') ||
            mimeTypeSuffix.includes('vnd.sun.xml.calc') ||
            mimeTypeSuffix.includes('opendocument.spreadsheet')
        ) {
            return 'spreadsheet';
        } else if (
            mimeTypeSuffix.includes('vnd.ms-powerpoint') ||
            mimeTypeSuffix.includes('presentationml') ||
            mimeTypeSuffix.includes('vnd.sun.xml.impress') ||
            mimeTypeSuffix.includes('opendocument.presentation')
        ) {
            return 'presentation';
        } else if (
            mimeTypeSuffix === 'msword' ||
            mimeTypeSuffix.includes('vnd.ms-word') ||
            mimeTypeSuffix.includes('officedocument.wordprocessingml') ||
            mimeTypeSuffix.includes('application/x-mswrite')
        ) {
            return 'word';
        }
    }

    return 'other';
}

// based on https://stackoverflow.com/questions/7584794/accessing-jpeg-exif-rotation-data-in-javascript-on-the-client-side/32490603#32490603
export function getExifOrientation(data: ArrayBufferLike) {
    const view = new DataView(data);

    if (view.getUint16(0, false) !== 0xffd8) {
        return -2;
    }

    const length = view.byteLength;
    let offset = 2;

    while (offset < length) {
        const marker = view.getUint16(offset, false);
        offset += 2;

        if (marker === 0xffe1) {
            if (view.getUint32((offset += 2), false) !== 0x45786966) {
                return -1;
            }

            const little = view.getUint16((offset += 6), false) === 0x4949;
            offset += view.getUint32(offset + 4, little);
            const tags = view.getUint16(offset, little);
            offset += 2;

            for (let i = 0; i < tags; i++) {
                if (view.getUint16(offset + i * 12, little) === 0x0112) {
                    return view.getUint16(offset + i * 12 + 8, little);
                }
            }
        } else if ((marker & 0xff00) === 0xff00) {
            offset += view.getUint16(offset, false);
        } else {
            break;
        }
    }
    return -1;
}

export function getOrientationStyles(orientation: number) {
    const {transform, 'transform-origin': transformOrigin} = exif2css(orientation);
    return {transform, transformOrigin};
}
