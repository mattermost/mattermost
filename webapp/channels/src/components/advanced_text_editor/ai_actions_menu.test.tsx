// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import React from 'react';

import * as Menu from 'components/menu';

import {testPluginComponentErrorHandling} from 'tests/helpers/plugin_error_handling';
import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import type {PostDraft} from 'types/store/draft';

import AIActionsMenu from './ai_actions_menu';

const mockDraft: PostDraft = {
    message: 'Test message',
    fileInfos: [],
    uploadsInProgress: [],
    createAt: 0,
    updateAt: 0,
    channelId: 'channel1',
    rootId: '',
    metadata: {},
};

function getBaseProps() {
    return {
        draft: mockDraft,
        getSelectedText: jest.fn(() => ({start: 0, end: 0})),
        updateText: jest.fn(),
        channelId: 'channel1',
        isRHS: false,
    };
}

const hoverMeItem = {
    id: 'plugin1',
    pluginId: 'test-plugin',
    component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
    icon: <span>{'icon'}</span>,
    text: 'Hover Me',
    sortOrder: 1,
};

const stateWithPluginItems = (items: unknown[]) =>
    ({
        entities: {
            general: {config: {}},
            preferences: {myPreferences: {}},
            users: {currentUserId: 'user1'},
        },
        plugins: {
            components: {
                AIActionMenuItem: items,
            },
        },
    }) as any;

describe('AIActionsMenu', () => {
    test('does not render when there are no plugin items and rewrite is disabled', () => {
        const {container} = renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            stateWithPluginItems([]),
        );
        expect(container.innerHTML).toBe('');
    });

    test('closes the AI Actions menu when Rewrite is chosen, then invokes onOpenRewrite', async () => {
        const onOpenRewrite = jest.fn();

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={true}
                onOpenRewrite={onOpenRewrite}
            />,
            stateWithPluginItems([]),
        );

        await userEvent.click(screen.getByRole('button', {name: 'AI Actions'}));
        await userEvent.click(await screen.findByRole('menuitem', {name: 'Rewrite'}));

        await waitFor(() => {
            expect(screen.queryByRole('menu', {name: 'AI Actions'})).not.toBeInTheDocument();
            expect(onOpenRewrite).toHaveBeenCalledTimes(1);
        });
    });

    test('renders plugin items sorted by sortOrder and invokes action items on click', async () => {
        const mockAction = jest.fn();
        const baseProps = getBaseProps();

        renderWithContext(
            <AIActionsMenu
                {...baseProps}
                aiRewriteEnabled={false}
            />,
            stateWithPluginItems([
                {
                    id: 'plugin2',
                    pluginId: 'test-plugin',
                    action: mockAction,
                    icon: <span>{'icon2'}</span>,
                    text: 'Second Action',
                    sortOrder: 20,
                },
                {
                    id: 'plugin1',
                    pluginId: 'test-plugin',
                    component: () => <div>{'First'}</div>,
                    icon: <span>{'icon1'}</span>,
                    text: 'First Action',
                    sortOrder: 10,
                },
            ]),
        );

        await userEvent.click(screen.getByRole('button', {name: 'AI Actions'}));
        const items = await screen.findAllByRole('menuitem');
        expect(items[0]).toHaveTextContent('First Action');
        expect(items[0]).toHaveAttribute('aria-haspopup', 'true');
        expect(items[1]).toHaveTextContent('Second Action');
        expect(items[1]).not.toHaveAttribute('aria-haspopup');

        await userEvent.click(items[1]);
        await waitFor(() => {
            expect(mockAction).toHaveBeenCalledWith({
                draft: baseProps.draft,
                getSelectedText: baseProps.getSelectedText,
                updateText: baseProps.updateText,
                channelId: baseProps.channelId,
                isRHS: baseProps.isRHS,
            });
        });
    });

    test('renders plugin component in submenu on hover with isRHS prop', async () => {
        let receivedProps: any = null;
        const MockPluginComponent = (props: any) => {
            receivedProps = props;
            return <div data-testid='plugin-submenu'>{'Plugin Content'}</div>;
        };

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                isRHS={true}
                aiRewriteEnabled={false}
            />,
            stateWithPluginItems([
                {
                    ...hoverMeItem,
                    component: MockPluginComponent,
                },
            ]),
        );

        await userEvent.click(screen.getByRole('button', {name: 'AI Actions'}));
        fireEvent.mouseEnter(await screen.findByRole('menuitem', {name: /Hover Me/}));

        expect(await screen.findByTestId('plugin-submenu')).toBeInTheDocument();
        expect(receivedProps.isRHS).toBe(true);
        expect(receivedProps.channelId).toBe('channel1');
    });

    test('embedded mode opens rewrite with null anchor on click instead of hover', async () => {
        const onOpenRewrite = jest.fn();

        renderWithContext(
            <Menu.Container
                menuButton={{id: 'plus-btn', children: '+'}}
                menu={{id: 'plus-menu', 'aria-label': 'Message options', compass: true}}
            >
                <AIActionsMenu
                    {...getBaseProps()}
                    embedded={true}
                    aiRewriteEnabled={true}
                    onOpenRewrite={onOpenRewrite}
                />
            </Menu.Container>,
            stateWithPluginItems([hoverMeItem]),
        );

        await userEvent.click(screen.getByRole('button', {name: '+'}));
        const rewriteItem = await screen.findByRole('menuitem', {name: 'Rewrite'});
        fireEvent.mouseEnter(rewriteItem);
        expect(onOpenRewrite).not.toHaveBeenCalled();

        await userEvent.click(rewriteItem);
        await waitFor(() => {
            expect(onOpenRewrite).toHaveBeenCalledWith(null);
        });
    });

    test('clicking or pressing Tab inside a plugin submenu does not close the parent Compass menu', async () => {
        const onPluginControlClick = jest.fn();
        const MockPluginComponent = () => (
            <div data-testid='plugin-submenu'>
                <input aria-label='Filter skills' />
                <button
                    type='button'
                    onClick={onPluginControlClick}
                >
                    {'Select agent'}
                </button>
            </div>
        );

        renderWithContext(
            <Menu.Container
                menuButton={{id: 'plus-btn', children: '+'}}
                menu={{id: 'plus-menu', 'aria-label': 'Message options', compass: true}}
            >
                <AIActionsMenu
                    {...getBaseProps()}
                    embedded={true}
                    aiRewriteEnabled={false}
                />
            </Menu.Container>,
            stateWithPluginItems([
                {
                    ...hoverMeItem,
                    component: MockPluginComponent,
                },
            ]),
        );

        await userEvent.click(screen.getByRole('button', {name: '+'}));
        fireEvent.mouseEnter(await screen.findByRole('menuitem', {name: /Hover Me/}));

        const innerButton = await screen.findByRole('button', {name: 'Select agent'});
        await userEvent.click(innerButton);

        const plusButton = document.getElementById('plus-btn');
        expect(onPluginControlClick).toHaveBeenCalledTimes(1);
        expect(plusButton).toHaveAttribute('aria-expanded', 'true');
        expect(document.getElementById('plus-menu')).toBeInTheDocument();
        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();

        const innerInput = screen.getByRole('textbox', {name: 'Filter skills'});
        innerInput.focus();
        fireEvent.keyDown(innerInput, {key: 'Tab', code: 'Tab', keyCode: 9});

        expect(plusButton).toHaveAttribute('aria-expanded', 'true');
        expect(document.getElementById('plus-menu')).toBeInTheDocument();
        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();
    });

    testPluginComponentErrorHandling((pluginComponent) => {
        renderWithContext(
            <ul role='menu'>
                <AIActionsMenu
                    {...getBaseProps()}
                    embedded={true}
                    aiRewriteEnabled={false}
                />
            </ul>,
            stateWithPluginItems([
                {
                    ...pluginComponent,
                    icon: <span>{'icon'}</span>,
                    text: 'Hover Me',
                    sortOrder: 1,
                },
            ]),
        );

        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);
    });
});
