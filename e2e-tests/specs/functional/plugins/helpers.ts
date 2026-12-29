// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

/** Plugin bundles the plugin specs install. */
export const demoPlugin = {
    id: 'com.mattermost.demo-plugin',
    version: '0.11.0',
    url: 'https://github.com/mattermost/mattermost-plugin-demo/releases/download/v0.11.0/mattermost-plugin-demo-v0.11.0.tar.gz',
    filename: 'mattermost-plugin-demo-v0.11.0.tar.gz',
};

export const demoPluginOld = {
    id: 'com.mattermost.demo-plugin',
    version: '0.8.0',
    url: 'https://github.com/mattermost/mattermost-plugin-demo/releases/download/v0.8.0/com.mattermost.demo-plugin-0.8.0.tar.gz',
    filename: 'com.mattermost.demo-plugin-0.8.0.tar.gz',
};

export const githubPlugin = {
    id: 'github',
    version: '2.0.1',
    url: 'https://github.com/mattermost/mattermost-plugin-github/releases/download/v2.0.1/github-2.0.1.tar.gz',
};

export const githubPluginOld = {
    id: 'github',
    version: '1.0.0',
    url: 'https://github.com/mattermost/mattermost-plugin-github/releases/download/v1.0.0/github-1.0.0.tar.gz',
};

export const gitlabPlugin = {
    id: 'com.github.manland.mattermost-plugin-gitlab',
    version: '1.3.0',
    url: 'https://github.com/mattermost/mattermost-plugin-gitlab/releases/download/v1.3.0/com.github.manland.mattermost-plugin-gitlab-1.3.0.tar.gz',
    filename: 'com.github.manland.mattermost-plugin-gitlab-1.3.0.tar.gz',
};

export const testPlugin = {
    id: 'com.mattermost.test-plugin',
    version: '0.1.0',
    url: 'https://github.com/mattermost/mattermost-plugin-test/releases/download/v0.1.0/com.mattermost.test-plugin-0.1.0.tar.gz',
};

export function pluginEnableToggleTestId(pluginId: string) {
    return `PluginSettings.PluginStates.${pluginId.replace(/\./g, '+')}.Enable-button`;
}

/** The Compass switch input is not the hit target; clicks go through the `<label for>` that wraps its track. */
export function pluginEnableToggleLabel(page: Page, pluginId: string) {
    return page.locator(`label[for="PluginSettings.PluginStates.${pluginId.replace(/\./g, '+')}.Enable"]`);
}

export function pluginSettingInputTestId(pluginId: string, settingKey: string) {
    return `PluginSettings.Plugins.${pluginId.replace(/\./g, '+')}.${settingKey}input`;
}
