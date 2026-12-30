// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import DatabaseSettings from 'components/admin_console/database_settings';

import {renderWithContext, screen} from 'tests/react_testing_utils';

jest.mock('components/admin_console/database', () => () => null);

describe('components/admin_console/DatabaseSettings', () => {
    test('points to the Search page instead of showing the database search settings', () => {
        const config = {
            SqlSettings: {
                DriverName: 'postgres',
                DataSource: 'postgres://mmuser:mostest@localhost/mattermost',
                MaxIdleConns: 20,
                MaxOpenConns: 300,
                Trace: false,
                DisableDatabaseSearch: false,
                QueryTimeout: 30,
                AnalyticsQueryTimeout: 300,
                ConnMaxLifetimeMilliseconds: 3600000,
                ConnMaxIdleTimeMilliseconds: 300000,
            },
            ServiceSettings: {
                MinimumHashtagLength: 3,
            },
        } as AdminConfig;

        // DatabaseSettings reads config through OLDAdminSettings, whose props it doesn't declare.
        const props = {config, license: {IsLicensed: 'false'}, isDisabled: false} as React.ComponentProps<typeof DatabaseSettings>;
        renderWithContext(<DatabaseSettings {...props}/>);

        expect(screen.queryByTestId('disableDatabaseSearchtrue')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('Active search backend:')).not.toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Search'})).toHaveAttribute('href', '/admin_console/environment/elasticsearch');
    });
});
