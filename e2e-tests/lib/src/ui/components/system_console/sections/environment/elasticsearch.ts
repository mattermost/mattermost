// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import JobTable from '../compliance/job_table';

/**
 * System Console -> Environment -> Elasticsearch
 */
export default class Elasticsearch {
    readonly container: Locator;

    readonly enableIndexingTrue: Locator;
    readonly discardChangesButton: Locator;
    readonly enableAutocompleteTrue: Locator;
    readonly enableAutocompleteFalse: Locator;
    readonly testConnectionButton: Locator;
    readonly testConnectionSuccessMessage: Locator;

    // Purge indexes
    readonly purgeIndexesSection: Locator;
    readonly purgeIndexesButton: Locator;
    readonly purgeIndexesSuccessMessage: Locator;

    // Bulk indexing
    readonly indexNowButton: Locator;
    readonly newestJobSuccessStatus: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.enableIndexingTrue = container.getByTestId('enableIndexingtrue');
        this.discardChangesButton = container.page().getByRole('button', {name: 'Yes, Discard'});
        this.enableAutocompleteTrue = container.getByTestId('enableAutocompletetrue');
        this.enableAutocompleteFalse = container.getByTestId('enableAutocompletefalse');
        this.testConnectionButton = container.getByRole('button', {name: 'Test Connection'});
        this.testConnectionSuccessMessage = container.getByText('Test successful. Configuration saved.');

        this.purgeIndexesSection = container.locator('#purgeIndexesSection');
        this.purgeIndexesButton = this.purgeIndexesSection.getByRole('button', {name: 'Purge Indexes'});
        this.purgeIndexesSuccessMessage = this.purgeIndexesSection.getByText('Indexes purged successfully.');

        this.indexNowButton = container.getByRole('button', {name: 'Index Now'});
        this.newestJobSuccessStatus = new JobTable(container).firstRow.locator('.status-icon-success');
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/elasticsearch');
    }

    /** Checks Enable Elasticsearch Indexing and Enable Elasticsearch for search queries/autocomplete. */
    async enableIndexingAndAutocomplete() {
        await this.enableIndexingTrue.check();
        await this.enableAutocompleteTrue.check();
    }

    async disableAutocomplete() {
        await this.enableAutocompleteFalse.check();
    }

    /**
     * Starts a bulk index and waits until the newest job reports Success. The job server can leave the first job waiting
     * (its worker starts once indexing is switched on) or end it in error, so after each wait that runs out the index is
     * started again, up to `attempts` times.
     */
    async indexUntilSuccess({attempts = 3, attemptTimeout = 100 * 1000} = {}) {
        for (let attempt = 1; ; attempt++) {
            await this.indexNowButton.click();
            try {
                await expect(this.newestJobSuccessStatus).toHaveText('Success', {timeout: attemptTimeout});
                return;
            } catch (error) {
                if (attempt >= attempts) {
                    throw error;
                }
            }
        }
    }

    /** A field of the page, found by its test id (e.g. 'connectionUrlinput'). */
    field(testId: string): Locator {
        return this.container.getByTestId(testId);
    }
}
