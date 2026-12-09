// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {IntlShape, MessageDescriptor} from 'react-intl';

import {samplePlugin1, samplePlugin2, samplePlugin3, samplePlugin4} from 'tests/helpers/admin_console_plugin_index_sample_pluings';

import {getPluginEntries} from './admin_console_plugin_index';

const intl = {
    formatMessage: (descriptor: MessageDescriptor) => descriptor.defaultMessage,
} as IntlShape;

describe('AdminConsolePluginsIndex.getPluginEntries', () => {
    it('should return an empty map in case of plugins is undefined', () => {
        const entries = getPluginEntries(undefined, intl);
        expect(entries).toEqual({});
    });

    it('should return an empty map in case of plugins is undefined', () => {
        const entries = getPluginEntries(undefined, intl);
        expect(entries).toEqual({});
    });

    it('should return an empty map in case of plugins is empty', () => {
        const entries = getPluginEntries({}, intl);
        expect(entries).toEqual({});
    });

    it('should return map with the text extracted from plugins', () => {
        const entries = getPluginEntries({[samplePlugin1.id]: samplePlugin1}, intl);
        expect(entries).toHaveProperty('plugin_mattermost-autolink');
    });

    it('should return map with the text extracted from plugins', () => {
        const entries = getPluginEntries({[samplePlugin1.id]: samplePlugin1, [samplePlugin2.id]: samplePlugin2}, intl);
        expect(entries).toHaveProperty('plugin_mattermost-autolink');
        expect(entries).toHaveProperty('plugin_Some-random-plugin');
    });

    it('should not return the markdown link texts', () => {
        const entries = getPluginEntries({[samplePlugin3.id]: samplePlugin3}, intl);
        expect(entries).toHaveProperty('plugin_plugin-with-markdown');
        expect(entries['plugin_plugin-with-markdown']).toContain('click here');
        expect(entries['plugin_plugin-with-markdown']).toContain('Markdown plugin label');
        expect(entries['plugin_plugin-with-markdown']).not.toContain('localhost');
    });

    it('should extract the text from label field', () => {
        const entries = getPluginEntries({[samplePlugin3.id]: samplePlugin3}, intl);
        expect(entries).toHaveProperty('plugin_plugin-with-markdown');
        expect(entries['plugin_plugin-with-markdown']).toContain('Markdown plugin label');
    });

    it('should index plugin action settings', () => {
        const entries = getPluginEntries({[samplePlugin3.id]: samplePlugin3}, intl);
        expect(entries).toHaveProperty('plugin_plugin-with-markdown');
        expect(entries['plugin_plugin-with-markdown']).toContain('Enable plugin');
        expect(entries['plugin_plugin-with-markdown']).toContain('Disable plugin');
        expect(entries['plugin_plugin-with-markdown']).toContain('Uninstall plugin');
        expect(entries['plugin_plugin-with-markdown']).toContain('Enabled');
        expect(entries['plugin_plugin-with-markdown']).toContain('Disabled');
        expect(entries['plugin_plugin-with-markdown']).toContain('PluginSettings.PluginStates.plugin-with-markdown.Enable');
    });

    it('should index plugin action settings even if other settings are not present', () => {
        const entries = getPluginEntries({[samplePlugin4.id]: samplePlugin4}, intl);
        expect(entries).toHaveProperty('plugin_plugin-without-settings');
        expect(entries['plugin_plugin-without-settings']).toContain('Enable plugin');
        expect(entries['plugin_plugin-without-settings']).toContain('Disable plugin');
        expect(entries['plugin_plugin-without-settings']).toContain('Uninstall plugin');
        expect(entries['plugin_plugin-without-settings']).toContain('Enabled');
        expect(entries['plugin_plugin-without-settings']).toContain('Disabled');
        expect(entries['plugin_plugin-without-settings']).toContain('PluginSettings.PluginStates.plugin-without-settings.Enable');
    });

    it('should index More about this plugin when the plugin has a homepage URL', () => {
        const pluginWithHomepage = {
            ...samplePlugin4,
            homepage_url: 'https://mattermost.com/marketplace/demo',
        };
        const entries = getPluginEntries({[pluginWithHomepage.id]: pluginWithHomepage}, intl);
        expect(entries[`plugin_${pluginWithHomepage.id}`]).toContain('More about this plugin');
    });

    it('should not index More about this plugin when there is no homepage URL', () => {
        const entries = getPluginEntries({[samplePlugin4.id]: samplePlugin4}, intl);
        expect(entries[`plugin_${samplePlugin4.id}`]).not.toContain('More about this plugin');
    });

    it('should index plugin section content and nested settings', () => {
        const plugin = {
            ...samplePlugin4,
            settings_schema: {
                ...samplePlugin4.settings_schema,
                sections: [
                    {
                        key: 'connection',
                        title: 'Connection Settings',
                        subtitle: 'Configure the service connection',
                        header: 'Read the [connection guide](https://example.com/header)',
                        footer: 'Restart after [saving](https://example.com/footer)',
                        settings: [
                            {
                                key: 'ServiceURL',
                                display_name: 'Service URL',
                                type: 'text',
                                help_text: 'Address of the [external service](https://example.com/service)',
                                placeholder: '',
                                default: '',
                            },
                        ],
                    },
                ],
            },
        };

        const entries = getPluginEntries({[plugin.id]: plugin}, intl)[`plugin_${plugin.id}`];

        expect(entries).toEqual(
            expect.arrayContaining([
                'connection',
                'Connection Settings',
                'Configure the service connection',
                'Read the connection guide',
                'Restart after saving',
                'ServiceURL',
                'Service URL',
                'Address of the external service',
            ]),
        );
        expect(entries.join(' ')).not.toContain('https://example.com');
    });
});
