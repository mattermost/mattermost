// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The custom brand text of the login page (rendered markdown below the custom brand image).
 */
export default class LoginBrandText {
    readonly container: Locator;

    readonly paragraphs: Locator;
    readonly emoji: Locator;
    readonly list: Locator;
    readonly listItems: Locator;
    /** The paragraph that follows the bullet list. */
    readonly paragraphAfterList: Locator;
    readonly bold: Locator;
    readonly strikethrough: Locator;
    readonly italic: Locator;
    readonly inlineCode: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.paragraphs = container.locator('p');
        this.emoji = container.locator('span.emoticon');
        this.list = container.getByRole('list');
        this.listItems = this.list.getByRole('listitem');
        this.paragraphAfterList = container.locator('ul + p');
        this.bold = this.paragraphAfterList.locator('strong');
        this.strikethrough = this.paragraphAfterList.locator('del');
        this.italic = this.paragraphAfterList.locator('em');
        this.inlineCode = this.paragraphAfterList.locator('.codespan__pre-wrap');
    }

    /** A link of the paragraph after the list, by its accessible name. */
    link(name: string): Locator {
        return this.paragraphAfterList.getByRole('link', {name});
    }
}
