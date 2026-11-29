// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, fireEvent} from '@testing-library/react';
import React from 'react';

import {testPluginComponentErrorHandling} from 'tests/helpers/plugin_error_handling';
import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import type {PostDraft} from 'types/store/draft';

import AIActionsMenu from './ai_actions_menu';
import {COMPOSER_PLUS_MENU_ID, ComposerSubmenuHoverProvider, submenuPointerDestination, useComposerSubmenuHover} from './composer_submenu_hover';
import {RewriteAction} from './rewrite_action';
import type {RewriteMenuProps} from './rewrite_menu';

jest.mock('./rewrite_menu', () => ({
    ...jest.requireActual('./rewrite_menu'),
    RewriteSubmenu: ({draftMessage}: any) => (
        draftMessage?.trim() ? <div data-testid='rewrite-submenu'>{'Rewrite Items'}</div> : null
    ),
    RewriteSubMenuHeader: () => (
        <div data-testid='rewrite-submenu-header'>{'Rewrite Header'}</div>
    ),
    RewriteSubMenuFooter: ({isProcessing, originalMessage, lastAction}: any) => (
        !isProcessing && originalMessage && lastAction ? <div data-testid='rewrite-submenu-footer'>{'Rewrite Footer'}</div> : null
    ),
}));

jest.mock('components/menu', () => {
    const react = jest.requireActual('react');
    return {
        ...jest.requireActual('components/menu'),
        Container: ({children, menuButton, menu}: any) => {
            react.useEffect(() => {
                menu?.onToggle?.(true);
            }, []);
            return (
                <div>
                    <div>{menuButton.children}</div>
                    <ul role='menu'>{children}</ul>
                </div>
            );
        },
        Item: ({labels, onClick, leadingElement, trailingElements, onMouseEnter, onMouseLeave, onKeyDown, children, ...rest}: any) => (
            <li
                role='menuitem'
                onClick={onClick}
                onMouseEnter={onMouseEnter}
                onMouseLeave={onMouseLeave}
                onKeyDown={onKeyDown}
                aria-haspopup={rest['aria-haspopup']}
                aria-expanded={rest['aria-expanded']}
            >
                {leadingElement}
                {labels}
                {trailingElements}
                {children}
            </li>
        ),
        Separator: () => <li role='separator'/>,
    };
});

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

function getRewriteMenuProps(): RewriteMenuProps {
    return {
        isProcessing: false,
        isMenuOpen: false,
        setIsMenuOpen: jest.fn(),
        draftMessage: 'Test message',
        prompt: '',
        setPrompt: jest.fn(),
        selectedAgentId: 'agent1',
        setSelectedAgentId: jest.fn(),
        agents: [],
        originalMessage: '',
        lastAction: RewriteAction.CUSTOM,
        onMenuAction: jest.fn(() => () => {}),
        onCustomPromptKeyDown: jest.fn(),
        onCancelProcessing: jest.fn(),
        onUndoMessage: jest.fn(),
        onRegenerateMessage: jest.fn(),
        customPromptRef: React.createRef<HTMLInputElement>(),
        openMenu: jest.fn(),
    };
}

describe('AIActionsMenu', () => {
    test('should not render when there are no plugin items and rewrite is disabled', () => {
        const {container} = renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [],
                    },
                },
            } as any,
        );
        expect(container.innerHTML).toBe('');
    });

    test('should render menu with rewrite item when rewrite is enabled', () => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={true}
                rewriteMenuProps={getRewriteMenuProps()}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [],
                    },
                },
            } as any,
        );

        expect(screen.getByText('Rewrite')).toBeInTheDocument();
    });

    test('should render plugin items from Redux store', () => {
        const MockPluginComponent = () => <div data-testid='plugin-component'>{'Plugin Content'}</div>;

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: MockPluginComponent,
                                icon: <span>{'icon'}</span>,
                                text: 'Test Action',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );
        expect(screen.getByText('Test Action')).toBeInTheDocument();
    });

    test('should render plugin items sorted by sortOrder', () => {
        const MockComponent1 = () => <div>{'First'}</div>;
        const MockComponent2 = () => <div>{'Second'}</div>;

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin2',
                                pluginId: 'test-plugin',
                                component: MockComponent2,
                                icon: <span>{'icon2'}</span>,
                                text: 'Second Action',
                                sortOrder: 20,
                            },
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: MockComponent1,
                                icon: <span>{'icon1'}</span>,
                                text: 'First Action',
                                sortOrder: 10,
                            },
                        ],
                    },
                },
            } as any,
        );
        const items = screen.getAllByRole('menuitem');
        expect(items[0]).toHaveTextContent('First Action');
        expect(items[1]).toHaveTextContent('Second Action');
    });

    test('should render separator between plugin items and rewrite when both are present', () => {
        const MockComponent = () => <div>{'Plugin'}</div>;

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={true}
                rewriteMenuProps={getRewriteMenuProps()}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: MockComponent,
                                icon: <span>{'icon'}</span>,
                                text: 'Plugin Action',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );
        expect(screen.getByRole('separator')).toBeInTheDocument();
        expect(screen.getByText('Plugin Action')).toBeInTheDocument();
        expect(screen.getByText('Rewrite')).toBeInTheDocument();
    });

    test('should not render separator when only rewrite items are present', () => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={true}
                rewriteMenuProps={getRewriteMenuProps()}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [],
                    },
                },
            } as any,
        );
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
    });

    test('should call action with correct props when action item is clicked', () => {
        const mockAction = jest.fn();
        const baseProps = getBaseProps();

        renderWithContext(
            <AIActionsMenu
                {...baseProps}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'action1',
                                pluginId: 'test-plugin',
                                action: mockAction,
                                icon: <span>{'icon'}</span>,
                                text: 'Quick Action',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        fireEvent.click(screen.getByText('Quick Action'));

        expect(mockAction).toHaveBeenCalledTimes(1);
        expect(mockAction).toHaveBeenCalledWith({
            draft: baseProps.draft,
            getSelectedText: baseProps.getSelectedText,
            updateText: baseProps.updateText,
            channelId: baseProps.channelId,
            isRHS: baseProps.isRHS,
        });
    });

    test('should render chevron for component items but not for action items', () => {
        const MockComponent = () => <div>{'Plugin'}</div>;

        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'submenu1',
                                pluginId: 'test-plugin',
                                component: MockComponent,
                                icon: <span>{'icon1'}</span>,
                                text: 'Submenu Item',
                                sortOrder: 1,
                            },
                            {
                                id: 'action1',
                                pluginId: 'test-plugin',
                                action: jest.fn(),
                                icon: <span>{'icon2'}</span>,
                                text: 'Action Item',
                                sortOrder: 2,
                            },
                        ],
                    },
                },
            } as any,
        );

        const submenuItem = screen.getByText('Submenu Item').closest('li')!;
        const actionItem = screen.getByText('Action Item').closest('li')!;

        expect(submenuItem).toHaveAttribute('aria-haspopup', 'menu');
        expect(actionItem).not.toHaveAttribute('aria-haspopup');
    });

    test('should render plugin component in submenu on hover with correct props including isRHS', () => {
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
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: MockPluginComponent,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);

        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();
        expect(receivedProps).not.toBeNull();
        expect(receivedProps.isRHS).toBe(true);
        expect(receivedProps.channelId).toBe('channel1');
        expect(receivedProps.draft).toBeDefined();
        expect(receivedProps.getSelectedText).toBeDefined();
        expect(receivedProps.updateText).toBeDefined();
    });

    test('wraps a plugin panel in the padded menu surface and does not strip that padding', () => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);

        // The surface supplies the outer vertical padding, so the host never strips it.
        const surface = screen.getByTestId('plugin-submenu').closest('.menu_menuStyled__surface');
        expect(surface).not.toBeNull();
        expect(surface).not.toHaveClass('menu_menuStyled__surface--flush');
    });

    test('should close the submenu when the pointer moves to another row', async () => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                            {
                                id: 'plugin2',
                                pluginId: 'test-plugin',
                                action: () => {},
                                icon: <span>{'icon'}</span>,
                                text: 'Do Something',
                                sortOrder: 2,
                            },
                        ],
                    },
                },
            } as any,
        );

        const submenuItem = screen.getByText('Hover Me').closest('li')!;
        fireEvent.mouseEnter(submenuItem);
        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();

        fireEvent.mouseEnter(screen.getByText('Do Something').closest('li')!);
        await waitFor(() => {
            expect(screen.queryByTestId('plugin-submenu')).not.toBeInTheDocument();
        });
    });

    test('should keep the submenu open while the pointer is in its panel', async () => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        const submenuItem = screen.getByText('Hover Me').closest('li')!;
        fireEvent.mouseEnter(submenuItem);
        const panel = screen.getByTestId('plugin-submenu');
        fireEvent.mouseLeave(submenuItem, {relatedTarget: panel});

        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 120));
        });

        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();
    });

    test('places a skill submenu inside the parent menu and flips it when it leaves the viewport', async () => {
        const originalRect = HTMLElement.prototype.getBoundingClientRect;
        let anchorRect = {
            x: 0,
            y: 0,
            top: 0,
            left: 0,
            right: 10,
            bottom: 10,
            width: 10,
            height: 10,
            toJSON() {
                return {};
            },
        };
        HTMLElement.prototype.getBoundingClientRect = function rect() {
            if (this.classList?.contains('menu_submenuAnchor')) {
                return anchorRect as DOMRect;
            }
            return originalRect.call(this);
        };

        try {
            renderWithContext(
                <AIActionsMenu
                    {...getBaseProps()}
                    aiRewriteEnabled={false}
                />,
                {
                    entities: {
                        general: {config: {}},
                        preferences: {myPreferences: {}},
                        users: {currentUserId: 'user1'},
                    },
                    plugins: {
                        components: {
                            AIActionMenuItem: [
                                {
                                    id: 'plugin1',
                                    pluginId: 'test-plugin',
                                    component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                                    icon: <span>{'icon'}</span>,
                                    text: 'Hover Me',
                                    sortOrder: 1,
                                },
                                {
                                    id: 'plugin2',
                                    pluginId: 'test-plugin',
                                    action: () => {},
                                    icon: <span>{'icon'}</span>,
                                    text: 'Do Something',
                                    sortOrder: 2,
                                },
                            ],
                        },
                    },
                } as any,
            );

            const row = screen.getByText('Hover Me').closest('li')!;
            fireEvent.mouseEnter(row);

            const anchor = document.querySelector('.menu_submenuAnchor');
            expect(anchor).not.toBeNull();
            expect(screen.getByRole('menu')).toContainElement(anchor as HTMLElement);
            expect(anchor).toHaveAttribute('data-x', 'right');
            expect(anchor).toHaveAttribute('data-y', 'down');
            expect(anchor?.querySelector('.menu_menuStyled__surface--origin-top-left')).not.toBeNull();

            fireEvent.mouseEnter(screen.getByText('Do Something').closest('li')!);
            await waitFor(() => {
                expect(screen.queryByTestId('plugin-submenu')).not.toBeInTheDocument();
            });

            anchorRect = {
                ...anchorRect,
                right: window.innerWidth + 40,
                bottom: window.innerHeight + 40,
            };
            fireEvent.mouseEnter(row);

            const flipped = document.querySelector('.menu_submenuAnchor');
            expect(flipped).toHaveAttribute('data-x', 'left');
            expect(flipped).toHaveAttribute('data-y', 'up');
            expect(flipped?.querySelector('.menu_menuStyled__surface--origin-bottom-right')).not.toBeNull();

            fireEvent.mouseEnter(screen.getByText('Do Something').closest('li')!);
            expect(document.querySelector('.menu_submenuAnchor')).toHaveAttribute('data-x', 'left');
            expect(document.querySelector('.menu_submenuAnchor')).toHaveAttribute('data-y', 'up');

            await waitFor(() => {
                expect(screen.queryByTestId('plugin-submenu')).not.toBeInTheDocument();
            });
        } finally {
            HTMLElement.prototype.getBoundingClientRect = originalRect;
        }
    });

    test('closes an embedded submenu when another row in the plus menu is hovered', async () => {
        const baseState = {
            entities: {
                general: {config: {}},
                preferences: {myPreferences: {}},
                users: {currentUserId: 'user1'},
            },
            plugins: {
                components: {
                    AIActionMenuItem: [
                        {
                            id: 'plugin1',
                            pluginId: 'test-plugin',
                            component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                            icon: <span>{'icon'}</span>,
                            text: 'Hover Me',
                            sortOrder: 1,
                        },
                    ],
                },
            },
        };

        function Harness() {
            const {claimRow} = useComposerSubmenuHover();
            return (
                <>
                    <button
                        type='button'
                        onMouseEnter={() => claimRow('other')}
                    >
                        {'Other row'}
                    </button>
                    <AIActionsMenu
                        {...getBaseProps()}
                        embedded={true}
                        parentOpen={true}
                        aiRewriteEnabled={false}
                    />
                </>
            );
        }

        renderWithContext(
            <ComposerSubmenuHoverProvider>
                <Harness/>
            </ComposerSubmenuHoverProvider>,
            baseState as any,
        );

        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);
        expect(screen.getByTestId('plugin-submenu')).toBeInTheDocument();

        fireEvent.mouseEnter(screen.getByRole('button', {name: 'Other row', hidden: true}));
        await waitFor(() => {
            expect(screen.queryByTestId('plugin-submenu')).not.toBeInTheDocument();
        });
    });

    test('treats a nested menu item as part of the open panel', () => {
        const nestedItem = document.createElement('div');
        nestedItem.setAttribute('role', 'menuitem');
        document.body.appendChild(nestedItem);

        expect(submenuPointerDestination(nestedItem, null, null)).toBe('stay');
        nestedItem.remove();
    });

    test('treats another plus-menu row as leaving the panel', () => {
        const parentMenu = document.createElement('ul');
        parentMenu.id = COMPOSER_PLUS_MENU_ID;
        const otherRow = document.createElement('li');
        otherRow.setAttribute('role', 'menuitem');
        parentMenu.appendChild(otherRow);
        document.body.appendChild(parentMenu);

        expect(submenuPointerDestination(otherRow, null, null)).toBe('close');
        parentMenu.remove();
    });

    test('opens rewrite from a click instead of a hover submenu', () => {
        const openMenu = jest.fn();

        renderWithContext(
            <ComposerSubmenuHoverProvider>
                <AIActionsMenu
                    {...getBaseProps()}
                    embedded={true}
                    parentOpen={true}
                    aiRewriteEnabled={true}
                    rewriteMenuProps={{
                        ...getRewriteMenuProps(),
                        openMenu,
                    }}
                />
            </ComposerSubmenuHoverProvider>,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                id: 'plugin1',
                                pluginId: 'test-plugin',
                                component: () => <div data-testid='plugin-submenu'>{'Plugin Content'}</div>,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);
        expect(openMenu).not.toHaveBeenCalled();

        fireEvent.mouseEnter(screen.getByText('Rewrite').closest('li')!);
        expect(openMenu).not.toHaveBeenCalled();
        expect(screen.queryByTestId('rewrite-submenu')).not.toBeInTheDocument();

        fireEvent.click(screen.getByText('Rewrite').closest('li')!);
        expect(openMenu).toHaveBeenCalled();
    });

    testPluginComponentErrorHandling((pluginComponent) => {
        renderWithContext(
            <AIActionsMenu
                {...getBaseProps()}
                aiRewriteEnabled={false}
            />,
            {
                entities: {
                    general: {config: {}},
                    preferences: {myPreferences: {}},
                    users: {currentUserId: 'user1'},
                },
                plugins: {
                    components: {
                        AIActionMenuItem: [
                            {
                                ...pluginComponent,
                                icon: <span>{'icon'}</span>,
                                text: 'Hover Me',
                                sortOrder: 1,
                            },
                        ],
                    },
                },
            } as any,
        );

        // The plugin component is only rendered once its submenu is opened by hovering the menu item.
        fireEvent.mouseEnter(screen.getByText('Hover Me').closest('li')!);
    });
});
