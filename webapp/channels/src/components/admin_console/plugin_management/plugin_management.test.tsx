// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import PluginState from 'mattermost-redux/constants/plugins';

import {PluginManagement} from 'components/admin_console/plugin_management/plugin_management';

import {defaultIntl} from 'tests/helpers/intl-test-helper';
import {act, createEvent, fireEvent, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

describe('components/PluginManagement', () => {
    const defaultProps = {
        intl: defaultIntl,
        config: {
            PluginSettings: {
                Enable: true,
                EnableUploads: true,
                AllowInsecureDownloadURL: false,
                EnableMarketplace: true,
                EnableRemoteMarketplace: true,
                AutomaticPrepackagedPlugins: true,
                MarketplaceURL: 'marketplace.example.com',
                RequirePluginSignature: false,
            },
            ExperimentalSettings: {
                RestrictSystemAdmin: false,
            },
        },
        pluginStatuses: {
            plugin_0: {
                id: 'plugin_0',
                version: '0.1.0',
                state: PluginState.PLUGIN_STATE_NOT_RUNNING,
                name: 'Plugin 0',
                description: 'The plugin 0.',
                active: false,
                instances: [
                    {
                        cluster_id: 'cluster_id_1',
                        state: PluginState.PLUGIN_STATE_NOT_RUNNING,
                        version: '0.1.0',
                    },
                ],
            },
            plugin_1: {
                id: 'plugin_1',
                version: '0.0.1',
                state: PluginState.PLUGIN_STATE_STOPPING,
                name: 'Plugin 1',
                description: 'The plugin.',
                active: true,
                instances: [
                    {
                        cluster_id: 'cluster_id_1',
                        state: PluginState.PLUGIN_STATE_NOT_RUNNING,
                        version: '0.0.1',
                    },
                    {
                        cluster_id: 'cluster_id_2',
                        state: PluginState.PLUGIN_STATE_RUNNING,
                        version: '0.0.2',
                    },
                ],
            },
        },
        plugins: {
            plugin_0: {
                active: false,
                description: 'The plugin 0.',
                id: 'plugin_0',
                name: 'Plugin 0',
                version: '0.1.0',
                settings_schema: {
                    footer: 'This is a footer',
                    header: 'This is a header',
                    settings: [],
                },
                webapp: {},
            },
            plugin_1: {
                active: true,
                description: 'The plugin 1.',
                id: 'plugin_1',
                name: 'Plugin 1',
                version: '0.1.0',
                settings_schema: {
                    footer: 'This is a footer',
                    header: 'This is a header',
                    settings: [],
                },
                webapp: {},
            },
        },
        appsFeatureFlagEnabled: false,
        actions: {
            uploadPlugin: jest.fn(),
            installPluginFromUrl: jest.fn(),
            removePlugin: jest.fn(),
            getPlugins: jest.fn().mockResolvedValue([]),
            getPluginStatuses: jest.fn().mockResolvedValue([]),
            enablePlugin: jest.fn(),
            disablePlugin: jest.fn(),
        },
    };

    const makeConflictProps = (versionDirection: string, existingVersion = '1.0.0', uploadedVersion = '2.0.0'): Record<string, string> => ({
        plugin_id: 'com.mattermost.test-plugin',
        plugin_name: 'Test Plugin',
        existing_version: existingVersion,
        uploaded_version: uploadedVersion,
        version_direction: versionDirection,
    });

    const renderWithUploadConflict = async (conflictProps: Record<string, string>) => {
        const uploadPlugin = jest.fn().mockResolvedValueOnce({
            error: {
                server_error_id: 'app.plugin.install_id.app_error',
                props: conflictProps,
                message: 'A plugin with this ID already exists.',
            },
        });
        const file = new File(['plugin'], 'plugin.tar.gz', {type: 'application/gzip'});
        const ref = React.createRef<InstanceType<typeof PluginManagement>>();

        renderWithContext(
            <PluginManagement
                {...defaultProps}
                ref={ref}
                actions={{
                    ...defaultProps.actions,
                    uploadPlugin,
                }}
            />,
        );

        act(() => {
            ref.current!.setState({file, fileSelected: true} as any);
        });
        await act(async () => {
            await ref.current!.helpSubmitUpload(file, false);
        });

        return {file, ref, uploadPlugin};
    };

    test.each([
        ['upgrade', '1.0.0', '2.0.0', 'This upload upgrades the existing plugin.'],
        ['same', '1.0.0', '1.0.0', 'This upload has the same version as the existing plugin.'],
        ['downgrade', '2.0.0', '1.0.0', 'This upload downgrades the existing plugin. Downgrades can remove fixes or features.'],
        ['unknown', '1.0.0', 'not-semver', 'Review the uploaded plugin before overwriting the existing installation. The server could not compare these plugin versions.'],
    ])('should render overwrite review panel for %s uploads', async (direction, existingVersion, uploadedVersion, message) => {
        await renderWithUploadConflict(makeConflictProps(direction, existingVersion, uploadedVersion));

        expect(screen.getByTestId('plugin-upload-overwrite-review')).toHaveClass(`PluginUploadOverwriteReview--${direction}`);
        expect(screen.getByText('Review plugin overwrite')).toBeInTheDocument();
        expect(screen.getByText(message)).toBeInTheDocument();
        expect(screen.getByText(`${existingVersion.startsWith('v') ? existingVersion : `v${existingVersion}`} \u2192 ${uploadedVersion.startsWith('v') ? uploadedVersion : `v${uploadedVersion}`}`)).toBeInTheDocument();
        expect(screen.getByText('com.mattermost.test-plugin')).toBeInTheDocument();
        expect(document.getElementById('confirmModalButton')).toBeInTheDocument();
    });

    test('should retry upload with force when overwrite is confirmed', async () => {
        const uploadPlugin = jest.fn().
            mockResolvedValueOnce({
                error: {
                    server_error_id: 'app.plugin.install_id.app_error',
                    props: makeConflictProps('upgrade'),
                    message: 'A plugin with this ID already exists.',
                },
            }).
            mockResolvedValueOnce({data: {}});
        const getPlugins = jest.fn().mockResolvedValue([]);
        const file = new File(['plugin'], 'plugin.tar.gz', {type: 'application/gzip'});
        const ref = React.createRef<InstanceType<typeof PluginManagement>>();

        renderWithContext(
            <PluginManagement
                {...defaultProps}
                ref={ref}
                actions={{
                    ...defaultProps.actions,
                    getPlugins,
                    uploadPlugin,
                }}
            />,
        );

        act(() => {
            ref.current!.setState({file, fileSelected: true} as any);
        });
        await act(async () => {
            await ref.current!.helpSubmitUpload(file, false);
        });

        await userEvent.click(document.getElementById('confirmModalButton')!);

        await waitFor(() => expect(uploadPlugin).toHaveBeenLastCalledWith(file, true));
        await waitFor(() => expect(getPlugins).toHaveBeenCalled());
        expect(screen.queryByTestId('plugin-upload-overwrite-review')).not.toBeInTheDocument();
    });

    test('should clear overwrite review when upload overwrite is cancelled', async () => {
        const {uploadPlugin} = await renderWithUploadConflict(makeConflictProps('downgrade', '2.0.0', '1.0.0'));

        await userEvent.click(document.getElementById('cancelModalButton')!);

        expect(screen.queryByTestId('plugin-upload-overwrite-review')).not.toBeInTheDocument();
        expect(uploadPlugin).toHaveBeenCalledTimes(1);
    });

    test('uploads the selected plugin bundle immediately', async () => {
        const uploadPlugin = jest.fn().mockResolvedValue({data: {}});
        const getPlugins = jest.fn().mockResolvedValue({data: {}});
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                uploadPlugin,
                getPlugins,
            },
        };
        const {container} = renderWithContext(<PluginManagement {...props}/>);

        const input = container.querySelector('input[type="file"]') as HTMLInputElement;
        const file = new File(['plugin'], 'sample-plugin.tar.gz', {type: 'application/gzip'});
        await userEvent.upload(input, file);

        await waitFor(() => {
            expect(uploadPlugin).toHaveBeenCalledWith(file, false);
            expect(getPlugins).toHaveBeenCalled();
        });
    });

    test('shows upload progress while the selected bundle is uploading', async () => {
        let resolveUpload: (value: {data: Record<string, never>}) => void = () => {};
        const uploadPlugin = jest.fn().mockImplementation(() => new Promise((resolve) => {
            resolveUpload = resolve;
        }));
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                uploadPlugin,
            },
        };
        const {container} = renderWithContext(<PluginManagement {...props}/>);

        const input = container.querySelector('input[type="file"]') as HTMLInputElement;
        const file = new File(['plugin'], 'sample-plugin.tar.gz', {type: 'application/gzip'});
        await userEvent.upload(input, file);

        expect(screen.getByRole('progressbar', {name: 'Plugin upload progress'})).toBeInTheDocument();

        resolveUpload({data: {}});
        await waitFor(() => {
            expect(screen.queryByRole('progressbar', {name: 'Plugin upload progress'})).not.toBeInTheDocument();
        });
    });

    test('keeps the dropzone active when dragging between child elements', () => {
        renderWithContext(<PluginManagement {...defaultProps}/>);

        const dropzone = screen.getByRole('button', {name: /Click or drop plugin bundle to upload/});
        const dropzoneTitle = dropzone.querySelector('.PluginManagement__uploadDropzoneTitle');
        expect(dropzoneTitle).not.toBeNull();

        fireEvent.dragEnter(dropzone);
        expect(dropzone).toHaveClass('PluginManagement__uploadDropzone--active');

        const dragLeaveChild = createEvent.dragLeave(dropzone);
        Object.defineProperty(dragLeaveChild, 'relatedTarget', {value: dropzoneTitle});
        fireEvent(dropzone, dragLeaveChild);
        expect(dropzone).toHaveClass('PluginManagement__uploadDropzone--active');

        const dragLeaveDropzone = createEvent.dragLeave(dropzone);
        Object.defineProperty(dragLeaveDropzone, 'relatedTarget', {value: document.body});
        fireEvent(dropzone, dragLeaveDropzone);
        expect(dropzone).not.toHaveClass('PluginManagement__uploadDropzone--active');
    });

    test('explains why direct upload is disabled when plugin signatures are required', () => {
        const props = {
            ...defaultProps,
            config: {
                ...defaultProps.config,
                PluginSettings: {
                    ...defaultProps.config.PluginSettings,
                    RequirePluginSignature: true,
                },
            },
        };
        renderWithContext(<PluginManagement {...props}/>);

        expect(screen.getByRole('button', {name: /Click or drop plugin bundle to upload/})).toBeDisabled();
        expect(screen.getByText('Plugin signatures are required. Install plugins through Marketplace instead.')).toBeInTheDocument();
    });

    test('explains why direct upload is disabled when plugin uploads are disabled', () => {
        const props = {
            ...defaultProps,
            config: {
                ...defaultProps.config,
                PluginSettings: {
                    ...defaultProps.config.PluginSettings,
                    EnableUploads: false,
                },
            },
        };
        renderWithContext(<PluginManagement {...props}/>);

        expect(screen.getByRole('button', {name: /Click or drop plugin bundle to upload/})).toBeDisabled();
        expect(screen.getByText('Plugin uploads are disabled. Enable plugin uploads in config.json before uploading a plugin.')).toBeInTheDocument();
    });

    test('explains why direct upload is disabled when the user lacks permission', () => {
        const props = {
            ...defaultProps,
            isDisabled: true,
        };
        renderWithContext(<PluginManagement {...props}/>);

        expect(screen.getByRole('button', {name: /Click or drop plugin bundle to upload/})).toBeDisabled();
        expect(screen.getByText('You need permission to manage plugins before uploading a plugin.')).toBeInTheDocument();
    });

    test('explains why direct upload is disabled when plugins are not enabled', () => {
        const props = {
            ...defaultProps,
            config: {
                ...defaultProps.config,
                PluginSettings: {
                    ...defaultProps.config.PluginSettings,
                    Enable: false,
                },
            },
        };
        renderWithContext(<PluginManagement {...props}/>);

        expect(screen.getByRole('button', {name: /Click or drop plugin bundle to upload/})).toBeDisabled();
        expect(screen.getByText('Enable plugins before uploading a plugin.')).toBeInTheDocument();
    });

    test('uploads a dropped plugin bundle', async () => {
        const uploadPlugin = jest.fn().mockResolvedValue({data: {}});
        const getPlugins = jest.fn().mockResolvedValue({data: {}});
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                uploadPlugin,
                getPlugins,
            },
        };
        renderWithContext(<PluginManagement {...props}/>);

        const dropzone = screen.getByRole('button', {name: /Click or drop plugin bundle to upload/});
        const file = new File(['plugin'], 'sample-plugin.tar.gz', {type: 'application/gzip'});

        fireEvent.drop(dropzone, {dataTransfer: {files: [file]}});

        await waitFor(() => {
            expect(uploadPlugin).toHaveBeenCalledWith(file, false);
            expect(getPlugins).toHaveBeenCalled();
        });
    });

    const overwriteUpload = async (data: {id: string; name: string; version: string}) => {
        const uploadPlugin = jest.fn().
            mockResolvedValueOnce({error: {server_error_id: 'app.plugin.install_id.app_error', message: 'A plugin with this ID already exists.'}}).
            mockResolvedValueOnce({data});
        const getPlugins = jest.fn().mockResolvedValue({data: {}});
        const props = {
            ...defaultProps,
            actions: {
                ...defaultProps.actions,
                uploadPlugin,
                getPlugins,
            },
        };
        const {container} = renderWithContext(<PluginManagement {...props}/>);

        const input = container.querySelector('input[type="file"]') as HTMLInputElement;
        const file = new File(['plugin'], 'sample-plugin.tar.gz', {type: 'application/gzip'});
        await userEvent.upload(input, file);

        const confirmButton = await screen.findByText('Overwrite');
        await userEvent.click(confirmButton);

        await waitFor(() => {
            expect(uploadPlugin).toHaveBeenCalledWith(file, true);
        });
    };

    test('formats an upgraded plugin overwrite message when the new version is newer', async () => {
        await overwriteUpload({id: 'plugin_0', name: 'Plugin 0', version: '0.2.0'});

        expect(await screen.findByText('Successfully upgraded plugin: Plugin 0 (v0.1.0 → v0.2.0)')).toBeInTheDocument();
    });

    test('formats a downgraded plugin overwrite message when the new version is older', async () => {
        await overwriteUpload({id: 'plugin_0', name: 'Plugin 0', version: '0.0.9'});

        expect(await screen.findByText('Successfully downgraded plugin: Plugin 0 (v0.1.0 → v0.0.9)')).toBeInTheDocument();
    });

    test('formats a same-version plugin overwrite message when the version is unchanged', async () => {
        await overwriteUpload({id: 'plugin_0', name: 'Plugin 0', version: '0.1.0'});

        expect(await screen.findByText('Successfully replaced plugin: Plugin 0 (same version v0.1.0)')).toBeInTheDocument();
    });

    test('falls back to a generic overwrite message when versions are missing or invalid semver', async () => {
        await overwriteUpload({id: 'plugin_unknown', name: 'Plugin Unknown', version: 'not-a-version'});

        expect(await screen.findByText('Successfully updated plugin: Plugin Unknown')).toBeInTheDocument();
    });

    test('should show the settings link for a plugin with sections only', () => {
        const props = {
            ...defaultProps,
            pluginStatuses: {
                plugin_0: defaultProps.pluginStatuses.plugin_0,
            },
            plugins: {
                plugin_0: {
                    ...defaultProps.plugins.plugin_0,
                    settings_schema: {
                        sections: [{
                            key: 'section',
                            settings: [],
                        }],
                    },
                },
            },
        };
        const ref = React.createRef<InstanceType<typeof PluginManagement>>();
        renderWithContext(
            <PluginManagement
                {...props}
                ref={ref}
            />,
        );
        act(() => {
            ref.current!.setState({loading: false} as any);
        });

        expect(screen.getByText('Settings')).toBeInTheDocument();
    });

    describe('plugins forced off by a state override', () => {
        // getPluginStateOverride holds a plugin at NotRunning with Enable still
        // true in config.
        const renderWithPluginState = (configEnabled: boolean) => {
            const props = {
                ...defaultProps,
                config: {
                    ...defaultProps.config,
                    PluginSettings: {
                        ...defaultProps.config.PluginSettings,
                        PluginStates: configEnabled ? {plugin_0: {Enable: true}} : {},
                    },
                },
            };
            const ref = React.createRef<InstanceType<typeof PluginManagement>>();
            renderWithContext(
                <PluginManagement
                    {...props}
                    ref={ref}
                />,
            );
            act(() => {
                ref.current!.setState({loading: false} as any);
            });
        };

        test('offers Disable when config says enabled but the plugin is not running', () => {
            renderWithPluginState(true);

            const row = screen.getByTestId('plugin_0');
            expect(row).toHaveTextContent('Disable');
            expect(row).not.toHaveTextContent('Enable');
        });

        test('still offers Enable when config says disabled and the plugin is not running', () => {
            renderWithPluginState(false);

            const row = screen.getByTestId('plugin_0');
            expect(row).toHaveTextContent('Enable');
            expect(row).not.toHaveTextContent('Disable');
        });
    });

    describe('unlicensed add-on plugins', () => {
        const renderAddOn = (license: Record<string, string>) => {
            const props = {
                ...defaultProps,
                license,
                plugins: {
                    plugin_0: {
                        ...defaultProps.plugins.plugin_0,
                        required_add_on: 'crossguard',
                    },
                },
            };
            const ref = React.createRef<InstanceType<typeof PluginManagement>>();
            renderWithContext(
                <PluginManagement
                    {...props}
                    ref={ref}
                />,
            );
            act(() => {
                ref.current!.setState({loading: false} as any);
            });
        };

        test('replaces the Enable link with an explanation when the license lacks the add-on', () => {
            renderAddOn({IsLicensed: 'true'});

            const row = screen.getByTestId('plugin_0');
            expect(row).toHaveTextContent('Not included in your license');
            expect(row).not.toHaveTextContent('Enable');
        });

        test('offers Enable when the license grants the add-on', () => {
            renderAddOn({IsLicensed: 'true', AddOns: 'crossguard'});

            const row = screen.getByTestId('plugin_0');
            expect(row).toHaveTextContent('Enable');
            expect(row).not.toHaveTextContent('Not included in your license');
        });
    });

    describe('plugin notices', () => {
        const renderWithNotice = (notice?: {deprecated: boolean; status?: string; message: string}, pluginId: 'plugin_0' | 'plugin_1' = 'plugin_0') => {
            const props = {
                ...defaultProps,
                plugins: {
                    ...defaultProps.plugins,
                    [pluginId]: {
                        ...defaultProps.plugins[pluginId],
                        notice,
                    },
                },
            };
            const ref = React.createRef<InstanceType<typeof PluginManagement>>();
            renderWithContext(
                <PluginManagement
                    {...props}
                    ref={ref}
                />,
            );
            act(() => {
                ref.current!.setState({loading: false} as any);
            });
        };

        test('shows the deprecated badge, status label and message for a deprecated plugin', () => {
            renderWithNotice({deprecated: true, message: 'This plugin is deprecated.'});

            const row = screen.getByTestId('plugin_0');
            expect(within(row).getByTestId('plugin-deprecated-badge')).toHaveTextContent('Deprecated');
            expect(within(row).getByTestId('plugin-status-label')).toHaveTextContent('Deprecated');
            expect(within(row).getByTestId('plugin-notice')).toHaveTextContent('This plugin is deprecated.');
            expect(within(row).getByTestId('plugin-notice').className).toContain('section-notice--type-warning');
            expect(row).toHaveTextContent('This plugin is not enabled.');
            expect(row).toHaveTextContent('Enable');
        });

        test('shows the custom status without the deprecated badge for a status-only notice', () => {
            renderWithNotice({deprecated: false, status: 'Unsupported', message: 'Not supported on your license.'});

            const row = screen.getByTestId('plugin_0');
            expect(within(row).queryByTestId('plugin-deprecated-badge')).not.toBeInTheDocument();
            expect(within(row).getByTestId('plugin-status-label')).toHaveTextContent('Unsupported');
            expect(within(row).getByTestId('plugin-notice')).toHaveTextContent('Not supported on your license.');
        });

        test('keeps the real instance state in the cluster table when the status is overridden', () => {
            renderWithNotice({deprecated: false, status: 'Unsupported', message: 'Not supported on your license.'}, 'plugin_1');

            const row = screen.getByTestId('plugin_1');
            expect(within(row).getByTestId('plugin-status-label')).toHaveTextContent('Unsupported');

            const instanceRow = within(row).getByText('cluster_id_2').closest('.row') as HTMLElement;
            expect(instanceRow).toHaveTextContent('Running');
            expect(instanceRow).not.toHaveTextContent('Unsupported');
        });

        test('renders unchanged when there is no notice', () => {
            renderWithNotice(undefined);

            const row = screen.getByTestId('plugin_0');
            expect(within(row).queryByTestId('plugin-deprecated-badge')).not.toBeInTheDocument();
            expect(within(row).queryByTestId('plugin-status-label')).not.toBeInTheDocument();
            expect(within(row).queryByTestId('plugin-notice')).not.toBeInTheDocument();
            expect(row).toHaveTextContent('This plugin is not enabled.');
        });
    });

    describe('server logs links', () => {
        const renderWithLogs = (canReadLogs: boolean, restrictSystemAdmin = false, fileJson = true) => {
            const props = {
                ...defaultProps,
                config: {...defaultProps.config, ExperimentalSettings: {RestrictSystemAdmin: restrictSystemAdmin}, LogSettings: {FileJson: fileJson}},
                consoleAccess: {read: {'reporting.server_logs': canReadLogs}, write: {}},
                pluginStatuses: {
                    ...defaultProps.pluginStatuses,
                    plugin_0: {...defaultProps.pluginStatuses.plugin_0, state: PluginState.PLUGIN_STATE_FAILED_TO_START},
                    plugin_1: {...defaultProps.pluginStatuses.plugin_1, state: PluginState.PLUGIN_STATE_FAILED_TO_STAY_RUNNING},
                },
            };
            const ref = React.createRef<InstanceType<typeof PluginManagement>>();
            renderWithContext(
                <PluginManagement
                    {...props}
                    ref={ref}
                />,
            );
            act(() => {
                ref.current!.setState({loading: false} as any);
            });
        };

        test('links each plugin to its entries, including failed ones', () => {
            renderWithLogs(true);

            for (const id of ['plugin_0', 'plugin_1']) {
                const row = within(screen.getByTestId(id));
                expect(row.getAllByRole('link', {name: 'View logs'})).toHaveLength(1);
                expect(row.getByRole('link', {name: 'View logs'})).toHaveAttribute('href', `/admin_console/reporting/server_logs?levels=all&node=&field.plugin_id=${id}`);
            }
        });

        test.each([
            ['without access to the server logs', false, false, true],
            ['when system admins are restricted', true, true, true],
            ['when the server only writes plain text logs', true, false, false],
        ])('leaves the links out %s', (_, canReadLogs, restrictSystemAdmin, fileJson) => {
            renderWithLogs(canReadLogs, restrictSystemAdmin, fileJson);

            expect(screen.queryByRole('link', {name: 'View logs'})).not.toBeInTheDocument();
        });
    });

    describe('plugin event bus settings', () => {
        const eventBusConfig = {
            ...defaultProps.config,
            FeatureFlags: {PluginEventBus: true},
            PluginSettings: {
                ...defaultProps.config.PluginSettings,
                EventBusActOnBehalfPluginIds: ['plugin_0'],
                EventBusMaxQueueSize: 1000,
                EventBusMaxWorkers: 8,
                EventBusRootRate: 10,
                EventBusRootBurst: 50,
            },
        };

        const renderEventBus = (config: Record<string, unknown> = eventBusConfig) => {
            const patchConfig = jest.fn().mockResolvedValue({data: config});
            renderWithContext(
                <PluginManagement
                    {...defaultProps}
                    config={config}
                    patchConfig={patchConfig}
                />,
            );
            return {patchConfig};
        };

        test('shows the configured values when the feature flag is on', () => {
            renderEventBus();

            expect(screen.getByText('Plugin Event Configuration')).toBeInTheDocument();
            expect(screen.getByRole('spinbutton', {name: 'Max queue size'})).toHaveValue(1000);
            expect(screen.getByRole('spinbutton', {name: 'Max workers'})).toHaveValue(8);
            expect(screen.getByRole('spinbutton', {name: 'Root rate'})).toHaveValue(10);
            expect(screen.getByRole('spinbutton', {name: 'Root burst'})).toHaveValue(50);
            expect(screen.getByRole('toolbar', {name: 'Act on behalf of users'})).toHaveTextContent('Plugin 0');
        });

        test.each([
            ['the feature flag is off', {...eventBusConfig, FeatureFlags: {PluginEventBus: false}}],
            ['plugins are disabled', {...eventBusConfig, PluginSettings: {...eventBusConfig.PluginSettings, Enable: false}}],
            ['system admins are restricted', {...eventBusConfig, ExperimentalSettings: {RestrictSystemAdmin: true}}],
        ])('is hidden when %s', (_, config) => {
            renderEventBus(config);

            expect(screen.queryByText('Plugin Event Configuration')).not.toBeInTheDocument();
        });

        test('saves edited values', async () => {
            const {patchConfig} = renderEventBus();

            const workers = screen.getByRole('spinbutton', {name: 'Max workers'});
            await userEvent.clear(workers);
            await userEvent.type(workers, '4');
            await userEvent.type(screen.getByRole('combobox', {name: 'Act on behalf of users'}), 'com.mattermost.weave{Enter}');
            await userEvent.click(screen.getByRole('button', {name: 'Save'}));

            await waitFor(() => expect(patchConfig).toHaveBeenCalled());
            expect(patchConfig.mock.calls[0][0].PluginSettings).toMatchObject({
                EventBusActOnBehalfPluginIds: ['plugin_0', 'com.mattermost.weave'],
                EventBusMaxQueueSize: 1000,
                EventBusMaxWorkers: 4,
                EventBusRootRate: 10,
                EventBusRootBurst: 50,
            });
        });

        test('blocks saving an out-of-range value', async () => {
            const {patchConfig} = renderEventBus();

            const workers = screen.getByRole('spinbutton', {name: 'Max workers'});
            await userEvent.clear(workers);
            await userEvent.type(workers, '25');

            expect(screen.getByText('Enter a whole number from 1 to 24.')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
            expect(patchConfig).not.toHaveBeenCalled();
        });

        test('leaves the event bus settings untouched when the feature flag is off', async () => {
            const config = {...eventBusConfig, FeatureFlags: {PluginEventBus: false}};
            const {patchConfig} = renderEventBus(config);

            await userEvent.type(screen.getByRole('textbox', {name: /Marketplace URL/}), '/v2');
            await userEvent.click(screen.getByRole('button', {name: 'Save'}));

            await waitFor(() => expect(patchConfig).toHaveBeenCalled());
            expect(patchConfig.mock.calls[0][0].PluginSettings).toMatchObject({
                MarketplaceURL: 'marketplace.example.com/v2',
                EventBusActOnBehalfPluginIds: ['plugin_0'],
                EventBusMaxWorkers: 8,
            });
        });
    });

    describe('admin panel structure', () => {
        test('hides Plugin Settings, Plugin Marketplace, and upload dropzone when RestrictSystemAdmin is true', async () => {
            renderWithContext(
                <PluginManagement
                    {...defaultProps}
                    config={{
                        ...defaultProps.config,
                        ExperimentalSettings: {
                            RestrictSystemAdmin: true,
                        },
                    }}
                />,
            );

            expect(screen.queryByRole('heading', {name: 'Plugin Settings'})).not.toBeInTheDocument();
            expect(screen.queryByRole('heading', {name: 'Plugin Marketplace'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: /Click or drop plugin bundle to upload/})).not.toBeInTheDocument();
            expect(screen.getByRole('heading', {name: 'Installed Plugins'})).toBeInTheDocument();
            expect(await screen.findByTestId('plugin_0')).toBeInTheDocument();
        });

        test('renders LoadingScreen inside Installed Plugins while plugins are loading', () => {
            const pending = new Promise(() => {});
            renderWithContext(
                <PluginManagement
                    {...defaultProps}
                    actions={{
                        ...defaultProps.actions,
                        getPlugins: jest.fn().mockReturnValue(pending),
                        getPluginStatuses: jest.fn().mockReturnValue(pending),
                    }}
                />,
            );

            const installedPanel = document.getElementById('InstalledPlugins')!;
            expect(within(installedPanel).getByText('Loading')).toBeInTheDocument();
        });
    });

    describe('plugin state notices', () => {
        type StatusOverrides = Partial<typeof defaultProps.pluginStatuses.plugin_0> & {error?: string};

        const renderPlugin = (overrides: StatusOverrides) => {
            const props = {
                ...defaultProps,
                pluginStatuses: {
                    plugin_0: {...defaultProps.pluginStatuses.plugin_0, ...overrides},
                },
            };
            const ref = React.createRef<InstanceType<typeof PluginManagement>>();
            renderWithContext(
                <PluginManagement
                    {...props}
                    ref={ref}
                />,
            );
            act(() => {
                ref.current!.setState({loading: false} as any);
            });
            return within(screen.getByTestId('plugin_0'));
        };

        test.each([
            [PluginState.PLUGIN_STATE_NOT_RUNNING, 'This plugin is not enabled.'],
            [PluginState.PLUGIN_STATE_STARTING, 'This plugin is starting.'],
            [PluginState.PLUGIN_STATE_RUNNING, 'This plugin is running.'],
            [PluginState.PLUGIN_STATE_STOPPING, 'This plugin is stopping.'],
        ])('shows a single-line notice for state %s', (state, message) => {
            const row = renderPlugin({state});

            expect(row.getByText(message)).toBeVisible();
        });

        test('splits a failed start into a title and the plugin error as subtext', () => {
            const row = renderPlugin({state: PluginState.PLUGIN_STATE_FAILED_TO_START, error: 'failed to load plugin bundle'});

            expect(row.getByText('This plugin failed to start.')).toBeVisible();
            expect(row.getByText('failed to load plugin bundle')).toBeVisible();
            expect(row.queryByText('Check your system logs for errors.')).not.toBeInTheDocument();
        });

        test('falls back to a log hint as subtext when a failed start has no error message', () => {
            const row = renderPlugin({state: PluginState.PLUGIN_STATE_FAILED_TO_START});

            expect(row.getByText('This plugin failed to start.')).toBeVisible();
            expect(row.getByText('Check your system logs for errors.')).toBeVisible();
        });

        test('splits a crashing plugin into a title and a log hint as subtext', () => {
            const row = renderPlugin({state: PluginState.PLUGIN_STATE_FAILED_TO_STAY_RUNNING});

            expect(row.getByText('This plugin crashed multiple times and is no longer running.')).toBeVisible();
            expect(row.getByText('Check your system logs for errors.')).toBeVisible();
        });

        test('warns when cluster instances run different versions of the plugin', () => {
            const row = renderPlugin({
                state: PluginState.PLUGIN_STATE_RUNNING,
                instances: [
                    {cluster_id: 'cluster_id_1', state: PluginState.PLUGIN_STATE_RUNNING, version: '0.1.0'},
                    {cluster_id: 'cluster_id_2', state: PluginState.PLUGIN_STATE_RUNNING, version: '0.0.9'},
                ],
            });

            expect(row.getByText(/There are multiple versions of this plugin installed across your cluster/)).toBeVisible();
            expect(row.getByText('This plugin is running.')).toBeVisible();
        });

        test('does not warn about versions when every instance matches', () => {
            const row = renderPlugin({
                state: PluginState.PLUGIN_STATE_RUNNING,
                instances: [
                    {cluster_id: 'cluster_id_1', state: PluginState.PLUGIN_STATE_RUNNING, version: '0.1.0'},
                    {cluster_id: 'cluster_id_2', state: PluginState.PLUGIN_STATE_RUNNING, version: '0.1.0'},
                ],
            });

            expect(row.queryByText(/There are multiple versions of this plugin/)).not.toBeInTheDocument();
        });
    });
});
