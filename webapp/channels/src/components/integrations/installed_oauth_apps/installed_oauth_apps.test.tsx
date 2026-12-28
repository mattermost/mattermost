// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import type {OAuthApp} from '@mattermost/types/integrations';

import InstalledOAuthApps from 'components/integrations/installed_oauth_apps/installed_oauth_apps';

import {renderWithContext, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

jest.mock('components/integrations/delete_integration_link', () => {
    const React = require('react');
    return {
        __esModule: true,
        default: (props: {onDelete: () => void}) => React.createElement('button', {onClick: props.onDelete}, 'Delete'),
    };
});

describe('components/integrations/InstalledOAuthApps', () => {
    const oauthApps = {
        facxd9wpzpbpfp8pad78xj75pr: {
            id: 'facxd9wpzpbpfp8pad78xj75pr',
            name: 'firstApp',
            client_secret: '88cxd9wpzpbpfp8pad78xj75pr',
            create_at: 1501365458934,
            creator_id: '88oybd1dwfdoxpkpw1h5kpbyco',
            description: 'testing',
            homepage: 'https://test.com',
            icon_url: 'https://test.com/icon',
            is_trusted: false,
            update_at: 1501365458934,
            callback_urls: ['https://test.com/callback'],
        },
        fzcxd9wpzpbpfp8pad78xj75pr: {
            id: 'fzcxd9wpzpbpfp8pad78xj75pr',
            name: 'secondApp',
            client_secret: 'decxd9wpzpbpfp8pad78xj75pr',
            create_at: 1501365459984,
            creator_id: '88oybd2dwfdoxpkpw1h5kpbyco',
            description: 'testing2',
            homepage: 'https://test2.com',
            icon_url: 'https://test2.com/icon',
            is_trusted: true,
            update_at: 1501365479988,
            callback_urls: ['https://test2.com/callback', 'https://test2.com/callback2'],
        },
    };

    const initialState = {
        entities: {
            general: {
                config: {},
            },
            users: {
                currentUserId: 'currentUserId',
                profiles: {},
            },
        },
    };

    const baseProps = {
        team: TestHelper.getTeamMock({
            name: 'test',
        }),
        oauthApps,
        canManageOauth: true,
        actions: {
            loadOAuthAppsAndProfiles: jest.fn().mockResolvedValue({}),
            regenOAuthAppSecret: jest.fn(),
            deleteOAuthApp: jest.fn(),
        },
        enableOAuthServiceProvider: true,
        appsOAuthAppIDs: [] as string[],
    };

    test('should render', async () => {
        renderWithContext(
            <InstalledOAuthApps {...baseProps}/>,
            initialState,
        );

        // Wait for loading to complete
        await screen.findByText('firstApp');

        // Both apps should be rendered
        expect(screen.getByText('firstApp')).toBeInTheDocument();
        expect(screen.getByText('secondApp')).toBeInTheDocument();

        // Should have add link and add text when canManageOauth is true
        expect(screen.getByText('Add OAuth 2.0 Application')).toBeInTheDocument();

        // Filter by typing in search input
        const searchInput = screen.getByPlaceholderText('Search OAuth 2.0 Applications');
        await userEvent.type(searchInput, 'first');
        expect(screen.getByText('firstApp')).toBeInTheDocument();
        expect(screen.queryByText('secondApp')).not.toBeInTheDocument();

        // Clear and type non-matching filter
        await userEvent.clear(searchInput);
        await userEvent.type(searchInput, 'ZZZ');
        expect(screen.queryByText('firstApp')).not.toBeInTheDocument();
        expect(screen.queryByText('secondApp')).not.toBeInTheDocument();

        // Clear filter to show all apps again
        await userEvent.clear(searchInput);
        expect(screen.getByText('firstApp')).toBeInTheDocument();
        expect(screen.getByText('secondApp')).toBeInTheDocument();

        // Re-render with canManageOauth=false, add link should not be present
        const {container: container2} = renderWithContext(
            <InstalledOAuthApps
                {...baseProps}
                canManageOauth={false}
            />,
            initialState,
        );

        await screen.findAllByText('firstApp');
        expect(container2.querySelector('#addOauthApp')).not.toBeInTheDocument();
    });

    test('should render for Apps', async () => {
        const props = {
            ...baseProps,
            appsOAuthAppIDs: ['fzcxd9wpzpbpfp8pad78xj75pr'],
        };

        renderWithContext(
            <InstalledOAuthApps {...props}/>,
            initialState,
        );

        // Wait for loading to complete
        await screen.findByText('firstApp');

        // The app managed by Apps Framework should show managed text
        expect(screen.getByText('Managed by Apps Framework')).toBeInTheDocument();
    });

    test('should props.deleteOAuthApp on deleteOAuthApp', async () => {
        const deleteOAuthApp = jest.fn();
        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                deleteOAuthApp,
            },
        };

        renderWithContext(
            <InstalledOAuthApps {...props}/>,
            initialState,
        );

        // Wait for loading to complete
        await screen.findByText('firstApp');

        // Click the first Delete button (mocked DeleteIntegrationLink)
        const deleteButtons = screen.getAllByRole('button', {name: 'Delete'});
        await userEvent.click(deleteButtons[0]);

        expect(deleteOAuthApp).toHaveBeenCalled();
        expect(deleteOAuthApp).toHaveBeenCalledWith(oauthApps.facxd9wpzpbpfp8pad78xj75pr.id);
    });

    test('shows only the error, not the empty state, when nothing could be loaded', async () => {
        renderWithContext(
            <InstalledOAuthApps
                {...baseProps}
                oauthApps={{}}
                actions={{...baseProps.actions, loadOAuthAppsAndProfiles: jest.fn().mockResolvedValue({error: {message: 'failed'}})}}
            />,
            initialState,
        );

        expect(await screen.findByText('OAuth 2.0 applications could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        expect(screen.queryByText('No OAuth 2.0 Applications found')).not.toBeInTheDocument();
    });

    test('shows the empty state when there are no OAuth apps', async () => {
        renderWithContext(
            <InstalledOAuthApps
                {...baseProps}
                oauthApps={{}}
                actions={{...baseProps.actions, loadOAuthAppsAndProfiles: jest.fn().mockResolvedValue({data: []})}}
            />,
            initialState,
        );

        expect(await screen.findByText('No OAuth 2.0 Applications found')).toBeInTheDocument();
    });

    describe('with more than 100 apps', () => {
        const makeApps = (count: number) => Array.from({length: count}, (_, i) => ({
            ...oauthApps.facxd9wpzpbpfp8pad78xj75pr,
            id: `app${i + 1}`,
            name: `OAuth App ${String(i + 1).padStart(3, '0')}`,
        }));

        // Serves the apps the way the server does, at most perPage at a time.
        const serverPages = (apps: OAuthApp[], failPages: number[] = []) => jest.fn(async (page: number, perPage: number) => {
            if (failPages.includes(page)) {
                return {error: {message: 'failed'}};
            }
            return {data: apps.slice(page * perPage, (page + 1) * perPage)};
        });

        const renderPage = (apps: OAuthApp[], loadOAuthAppsAndProfiles: ReturnType<typeof serverPages>) => renderWithContext(
            <InstalledOAuthApps
                {...baseProps}
                oauthApps={Object.fromEntries(apps.map((app) => [app.id, app]))}
                actions={{...baseProps.actions, loadOAuthAppsAndProfiles}}
            />,
            initialState,
        );

        test('shows all 101 apps, 50 at a time', async () => {
            const apps = makeApps(101);
            const load = serverPages(apps);
            renderPage(apps, load);

            expect(await screen.findByText('1 - 50 of 101')).toBeInTheDocument();
            expect(load.mock.calls.map(([page, perPage]) => [page, perPage])).toEqual([[0, 200]]);
            expect(screen.getByText('OAuth App 001')).toBeInTheDocument();
            expect(screen.getByText('OAuth App 050')).toBeInTheDocument();
            expect(screen.queryByText('OAuth App 051')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Previous page'})).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));

            expect(screen.getByText('101 - 101 of 101')).toBeInTheDocument();
            expect(screen.getByText('OAuth App 101')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeDisabled();
        });

        test('loads every server page when there are more than 200 apps', async () => {
            const apps = makeApps(201);
            const load = serverPages(apps);
            renderPage(apps, load);

            expect(await screen.findByText('1 - 50 of 201')).toBeInTheDocument();
            expect(load.mock.calls.map(([page, perPage]) => [page, perPage])).toEqual([[0, 200], [1, 200]]);
        });

        test('search finds an app on a later page and starts again at page 1', async () => {
            const apps = makeApps(101);
            renderPage(apps, serverPages(apps));
            await screen.findByText('1 - 50 of 101');

            await userEvent.click(screen.getByRole('button', {name: 'Next page'}));
            expect(screen.getByText('51 - 100 of 101')).toBeInTheDocument();

            await userEvent.type(screen.getByPlaceholderText('Search OAuth 2.0 Applications'), 'app 10');

            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
            expect(screen.getByText('OAuth App 100')).toBeInTheDocument();
            expect(screen.getByText('OAuth App 101')).toBeInTheDocument();
        });

        test('warns that the list may be incomplete when a later page fails', async () => {
            const apps = makeApps(201);
            renderPage(apps, serverPages(apps, [1]));

            expect(await screen.findByText('Some OAuth 2.0 applications could not be loaded, so this list may be incomplete. Refresh the page to try again.')).toBeInTheDocument();
        });

        test('shows an error when the first page fails', async () => {
            const apps = makeApps(101);
            renderPage(apps, serverPages(apps, [0]));

            expect(await screen.findByText('OAuth 2.0 applications could not be loaded. Refresh the page to try again.')).toBeInTheDocument();
        });
    });
});
