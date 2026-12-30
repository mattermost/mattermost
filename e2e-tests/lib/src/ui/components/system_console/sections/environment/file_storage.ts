// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Environment -> File Storage
 */
export default class FileStorage {
    readonly container: Locator;

    readonly driverDropdown: Locator;
    readonly directoryInput: Locator;
    readonly maxFileSizeInput: Locator;

    // Amazon S3
    readonly s3BucketInput: Locator;
    readonly s3PathPrefixInput: Locator;
    readonly s3RegionInput: Locator;
    readonly s3AccessKeyIdInput: Locator;

    // Azure Blob Storage
    readonly azureStorageAccountInput: Locator;
    readonly azureContainerInput: Locator;
    readonly azurePathPrefixInput: Locator;
    readonly azureAuthModeDropdown: Locator;
    readonly azureAccessKeyInput: Locator;
    readonly azureCloudDropdown: Locator;
    readonly azureRequestTimeoutInput: Locator;
    readonly azureEndpointInput: Locator;
    readonly azureSslToggle: Locator;

    // Test connection
    readonly testConnection: Locator;
    readonly testConnectionButton: Locator;
    readonly legacyS3TestConnection: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.driverDropdown = container.getByTestId('FileSettings.DriverNamedropdown');
        this.directoryInput = container.getByTestId('FileSettings.Directoryinput');
        this.maxFileSizeInput = container.getByTestId('FileSettings.MaxFileSizenumber');

        this.s3BucketInput = container.getByTestId('FileSettings.AmazonS3Bucketinput');
        this.s3PathPrefixInput = container.getByTestId('FileSettings.AmazonS3PathPrefixinput');
        this.s3RegionInput = container.getByTestId('FileSettings.AmazonS3Regioninput');
        this.s3AccessKeyIdInput = container.getByTestId('FileSettings.AmazonS3AccessKeyIdinput');

        this.azureStorageAccountInput = container.getByTestId('FileSettings.AzureStorageAccountinput');
        this.azureContainerInput = container.getByTestId('FileSettings.AzureContainerinput');
        this.azurePathPrefixInput = container.getByTestId('FileSettings.AzurePathPrefixinput');
        this.azureAuthModeDropdown = container.getByTestId('FileSettings.AzureAuthModedropdown');
        this.azureAccessKeyInput = container.getByTestId('FileSettings.AzureAccessKeyinput');
        this.azureCloudDropdown = container.getByTestId('FileSettings.AzureClouddropdown');
        this.azureRequestTimeoutInput = container.getByTestId('FileSettings.AzureRequestTimeoutMillisecondsnumber');
        this.azureEndpointInput = container.getByTestId('FileSettings.AzureEndpointinput');
        this.azureSslToggle = container.getByTestId('FileSettings.AzureSSLtrue');

        this.testConnection = container.locator('#TestFileStoreConnection');
        this.testConnectionButton = this.testConnection.getByText('Test Connection');
        this.legacyS3TestConnection = container.locator('#TestS3Connection');
    }

    async toBeVisible() {
        await expect(this.driverDropdown).toBeVisible();
    }

    async selectDriverByLabel(label: string) {
        await this.driverDropdown.selectOption({label});
    }

    async selectDriver(value: string) {
        await this.driverDropdown.selectOption(value);
    }

    /** The <option> of the File Storage System dropdown with the given value. */
    driverOption(value: string): Locator {
        return this.driverDropdown.locator(`option[value="${value}"]`);
    }

    /** The <option> of the Azure cloud dropdown with the given value. */
    azureCloudOption(value: string): Locator {
        return this.azureCloudDropdown.locator(`option[value="${value}"]`);
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/file_storage');
    }

    async runTestConnection() {
        await this.testConnection.scrollIntoViewIfNeeded();
        await this.testConnectionButton.click();
    }

    /** The connection result message shown after Test Connection, found by its text. */
    connectionMessage(text: string): Locator {
        return this.container.getByText(text);
    }
}
