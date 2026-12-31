// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function openFileStorageSettings(pw: PlaywrightExtended) {
    // The driver is pinned by an env var of the test server, which makes it read-only in the System Console
    await pw.ensureServerEnvUnset('MM_FILESETTINGS_DRIVERNAME');

    const {adminUser, adminClient} = await pw.initSetup();
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);

    // # Open Environment > File Storage
    const fileStorage = systemConsolePage.fileStorage;
    await fileStorage.goto();
    await fileStorage.toBeVisible();

    return {systemConsolePage, fileStorage, adminClient};
}

/**
 * @objective Verify the Amazon S3 driver enables the S3 fields, disables the local directory, and saves the entered values
 */
test('MM-T995 Amazon S3 settings', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, fileStorage, adminClient} = await openFileStorageSettings(pw);
    const original = (await adminClient.getConfig()).FileSettings;

    try {
        // # Select the Amazon S3 driver
        await fileStorage.selectDriverByLabel('Amazon S3');

        // * Verify the local directory is disabled and the S3 fields are enabled
        await expect(fileStorage.directoryInput).toBeDisabled();
        await expect(fileStorage.maxFileSizeInput).toBeEnabled();
        await expect(fileStorage.s3BucketInput).toBeEnabled();
        await expect(fileStorage.s3PathPrefixInput).toBeEnabled();
        await expect(fileStorage.s3RegionInput).toBeEnabled();
        await expect(fileStorage.s3AccessKeyIdInput).toBeEnabled();

        // # Fill in the S3 settings and save
        await fileStorage.maxFileSizeInput.fill('52428800');
        await fileStorage.s3BucketInput.fill('test');
        await fileStorage.s3PathPrefixInput.fill('test');
        await systemConsolePage.saveButton.click();

        // * Verify the values were saved
        await expect.poll(async () => (await adminClient.getConfig()).FileSettings.AmazonS3Bucket).toBe('test');
        expect((await adminClient.getConfig()).FileSettings.AmazonS3PathPrefix).toBe('test');
    } finally {
        await adminClient.patchConfig({
            FileSettings: {
                DriverName: original.DriverName,
                MaxFileSize: original.MaxFileSize,
                AmazonS3Bucket: original.AmazonS3Bucket,
                AmazonS3PathPrefix: original.AmazonS3PathPrefix,
            },
        });
    }
});

/**
 * @objective Verify the Test Connection button reports clear errors for a missing bucket and for bad credentials
 */
test('MM-T996 Amazon S3 connection error messaging', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, fileStorage, adminClient} = await openFileStorageSettings(pw);
    const original = (await adminClient.getConfig()).FileSettings;

    try {
        // # Select the Amazon S3 driver, clear the bucket, set a path prefix and save
        await fileStorage.selectDriverByLabel('Amazon S3');
        await fileStorage.s3BucketInput.fill('');
        await fileStorage.s3PathPrefixInput.fill('test');
        await systemConsolePage.saveButton.click();
        await expect.poll(async () => (await adminClient.getConfig()).FileSettings.AmazonS3PathPrefix).toBe('test');
        await expect(systemConsolePage.saveButton).toBeDisabled();

        // # Test the connection
        await fileStorage.runTestConnection();

        // * Verify the missing bucket error
        await expect(fileStorage.connectionMessage('Connection unsuccessful: S3 Bucket is required')).toBeVisible();

        // # Enter a bucket name, save and test again
        await fileStorage.s3BucketInput.fill('12');
        await systemConsolePage.saveButton.click();
        await expect.poll(async () => (await adminClient.getConfig()).FileSettings.AmazonS3Bucket).toBe('12');
        await expect(systemConsolePage.saveButton).toBeDisabled();
        await fileStorage.testConnectionButton.click();

        // * Verify the authentication error
        await expect(
            fileStorage.connectionMessage(
                'Connection unsuccessful: Unable to authenticate against the file storage backend. Verify your credentials and authentication settings.',
            ),
        ).toBeVisible();
    } finally {
        await adminClient.patchConfig({
            FileSettings: {
                DriverName: original.DriverName,
                AmazonS3Bucket: original.AmazonS3Bucket,
                AmazonS3PathPrefix: original.AmazonS3PathPrefix,
            },
        });
    }
});

test.describe('Azure Blob Storage settings', () => {
    /**
     * @objective Verify the Azure Blob Storage option is listed in the File Storage System dropdown
     */
    test(
        'shows the Azure Blob Storage option in the File Storage System dropdown',
        {tag: '@system_console'},
        async ({pw}) => {
            // # Open Environment > File Storage
            const {fileStorage} = await openFileStorageSettings(pw);

            // * Verify the Azure option is present
            await expect(fileStorage.driverOption('azureblob')).toHaveText('Azure Blob Storage');
        },
    );

    /**
     * @objective Verify Azure-only fields are enabled and S3-only fields are hidden when Azure is selected
     */
    test(
        'enables Azure-only fields and hides S3-only fields when Azure is selected',
        {tag: '@system_console'},
        async ({pw}) => {
            const {fileStorage} = await openFileStorageSettings(pw);

            // # Select the Azure driver
            await fileStorage.selectDriver('azureblob');

            // * Verify Azure fields are enabled
            for (const field of [
                fileStorage.azureStorageAccountInput,
                fileStorage.azureContainerInput,
                fileStorage.azurePathPrefixInput,
                fileStorage.azureAuthModeDropdown,
                fileStorage.azureAccessKeyInput,
                fileStorage.azureCloudDropdown,
                fileStorage.azureRequestTimeoutInput,
            ]) {
                await expect(field).toBeEnabled();
            }

            // * Verify the cloud dropdown exposes commercial, government and custom
            await expect(fileStorage.azureCloudOption('commercial')).toHaveText('Azure Commercial');
            await expect(fileStorage.azureCloudOption('government')).toHaveText('Azure Government');
            await expect(fileStorage.azureCloudOption('custom')).toHaveText('Custom Endpoint');

            // * Verify S3 fields are not rendered
            await expect(fileStorage.s3BucketInput).toHaveCount(0);
            await expect(fileStorage.s3AccessKeyIdInput).toHaveCount(0);

            // * Verify the local directory is still rendered but disabled
            await expect(fileStorage.directoryInput).toBeDisabled();
        },
    );

    /**
     * @objective Verify the custom endpoint shows only for the Custom cloud and the SSL toggle only for the other clouds
     */
    test(
        'shows the custom endpoint only for the Custom cloud and the SSL toggle only for the other clouds',
        {tag: '@system_console'},
        async ({pw}) => {
            const {fileStorage} = await openFileStorageSettings(pw);
            const cloud = fileStorage.azureCloudDropdown;
            const endpoint = fileStorage.azureEndpointInput;
            const ssl = fileStorage.azureSslToggle;

            // # Select the Azure driver, then Commercial
            await fileStorage.selectDriver('azureblob');
            await cloud.selectOption('commercial');

            // * Verify the endpoint is hidden and the SSL toggle is enabled
            await expect(endpoint).toHaveCount(0);
            await expect(ssl).toBeEnabled();

            // # Switch to Government
            await cloud.selectOption('government');

            // * Verify the endpoint is hidden and the SSL toggle is enabled
            await expect(endpoint).toHaveCount(0);
            await expect(ssl).toBeEnabled();

            // # Switch to Custom
            await cloud.selectOption('custom');

            // * Verify the endpoint is enabled and the SSL toggle is gone
            await expect(endpoint).toBeEnabled();
            await expect(ssl).toHaveCount(0);
        },
    );

    /**
     * @objective Verify Azure-only fields are hidden when the S3 driver is selected
     */
    test('hides Azure-only fields when the S3 driver is selected', {tag: '@system_console'}, async ({pw}) => {
        const {fileStorage} = await openFileStorageSettings(pw);

        // # Select the S3 driver
        await fileStorage.selectDriver('amazons3');

        // * Verify Azure fields are not rendered
        for (const field of [
            fileStorage.azureStorageAccountInput,
            fileStorage.azureContainerInput,
            fileStorage.azureAuthModeDropdown,
            fileStorage.azureAccessKeyInput,
            fileStorage.azureCloudDropdown,
            fileStorage.azureEndpointInput,
        ]) {
            await expect(field).toHaveCount(0);
        }
    });

    /**
     * @objective Verify the access key is hidden when the authentication mode is default credential
     */
    test(
        'hides the access key when the authentication mode is default credential',
        {tag: '@system_console'},
        async ({pw}) => {
            const {fileStorage} = await openFileStorageSettings(pw);
            const authMode = fileStorage.azureAuthModeDropdown;
            const accessKey = fileStorage.azureAccessKeyInput;

            // # Select the Azure driver
            await fileStorage.selectDriver('azureblob');

            // * Verify shared key is the default and the access key is visible
            await expect(authMode).toHaveValue('shared_key');
            await expect(accessKey).toBeVisible();

            // # Switch to default credential
            await authMode.selectOption('default_credential');

            // * Verify the access key is removed
            await expect(accessKey).toHaveCount(0);

            // # Switch back to shared key
            await authMode.selectOption('shared_key');

            // * Verify the access key reappears
            await expect(accessKey).toBeVisible();
        },
    );

    /**
     * @objective Verify the backend-agnostic Test Connection button is shown when Azure is selected
     */
    test(
        'exposes the backend-agnostic Test Connection button when Azure is selected',
        {tag: '@system_console'},
        async ({pw}) => {
            const {fileStorage} = await openFileStorageSettings(pw);

            // # Select the Azure driver
            await fileStorage.selectDriver('azureblob');

            // * Verify the generic button is rendered and the S3-named one is not
            await expect(fileStorage.testConnection).toBeVisible();
            await expect(fileStorage.testConnectionButton).toBeVisible();
            await expect(fileStorage.legacyS3TestConnection).toHaveCount(0);
        },
    );
});
