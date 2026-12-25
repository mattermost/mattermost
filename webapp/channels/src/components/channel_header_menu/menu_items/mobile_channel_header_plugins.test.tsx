// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cloneDeep from 'lodash/cloneDeep';
import React from 'react';
import {useDispatch} from 'react-redux';

import {AppBindingLocations, AppCallResponseTypes} from 'mattermost-redux/constants/apps';

import * as appsActions from 'actions/apps';
import * as channelActions from 'actions/views/channel';
import * as modalActions from 'actions/views/modals';

import {
    channelMember,
    dmChannel,
    inCall,
    makeCallButton,
    makeStartMenuCallButton,
    makeState,
    renderOptions as callsRenderOptions,
    userId,
} from 'components/call_menu/call_menu_test_helpers';
import {WithTestMenuContext} from 'components/menu/menu_context_test';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import MobileChannelHeaderPlugins from './mobile_channel_header_plugins';

describe('components/ChannelHeaderMenu/MenuItems/MobileChannelHeaderPlugins, with no extended components', () => {
    jest.mock('actions/apps', () => ({
        ...jest.requireActual('actions/apps'),
        handleBindingClick: jest.fn(),
    }));
    beforeEach(() => {
        jest.spyOn(modalActions, 'openModal');
        jest.spyOn(channelActions, 'leaveChannel');

        // jest.spyOn(appsActions, 'handleBindingClick');
        jest.spyOn(appsActions, 'openAppsModal');
        jest.spyOn(appsActions, 'postEphemeralCallResponseForChannel');

        // Mock useDispatch to return our custom dispatch function
        jest.spyOn(require('react-redux'), 'useDispatch');
    });

    afterEach(() => {
        jest.clearAllMocks();
    });

    const channel = TestHelper.getChannelMock();
    const action = jest.fn();
    const pluginState = {
        plugins: {
            components: {
                MobileChannelHeaderButton: [
                    {
                        id: 'someid',
                        pluginId: 'pluginid',
                        icon: <i className='fa fa-anchor'/>,
                        action,
                        dropdownText: 'some dropdown text',
                    },
                ],
            },
        },
    };

    const bindingState = {
        entities: {
            apps: {
                main: {
                    bindings: [
                        {
                            app_id: 'appid',
                            location: AppBindingLocations.CHANNEL_HEADER_ICON,
                            icon: 'http://test.com/icon.png',
                            label: 'Label',
                            hint: 'Hint',
                            bindings: [
                                {
                                    app_id: 'app1',
                                    location: 'channel-header-1',
                                    label: 'App 1 Channel Header',
                                    form: {
                                        submit: {
                                            path: '/call/path',
                                        },
                                    },
                                },
                            ],
                        },
                    ],
                },
            },
            general: {
                config: {
                    FeatureFlagAppsEnabled: 'true',
                },
            },
        },
    };

    test('renders the component correctly', () => {
        const {container} = renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, {},
        );
        expect(container.firstChild).toBeNull();
    });

    test('renders the component correctly, with one extended component, and handle click event', async () => {
        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, pluginState,
        );
        const menuItem = screen.getByText('some dropdown text');
        expect(menuItem).toBeInTheDocument();
        await userEvent.click(menuItem);
        expect(action).toHaveBeenCalledTimes(1);
    });

    test('renders the component correctly, with two extended component', () => {
        const testState = {
            ...pluginState,
            plugins: {
                ...pluginState.plugins,
                components: {
                    ...pluginState.plugins.components,
                    MobileChannelHeaderButton: [
                        ...pluginState.plugins.components.MobileChannelHeaderButton,
                        {
                            id: 'someid2',
                            pluginId: 'pluginid2',
                            icon: <i className='fa fa-anchor'/>,
                            action: jest.fn(),
                            dropdownText: 'some other dropdown text',
                        },
                    ],
                },
            },
        };

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, testState,
        );
        const menuItem = screen.getByText('some dropdown text');
        expect(menuItem).toBeInTheDocument();
        const menuItem2 = screen.getByText('some other dropdown text');
        expect(menuItem2).toBeInTheDocument();
    });

    test('renders the component correctly, with two extended bindings', () => {
        const testState = cloneDeep(bindingState);
        testState.entities.apps.main.bindings[0].bindings.push({
            app_id: 'app2',
            location: 'channel-header-2',
            label: 'App 2 Channel Header',
            form: {
                submit: {
                    path: '/call/path',
                },
            },
        });

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, testState,
        );

        const menuItem = screen.getByText('App 1 Channel Header');
        expect(menuItem).toBeInTheDocument();

        const menuItem2 = screen.getByText('App 2 Channel Header');
        expect(menuItem2).toBeInTheDocument();
    });

    test('Processes handleBinding, returns AppCallResponseTypes.OK', async () => {
        jest.spyOn(appsActions, 'handleBindingClick').mockReturnValueOnce(() => {
            return Promise.resolve({
                data: {
                    type: AppCallResponseTypes.OK,
                    text: 'hello',
                },
            });
        });

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, bindingState,
        );

        const menuItem = screen.getByText('App 1 Channel Header');
        expect(menuItem).toBeInTheDocument();

        await userEvent.click(menuItem);
        await waitFor(() => {
            expect(useDispatch).toHaveBeenCalledTimes(1); // Ensure dispatch was called
            expect(appsActions.handleBindingClick).toHaveBeenCalledTimes(1);
            expect(appsActions.postEphemeralCallResponseForChannel).toHaveBeenCalledTimes(1);
        });
    });

    test('Processes handleBinding, returns AppCallResponseTypes.Form', async () => {
        jest.spyOn(appsActions, 'handleBindingClick').mockReturnValueOnce(() => {
            return Promise.resolve({
                data: {
                    type: AppCallResponseTypes.FORM,
                    form: {
                        submit: {
                            path: '/call/path',
                        },
                    },
                },
            });
        });

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, bindingState,
        );

        const menuItem = screen.getByText('App 1 Channel Header');
        expect(menuItem).toBeInTheDocument();

        await userEvent.click(menuItem);
        await waitFor(() => {
            // expect(useDispatch).toHaveBeenCalledTimes(1); // Ensure dispatch was called
            expect(appsActions.handleBindingClick).toHaveBeenCalledTimes(1);
            expect(appsActions.openAppsModal).toHaveBeenCalledTimes(1);
        });
    });

    test('Processes handleBinding, returns Error', async () => {
        jest.spyOn(appsActions, 'handleBindingClick').mockReturnValueOnce(() => {
            return Promise.resolve({
                error: {
                    type: AppCallResponseTypes.ERROR,
                    text: 'Error returned from method',
                },
            });
        });

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={true}
                />
            </WithTestMenuContext>, bindingState,
        );

        const menuItem = screen.getByText('App 1 Channel Header');
        expect(menuItem).toBeInTheDocument();

        await userEvent.click(menuItem);
        await waitFor(() => {
            // expect(useDispatch).toHaveBeenCalledTimes(1); // Ensure dispatch was called
            expect(appsActions.handleBindingClick).toHaveBeenCalledTimes(1);
            expect(appsActions.postEphemeralCallResponseForChannel).toHaveBeenCalledTimes(1);
        });
    });

    test('renders the component correctly, with one extended component, isDropDown false', async () => {
        const action = jest.fn();
        const pluginState = {
            plugins: {
                components: {
                    MobileChannelHeaderButton: [
                        {
                            id: 'someid',
                            pluginId: 'pluginid',
                            icon: <i className='fa fa-anchor'/>,
                            action,
                            dropdownText: 'some dropdown text',
                        },
                    ],
                },
            },
        };

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={false}
                />
            </WithTestMenuContext>, pluginState,
        );
        const button = screen.getByRole('button');
        expect(button).toBeInTheDocument();
        await userEvent.click(button);
        expect(action).toHaveBeenCalledTimes(1);
    });

    test('renders the component correctly, with one extended appbinding, isDropDown false', async () => {
        jest.spyOn(appsActions, 'handleBindingClick').mockReturnValueOnce(() => {
            return Promise.resolve({
                data: {
                    type: AppCallResponseTypes.OK,
                },
            });
        });

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={false}
                />
            </WithTestMenuContext>, bindingState,
        );
        const button = screen.getByRole('button');
        expect(button).toBeInTheDocument();
        await userEvent.click(button);
        await waitFor(() => {
            expect(appsActions.handleBindingClick).toHaveBeenCalledTimes(1);
        });
    });

    test('renders noting if multiple appbindings or components isDropDown false', () => {
        const pluginState = {
            plugins: {
                components: {
                    MobileChannelHeaderButton: [
                        {
                            id: 'someid',
                            pluginId: 'pluginid',
                            icon: <i className='fa fa-anchor'/>,
                            action: jest.fn(),
                            dropdownText: 'some dropdown text',
                        },
                    ],
                },
            },
        };
        const bothState = {
            ...bindingState,
            ...pluginState,
        };

        renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={channel}
                    isDropdown={false}
                />
            </WithTestMenuContext>, bothState,
        );
        const button = screen.queryByRole('button');
        expect(button).toBeNull();
    });

    describe('calling plugins', () => {
        const calls = makeStartMenuCallButton(false, {
            icon: <button><i className='icon icon-phone'/>{'Plugin start call'}</button>,
            labels: <button><i className='icon icon-phone'/>{'Plugin dropdown'}</button>,
        });
        const meet = makeCallButton(false, {
            id: 'meet',
            pluginId: 'com.mattermost.google-meet',
            icon: <button aria-label='Start Google Meet'><svg/></button>,
            labels: <button><svg/><div><span>{'Start Google Meet'}</span><span>{'In this channel'}</span></div></button>,
        });
        const withHeaderButtons = (state: ReturnType<typeof makeState>, headerButtons: object[] = []) => ({
            ...state,
            plugins: {...state.plugins, components: {...state.plugins.components, MobileChannelHeaderButton: headerButtons}},
        });
        const renderMenu = (state: object, isDropdown = true) => renderWithContext(
            <WithTestMenuContext>
                <MobileChannelHeaderPlugins
                    channel={dmChannel}
                    isDropdown={isDropdown}
                />
            </WithTestMenuContext>,
            state,
            callsRenderOptions,
        );
        const rowNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

        test('offers Mattermost Calls\' own Start call first, then the other calling plugins drawn from their markup', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [meet, calls]}), pluginState.plugins.components.MobileChannelHeaderButton));

            expect(rowNames()).toEqual(['Start call', 'Start Google MeetIn this channel', 'some dropdown text']);
            expect(screen.queryByText('Plugin dropdown')).not.toBeInTheDocument();
        });

        test('starts Mattermost Calls\' call in the channel when its row is chosen', async () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls, meet]})));

            await userEvent.click(screen.getByRole('menuitem', {name: 'Start call'}));
            await waitFor(() => expect(calls.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        });

        test('starts another plugin\'s call in the channel when its row is chosen', async () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls, meet]})));

            await userEvent.click(screen.getByRole('menuitem', {name: /Start Google Meet/}));
            await waitFor(() => expect(meet.startCallAction).toHaveBeenCalledWith(dmChannel, channelMember));
        });

        test('offers Join call when a call is going in the channel', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls], sessions: {[dmChannel.id]: {session1: {user_id: userId}}}})));

            expect(rowNames()).toEqual(['Join call']);
        });

        test('shows In call, which can\'t be chosen, while in the call', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls], ...inCall})));

            expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveAttribute('aria-disabled', 'true');
        });

        test('leaves out Mattermost Calls where it can\'t run, keeping the other plugins', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls, meet], callsInstalled: false})));

            expect(rowNames()).toEqual(['Start Google MeetIn this channel']);
        });

        test('adds no separator for Mattermost Calls where it can\'t run and is the only calling plugin', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls], callsInstalled: false}), pluginState.plugins.components.MobileChannelHeaderButton));

            expect(rowNames()).toEqual(['some dropdown text']);
            expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        });

        test('adds no separator for a calling plugin whose markup has no label', () => {
            const iconOnly = {...meet, icon: <svg/>, labels: undefined};
            renderMenu(withHeaderButtons(makeState({callButtons: [calls, iconOnly], callsInstalled: false}), pluginState.plugins.components.MobileChannelHeaderButton));

            expect(rowNames()).toEqual(['some dropdown text']);
            expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        });

        test('leaves out a calling plugin with no start action', () => {
            renderMenu(withHeaderButtons(makeState({callButtons: [calls, {...meet, startCallAction: undefined}]})));

            expect(rowNames()).toEqual(['Start call']);
        });

        test('adds nothing to the channel header itself', () => {
            const {container} = renderMenu(withHeaderButtons(makeState({callButtons: [calls, meet]})), false);

            expect(container).toBeEmptyDOMElement();
        });
    });
});
