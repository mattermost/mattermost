// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {getDayPickerDayCell} from '../day_picker';

import SearchTeamSelector from './search_team_selector';

export default class SearchBox {
    readonly container: Locator;

    readonly messagesButton;
    readonly filesButton;
    readonly searchInput;
    readonly searchBoxClose;
    readonly selectedSuggestion;
    readonly searchHints;
    readonly suggestionOptions;
    readonly clearButton;
    readonly teamSelector: SearchTeamSelector;
    readonly options;

    constructor(container: Locator) {
        this.container = container;

        this.messagesButton = container.getByRole('button', {name: 'Messages'});
        this.filesButton = container.getByRole('button', {name: 'Files'});
        this.searchInput = container.getByLabel('Search messages');
        this.searchBoxClose = container.getByTestId('searchBoxClose');
        this.selectedSuggestion = container.getByTestId('suggestion-selected').getByTestId('suggestion-list__main');
        this.searchHints = container.locator('#searchHints');
        this.suggestionOptions = container.getByRole('option');
        this.clearButton = container.getByTestId('input-clear');
        this.options = container.getByRole('option');
        this.teamSelector = new SearchTeamSelector(container.getByTestId('searchTeamSelector'));
    }

    // clearIfPossible clears the search input if the clear button is visible. Returns true if the clear button was clicked.
    async clearIfPossible() {
        if (await this.clearButton.isVisible()) {
            await this.clearButton.click();
            await expect(this.searchInput).toHaveValue('');
            return true;
        }
        return false;
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Fills the search input with the given term and submits the search.
     */
    async search(term: string) {
        await expect(this.searchInput).toBeVisible();
        await this.searchInput.fill(term);
        await this.searchInput.press('Enter');
    }

    /**
     * Locates a suggestion option of the open search autocomplete by its text, e.g. "~off-topic".
     */
    suggestionOption(text: string) {
        return this.container.page().getByRole('option').filter({hasText: text});
    }

    /**
     * The option of the open search autocomplete that contains all the given texts, for example the usernames
     * naming a group message.
     */
    optionContaining(...texts: string[]): Locator {
        let option = this.options;
        for (const text of texts) {
            option = option.filter({hasText: text});
        }
        return option;
    }

    getSelectedSuggestion() {
        return this.searchHints.getByTestId('suggestion-selected');
    }

    async selectSuggestionMatching(text: string) {
        const suggestion = this.container.getByText(text, {exact: false}).first();
        await expect(suggestion).toBeVisible();
        await suggestion.click();
    }

    /**
     * Locates a day in the "on:" date-filter day picker by day-of-month.
     * @param dayOfMonth
     */
    getDayPickerDay(dayOfMonth: number): Locator {
        return getDayPickerDayCell(this.container, dayOfMonth);
    }
}
