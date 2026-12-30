// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogSubmit} from './dialog_network';

const PDF_NAME = 'preview-demo.pdf';
const IMAGE_NAME = 'preview-demo.png';

// Opens the preview dialog and waits for it to render.
async function openPreviewDialog(
    pw: PlaywrightExtended,
    request: APIRequestContext,
    opts: {
        viewport?: {width: number; height: number};
        beforeOpen?: (page: import('@playwright/test').Page) => void;
    } = {},
) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'preview_dialog',
        requestPath: '/dialog/preview',
        description: 'Test for the dialog preview element',
        displayName: 'Preview Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    if (opts.viewport) {
        await page.setViewportSize(opts.viewport);
    }
    opts.beforeOpen?.(page);
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    await expect(modal.title).toContainText('Preview Demo');
    return {channelsPage, page, modal, group: (label: string) => modal.field(label)};
}

/**
 * @objective Verify a PDF renders as a scrollable viewer of every page, sized to its first page
 */
test(
    'renders a PDF as a scrollable viewer of every page, sized to its first page',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the preview dialog in a window tall enough to fit a whole page
        const {group} = await openPreviewDialog(pw, request, {viewport: {width: 1300, height: 1000}});
        const inline = group('Inline PDF');

        // * The viewer is a labelled, keyboard-focusable button
        const viewer = inline.previewViewer(PDF_NAME);
        await expect(viewer).toHaveAttribute('tabindex', '0');
        await expect(viewer).toHaveClass(/apps-form-preview__viewer/);

        // * Every page has a canvas, and the first page has been drawn
        const canvases = inline.previewCanvases;
        await expect(canvases).toHaveCount(6);
        await expect.poll(() => inline.isCanvasDrawn(canvases.first())).toBe(true);

        // * The viewer is one page tall, so the later pages are scrolled to
        await expect
            .poll(() =>
                viewer.evaluate((el: Element) => {
                    const first = el.querySelector('canvas')!;
                    return {
                        diff: Math.abs(el.clientHeight - first.getBoundingClientRect().height),
                        scrolls: el.scrollHeight > el.clientHeight,
                    };
                }),
            )
            .toMatchObject({scrolls: true, diff: expect.any(Number)});
        const diff = await viewer.evaluate((el: Element) =>
            Math.abs(el.clientHeight - el.querySelector('canvas')!.getBoundingClientRect().height),
        );
        expect(diff).toBeLessThanOrEqual(2);

        // * The help text is shown below the viewer
        const help = inline.helpTextWith('Scrollable viewer of every page');
        await help.scrollIntoViewIfNeeded();
        await expect(help).toBeVisible();
    },
);

/**
 * @objective Verify a later PDF page is only drawn once it scrolls into the viewer
 */
test('draws a later PDF page once it scrolls into the viewer', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {group} = await openPreviewDialog(pw, request);
    const inline = group('Inline PDF');
    const viewer = inline.previewViewer(PDF_NAME);
    const canvases = inline.previewCanvases;

    // * The first three pages are drawn on load; the fourth waits until it is scrolled to
    await expect(canvases).toHaveCount(6);
    await expect.poll(() => inline.isCanvasDrawn(canvases.nth(2))).toBe(true);
    expect(await inline.isCanvasDrawn(canvases.nth(3))).toBe(false);

    // # Scroll the viewer so the top 40px of page 4 show at its bottom edge
    await viewer.evaluate((el: Element) => {
        const pageCanvas = el.querySelectorAll('canvas')[3];
        const pageTop = pageCanvas.getBoundingClientRect().top - el.getBoundingClientRect().top + el.scrollTop;
        el.scrollTop = pageTop - el.clientHeight + 40;
    });

    // * Page 4 is drawn
    await expect.poll(() => inline.isCanvasDrawn(canvases.nth(3))).toBe(true);
});

/**
 * @objective Verify the first_page subtype renders only the first PDF page cropped to max_height
 */
test(
    'renders only the first page of a PDF, cropped to max_height, for the first_page subtype',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the preview dialog
        const {group} = await openPreviewDialog(pw, request);
        const firstPage = group('First page');
        const viewer = firstPage.previewViewer(PDF_NAME);

        await expect(viewer).toHaveClass(/apps-form-preview__viewer--first-page/);
        await expect(viewer).toHaveCSS('max-height', '200px');

        // * Only one page is drawn, and the viewer does not scroll
        await expect(firstPage.previewCanvases).toHaveCount(1);
        await expect(viewer).toHaveCSS('overflow-y', 'hidden');
        await expect.poll(async () => (await viewer.boundingBox())!.height).toBeLessThanOrEqual(200);
    },
);

/**
 * @objective Verify the file subtype renders a standard file card instead of the PDF itself
 */
test('renders a file card for the file subtype', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the preview dialog
    const {group} = await openPreviewDialog(pw, request);
    const card = group('File card');

    // * A standard file attachment card is shown instead of the PDF itself
    await card.previewFileCard.scrollIntoViewIfNeeded();
    await expect(card.previewFileCard).toBeVisible();
    await expect(card.previewFileCard).toContainText(PDF_NAME);
    await expect(card.previewCanvases).toHaveCount(0);
});

/**
 * @objective Verify an image preview renders at its natural size without being stretched
 */
test(
    'renders an image at its natural size, without stretching it',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the preview dialog
        const {group} = await openPreviewDialog(pw, request);

        // * The image has the media class and loaded
        const img = group('Image').previewImage(IMAGE_NAME);
        await expect(img).toHaveClass(/apps-form-preview__media--image/);
        await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);

        // * The demo image is smaller than the dialog, so it is not scaled up
        const {natural, width} = await img.evaluate((el: HTMLImageElement) => ({
            natural: el.naturalWidth,
            width: el.getBoundingClientRect().width,
        }));
        expect(width).toBeLessThanOrEqual(natural);
    },
);

/**
 * @objective Verify an invalid file ID shows "Preview unavailable" and makes no request built from the ID
 */
test(
    'shows "Preview unavailable" and requests nothing for an invalid file ID',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Watch for a request built from the invalid ID ("../users/me")
        const pathRequests: string[] = [];
        const {group} = await openPreviewDialog(pw, request, {
            beforeOpen: (page) => {
                page.on('request', (req) => {
                    if (req.method() === 'GET' && /\/api\/v4\/users\/me\/info/.test(req.url())) {
                        pathRequests.push(req.url());
                    }
                });
            },
        });

        // * The disabled preview is named by its message, not an empty "Open" label
        const unavailable = group('Invalid file ID').previewUnavailableButton();
        await unavailable.scrollIntoViewIfNeeded();
        await expect(unavailable).toBeVisible();
        await expect(unavailable).toBeDisabled();

        // * The other previews load, and no request was made from the invalid ID
        const image = group('Image').previewImages;
        await image.scrollIntoViewIfNeeded();
        await expect(image).toBeVisible();
        expect(pathRequests).toHaveLength(0);
    },
);

/**
 * @objective Verify clicking or pressing Enter on a preview opens the full file in the file preview modal
 */
test(
    'opens the full file in the file preview modal by click or keyboard',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, modal, group} = await openPreviewDialog(pw, request);
        const previewModal = channelsPage.filePreviewModal;

        // # Click the inline PDF viewer
        await group('Inline PDF').previewViewer(PDF_NAME).click();

        // * The file preview modal opens on the PDF
        await expect(previewModal.container).toBeVisible();
        await expect(previewModal.fileName).toContainText(PDF_NAME);

        // # Close the modal, then open the image with Enter
        await modal.pressKey('Escape');
        await expect(previewModal.container).toHaveCount(0);
        const imageButton = group('Image').previewViewer(IMAGE_NAME);
        await imageButton.scrollIntoViewIfNeeded();
        await imageButton.focus();
        await modal.pressKey('Enter');

        // * The file preview modal opens on the image
        await expect(previewModal.fileName).toContainText(IMAGE_NAME);
    },
);

/**
 * @objective Verify preview elements are left out of the dialog submission
 */
test('leaves previews out of the submission', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await openPreviewDialog(pw, request);

    // # Submit the dialog
    const submitted = waitForDialogSubmit(page);
    await modal.submit();

    // * No preview element is submitted, and the dialog closes
    const body = (await submitted).request().postDataJSON();
    expect(body.callback_id).toBe('preview_demo');
    for (const key of ['pdf_inline', 'pdf_first_page', 'pdf_file', 'image', 'invalid']) {
        expect(Object.keys(body.submission || {})).not.toContain(key);
    }
    await expect(modal.container).toHaveCount(0);
});
