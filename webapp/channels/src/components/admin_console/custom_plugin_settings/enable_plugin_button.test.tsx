// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import {getPluginIdFromEnableSettingId, PluginEnableButton} from './enable_plugin_button';

describe('components/admin_console/custom_plugin_settings/PluginEnableButton', () => {
    it('extracts plugin IDs from escaped plugin state setting paths', () => {
        expect(getPluginIdFromEnableSettingId('PluginSettings.PluginStates.com+mattermost+calls.Enable')).toBe('com.mattermost.calls');
        expect(getPluginIdFromEnableSettingId('invalid')).toBe('');
    });

    it('enables the plugin when clicked', async () => {
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn().mockResolvedValue({data: true});
        const removePlugin = jest.fn();

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={false}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        expect(screen.getByText('Disabled')).toBeInTheDocument();
        const enableSwitch = screen.getByRole('switch', {name: 'Enable plugin'});
        expect(enableSwitch.closest('label')?.className).toMatch(/switch--size-medium/);
        await userEvent.click(enableSwitch);

        expect(enablePlugin).toHaveBeenCalledWith('com.mattermost.calls');
        expect(disablePlugin).not.toHaveBeenCalled();
        expect(screen.getByRole('switch', {name: 'Enable plugin'}).closest('.col-sm-offset-4')).toBeNull();
    });

    it('disables the plugin when clicked while enabled', async () => {
        const disablePlugin = jest.fn().mockResolvedValue({data: true});
        const enablePlugin = jest.fn();
        const removePlugin = jest.fn();

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={true}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        expect(screen.getByText('Enabled')).toBeInTheDocument();
        await userEvent.click(screen.getByRole('switch', {name: 'Disable plugin'}));

        expect(disablePlugin).toHaveBeenCalledWith('com.mattermost.calls');
        expect(enablePlugin).not.toHaveBeenCalled();
        expect(screen.getByRole('switch', {name: 'Disable plugin'})).toBeChecked();

        await userEvent.click(screen.getByRole('button', {name: 'Plugin actions'}));
        expect(screen.getByRole('menuitem', {name: 'Uninstall plugin'})).toBeInTheDocument();
        expect(screen.queryByRole('menuitem', {name: 'More about this plugin'})).not.toBeInTheDocument();
    });

    it('opens the plugin homepage from the actions menu', async () => {
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn();
        const removePlugin = jest.fn();
        const openSpy = jest.spyOn(window, 'open').mockImplementation(() => null);

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                homepageUrl='https://mattermost.com/marketplace/calls'
                value={true}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Plugin actions'}));
        const menuItems = screen.getAllByRole('menuitem');
        expect(menuItems[0]).toHaveAccessibleName('More about this plugin');
        expect(menuItems[1]).toHaveAccessibleName('Uninstall plugin');

        await userEvent.click(menuItems[0]);

        await waitFor(() => {
            expect(openSpy).toHaveBeenCalledWith('https://mattermost.com/marketplace/calls', '_blank', 'noopener,noreferrer');
        });
        openSpy.mockRestore();
    });

    it('links to the plugin logs, even for admins who cannot change the plugin', () => {
        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={true}
                logsPath='/admin_console/reporting/server_logs?field.plugin_id=com.mattermost.calls'
                value={true}
                actions={{disablePlugin: jest.fn(), enablePlugin: jest.fn(), removePlugin: jest.fn()}}
            />,
        );

        expect(screen.getByRole('link', {name: 'View logs'})).toHaveAttribute(
            'href',
            '/admin_console/reporting/server_logs?field.plugin_id=com.mattermost.calls',
        );
        expect(screen.getByRole('switch', {name: 'Disable plugin'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeDisabled();
    });

    it('asks before leaving unsaved settings for the plugin logs', async () => {
        const {store} = renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                logsPath='/admin_console/reporting/server_logs?field.plugin_id=com.mattermost.calls'
                saveNeeded='config'
                value={true}
                actions={{disablePlugin: jest.fn(), enablePlugin: jest.fn(), removePlugin: jest.fn()}}
            />,
            {views: {admin: {navigationBlock: {blocked: true}}}},
        );
        const pathname = window.location.pathname;

        await userEvent.click(screen.getByRole('link', {name: 'View logs'}));

        expect(window.location.pathname).toBe(pathname);
        expect(store.getState().views.admin.navigationBlock.showNavigationPrompt).toBe(true);
    });

    it('leaves out the logs link without access to the logs', () => {
        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={true}
                actions={{disablePlugin: jest.fn(), enablePlugin: jest.fn(), removePlugin: jest.fn()}}
            />,
        );

        expect(screen.queryByRole('link', {name: 'View logs'})).not.toBeInTheDocument();
    });

    it('shows a loading state while enabling', async () => {
        let resolveEnable: (value: {data: true}) => void = () => {};
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn(
            () =>
                new Promise<{data: true}>((resolve) => {
                    resolveEnable = resolve;
                }),
        );
        const removePlugin = jest.fn();

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={false}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        await userEvent.click(screen.getByRole('switch', {name: 'Enable plugin'}));

        expect(screen.getByText('Enabling')).toBeInTheDocument();
        expect(screen.getByTestId('loadingSpinner')).toBeInTheDocument();
        expect(screen.getByRole('switch', {name: 'Enable plugin'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeDisabled();
        expect(screen.queryByText('Enabled')).not.toBeInTheDocument();

        resolveEnable({data: true});

        await waitFor(() => {
            expect(screen.queryByText('Enabling')).not.toBeInTheDocument();
        });
        expect(screen.getByRole('switch', {name: 'Enable plugin'})).toBeEnabled();
        expect(screen.getByText('Disabled')).toBeInTheDocument();
    });

    it('shows an error when enabling fails', async () => {
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn().mockResolvedValue({error: {message: 'Unable to enable plugin'}});
        const removePlugin = jest.fn();

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={false}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        await userEvent.click(screen.getByRole('switch', {name: 'Enable plugin'}));

        await waitFor(() => {
            expect(screen.getByText('Unable to enable plugin')).toBeInTheDocument();
        });
    });

    it('blocks plugin actions when there are unsaved setting changes', async () => {
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn();
        const removePlugin = jest.fn();

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                saveNeeded='config'
                value={false}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        await userEvent.click(screen.getByRole('switch', {name: 'Enable plugin'}));

        expect(screen.getByText('Please save unsaved changes first')).toBeInTheDocument();
        expect(enablePlugin).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Plugin actions'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Uninstall plugin'}));

        expect(screen.getByText('Please save unsaved changes first')).toBeInTheDocument();
        expect(screen.queryByText('Remove plugin?')).not.toBeInTheDocument();
        expect(removePlugin).not.toHaveBeenCalled();
    });

    it('confirms before uninstalling the plugin', async () => {
        const disablePlugin = jest.fn();
        const enablePlugin = jest.fn();
        const removePlugin = jest.fn().mockResolvedValue({data: true});

        renderWithContext(
            <PluginEnableButton
                id='PluginSettings.PluginStates.com+mattermost+calls.Enable'
                disabled={false}
                value={false}
                actions={{disablePlugin, enablePlugin, removePlugin}}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Plugin actions'}));
        await userEvent.click(screen.getByRole('menuitem', {name: 'Uninstall plugin'}));

        expect(await screen.findByText('Remove plugin?')).toBeInTheDocument();
        expect(screen.getByText('Are you sure you would like to remove the plugin?')).toBeInTheDocument();
        expect(removePlugin).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Remove'}));

        expect(removePlugin).toHaveBeenCalledWith('com.mattermost.calls');
    });
});
