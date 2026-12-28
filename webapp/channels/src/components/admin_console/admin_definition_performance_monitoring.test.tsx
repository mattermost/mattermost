// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen, userEvent, within} from 'tests/react_testing_utils';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

const metricsSchema = AdminDefinition.environment.subsections.metrics.schema as AdminDefinitionSubSectionSchema;

const consoleAccess = {
    read: {[RESOURCE_KEYS.ENVIRONMENT.PERFORMANCE_MONITORING]: true},
    write: {[RESOURCE_KEYS.ENVIRONMENT.PERFORMANCE_MONITORING]: true},
} as unknown as ConsoleAccess;

const unlicensed = {IsLicensed: 'false'} as ClientLicense;
const professionalLicense = {IsLicensed: 'true', SkuShortName: 'professional', Metrics: 'false'} as ClientLicense;
const enterpriseLicense = {IsLicensed: 'true', SkuShortName: 'enterprise', Metrics: 'true'} as ClientLicense;

const discoveryTitle = 'Monitor web and desktop app performance with Mattermost Enterprise';

describe('AdminDefinition - Performance Monitoring', () => {
    const renderPage = (license: ClientLicense, enable = true) => renderWithContext(
        <SchemaAdminSettings
            cloud={{} as CloudState}
            config={{
                MetricsSettings: {
                    Enable: enable,
                    EnableClientMetrics: true,
                    ClientSideUserIds: [],
                    ListenAddress: ':8067',
                },
            } as unknown as Partial<AdminConfig>}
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

    test.each([
        ['without a license', unlicensed],
        ['with a license that lacks the Metrics feature', professionalLicense],
    ])('replaces the client metrics settings with an Enterprise feature discovery card %s', (_, license) => {
        renderPage(license);

        expect(screen.getByTestId('MetricsSettings.Enabletrue')).toBeEnabled();
        expect(screen.getByRole('textbox', {name: /^Listen Address:/})).toBeEnabled();

        expect(screen.queryByText('Client Performance Monitoring')).not.toBeInTheDocument();
        expect(screen.queryByTestId('MetricsSettings.EnableClientMetricstrue')).not.toBeInTheDocument();
        expect(screen.queryByText('Client side user ids:')).not.toBeInTheDocument();

        const card = screen.getByTestId('MetricsSettings.ClientPerformanceMonitoringDiscovery');
        expect(card).toHaveTextContent(discoveryTitle);
        expect(card).toHaveTextContent('Prometheus and Grafana');
        expect(within(card).getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.queryByLabelText('Requires Enterprise Advanced license')).not.toBeInTheDocument();
    });

    test('shows the client metrics section with an Enterprise badge when the license includes the Metrics feature', () => {
        renderPage(enterpriseLicense);

        const section = screen.getByTestId('MetricsSettings.ClientPerformanceMonitoring');
        expect(section).toHaveTextContent('Client Performance Monitoring');
        expect(within(section).getByLabelText('Requires Enterprise license')).toBeInTheDocument();
        expect(screen.getByTestId('MetricsSettings.EnableClientMetricstrue')).toBeEnabled();
        expect(screen.getByText('Client side user ids:')).toBeInTheDocument();
        expect(screen.queryByText(discoveryTitle)).not.toBeInTheDocument();
    });

    test.each([
        ['without a license', unlicensed],
        ['with the Metrics feature', enterpriseLicense],
    ])('lists Enable Performance Monitoring, then Listen Address, then the client metrics section %s', (_, license) => {
        renderPage(license);

        const enable = screen.getByText('Enable Performance Monitoring:');
        const listenAddress = screen.getByText('Listen Address:');
        const clientSection = screen.getByTestId(license.Metrics === 'true' ? 'MetricsSettings.ClientPerformanceMonitoring' : 'MetricsSettings.ClientPerformanceMonitoringDiscovery');

        expect(enable.compareDocumentPosition(listenAddress) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        expect(listenAddress.compareDocumentPosition(clientSection) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    test('disables Listen Address until performance monitoring is turned on', async () => {
        renderPage(unlicensed, false);

        const listenAddress = screen.getByRole('textbox', {name: /^Listen Address:/});
        expect(listenAddress).toBeDisabled();

        await userEvent.click(screen.getByTestId('MetricsSettings.Enabletrue'));
        expect(listenAddress).toBeEnabled();

        await userEvent.click(screen.getByTestId('MetricsSettings.Enablefalse'));
        expect(listenAddress).toBeDisabled();
    });

    test('explains which monitoring features need a license', () => {
        renderPage(unlicensed);

        expect(screen.getByText(/Profiling and plugin metrics are available on all plans\./)).toBeInTheDocument();
        expect(screen.getByText('/metrics').tagName).toBe('CODE');
        expect(screen.getByText(/endpoint requires an Enterprise license\./)).toBeInTheDocument();
    });
});
