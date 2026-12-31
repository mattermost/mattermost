// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * A System Console list with a search input that runs on Enter (the Teams and Channels lists).
 */
export default abstract class SearchableList {
    abstract readonly searchInput: Locator;

    /** Types the term into the search input and submits it. */
    async search(term: string) {
        await this.searchInput.fill(term);
        await this.searchInput.press('Enter');
    }

    /** Deletes the search text with the keyboard (select all, then Delete). */
    async clearSearchWithKeyboard() {
        await this.searchInput.press('ControlOrMeta+a');
        await this.searchInput.press('Delete');
    }
}
