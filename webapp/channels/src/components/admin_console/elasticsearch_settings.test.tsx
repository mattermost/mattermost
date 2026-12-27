// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import ElasticSearchSettings from 'components/admin_console/elasticsearch_settings';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

jest.mock('actions/admin_actions', () => {
    return {
        elasticsearchPurgeIndexes: jest.fn(),
        rebuildChannelsIndex: jest.fn(),
        elasticsearchTest: (config: AdminConfig, success: () => void) => success(),
        ping: () => () => Promise.resolve({ActiveSearchBackend: 'database'}),
    };
});

const elasticsearchLicense = {IsLicensed: 'true', Elasticsearch: 'true'} as ClientLicense;
const licenseWithoutElasticsearch = {IsLicensed: 'true', Elasticsearch: 'false'} as ClientLicense;
const cloudLicense = {IsLicensed: 'true', Elasticsearch: 'true', Cloud: 'true'} as ClientLicense;

const sniffWarning = 'Do not enable cluster sniffing with cloud-hosted providers such as Elastic Cloud or Amazon OpenSearch Service.';

function makeConfig(elasticsearchSettings: Partial<AdminConfig['ElasticsearchSettings']> = {}) {
    return {
        SqlSettings: {
            DisableDatabaseSearch: false,
        },
        ElasticsearchSettings: {
            ConnectionURL: 'test',
            Backend: 'elasticsearch',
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
            ...elasticsearchSettings,
        },
    } as AdminConfig;
}

async function renderSettings(props: Partial<React.ComponentProps<typeof ElasticSearchSettings>> = {}) {
    const patchConfig = jest.fn((config) => Promise.resolve({data: config}));
    renderWithContext(
        <ElasticSearchSettings
            config={makeConfig()}
            license={elasticsearchLicense}
            isDisabled={false}
            isCurrentUserSystemAdmin={true}
            patchConfig={patchConfig as unknown as React.ComponentProps<typeof ElasticSearchSettings>['patchConfig']}
            {...props}
        />,
    );
    await waitFor(() => expect(screen.getByLabelText('Active search backend:')).toHaveValue('database'));
    return patchConfig;
}

describe('components/ElasticSearchSettings', () => {
    test('should show warning when sniff is enabled', async () => {
        await renderSettings({config: makeConfig({Sniff: true})});
        expect(screen.getByText(sniffWarning)).toBeInTheDocument();
    });

    test('should not show warning when sniff is disabled', async () => {
        await renderSettings({config: makeConfig({Sniff: false})});
        expect(screen.queryByText(sniffWarning)).not.toBeInTheDocument();
    });

    test('should maintain save disable until is tested', async () => {
        await renderSettings({config: makeConfig({EnableIndexing: false, Username: 'test', Password: 'test'})});

        expect(screen.getByTestId('saveSetting')).toBeDisabled();

        await userEvent.click(screen.getByTestId('enableIndexingtrue'));

        // Save stays disabled because the config hasn't been tested
        expect(screen.getByTestId('saveSetting')).toBeDisabled();

        await userEvent.click(screen.getByText('Test Connection'));

        expect(screen.getByTestId('saveSetting')).not.toBeDisabled();
    });

    test('disables connection settings for non-system-admins while keeping non-connection settings enabled', async () => {
        await renderSettings({
            config: makeConfig({ConnectionURL: 'https://es.example.com:9200', Username: 'elastic', Password: 'password', EnableSearching: true}),
            isCurrentUserSystemAdmin: false,
        });

        for (const testId of [
            'backenddropdown',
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
            'disableDatabaseSearchtrue',
        ]) {
            expect(screen.getByTestId(testId)).toBeEnabled();
        }
    });

    test('enables connection settings for system admins when indexing is enabled', async () => {
        await renderSettings({
            config: makeConfig({ConnectionURL: 'https://es.example.com:9200', Username: 'elastic', Password: 'password', EnableSearching: true}),
        });

        for (const testId of [
            'backenddropdown',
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

    test('offers Elasticsearch and OpenSearch as the backend type and saves the chosen one before indexing is enabled', async () => {
        const patchConfig = await renderSettings({config: makeConfig({EnableIndexing: false})});

        const backend = screen.getByTestId('backenddropdown');
        expect(screen.getAllByRole('option').map((option) => [option.getAttribute('value'), option.textContent])).toEqual([
            ['elasticsearch', 'Elasticsearch'],
            ['opensearch', 'OpenSearch'],
        ]);
        expect(backend).toHaveValue('elasticsearch');
        expect(backend).toBeEnabled();
        expect(screen.getByTestId('connectionUrlinput')).toBeDisabled();

        await userEvent.selectOptions(backend, 'opensearch');

        // The connection test runs with the backend the server started with, so a backend change alone needs no test.
        expect(screen.getByTestId('saveSetting')).toBeEnabled();
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(patchConfig).toHaveBeenCalledWith(expect.objectContaining({
            ElasticsearchSettings: expect.objectContaining({Backend: 'opensearch'}),
        }));
    });

    test('shows the active search backend and saves Disable database search', async () => {
        const patchConfig = await renderSettings();

        expect(screen.getByTestId('databaseSearchSection')).toBeInTheDocument();
        expect(screen.getByLabelText('Active search backend:')).toHaveValue('database');

        await userEvent.click(screen.getByTestId('disableDatabaseSearchtrue'));

        // Database search doesn't affect the search server indexes, so the index actions stay available.
        expect(screen.getByRole('button', {name: 'Purge Indexes'})).toBeEnabled();

        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(patchConfig).toHaveBeenCalledWith(expect.objectContaining({
            SqlSettings: expect.objectContaining({DisableDatabaseSearch: true}),
        }));
    });

    test('without the Elasticsearch license, shows database search and the feature discovery panel instead of the search server settings', async () => {
        const patchConfig = await renderSettings({license: licenseWithoutElasticsearch});

        expect(screen.getByTestId('databaseSearchSection')).toBeInTheDocument();
        expect(screen.queryByTestId('externalSearchSection')).not.toBeInTheDocument();
        expect(screen.queryByTestId('backenddropdown')).not.toBeInTheDocument();
        expect(screen.getByText('Keep search fast at scale with Elasticsearch or OpenSearch')).toBeInTheDocument();
        expect(screen.getByText('Enterprise')).toBeInTheDocument();

        await userEvent.click(screen.getByTestId('disableDatabaseSearchtrue'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(patchConfig).toHaveBeenCalledWith(expect.objectContaining({
            SqlSettings: expect.objectContaining({DisableDatabaseSearch: true}),
        }));
    });

    test('hides Disable database search on Cloud and does not save it', async () => {
        // Cloud strips the cloud-restrictable setting from the config it returns.
        const config = {...makeConfig({EnableIndexing: false}), SqlSettings: {}} as AdminConfig;
        const patchConfig = await renderSettings({license: cloudLicense, config});

        expect(screen.getByLabelText('Active search backend:')).toBeInTheDocument();
        expect(screen.queryByTestId('disableDatabaseSearchtrue')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('enableIndexingtrue'));
        await userEvent.click(screen.getByText('Test Connection'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(patchConfig).toHaveBeenCalledTimes(1);
        expect(patchConfig.mock.calls[0][0].SqlSettings).not.toHaveProperty('DisableDatabaseSearch');
    });
});
