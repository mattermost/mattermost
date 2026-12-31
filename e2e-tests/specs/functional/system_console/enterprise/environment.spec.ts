// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const DISABLED_FIELDS = [
    'connectionUrlinput',
    'skipTLSVerificationfalse',
    'usernameinput',
    'passwordinput',
    'snifftrue',
    'snifffalse',
    'enableSearchingtrue',
    'enableSearchingfalse',
    'enableAutocompletetrue',
    'enableAutocompletefalse',
];

const FIELDS_ENABLED_BY_INDEXING = DISABLED_FIELDS.slice(0, 6);

/**
 * @objective Verify Elasticsearch fields are disabled until indexing is enabled, and that leaving with unsaved changes prompts to discard.
 */
test(
    'MM-T994 Fields editable when enabled, but not saveable until validated',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, adminClient} = await pw.initSetup();
        const license = await adminClient.getClientLicenseOld();
        test.skip(license.Elasticsearch !== 'true', 'Skipping test - license has no Elasticsearch feature');

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {elasticsearch} = systemConsolePage;
        await elasticsearch.goto();

        // * Verify the Elasticsearch fields are disabled
        for (const testId of DISABLED_FIELDS) {
            await expect(elasticsearch.field(testId)).toBeDisabled();
        }

        // # Enable Elasticsearch indexing
        await elasticsearch.enableIndexingTrue.check();

        // * Verify the connection fields are now enabled
        for (const testId of FIELDS_ENABLED_BY_INDEXING) {
            await expect(elasticsearch.field(testId)).toBeEnabled();
        }

        // # Navigate away with unsaved changes
        await systemConsolePage.sidebar.about.editionAndLicense.click();

        // * Verify the discard confirmation is shown and dismisses on Yes, Discard
        const discardButton = elasticsearch.discardChangesButton;
        await expect(discardButton).toBeVisible();
        await discardButton.click();
        await expect(discardButton).not.toBeVisible();
    },
);
