// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {customStatusEmoji} from './custom_status_modal';

/**
 * The legacy Slack-style message attachment rendered inside a post
 * (`components/post_view/message_attachments/message_attachment`), with its "Show more" toggle and action controls.
 * Pass the post container (center or RHS row) as the container.
 */
export default class PostMessageAttachment {
    readonly container: Locator;

    readonly showMoreButton: Locator;
    readonly footer: Locator;
    readonly image: Locator;
    readonly pretext: Locator;
    readonly bodyParagraph: Locator;
    readonly bodyMention: Locator;
    readonly thumbnailImage: Locator;
    readonly selectors: Locator;
    readonly blocksImage: Locator;
    readonly footerStrong: Locator;
    readonly footerEmphasis: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.showMoreButton = container.locator('#showMoreButton');
        this.footer = container.locator('.attachment__footer-container');
        this.image = container.locator('.attachment__image');
        this.pretext = container.locator('.attachment__thumb-pretext');
        this.bodyParagraph = container.locator('.attachment__body .post-message__text-container p');
        this.bodyMention = container.locator('.attachment__body .post-message__text-container span.mention-link');
        this.thumbnailImage = container.locator('.attachment__thumb-container .file-preview__button img');
        this.selectors = container.getByTestId('autoCompleteSelector');
        this.blocksImage = container.locator('.mm-blocks-image');
        this.footerStrong = this.footer.locator('strong');
        this.footerEmphasis = this.footer.locator('em');
    }

    /** The link of the attachment footer, found by its accessible name. */
    footerLink(name: string): Locator {
        return this.footer.getByRole('link', {name});
    }

    /** The `<img>` of the attachment image. */
    get imageElement(): Locator {
        return this.container.locator('img.attachment__image');
    }

    /** A link of the attachment (author or title), found by its accessible name; works for both the legacy and the blocks rendering. */
    link(name: string): Locator {
        return this.container.getByRole('link', {name, exact: true});
    }

    /** The attachment title link with the given href. */
    titleLink(href: string): Locator {
        return this.container.locator(`a.attachment__title-link[href="${href}"]`);
    }

    /** The markdown link with the given href inside an attachment field. */
    fieldLink(href: string): Locator {
        return this.container.locator(`.attachment-field a.markdown__link[href="${href}"]`);
    }

    /** The emoji span with the given name inside an attachment field. */
    fieldEmoji(name: string): Locator {
        return customStatusEmoji(this.container.locator('.attachment-field'), name);
    }

    /** The emoji span with the given name inside the attachment pretext. */
    pretextEmoji(name: string): Locator {
        return customStatusEmoji(this.pretext, name);
    }

    /** The mention link inside the attachment pretext. */
    get pretextMention(): Locator {
        return this.pretext.locator('span.mention-link');
    }

    /** The emoji span with the given name inside the attachment footer. */
    footerEmoji(name: string): Locator {
        return customStatusEmoji(this.footer, name);
    }

    /** The label of a field in the mm_blocks rendering of an attachment. */
    blocksFieldLabel(label: string): Locator {
        return this.container.locator('.mm-blocks-field__label', {hasText: label});
    }

    /** The table of a short field row, found by one of its column headers. */
    fieldTable(columnHeader: string): Locator {
        return this.container
            .locator('table')
            .filter({has: this.container.page().getByRole('columnheader', {name: columnHeader, exact: true})});
    }

    /** The select menu input of the autocomplete selector at the given position. */
    selectorInput(index: number): Locator {
        return this.selectors.nth(index).locator('input');
    }

    /** A cell of the short field table identified by one of its column headers. */
    fieldTableCell(columnHeader: string, cell: string): Locator {
        return this.fieldTable(columnHeader).getByRole('cell', {name: cell});
    }

    /** A column header of the short field table identified by one of its column headers. */
    fieldTableHeader(columnHeader: string, header: string): Locator {
        return this.fieldTable(columnHeader).getByRole('columnheader', {name: header, exact: true});
    }

    /** An action button of the attachment, found by its exact name. */
    actionButton(name: string): Locator {
        return this.container.getByRole('button', {name, exact: true});
    }
}
