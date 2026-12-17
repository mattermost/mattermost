// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

const metricsSchema = AdminDefinition.environment.subsections.metrics.schema as AdminDefinitionSubSectionSchema;

const config = {
    MetricsSettings: {
        Enable: true,
        EnableClientMetrics: true,
        ClientSideUserIds: [],
        ListenAddress: ':8067',
    },
} as unknown as Partial<AdminConfig>;

const consoleAccess = {
    read: {[RESOURCE_KEYS.ENVIRONMENT.PERFORMANCE_MONITORING]: true},
    write: {[RESOURCE_KEYS.ENVIRONMENT.PERFORMANCE_MONITORING]: true},
} as unknown as ConsoleAccess;

describe('AdminDefinition - Performance Monitoring', () => {
    const renderPage = (license: ClientLicense) => renderWithContext(
        <SchemaAdminSettings
            cloud={{} as CloudState}
            config={config}
            environmentConfig={{}}
            consoleAccess={consoleAccess}
            editRole={jest.fn()}
            enterpriseReady={true}
            isCurrentUserSystemAdmin={true}
            isDisabled={false}
            license={license}
            roles={{}}
            setNavigationBlocked={jest.fn()}
            schema={metricsSchema}
            patchConfig={jest.fn()}
        />,
    );

    const expectServerSettingsEditable = () => {
        expect(screen.getByTestId('MetricsSettings.Enabletrue')).toBeEnabled();
        expect(screen.getByRole('textbox', {name: /^Listen Address:/})).toBeEnabled();
    };

    test.each([
        ['an unlicensed server', {IsLicensed: 'false'}],
        ['a license without the Metrics feature', {IsLicensed: 'true', SkuShortName: 'professional', Metrics: 'false'}],
    ])('replaces client metrics settings with an Enterprise discovery card on %s', (_, license) => {
        renderPage(license);

        expectServerSettingsEditable();
        expect(screen.queryByText('Enable Client Performance Monitoring:')).not.toBeInTheDocument();
        expect(screen.queryByText('Client side user ids:')).not.toBeInTheDocument();

        expect(screen.getByRole('heading', {name: 'Monitor web and desktop app performance'})).toBeInTheDocument();
        expect(screen.getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Contact sales'})).toBeInTheDocument();
    });

    test('shows client metrics settings with an Enterprise badge when the license includes Metrics', () => {
        renderPage({IsLicensed: 'true', SkuShortName: 'enterprise', Metrics: 'true'});

        expectServerSettingsEditable();
        expect(screen.getByText('Client Performance Monitoring')).toBeInTheDocument();
        expect(screen.getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.getByTestId('MetricsSettings.EnableClientMetricstrue')).toBeEnabled();
        expect(screen.queryByText('Monitor web and desktop app performance')).not.toBeInTheDocument();
    });

    test('lists Enable Performance Monitoring, then Listen Address, then the client metrics section', () => {
        const {container} = renderPage({IsLicensed: 'true', SkuShortName: 'enterprise', Metrics: 'true'});

        const text = container.textContent ?? '';
        const enableIndex = text.indexOf('Enable Performance Monitoring:');
        const listenIndex = text.indexOf('Listen Address:');
        const clientIndex = text.indexOf('Enable Client Performance Monitoring:');

        expect(enableIndex).toBeGreaterThanOrEqual(0);
        expect(listenIndex).toBeGreaterThan(enableIndex);
        expect(clientIndex).toBeGreaterThan(listenIndex);
    });

    test('disables Listen Address when performance monitoring is turned off', async () => {
        renderPage({IsLicensed: 'false'});

        const listenAddress = screen.getByRole('textbox', {name: /^Listen Address:/});
        expect(listenAddress).toBeEnabled();

        await userEvent.click(screen.getByTestId('MetricsSettings.Enablefalse'));

        expect(listenAddress).toBeDisabled();
    });
});
