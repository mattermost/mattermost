// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import BaseModal from '../system_console/base_modal';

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
 * The file preview modal that opens when clicking on a file thumbnail.
 */
export default class FilePreviewModal extends BaseModal {
    readonly page: Page;

    readonly header;
    readonly content;
    readonly fileName;
    readonly downloadLink;
    readonly publicLinkButton;
    readonly publicLinkCopiedButton;
    readonly publicLinkTooltip;
    readonly previousButton;
    readonly nextButton;
    readonly video;
    readonly code;
    readonly pdfPages;
    readonly images;
    readonly firstImage;
    readonly imagePreview;
    readonly zoomButtons;
    readonly zoomInButton;

    constructor(page: Page) {
        const container = page.locator('.file-preview-modal.modal');
        super(container);
        this.page = page;

        this.header = container.locator('.file-preview-modal-header');
        this.content = container.locator('.file-preview-modal__content');
        this.fileName = container.locator('.file-preview-modal__file-name');
        this.downloadLink = container.locator('.file-preview-modal-main-actions__download');
        this.publicLinkButton = container.locator(
            '[aria-label="Get a public link"], [aria-label="Public link copied"]',
        );
        this.publicLinkCopiedButton = container.locator('[aria-label="Public link copied"]');
        this.publicLinkTooltip = page.getByText('Get a public link').first();
        this.previousButton = container.locator('.file_preview_modal_main_nav__prev');
        this.nextButton = container.locator('.file_preview_modal_main_nav__next');
        this.video = container.locator('video');
        this.code = container.locator('code');
        this.pdfPages = container.locator('canvas');
        this.images = this.content.locator('img');
        this.firstImage = this.images.first();
        this.imagePreview = container.getByTestId('imagePreview');
        this.zoomButtons = container.locator('.file-preview-modal__zoom-bar .modal-zoom-btn');
        this.zoomInButton = container.locator('.modal-zoom-btn .icon-plus');
    }

    /**
     * Resets the zoom of the previewed image with the keyboard shortcut.
     */
    async resetZoom() {
        await this.page.keyboard.press('0');
    }
}
