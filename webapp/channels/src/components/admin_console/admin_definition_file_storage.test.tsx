// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import AdminDefinition from './admin_definition';
import type {AdminDefinitionSetting, Check, ConsoleAccess} from './types';

const consoleAccessWithWrite = {
    read: {[RESOURCE_KEYS.ENVIRONMENT.FILE_STORAGE]: true},
    write: {[RESOURCE_KEYS.ENVIRONMENT.FILE_STORAGE]: true},
} as unknown as ConsoleAccess;

const license = {IsLicensed: 'true', Compliance: 'true'} as ClientLicense;

function getStorageSettings(): AdminDefinitionSetting[] {
    const schema = AdminDefinition.environment.subsections.storage.schema;
    return (schema && 'settings' in schema && schema.settings) ? schema.settings : [];
}

function isSettingDisabled(key: string, config: Partial<AdminConfig>, state: Record<string, unknown>, isSystemAdmin: boolean): boolean {
    const setting = getStorageSettings().find((item) => item.key === key);
    expect(setting).toBeDefined();
    const check = setting?.isDisabled as Exclude<Check, boolean>;
    return check(config, state, license, true, consoleAccessWithWrite, undefined, isSystemAdmin);
}

describe('AdminDefinition - File Storage connection settings', () => {
    const config = {
        FileSettings: {
            ExtractContent: true,
        },
    } as Partial<AdminConfig>;

    const protectedByState: Array<[string, Record<string, unknown>]> = [
        ['FileSettings.DriverName', {'FileSettings.DriverName': 'local'}],
        ['FileSettings.Directory', {'FileSettings.DriverName': 'local'}],
        ['FileSettings.AmazonS3Bucket', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3PathPrefix', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3Region', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3AccessKeyId', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3Endpoint', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3SecretAccessKey', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3SSL', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3SSE', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AmazonS3Trace', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AzureCloud', {'FileSettings.DriverName': 'azureblob'}],
        ['FileSettings.AzureStorageAccount', {'FileSettings.DriverName': 'azureblob'}],
        ['FileSettings.AzureContainer', {'FileSettings.DriverName': 'azureblob'}],
        ['FileSettings.AzurePathPrefix', {'FileSettings.DriverName': 'azureblob'}],
        ['FileSettings.AzureAuthMode', {'FileSettings.DriverName': 'azureblob'}],
        ['FileSettings.AzureAccessKey', {'FileSettings.DriverName': 'azureblob', 'FileSettings.AzureAuthMode': 'shared_key'}],
        ['FileSettings.AzureEndpoint', {'FileSettings.DriverName': 'azureblob', 'FileSettings.AzureCloud': 'custom'}],
        ['FileSettings.AzureSSL', {'FileSettings.DriverName': 'azureblob', 'FileSettings.AzureCloud': 'commercial'}],
    ];

    const unrestrictedByState: Array<[string, Record<string, unknown>]> = [
        ['FileSettings.MaxFileSize', {'FileSettings.DriverName': 'local'}],
        ['FileSettings.ExtractContent', {'FileSettings.DriverName': 'local'}],
        ['FileSettings.ExtractContentTimeout', {'FileSettings.DriverName': 'local'}],
        ['FileSettings.AmazonS3StorageClass', {'FileSettings.DriverName': 'amazons3'}],
        ['FileSettings.AzureRequestTimeoutMilliseconds', {'FileSettings.DriverName': 'azureblob'}],
        ['TestFileStoreConnection', {'FileSettings.DriverName': 'amazons3'}],
    ];

    test('disables connection settings for non-system-admins and enables them for system admins', () => {
        for (const [key, state] of protectedByState) {
            expect(isSettingDisabled(key, config, state, false)).toBe(true);
            expect(isSettingDisabled(key, config, state, true)).toBe(false);
        }
    });

    test('keeps non-connection settings enabled for delegated admins with write permission', () => {
        for (const [key, state] of unrestrictedByState) {
            expect(isSettingDisabled(key, config, state, false)).toBe(false);
        }
    });
});
