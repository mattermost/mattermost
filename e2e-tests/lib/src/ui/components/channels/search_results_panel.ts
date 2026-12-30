// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import MentionFilters from './mention_filters';
import SearchTeamSelector from './search_team_selector';

/**
 * The right-hand-side panel that renders search results, saved messages, and
 * recent mentions. All three share the `#searchContainer` region.
 */
export default class SearchResultsPanel {
    readonly container: Locator;
    readonly filesTab: Locator;
    readonly teamSelector: SearchTeamSelector;
    readonly mentionFilters: MentionFilters;

    constructor(container: Locator) {
        this.container = container;
        this.filesTab = container.getByRole('tab', {name: /^Files/});
        this.teamSelector = new SearchTeamSelector(container.getByTestId('searchResultsTeamSelector'));
        this.mentionFilters = new MentionFilters(container);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async notToBeVisible() {
        await expect(this.container).not.toBeVisible();
    }

    async toHaveHeading(name: string) {
        await expect(this.container.getByRole('heading', {name, exact: true})).toBeVisible();
    }

    /**
     * All result items currently shown in the panel.
     */
    getResultItems() {
        return this.container.getByTestId('search-item-container');
    }

    /**
     * A single result item that contains the given text.
     */
    getResultByText(text: string) {
        return this.getResultItems().filter({hasText: text});
    }

    /**
     * The empty-results message shown for the given query.
     */
    noResultsFor(query: string) {
        return this.container.getByText(`No results for “${query}”`, {exact: true});
    }

    /**
     * The hover post menu of the result item that contains the given text.
     */
    getResultPostMenu(text: string) {
        return this.getResultByText(text).getByTestId(/^post-menu/);
    }

    /**
     * The "add reaction" button in the hover post menu of the result item that contains the given text.
     */
    getResultAddReactionButton(text: string) {
        return this.getResultPostMenu(text).getByRole('button', {name: 'add reaction'});
    }

    /**
     * All highlighted search terms currently rendered in the panel.
     */
    getHighlightedTerms() {
        return this.container.getByTestId('search-highlight');
    }

    /**
     * The button that pops the panel out into its own window.
     */
    getPopoutButton() {
        return this.container.getByRole('button', {name: 'Open in new window'});
    }

    async toContainText(text: string) {
        await expect(this.container).toContainText(text);
    }

    /**
     * Clicks the reply (comment) arrow on the result item that contains the given text.
     */
    async replyToResultWithText(text: string) {
        const item = this.getResultByText(text).first();
        await item.hover();
        await item.getByRole('button', {name: 'reply'}).click();
    }

    /**
     * Hovers the result item that contains the given text and opens its "more" (dot) menu
     * with Enter, so the pointer is not left where the menu may open over it.
     */
    async openResultDotMenu(text: string) {
        const item = this.getResultByText(text).first();
        await item.hover();
        await item.getByRole('button', {name: 'more'}).press('Enter');
    }

    /**
     * Clicks the "Jump" link on the result item that contains the given text.
     */
    async jumpToResultWithText(text: string) {
        await this.getResultByText(text).first().getByRole('link', {name: 'Jump'}).click();
    }
}
