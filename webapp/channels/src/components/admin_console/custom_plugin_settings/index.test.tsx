// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';
import type {match} from 'react-router-dom';

import type {CloudState} from '@mattermost/types/cloud';
import type {ExperimentalSettings, LogSettings, PluginSettings} from '@mattermost/types/config';
import type {PluginSetting} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';
import PluginState from 'mattermost-redux/constants/plugins';

import CustomPluginSettings from 'components/admin_console/custom_plugin_settings';

import {screen, renderWithContext, waitFor, act} from 'tests/react_testing_utils';

Client4.setUrl('http://localhost:8065');

jest.mock('mattermost-redux/actions/admin', () => ({
    ...jest.requireActual('mattermost-redux/actions/admin'),
    getPlugins: jest.fn(() => async () => ({data: []})),
}));

const mockGetPlugins = jest.requireMock('mattermost-redux/actions/admin').getPlugins as jest.Mock;

describe('custom plugin sections and settings', () => {
    let pluginStatusesResponse: unknown[];

    beforeAll(() => {
        nock(Client4.getBaseRoute()).persist().get('/plugins/statuses').reply(200, () => pluginStatusesResponse);
    });

    beforeEach(() => {
        pluginStatusesResponse = [];
    });

    afterAll(() => {
        nock.cleanAll();
    });

    const plugin = {
        id: 'testplugin',
        name: 'testplugin',
        description: '',
        version: '',
        active: true,
        webapp: {
            bundle_path: '/static/testplugin_bundle.js',
        },
        settings_schema: {
            header: 'This is the header',
            footer: 'This is the footer',
            settings: [],
            sections: [],
        },
    };

    const baseProps = {
        isDisabled: false,
        environmentConfig: {},
        setNavigationBlocked: jest.fn(),
        roles: {},
        cloud: {} as CloudState,
        license: {},
        editRole: jest.fn(),
        isCurrentUserSystemAdmin: false,
        enterpriseReady: false,
        match: {params: {plugin_id: 'testplugin'}} as match<{plugin_id: string}>,
        config: {
            PluginSettings: {
                Plugins: {
                    testplugin: {
                    },
                },
                PluginStates: {
                    testplugin: {
                        Enable: true,
                    },
                },
            } as unknown as PluginSettings,
        },
        consoleAccess: {
            read: {
                about: true,
                reporting: true,
                environment: true,
                site_configuration: true,
                authentication: true,
                plugins: true,
                integrations: true,
                compliance: true,
            },
            write: {
                about: true,
                reporting: true,
                environment: true,
                site_configuration: true,
                authentication: true,
                plugins: true,
                integrations: true,
                compliance: true,
            },
        },
    };

    const baseState = {
        entities: {
            admin: {
                plugins: {
                    testplugin: plugin,
                },
            },
        },
    };

    const expectPluginPageTitle = (pluginName: string, pluginId: string) => {
        expect(screen.getByTestId('admin-console-header')).toHaveTextContent(pluginName);
        expect(screen.getByTestId('plugin-metadata-id')).toHaveTextContent(pluginId);
        expect(document.querySelector('.PluginMetadataPanel__actionsPanel')).toContainElement(screen.getByTestId('plugin-metadata-id'));
        expect(screen.queryByTestId('plugin-metadata-name')).not.toBeInTheDocument();
    };

    const expectPluginActionsInMetadataPanel = () => {
        const wrapper = document.querySelector('.PluginMetadataPanel__actionsPanel');
        const toggleButton = screen.queryByRole('switch', {name: 'Enable plugin'}) || screen.getByRole('switch', {name: 'Disable plugin'});
        expect(wrapper).toContainElement(toggleButton);
        expect(wrapper).toContainElement(screen.getByRole('button', {name: 'Plugin actions'}));
    };

    it('empty sections and settings', () => {
        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            {...baseState});

        expectPluginPageTitle('testplugin', 'testplugin');
        expect(screen.getByRole('switch', {name: 'Disable plugin'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeInTheDocument();
        expectPluginActionsInMetadataPanel();
        const runningBadge = screen.getByTestId('plugin-metadata-status');
        expect(runningBadge).toHaveTextContent('Running');
        expect(runningBadge).toHaveClass('PluginMetadataPanel__statusBadge--running');
        expect(screen.getByTestId('admin-console-header')).toContainElement(runningBadge);
        expect(screen.queryByText('This is the header')).not.toBeInTheDocument();
        expect(screen.getByText('This is the footer')).toBeInTheDocument();
    });

    it('keeps failed-to-start details out of the status badge', () => {
        const error = 'unable to generate plugin checksum: no such file or directory';
        pluginStatusesResponse = [{
            plugin_id: 'testplugin',
            cluster_id: 'cluster1',
            state: PluginState.PLUGIN_STATE_FAILED_TO_START,
            error,
            name: 'testplugin',
            description: '',
            version: '',
        }];

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            {
                entities: {
                    admin: {
                        plugins: {
                            testplugin: plugin,
                        },
                        pluginStatuses: {
                            testplugin: {
                                id: 'testplugin',
                                name: 'testplugin',
                                description: '',
                                version: '',
                                active: false,
                                state: PluginState.PLUGIN_STATE_FAILED_TO_START,
                                error,
                                instances: [],
                            },
                        },
                    },
                },
            },
        );

        const badge = screen.getByTestId('plugin-metadata-status');
        expect(badge).toHaveTextContent('Failed to start');
        expect(badge).not.toHaveTextContent(error);
        expect(screen.getByTestId('admin-console-header')).toContainElement(badge);
        expect(screen.getByTestId('plugin-metadata-status-error')).toHaveTextContent(error);
        expect(document.querySelector('[class*="section-notice--type-warning"]')).toBeInTheDocument();
    });

    it('fetches plugin statuses on mount so a failed plugin shows as failed on a direct visit', async () => {
        const error = 'unable to generate plugin checksum: no such file or directory';
        pluginStatusesResponse = [{
            plugin_id: 'testplugin',
            cluster_id: 'cluster1',
            state: PluginState.PLUGIN_STATE_FAILED_TO_START,
            error,
            name: 'testplugin',
            description: '',
            version: '',
        }];

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            {
                entities: {
                    admin: {
                        plugins: {
                            testplugin: {...plugin, active: false},
                        },
                        pluginStatuses: {},
                    },
                },
            },
        );

        await waitFor(() => {
            expect(screen.getByTestId('plugin-metadata-status')).toHaveTextContent('Failed to start');
        });
        expect(screen.getByTestId('plugin-metadata-status-error')).toHaveTextContent(error);
    });

    describe('server logs', () => {
        const failedState = {
            entities: {
                admin: {
                    plugins: {
                        testplugin: plugin,
                    },
                    pluginStatuses: {
                        testplugin: {
                            id: 'testplugin',
                            name: 'testplugin',
                            description: '',
                            version: '',
                            active: false,
                            state: PluginState.PLUGIN_STATE_FAILED_TO_STAY_RUNNING,
                            instances: [],
                        },
                    },
                },
            },
        };

        const renderFailed = (canReadLogs: boolean, restrictSystemAdmin = false, fileJson = true) => renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                config={{...baseProps.config, ExperimentalSettings: {RestrictSystemAdmin: restrictSystemAdmin} as ExperimentalSettings, LogSettings: {FileJson: fileJson} as LogSettings}}
                consoleAccess={{...baseProps.consoleAccess, read: {...baseProps.consoleAccess.read, 'reporting.server_logs': canReadLogs}}}
                patchConfig={jest.fn()}
            />,
            failedState,
        );

        it('links to the logs of a failed plugin next to its enable switch', () => {
            renderFailed(true);

            expect(screen.getByRole('link', {name: 'View logs'})).toHaveAttribute('href', '/admin_console/reporting/server_logs?levels=all&node=&field.plugin_id=testplugin');
            expect(screen.getByTestId('plugin-metadata-status-error')).toHaveTextContent('Check your system logs for errors.');
        });

        it.each([
            ['without access to the server logs', false, false, true],
            ['when system admins are restricted', true, true, true],
            ['when the server only writes plain text logs', true, false, false],
        ])('leaves the logs out %s', (_, canReadLogs, restrictSystemAdmin, fileJson) => {
            renderFailed(canReadLogs, restrictSystemAdmin, fileJson);

            expect(screen.queryByRole('link', {name: 'View logs'})).not.toBeInTheDocument();
        });
    });

    it('renders top-level settings together with sections', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                settings: [{
                                    key: 'topLevelSetting',
                                    display_name: 'Top-level Setting',
                                    type: 'text' as const,
                                    help_text: 'Top-level setting help text',
                                    placeholder: '',
                                    default: '',
                                }],
                                sections: [{
                                    key: 'section1',
                                    title: 'Section 1',
                                    settings: [{
                                        key: 'sectionSetting',
                                        display_name: 'Section Setting',
                                        type: 'text' as const,
                                        help_text: 'Section setting help text',
                                        placeholder: '',
                                        default: '',
                                    }],
                                }],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByText('Top-level Setting')).toBeInTheDocument();
        expect(screen.getByText('Section 1')).toBeInTheDocument();
        expect(screen.getByText('Section Setting')).toBeInTheDocument();
    });

    it('keeps section settings editable when the enabled plugin has no footer', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                footer: '',
                                settings: [],
                                sections: [{
                                    key: 'section1',
                                    title: 'Section 1',
                                    settings: [{
                                        key: 'sectionSetting',
                                        display_name: 'Section Setting',
                                        type: 'text' as const,
                                        help_text: 'Section setting help text',
                                        placeholder: '',
                                        default: '',
                                    }],
                                }],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByTestId('PluginSettings.Plugins.testplugin.sectionsettinginput')).not.toBeDisabled();
    });

    it('keeps section settings editable when the enabled plugin has a footer', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                footer: 'This is the footer',
                                settings: [],
                                sections: [{
                                    key: 'section1',
                                    title: 'Section 1',
                                    settings: [{
                                        key: 'sectionSetting',
                                        display_name: 'Section Setting',
                                        type: 'text' as const,
                                        help_text: 'Section setting help text',
                                        placeholder: '',
                                        default: '',
                                    }],
                                }],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByTestId('PluginSettings.Plugins.testplugin.sectionsettinginput')).not.toBeDisabled();
    });

    it('keeps top-level settings editable for an enabled flat-settings plugin', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                settings: [{
                                    key: 'topLevelSetting',
                                    display_name: 'Top-level Setting',
                                    type: 'text' as const,
                                    help_text: 'Top-level setting help text',
                                    placeholder: '',
                                    default: '',
                                }],
                                sections: [],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByTestId('PluginSettings.Plugins.testplugin.toplevelsettinginput')).not.toBeDisabled();
    });

    it('renders warnings for top-level custom settings when plugin activation failed', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            active: false,
                            settings_schema: {
                                ...plugin.settings_schema,
                                settings: [
                                    {
                                        key: 'customSetting1',
                                        display_name: 'Custom Setting 1',
                                        type: 'custom' as const,
                                        help_text: '',
                                    },
                                    {
                                        key: 'customSetting2',
                                        display_name: 'Custom Setting 2',
                                        type: 'custom' as const,
                                        help_text: '',
                                    },
                                ],
                                sections: [{
                                    key: 'section1',
                                    title: 'Section 1',
                                    settings: [],
                                }],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                config={{
                    PluginSettings: {
                        PluginStates: {
                            testplugin: {
                                Enable: true,
                            },
                        },
                        Plugins: {
                            testplugin: {},
                        },
                    } as unknown as PluginSettings,
                }}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getAllByText('In order to view this setting, enable the plugin.')).toHaveLength(2);
        expect(screen.getByText('Section 1')).toBeInTheDocument();
    });

    it('renders top-level settings when sections is empty', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                settings: [{
                                    key: 'topLevelSetting',
                                    display_name: 'Top-level Setting',
                                    type: 'text' as const,
                                    help_text: 'Top-level setting help text',
                                    placeholder: '',
                                    default: '',
                                }],
                                sections: [],
                            },
                        },
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByText('Top-level Setting')).toBeInTheDocument();
    });

    it('renders plugin metadata with distinct display name and id', () => {
        const pluginId = 'com.mattermost.fl3xx';
        const pluginName = 'FL3XX';
        const namedPlugin = {
            ...plugin,
            id: pluginId,
            name: pluginName,
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                match={{params: {plugin_id: pluginId}} as match<{plugin_id: string}>}
                config={{
                    PluginSettings: {
                        Plugins: {
                            [pluginId]: {},
                        },
                    } as unknown as PluginSettings,
                }}
                patchConfig={jest.fn()}
            />,
            {
                entities: {
                    admin: {
                        plugins: {
                            [pluginId]: namedPlugin,
                        },
                    },
                },
            },
        );

        expectPluginPageTitle(pluginName, pluginId);
    });

    it('renders plugin description in the metadata panel when present', () => {
        const describedPlugin = {
            ...plugin,
            description: 'Sticky notes for channels',
        };

        renderWithContext(
            <CustomPluginSettings
                {...baseProps}
                patchConfig={jest.fn()}
            />,
            {
                entities: {
                    admin: {
                        plugins: {
                            testplugin: describedPlugin,
                        },
                    },
                },
            },
        );

        const description = screen.getByText('Sticky notes for channels');
        expect(document.querySelector('.PluginMetadataPanel__actionsPanel')).toContainElement(description);
        expect(description).toHaveClass('PluginMetadataPanel__description');
    });

    it('all custom sections with plugin disabled should show single warning', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            active: false,
                            settings_schema: {
                                ...plugin.settings_schema,
                                sections: [
                                    {
                                        key: 'section1',
                                        title: 'Custom Section 1',
                                        settings: [
                                            {
                                                key: 'customsection1numbersetting',
                                                label: 'Custom Section Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Custom Section Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                    },
                                    {
                                        key: 'section2',
                                        title: 'Custom Section 2',
                                        settings: [
                                            {
                                                key: 'customsection2numbersetting',
                                                label: 'Custom Section Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Custom Section Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                    },
                                ],
                            },
                        },
                    },
                },
            },
        };

        const props = {
            ...baseProps,
            config: {
                PluginSettings: {
                    Plugins: {
                        testplugin: {},
                    },
                    PluginStates: {
                        testplugin: {
                            Enable: false,
                        },
                    },
                } as unknown as PluginSettings,
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...props}
                patchConfig={jest.fn()}
            />,
            {...state});

        expectPluginPageTitle('testplugin', 'testplugin');
        expect(screen.getByRole('switch', {name: 'Enable plugin'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enabletrue')).not.toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enablefalse')).not.toBeInTheDocument();
        expect(screen.queryByText('Enable Plugin:')).not.toBeInTheDocument();
        expect(screen.queryByText('When true, this plugin is enabled.')).not.toBeInTheDocument();
        expect(screen.getByText('In order to view and configure plugin settings, enable the plugin.')).toBeInTheDocument();
        expect(screen.queryByText('Custom Section 1')).not.toBeInTheDocument();
        expect(screen.queryByText('Custom Section 2')).not.toBeInTheDocument();
    });

    it('all custom sections with plugin disabled and fallback enabled should render available settings', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            active: false,
                            settings_schema: {
                                ...plugin.settings_schema,
                                sections: [
                                    {
                                        key: 'section1',
                                        title: 'Custom Section 1',
                                        settings: [
                                            {
                                                key: 'customsection1numbersetting',
                                                label: 'Custom Section Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Custom Section Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: true,
                                    },
                                    {
                                        key: 'section2',
                                        title: 'Custom Section 2',
                                        settings: [
                                            {
                                                key: 'customsection2numbersetting',
                                                label: 'Custom Section Bool Setting',
                                                type: 'bool' as const,
                                                help_text: 'Custom Section Bool Setting Help Text',
                                            },
                                            {
                                                key: 'customsection2customsetting',
                                                label: 'Custom Section Custom Setting',
                                                type: 'custom' as const,
                                                help_text: 'Custom Section Custom Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: true,
                                    },
                                ],
                            },
                        },
                    },
                },
            },
        };

        const props = {
            ...baseProps,
            config: {
                PluginSettings: {
                    Plugins: {
                        testplugin: {},
                    },
                    PluginStates: {
                        testplugin: {
                            Enable: false,
                        },
                    },
                } as unknown as PluginSettings,
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...props}
                patchConfig={jest.fn()}
            />,
            {...state});

        expectPluginPageTitle('testplugin', 'testplugin');
        expect(screen.getByRole('switch', {name: 'Enable plugin'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enabletrue')).not.toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enablefalse')).not.toBeInTheDocument();
        expect(screen.queryByText('Enable Plugin:')).not.toBeInTheDocument();
        expect(screen.queryByText('When true, this plugin is enabled.')).not.toBeInTheDocument();
        expect(screen.queryByText('In order to view and configure plugin settings, enable the plugin.')).not.toBeInTheDocument();
        expect(screen.queryByText('Custom Section 1')).toBeInTheDocument();
        expect(screen.queryByText('Custom Section 2')).toBeInTheDocument();
        expect(screen.getByText('Custom Section Number Setting Help Text')).toBeInTheDocument();
        expect(screen.getByText('Custom Section Bool Setting Help Text')).toBeInTheDocument();
        expect(screen.queryByText('Custom Section Custom Setting Help Text')).not.toBeInTheDocument();
        expect(screen.getByText('In order to view this setting, enable the plugin.')).toBeInTheDocument();
    });

    it('reloads plugin enable setting state when the plugin becomes active', () => {
        const disabledPlugin = {
            ...plugin,
            active: false,
        };
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: disabledPlugin,
                    },
                },
            },
        };

        const disabledProps = {
            ...baseProps,
            config: {
                PluginSettings: {
                    Plugins: {
                        testplugin: {},
                    },
                    PluginStates: {
                        testplugin: {
                            Enable: false,
                        },
                    },
                } as unknown as PluginSettings,
            },
        };

        const {rerender, updateStoreState} = renderWithContext(
            <CustomPluginSettings
                {...disabledProps}
                patchConfig={jest.fn()}
            />,
            state,
        );

        expect(screen.getByRole('switch', {name: 'Enable plugin'})).toBeInTheDocument();

        updateStoreState({
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...disabledPlugin,
                            active: true,
                        },
                    },
                },
            },
        });

        rerender(
            <CustomPluginSettings
                {...disabledProps}
                config={{
                    PluginSettings: {
                        Plugins: {
                            testplugin: {},
                        },
                        PluginStates: {
                            testplugin: {
                                Enable: true,
                            },
                        },
                    } as unknown as PluginSettings,
                }}
                patchConfig={jest.fn()}
            />,
        );

        expect(screen.queryByRole('switch', {name: 'Enable plugin'})).not.toBeInTheDocument();
        expect(screen.getByRole('switch', {name: 'Disable plugin'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enabletrue')).not.toBeInTheDocument();
    });

    it('mixed custom section fallback with plugin disabled keeps fallback sections visible', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                sections: [
                                    {
                                        key: 'section1',
                                        title: 'Fallback Section',
                                        settings: [
                                            {
                                                key: 'fallbacknumbersetting',
                                                label: 'Fallback Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Fallback Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: true,
                                    },
                                    {
                                        key: 'section2',
                                        title: 'No Fallback Section',
                                        settings: [
                                            {
                                                key: 'nofallbacknumbersetting',
                                                label: 'No Fallback Number Setting',
                                                type: 'number' as const,
                                                help_text: 'No Fallback Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: false,
                                    },
                                ],
                            },
                        },
                    },
                },
            },
        };

        const props = {
            ...baseProps,
            config: {
                ...baseProps.config,
                PluginStates: {
                    testplugin: {
                        Enabled: false,
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...props}
                patchConfig={jest.fn()}
            />,
            {...state});

        expectPluginPageTitle('testplugin', 'testplugin');
        expect(screen.getByTestId('PluginSettings.PluginStates.testplugin.Enable-button')).toBeInTheDocument();

        // The single collapse warning must not replace the whole page when at least one section allows a fallback.
        expect(screen.queryByText('In order to view and configure plugin settings, enable the plugin.')).not.toBeInTheDocument();

        // The fallback-enabled section stays configurable.
        expect(screen.getByText('Fallback Section')).toBeInTheDocument();
        expect(screen.getByText('Fallback Number Setting Help Text')).toBeInTheDocument();

        // The non-fallback section is hidden behind its own per-section warning.
        expect(screen.getByText('No Fallback Section')).toBeInTheDocument();
        expect(screen.getByText('In order to view this section, enable the plugin.')).toBeInTheDocument();
        expect(screen.queryByText('No Fallback Number Setting Help Text')).not.toBeInTheDocument();
    });

    it('mixed custom section fallback is order-independent', () => {
        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                sections: [
                                    {
                                        key: 'section1',
                                        title: 'No Fallback Section',
                                        settings: [
                                            {
                                                key: 'nofallbacknumbersetting',
                                                label: 'No Fallback Number Setting',
                                                type: 'number' as const,
                                                help_text: 'No Fallback Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: false,
                                    },
                                    {
                                        key: 'section2',
                                        title: 'Fallback Section',
                                        settings: [
                                            {
                                                key: 'fallbacknumbersetting',
                                                label: 'Fallback Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Fallback Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                        fallback: true,
                                    },
                                ],
                            },
                        },
                    },
                },
            },
        };

        const props = {
            ...baseProps,
            config: {
                ...baseProps.config,
                PluginStates: {
                    testplugin: {
                        Enabled: false,
                    },
                },
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...props}
                patchConfig={jest.fn()}
            />,
            {...state});

        expect(screen.queryByText('In order to view and configure plugin settings, enable the plugin.')).not.toBeInTheDocument();
        expect(screen.getByText('Fallback Section')).toBeInTheDocument();
        expect(screen.getByText('Fallback Number Setting Help Text')).toBeInTheDocument();
        expect(screen.getByText('No Fallback Section')).toBeInTheDocument();
        expect(screen.getByText('In order to view this section, enable the plugin.')).toBeInTheDocument();
        expect(screen.queryByText('No Fallback Number Setting Help Text')).not.toBeInTheDocument();
    });

    it('custom sections with plugin enabled should render as expected', () => {
        const CustomSection1 = () => {
            return (
                <div>{'Custom Component Section 1'}</div>
            );
        };

        const CustomSection2 = () => {
            return (
                <div>{'Custom Component Section 2'}</div>
            );
        };

        const state = {
            ...baseState,
            entities: {
                admin: {
                    plugins: {
                        testplugin: {
                            ...plugin,
                            settings_schema: {
                                ...plugin.settings_schema,
                                sections: [
                                    {
                                        key: 'section1',
                                        title: 'Custom Section 1',
                                        settings: [
                                            {
                                                key: 'customsection1numbersetting',
                                                label: 'Custom Section Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Custom Section Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                    },
                                    {
                                        key: 'section2',
                                        title: 'Custom Section 2',
                                        settings: [
                                            {
                                                key: 'customsection2numbersetting',
                                                label: 'Custom Section Number Setting',
                                                type: 'number' as const,
                                                help_text: 'Custom Section Number Setting Help Text',
                                            },
                                        ],
                                        custom: true,
                                    },
                                ],
                            },
                        },
                    },
                },
            },
            plugins: {
                adminConsoleCustomSections: {
                    testplugin: {
                        section1: {
                            pluginId: 'testplugin',
                            key: 'section1',
                            component: CustomSection1 as unknown as React.Component,
                        },
                        section2: {
                            pluginId: 'testplugin',
                            key: 'section2',
                            component: CustomSection2 as unknown as React.Component,
                        },
                    },
                },
            },
        };

        const props = {
            ...baseProps,
            config: {
                PluginSettings: {
                    Plugins: {
                        testplugin: {},
                    },
                    PluginStates: {
                        testplugin: {
                            Enable: true,
                        },
                    },
                } as unknown as PluginSettings,
            },
        };

        renderWithContext(
            <CustomPluginSettings
                {...props}
                patchConfig={jest.fn()}
            />,
            {...state});

        expectPluginPageTitle('testplugin', 'testplugin');
        expect(screen.getByRole('switch', {name: 'Disable plugin'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Plugin actions'})).toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enabletrue')).not.toBeInTheDocument();
        expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enablefalse')).not.toBeInTheDocument();
        expect(screen.queryByRole('switch', {name: 'Enable plugin'})).not.toBeInTheDocument();
        expect(screen.queryByText('In order to view and configure plugin settings, enable the plugin.')).not.toBeInTheDocument();
        expect(screen.getByText('Custom Component Section 1')).toBeInTheDocument();
        expect(screen.getByText('Custom Component Section 2')).toBeInTheDocument();
    });

    describe('licensed add-on plugins', () => {
        const addOnBannerText = 'This plugin is a licensed add-on. Your license does not include it, so it cannot be enabled. Contact your Mattermost account team to purchase it.';

        const addOnPlugin = {
            ...plugin,
            id: 'crossguard',
            name: 'Cross Guard',
            required_add_on: 'crossguard',
        };

        const renderAddOnPlugin = (license: Record<string, string>, consoleAccess = baseProps.consoleAccess) => {
            const props = {
                ...baseProps,
                license,
                consoleAccess,
                match: {params: {plugin_id: 'crossguard'}} as match<{plugin_id: string}>,
            };

            renderWithContext(
                <CustomPluginSettings
                    {...props}
                    patchConfig={jest.fn()}
                />,
                {
                    entities: {
                        admin: {plugins: {crossguard: addOnPlugin}},
                        general: {license},
                    },
                },
            );
        };

        it('hides every enable control and explains why when the license lacks the add-on', () => {
            renderAddOnPlugin({IsLicensed: 'true'});

            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable')).not.toBeInTheDocument();
            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable-button')).not.toBeInTheDocument();
            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
        });

        it('hides every enable control on an unlicensed server', () => {
            renderAddOnPlugin({IsLicensed: 'false'});

            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable')).not.toBeInTheDocument();
            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable-button')).not.toBeInTheDocument();
            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
        });

        it('drops the schema footer along with the settings', () => {
            renderAddOnPlugin({IsLicensed: 'true'});

            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
            expect(screen.queryByText('This is the footer')).not.toBeInTheDocument();
        });

        it('shows the enable control when the license grants the add-on', () => {
            renderAddOnPlugin({IsLicensed: 'true', AddOns: 'crossguard'});

            expect(screen.getByTestId('PluginSettings.PluginStates.crossguard.Enable-button')).toBeInTheDocument();
            expect(screen.queryByText(addOnBannerText)).not.toBeInTheDocument();
        });

        it('keeps the explanation visible to a read-only admin', () => {
            renderAddOnPlugin(
                {IsLicensed: 'true'},
                {
                    ...baseProps.consoleAccess,
                    write: {...baseProps.consoleAccess.write, plugins: false},
                },
            );

            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable-button')).not.toBeInTheDocument();
        });

        it('does not match an add-on on a substring', () => {
            renderAddOnPlugin({IsLicensed: 'true', AddOns: 'crossguard-premium'});

            expect(screen.queryByTestId('PluginSettings.PluginStates.crossguard.Enable-button')).not.toBeInTheDocument();
            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
        });

        it('gates on the manifest field rather than the plugin id', () => {
            renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    license={{IsLicensed: 'true'}}
                    patchConfig={jest.fn()}
                />,
                {
                    entities: {
                        admin: {plugins: {testplugin: {...plugin, required_add_on: 'crossguard'}}},
                        general: {license: {IsLicensed: 'true'}},
                    },
                },
            );

            expect(screen.queryByTestId('PluginSettings.PluginStates.testplugin.Enable-button')).not.toBeInTheDocument();
            expect(screen.getByText(addOnBannerText)).toBeInTheDocument();
        });

        it('leaves plugins that are not add-ons alone', () => {
            renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    license={{IsLicensed: 'true'}}
                    patchConfig={jest.fn()}
                />,
                {
                    entities: {
                        admin: {plugins: {testplugin: plugin}},
                        general: {license: {IsLicensed: 'true'}},
                    },
                },
            );

            expect(screen.getByTestId('PluginSettings.PluginStates.testplugin.Enable-button')).toBeInTheDocument();
            expect(screen.queryByText(addOnBannerText)).not.toBeInTheDocument();
        });
    });

    describe('plugin version changes', () => {
        const status = (version: string) => ({
            id: 'testplugin',
            name: 'testplugin',
            description: '',
            version,
            active: true,
            state: PluginState.PLUGIN_STATE_RUNNING,
            instances: [],
        });

        const stateWith = (manifestVersion: string, statusVersion: string, settings: Array<Partial<PluginSetting>> = []) => ({
            entities: {
                admin: {
                    plugins: {
                        testplugin: {...plugin, version: manifestVersion, settings_schema: {...plugin.settings_schema, settings}},
                    },
                    pluginStatuses: {testplugin: status(statusVersion)},
                },
            },
        });

        beforeEach(() => {
            mockGetPlugins.mockClear();
        });

        it('refetches the manifests when the running version differs from the loaded manifest', () => {
            renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    patchConfig={jest.fn()}
                />,
                stateWith('1.0.0', '2.0.0'),
            );

            expect(mockGetPlugins).toHaveBeenCalledTimes(1);
        });

        it('retries the manifest refetch on the next statuses update after a failure', async () => {
            mockGetPlugins.mockImplementationOnce(() => async () => ({error: new Error('network')}));

            const {replaceStoreState} = renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    patchConfig={jest.fn()}
                />,
                stateWith('1.0.0', '2.0.0'),
            );
            await act(async () => {});
            expect(mockGetPlugins).toHaveBeenCalledTimes(1);

            // A later statuses update for the same version retries because the first request failed.
            replaceStoreState(stateWith('1.0.0', '2.0.0'));
            await act(async () => {});
            expect(mockGetPlugins).toHaveBeenCalledTimes(2);

            // Once a refetch succeeds, further statuses updates for that version do not repeat it.
            replaceStoreState(stateWith('1.0.0', '2.0.0'));
            await act(async () => {});
            expect(mockGetPlugins).toHaveBeenCalledTimes(2);
        });

        it('does not refetch the manifests when the versions match', () => {
            renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    patchConfig={jest.fn()}
                />,
                stateWith('2.0.0', '2.0.0'),
            );

            expect(mockGetPlugins).not.toHaveBeenCalled();
        });

        it('fills in settings from the config when the manifest is replaced by another version', () => {
            const liveKitSetting = {key: 'livekiturl', display_name: 'LiveKit URL', type: 'text'};
            const config = {
                PluginSettings: {
                    ...baseProps.config.PluginSettings,
                    Plugins: {testplugin: {livekiturl: 'ws://localhost:7880'}},
                } as unknown as PluginSettings,
            };

            const {replaceStoreState} = renderWithContext(
                <CustomPluginSettings
                    {...baseProps}
                    config={config}
                    patchConfig={jest.fn()}
                />,
                stateWith('1.0.0', '1.0.0'),
            );

            expect(screen.queryByDisplayValue('ws://localhost:7880')).not.toBeInTheDocument();

            replaceStoreState(stateWith('2.0.0', '2.0.0', [liveKitSetting]));

            expect(screen.getByDisplayValue('ws://localhost:7880')).toBeInTheDocument();
        });
    });
});
