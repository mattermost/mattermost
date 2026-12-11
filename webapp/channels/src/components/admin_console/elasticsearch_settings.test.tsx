// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import ElasticSearchSettings from 'components/admin_console/elasticsearch_settings';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

jest.mock('actions/admin_actions', () => {
    return {
        elasticsearchPurgeIndexes: jest.fn(),
        rebuildChannelsIndex: jest.fn(),
        elasticsearchTest: (config: AdminConfig, success: () => void) => success(),
    };
});

describe('components/ElasticSearchSettings', () => {
    test('should match snapshot, disabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: 'test.ca',
                ClientCert: 'test.crt',
                ClientKey: 'test.key',
                Username: 'test',
                Password: 'test',
                Sniff: false,
                EnableIndexing: false,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        const {container} = renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );
        expect(container).toMatchSnapshot();
    });

    test('should match snapshot, enabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: 'test.ca',
                ClientCert: 'test.crt',
                ClientKey: 'test.key',
                Username: 'test',
                Password: 'test',
                Sniff: false,
                EnableIndexing: true,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        const {container} = renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );
        expect(container).toMatchSnapshot();
    });

    test('should match snapshot, sniff enabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: 'test.ca',
                ClientCert: 'test.crt',
                ClientKey: 'test.key',
                Username: 'test',
                Password: 'test',
                Sniff: true,
                EnableIndexing: true,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        const {container} = renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );
        expect(container).toMatchSnapshot();
    });

    test('should show warning when sniff is enabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: '',
                ClientCert: '',
                ClientKey: '',
                Username: '',
                Password: '',
                Sniff: true,
                EnableIndexing: true,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );
        expect(screen.getByText('Do not enable cluster sniffing with cloud-hosted providers such as Elastic Cloud or Amazon OpenSearch Service.')).toBeInTheDocument();
    });

    test('should not show warning when sniff is disabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: '',
                ClientCert: '',
                ClientKey: '',
                Username: '',
                Password: '',
                Sniff: false,
                EnableIndexing: true,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );
        expect(screen.queryByText('Do not enable cluster sniffing with cloud-hosted providers such as Elastic Cloud or Amazon OpenSearch Service.')).not.toBeInTheDocument();
    });

    test('should maintain save disable until is tested', async () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'test',
                Backend: '',
                SkipTLSVerification: false,
                CA: '',
                ClientCert: '',
                ClientKey: '',
                Username: 'test',
                Password: 'test',
                Sniff: false,
                EnableIndexing: false,
                EnableSearching: false,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };
        renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );

        // Save button should be disabled initially (no changes)
        expect(screen.getByTestId('saveSetting')).toBeDisabled();

        // Enable indexing by clicking the true radio for enableIndexing
        const enableIndexingTrue = screen.getByTestId('enableIndexingtrue');
        await userEvent.click(enableIndexingTrue);

        // Save button should still be disabled because config hasn't been tested
        expect(screen.getByTestId('saveSetting')).toBeDisabled();

        // Click Test Connection button to test config
        const testButton = screen.getByText('Test Connection');
        await userEvent.click(testButton);

        // After successful test, save button should be enabled
        expect(screen.getByTestId('saveSetting')).not.toBeDisabled();
    });

    test('disables connection settings for non-system-admins while keeping non-connection settings enabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'https://es.example.com:9200',
                Backend: 'elasticsearch',
                SkipTLSVerification: false,
                CA: '',
                ClientCert: '',
                ClientKey: '',
                Username: 'elastic',
                Password: 'password',
                Sniff: false,
                EnableIndexing: true,
                EnableSearching: true,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };

        renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={false}
            />,
        );

        for (const testId of [
            'backendinput',
            'connectionUrlinput',
            'cainput',
            'clientCertinput',
            'clientKeyinput',
            'skipTLSVerificationtrue',
            'usernameinput',
            'passwordinput',
            'snifftrue',
        ]) {
            expect(screen.getByTestId(testId)).toBeDisabled();
        }

        for (const testId of [
            'enableIndexingtrue',
            'ignoredPurgeIndexesinput',
            'enableSearchingtrue',
            'enableAutocompletetrue',
            'enableSearchPublicChannelsWithoutMembershiptrue',
            'enableFileIndexingtrue',
        ]) {
            expect(screen.getByTestId(testId)).toBeEnabled();
        }
    });

    test('enables connection settings for system admins when indexing is enabled', () => {
        const config = {
            ElasticsearchSettings: {
                ConnectionURL: 'https://es.example.com:9200',
                Backend: 'elasticsearch',
                SkipTLSVerification: false,
                CA: '',
                ClientCert: '',
                ClientKey: '',
                Username: 'elastic',
                Password: 'password',
                Sniff: false,
                EnableIndexing: true,
                EnableSearching: true,
                EnableAutocomplete: false,
                EnableSearchPublicChannelsWithoutMembership: false,
                EnableFileIndexing: true,
                IgnoredPurgeIndexes: '',
            },
        };

        renderWithContext(
            <ElasticSearchSettings
                config={config as AdminConfig}
                isDisabled={false}
                isCurrentUserSystemAdmin={true}
            />,
        );

        for (const testId of [
            'backendinput',
            'connectionUrlinput',
            'cainput',
            'clientCertinput',
            'clientKeyinput',
            'skipTLSVerificationtrue',
            'usernameinput',
            'passwordinput',
            'snifftrue',
        ]) {
            expect(screen.getByTestId(testId)).toBeEnabled();
        }
    });
});
