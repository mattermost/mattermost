// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {DotsVerticalIcon} from '@mattermost/compass-icons/components';
import {GenericModal} from '@mattermost/components';

import ModalController from 'components/modal_controller';

import {
    renderWithContext,
    screen,
    userEvent,
    waitFor,
    waitForElementToBeRemoved,
} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import {Menu} from './menu';
import {MenuItem} from './menu_item';
import {SubMenu} from './sub_menu';

describe('menu click handlers', () => {
    test('should be able to open a React Bootstrap modal with the mouse', async () => {
        renderWithContext(
            <MenuWithModal/>,
        );

        expect(screen.queryByText('Open modal')).not.toBeInTheDocument();
        expect(screen.queryByText('A Modal')).not.toBeInTheDocument();

        // Click to open the menu
        await userEvent.click(screen.getByLabelText('menu with modal button'));

        expect(screen.getByText('Open modal')).toBeInTheDocument();

        // Click to open the modal
        await userEvent.click(screen.getByText('Open modal'));

        // Wait for the menu to close before the modal will be opened
        await waitForElementToBeRemoved(() => screen.queryByText('Open modal'));

        expect(screen.getByText('A Modal')).toBeInTheDocument();
    });

    for (const enterOrSpace of ['enter', 'space']) {
        const key = enterOrSpace === 'space' ? ' ' : '{enter}';

        test(`should be able to open a React Bootstrap modal with the keyboard using the ${enterOrSpace} key`, async () => {
            renderWithContext(
                <MenuWithModal/>,
            );

            expect(screen.queryByText('Open modal')).not.toBeInTheDocument();
            expect(screen.queryByText('A Modal')).not.toBeInTheDocument();

            expect(document.body).toHaveFocus();

            // Tab to select the menu button
            await userEvent.tab();

            expect(screen.getByLabelText('menu with modal button')).toHaveFocus();

            // Press the key to open the menu
            await userEvent.keyboard(key);

            expect(screen.getByText('Open modal')).toBeInTheDocument();

            // Press the down arrow twice to select the menu item we want
            await userEvent.keyboard('{arrowdown}{arrowdown}');

            expect(screen.getByText('Open modal').closest('li')).toHaveFocus();

            // Press the key to open the modal
            await userEvent.keyboard(key);

            // Wait for the menu to close before the modal will be opened
            await waitForElementToBeRemoved(() => screen.queryByText('Open modal'));

            expect(screen.getByText('A Modal')).toBeInTheDocument();
        });
    }

    test('should be able to open a React Bootstrap modal from a submenu with the mouse', async () => {
        renderWithContext(
            <MenuWithSubMenuModal/>,
        );

        expect(screen.queryByText('Open submenu')).not.toBeInTheDocument();
        expect(screen.queryByText('Open modal')).not.toBeInTheDocument();
        expect(screen.queryByText('A Modal')).not.toBeInTheDocument();

        // Click to open the menu
        await userEvent.click(screen.getByLabelText('menu with modal button'));

        expect(screen.getByText('Open submenu')).toBeInTheDocument();
        expect(screen.queryByText('Open model from submenu')).not.toBeInTheDocument();

        // Hover to open the submenu
        await userEvent.hover(screen.getByText('Open submenu'));

        expect(screen.getByText('Open modal from submenu')).toBeInTheDocument();

        // Click to open the modal
        await userEvent.click(screen.getByText('Open modal from submenu'));

        // Wait for the menu and submenu to close before the modal will be opened
        await waitFor(() => {
            expect(screen.queryByText('Open modal from submenu')).not.toBeInTheDocument();
            expect(screen.queryByText('Open submenu')).not.toBeInTheDocument();
        });

        expect(screen.getByText('A Modal')).toBeInTheDocument();
    });

    for (const enterOrSpace of ['enter', 'space']) {
        const key = enterOrSpace === 'space' ? ' ' : '{enter}';

        test(`should be able to open a React Bootstrap modal with the keyboard using the ${enterOrSpace} key`, async () => {
            renderWithContext(
                <MenuWithSubMenuModal/>,
            );

            expect(screen.queryByText('Open submenu')).not.toBeInTheDocument();
            expect(screen.queryByText('Open modal')).not.toBeInTheDocument();
            expect(screen.queryByText('A Modal')).not.toBeInTheDocument();

            expect(document.body).toHaveFocus();

            // Tab to select the menu button
            await userEvent.tab();

            expect(screen.getByLabelText('menu with modal button')).toHaveFocus();

            // Press the key to open the menu
            await userEvent.keyboard(key);

            expect(screen.getByText('Open submenu')).toBeInTheDocument();
            expect(screen.queryByText('Open model from submenu')).not.toBeInTheDocument();

            // Press the down arrow to select the submenu item
            await userEvent.keyboard('{arrowdown}');

            expect(screen.getByText('Open submenu').closest('li')).toHaveFocus();

            // Press the right arrow to open the submenu
            await userEvent.keyboard('{arrowright}');

            expect(screen.getByText('Open modal from submenu')).toBeInTheDocument();

            // Press the down arrow once to focus first submenu item and then twice more to select the one we want
            await userEvent.keyboard('{arrowdown}{arrowdown}');

            expect(screen.getByText('Open modal from submenu').closest('li')).toHaveFocus();

            // Press the key to open the modal
            await userEvent.keyboard(key);

            // Wait for the menu and submenu to close before the modal will be opened
            await waitForElementToBeRemoved(() => screen.queryByText('Open submenu'));

            expect(screen.getByText('A Modal')).toBeInTheDocument();
        });
    }
});

function MenuWithModal() {
    const [showModal, setShowModal] = useState(false);

    let modal;
    if (showModal) {
        modal = (
            <GenericModal
                show={showModal}
                confirmButtonText='Confirm button'
                modalHeaderText='A Modal'
                onExited={() => setShowModal(false)}
            >
                {'The contents of A Modal'}
            </GenericModal>
        );
    }

    return (
        <>
            <Menu
                menu={{
                    id: 'Menu',
                }}
                menuButton={{
                    id: 'Menu-Button',
                    'aria-label': 'menu with modal button',
                    children: <DotsVerticalIcon size={16}/>,
                }}
            >
                <OtherMenuItem/>
                <OtherMenuItem/>
                <MenuItem
                    labels={<span>{'Open modal'}</span>}
                    onClick={() => setShowModal(true)}
                />
            </Menu>
            {modal}
        </>
    );
}

function MenuWithSubMenuModal() {
    const [showModal, setShowModal] = useState(false);

    let modal;
    if (showModal) {
        modal = (
            <GenericModal
                show={showModal}
                confirmButtonText='Confirm button'
                modalHeaderText='A Modal'
                onExited={() => setShowModal(false)}
            >
                {'The contents of A Modal'}
            </GenericModal>
        );
    }

    return (
        <>
            <Menu
                menu={{
                    id: 'Menu',
                }}
                menuButton={{
                    id: 'Menu-Button',
                    'aria-label': 'menu with modal button',
                    children: <DotsVerticalIcon size={16}/>,
                }}
            >
                <OtherMenuItem/>
                <SubMenu
                    id='Menu-SubMenu'
                    labels={<>{'Open submenu'}</>}
                    menuId='Menu-SubMenu-Menu'
                >
                    <OtherMenuItem/>
                    <OtherMenuItem/>
                    <MenuItem
                        labels={<span>{'Open modal from submenu'}</span>}
                        onClick={() => setShowModal(true)}
                    />
                    <OtherMenuItem/>
                </SubMenu>
            </Menu>
            {modal}
        </>
    );
}

function OtherMenuItem(props: any) {
    return (
        <MenuItem
            {...props}
            labels={<>{'Some menu item'}</>}
            onClick={() => {
                throw new Error("don't click me");
            }}
        />
    );
}

/**
 * In mobile view the menu renders as a modal with no MenuContext, so it can only dismiss
 * once the click bubbles up to the list wrapping the menu items. Items that opt out of
 * closing rely on that same mechanism by stopping propagation.
 */
describe('Menu in mobile view', () => {
    const mobileState = {
        views: {
            browser: {
                windowSize: WindowSizes.MOBILE_VIEW,
            },
        },
    };

    const onItemClick = jest.fn();

    beforeEach(() => {
        onItemClick.mockReset();
    });

    function MobileMenu({disableCloseOnSelect}: {disableCloseOnSelect?: boolean}) {
        return (
            <>
                <Menu
                    menu={{id: 'Menu'}}
                    menuButton={{
                        id: 'Menu-Button',
                        'aria-label': 'mobile menu button',
                        children: <DotsVerticalIcon size={16}/>,
                    }}
                >
                    <MenuItem
                        labels={<span>{'Item 1'}</span>}
                        disableCloseOnSelect={disableCloseOnSelect}
                        onClick={onItemClick}
                    />
                </Menu>
                <ModalController/>
            </>
        );
    }

    function menuModal() {
        return document.querySelector('.modal-dialog.menuModal');
    }

    test('opens as a modal and closes when a menu item is selected', async () => {
        renderWithContext(<MobileMenu/>, mobileState);

        await userEvent.click(screen.getByLabelText('mobile menu button'));

        expect(menuModal()).toBeVisible();

        await userEvent.click(screen.getByText('Item 1'));

        expect(onItemClick).toHaveBeenCalledTimes(1);
        expect(menuModal()).toBeNull();
    });

    test('stays open when a menu item opts out of closing on select', async () => {
        renderWithContext(<MobileMenu disableCloseOnSelect={true}/>, mobileState);

        await userEvent.click(screen.getByLabelText('mobile menu button'));

        await userEvent.click(screen.getByText('Item 1'));

        expect(onItemClick).toHaveBeenCalledTimes(1);
        expect(menuModal()).toBeVisible();
    });
});

/**
 * isMenuOpen control transition matrix.
 *
 * Reference: react.dev/learn/you-might-not-need-an-effect#adjusting-some-state-when-a-prop-changes
 *
 * The Menu mirrors the controlled `isMenuOpen` prop into internal state on
 * transition. After the transition, internal state is the source of truth;
 * releasing control (true → undefined) leaves the menu open until the user
 * dismisses, and a controlled-false closes regardless of internal state.
 */
describe('Menu — isMenuOpen control transition matrix', () => {
    function ControllableMenu({forceOpen, onToggle}: {forceOpen?: boolean; onToggle?: (open: boolean) => void}) {
        return (
            <Menu
                menu={{
                    id: 'Menu',
                    isMenuOpen: forceOpen,
                    onToggle,
                }}
                menuButton={{
                    id: 'Menu-Button',
                    'aria-label': 'controlled menu button',
                    children: <DotsVerticalIcon size={16}/>,
                }}
            >
                <MenuItem
                    labels={<span>{'Item 1'}</span>}
                    onClick={() => { /* noop */ }}
                />
            </Menu>
        );
    }

    function getMenu() {
        return screen.queryByText('Item 1');
    }

    describe('uncontrolled (no isMenuOpen prop)', () => {
        test('starts closed; user click opens', async () => {
            renderWithContext(<ControllableMenu/>);

            expect(getMenu()).not.toBeInTheDocument();

            await userEvent.click(screen.getByLabelText('controlled menu button'));

            expect(getMenu()).toBeInTheDocument();
        });

        test('Escape closes the open menu', async () => {
            renderWithContext(<ControllableMenu/>);

            await userEvent.click(screen.getByLabelText('controlled menu button'));
            expect(getMenu()).toBeInTheDocument();

            await userEvent.keyboard('{Escape}');

            await waitForElementToBeRemoved(getMenu);
        });
    });

    describe('controlled mount', () => {
        test('mounting with isMenuOpen={true} opens immediately', () => {
            renderWithContext(<ControllableMenu forceOpen={true}/>);

            expect(getMenu()).toBeInTheDocument();
        });

        test('mounting with isMenuOpen={false} stays closed', () => {
            renderWithContext(<ControllableMenu forceOpen={false}/>);

            expect(getMenu()).not.toBeInTheDocument();
        });
    });

    describe('controlled prop transitions', () => {
        test('undefined → true: opens', () => {
            const {rerender} = renderWithContext(<ControllableMenu/>);
            expect(getMenu()).not.toBeInTheDocument();

            rerender(<ControllableMenu forceOpen={true}/>);

            expect(getMenu()).toBeInTheDocument();
        });

        test('true → false: closes', async () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={true}/>);
            expect(getMenu()).toBeInTheDocument();

            rerender(<ControllableMenu forceOpen={false}/>);

            await waitForElementToBeRemoved(getMenu);
        });

        test('false → true: opens', () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={false}/>);
            expect(getMenu()).not.toBeInTheDocument();

            rerender(<ControllableMenu forceOpen={true}/>);

            expect(getMenu()).toBeInTheDocument();
        });

        test('true → undefined: stays open (releases control)', () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={true}/>);
            expect(getMenu()).toBeInTheDocument();

            rerender(<ControllableMenu/>);

            expect(getMenu()).toBeInTheDocument();
        });

        test('false → undefined: stays closed', () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={false}/>);
            expect(getMenu()).not.toBeInTheDocument();

            rerender(<ControllableMenu/>);

            expect(getMenu()).not.toBeInTheDocument();
        });
    });

    describe('hybrid (controlled prop + user actions)', () => {
        test('uncontrolled-open → controlled-true → controlled-false closes', async () => {
            // The bookmark keyboard-reorder integration relies on this exact
            // sequence: user opens menu (uncontrolled), reorder fallback
            // promotes to controlled-true, then onOverflowOpenChange(false)
            // sets controlled-false, menu must close.
            const {rerender} = renderWithContext(<ControllableMenu/>);
            await userEvent.click(screen.getByLabelText('controlled menu button'));
            expect(getMenu()).toBeInTheDocument();

            // Reorder starts → fallback promotes to controlled-true
            rerender(<ControllableMenu forceOpen={true}/>);
            expect(getMenu()).toBeInTheDocument();

            // Cross overflow→bar → controlled-false issued
            rerender(<ControllableMenu forceOpen={false}/>);

            await waitForElementToBeRemoved(getMenu);
        });

        test('after release, user can dismiss the open menu', async () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={true}/>);
            expect(getMenu()).toBeInTheDocument();

            // Caller releases control; menu stays open in uncontrolled mode
            rerender(<ControllableMenu/>);
            expect(getMenu()).toBeInTheDocument();

            // User dismisses
            await userEvent.keyboard('{Escape}');

            await waitForElementToBeRemoved(getMenu);
        });

        test('after release, user can re-open via the button', async () => {
            const {rerender} = renderWithContext(<ControllableMenu forceOpen={false}/>);
            expect(getMenu()).not.toBeInTheDocument();

            // Caller releases the close command
            rerender(<ControllableMenu/>);
            expect(getMenu()).not.toBeInTheDocument();

            await userEvent.click(screen.getByLabelText('controlled menu button'));

            expect(getMenu()).toBeInTheDocument();
        });
    });

    describe('onToggle callback', () => {
        test('fires (true) when the menu opens via prop', () => {
            const onToggle = jest.fn();
            renderWithContext(
                <ControllableMenu
                    forceOpen={true}
                    onToggle={onToggle}
                />,
            );

            expect(onToggle).toHaveBeenCalledWith(true);
        });

        test('fires (false) when controlled prop closes the menu', async () => {
            const onToggle = jest.fn();
            const {rerender} = renderWithContext(
                <ControllableMenu
                    forceOpen={true}
                    onToggle={onToggle}
                />,
            );
            onToggle.mockClear();

            rerender(
                <ControllableMenu
                    forceOpen={false}
                    onToggle={onToggle}
                />,
            );

            await waitFor(() => expect(onToggle).toHaveBeenCalledWith(false));
        });

        test('fires (false) when user dismisses the menu', async () => {
            const onToggle = jest.fn();
            renderWithContext(
                <ControllableMenu
                    forceOpen={true}
                    onToggle={onToggle}
                />,
            );
            onToggle.mockClear();

            await userEvent.keyboard('{Escape}');

            await waitFor(() => expect(onToggle).toHaveBeenCalledWith(false));
        });
    });
});

describe('Menu with openOnHover', () => {
    // Only a menu opened by a click hides the rest of the page from assistive technology.
    const teamsButton = () => screen.getByRole('button', {name: 'Teams', hidden: true});

    function renderHoverMenu() {
        const onItemClick = jest.fn();
        renderWithContext(
            <>
                <input aria-label='Message'/>
                <Menu
                    menuButton={{id: 'hover-menu-button', children: 'Teams'}}
                    menu={{id: 'hover-menu', 'aria-label': 'Teams menu', openOnHover: true}}
                >
                    <MenuItem
                        id='hover-menu-item'
                        labels={<span>{'Alpha'}</span>}
                        onClick={onItemClick}
                    />
                </Menu>
            </>,
        );
        return {onItemClick};
    }

    test('should open on hover without taking focus, and close when the pointer leaves', async () => {
        renderHoverMenu();
        const message = screen.getByRole('textbox', {name: 'Message'});
        message.focus();

        await userEvent.hover(teamsButton());

        expect(await screen.findByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();
        expect(message).toHaveFocus();

        // The page stays available to assistive technology under a menu opened by hovering.
        expect(screen.getByRole('textbox', {name: 'Message'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Teams'})).toBeInTheDocument();

        await userEvent.unhover(teamsButton());

        await waitFor(() => expect(screen.queryByRole('menuitem', {name: 'Alpha'})).not.toBeInTheDocument());
    });

    test('should stay open while the pointer moves onto the menu, and run its items', async () => {
        const {onItemClick} = renderHoverMenu();

        await userEvent.hover(teamsButton());
        const item = await screen.findByRole('menuitem', {name: 'Alpha'});
        await userEvent.unhover(teamsButton());
        await userEvent.hover(item);
        await userEvent.click(item);

        await waitFor(() => expect(onItemClick).toHaveBeenCalled());
    });

    test('should stay open after the pointer leaves when opened by a click', async () => {
        renderHoverMenu();

        await userEvent.click(teamsButton());
        expect(await screen.findByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();

        await userEvent.unhover(teamsButton());
        await new Promise((resolve) => setTimeout(resolve, 400));

        expect(screen.getByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();
    });

    test('should close on Escape while focus stays outside it', async () => {
        renderHoverMenu();
        screen.getByRole('textbox', {name: 'Message'}).focus();

        await userEvent.hover(teamsButton());
        expect(await screen.findByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();

        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByRole('menuitem', {name: 'Alpha'})).not.toBeInTheDocument());
        expect(screen.getByRole('textbox', {name: 'Message'})).toHaveFocus();
    });

    test('should behave as a click-opened menu once a click takes over, and return focus to the trigger', async () => {
        renderHoverMenu();

        await userEvent.hover(teamsButton());
        expect(await screen.findByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();
        await userEvent.click(teamsButton());

        // Like a click-opened menu, it now hides the rest of the page from assistive technology.
        await waitFor(() => expect(screen.queryByRole('button', {name: 'Teams'})).not.toBeInTheDocument());
        expect(screen.getByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();

        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByRole('menuitem', {name: 'Alpha'})).not.toBeInTheDocument());
        expect(teamsButton()).toHaveFocus();
    });

    test('should leave focus alone after a click took over, when the menu opts out of restoring it', async () => {
        renderWithContext(
            <Menu
                menuButton={{id: 'hover-menu-button', children: 'Teams'}}
                menu={{id: 'hover-menu', 'aria-label': 'Teams menu', openOnHover: true, disableRestoreFocus: true}}
            >
                <MenuItem
                    id='hover-menu-item'
                    labels={<span>{'Alpha'}</span>}
                />
            </Menu>,
        );

        await userEvent.hover(teamsButton());
        expect(await screen.findByRole('menuitem', {name: 'Alpha'})).toBeInTheDocument();
        await userEvent.click(teamsButton());
        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByRole('menuitem', {name: 'Alpha'})).not.toBeInTheDocument());
        expect(teamsButton()).not.toHaveFocus();
    });
});

describe('SubMenu whose items are all disabled', () => {
    test('Escape closes the submenu', async () => {
        renderWithContext(
            <Menu
                menu={{id: 'disabled-sub-menu'}}
                menuButton={{id: 'disabled-sub-menu-button', 'aria-label': 'menu with a disabled submenu', children: <DotsVerticalIcon size={16}/>}}
            >
                <OtherMenuItem/>
                <SubMenu
                    id='disabled-sub-menu-trigger'
                    labels={<>{'Not available'}</>}
                    menuId='disabled-sub-menu-list'
                >
                    <MenuItem
                        disabled={true}
                        labels={<span>{'Disabled item'}</span>}
                    />
                </SubMenu>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('menu with a disabled submenu'));
        await userEvent.hover(screen.getByText('Not available'));
        expect(screen.getByText('Disabled item')).toBeInTheDocument();

        // No item can take focus, so the popover holds it rather than the list
        await waitFor(() => expect(screen.getByText('Disabled item').closest('li')).not.toHaveFocus());
        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByText('Disabled item')).not.toBeInTheDocument());
        expect(screen.getByText('Not available')).toBeInTheDocument();
    });
});

describe('mobile button-triggered menu', () => {
    test('opens MenuModal without setting desktop popover open state or triggering onToggle(true)', async () => {
        const onToggle = jest.fn();
        const mobileState = {
            views: {
                browser: {
                    windowSize: WindowSizes.MOBILE_VIEW,
                },
                modals: {
                    modalState: {},
                    showLaunchingWorkspace: false,
                },
            },
        };

        renderWithContext(
            <>
                <ModalController/>
                <Menu
                    menuButton={{id: 'mobile-dot-btn', children: 'More'}}
                    menu={{id: 'mobile-dot-menu', 'aria-label': 'Post options', onToggle}}
                >
                    <MenuItem
                        id='delete-item'
                        labels={<span>{'Delete'}</span>}
                    />
                </Menu>
            </>,
            mobileState,
        );

        onToggle.mockClear();
        await userEvent.click(screen.getByRole('button', {name: 'More'}));

        expect(await screen.findByText('Delete')).toBeInTheDocument();
        expect(onToggle).not.toHaveBeenCalledWith(true);
        expect(document.getElementById('backdropForMenuComponent')).toBeNull();
    });

    test('a compass menu opens as a popover on mobile rather than a modal', async () => {
        const onItemClick = jest.fn();
        const mobileState = {
            views: {
                browser: {
                    windowSize: WindowSizes.MOBILE_VIEW,
                },
                modals: {
                    modalState: {},
                    showLaunchingWorkspace: false,
                },
            },
        };

        renderWithContext(
            <>
                <ModalController/>
                <Menu
                    menu={{id: 'CompassMenu', compass: true, 'aria-label': 'compass menu'}}
                    menuButton={{
                        id: 'CompassMenu-Button',
                        'aria-label': 'compass menu button',
                        children: <DotsVerticalIcon size={16}/>,
                    }}
                >
                    <MenuItem
                        labels={<span>{'Item 1'}</span>}
                        onClick={onItemClick}
                    />
                </Menu>
            </>,
            mobileState,
        );

        await userEvent.click(screen.getByLabelText('compass menu button'));

        expect(screen.getByText('Item 1')).toBeVisible();
        expect(document.querySelector('.modal-dialog.menuModal')).toBeNull();
        expect(document.querySelector('.menu_menuStyled--compass')).toBeInTheDocument();
    });
});

describe('Menu — compass surface and above-trigger margin', () => {
    const renderUpwardMenu = (compass: boolean) => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'upward-menu-button',
                    'aria-label': 'upward menu button',
                    children: 'Open',
                }}
                menu={{
                    id: 'upward-menu',
                    'aria-label': 'upward menu',
                    compass,
                }}
                anchorOrigin={{vertical: 'top', horizontal: 'left'}}
                transformOrigin={{vertical: 'bottom', horizontal: 'left'}}
            >
                <MenuItem labels={<span>{'Item'}</span>}/>
            </Menu>,
        );
    };

    test('a compass menu that opens above its trigger gets the above class', async () => {
        renderUpwardMenu(true);
        await userEvent.click(screen.getByLabelText('upward menu button'));

        expect(document.querySelector('.menu_menuStyled')).toHaveClass('menu_menuStyled--above');
        expect(document.querySelector('.menu_menuStyled')).toHaveClass('menu_menuStyled--compass');
    });

    test('a non-compass menu keeps the shared margin even when it opens above its trigger', async () => {
        renderUpwardMenu(false);
        await userEvent.click(screen.getByLabelText('upward menu button'));

        expect(document.querySelector('.menu_menuStyled')).toBeInTheDocument();
        expect(document.querySelector('.menu_menuStyled')).not.toHaveClass('menu_menuStyled--above');
    });

    test('a compass submenu renders a child PopoverMenu surface', async () => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'compass-parent-button',
                    'aria-label': 'compass parent button',
                    children: 'Open',
                }}
                menu={{
                    id: 'compass-parent-menu',
                    'aria-label': 'compass parent menu',
                    compass: true,
                }}
            >
                <SubMenu
                    id='compass-sub-trigger'
                    menuId='compass-sub-menu'
                    labels={<span>{'More options'}</span>}
                >
                    <MenuItem labels={<span>{'Sub item'}</span>}/>
                </SubMenu>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('compass parent button'));
        await userEvent.hover(await screen.findByRole('menuitem', {name: 'More options'}));

        expect(await screen.findByRole('menuitem', {name: 'Sub item'})).toBeVisible();
        expect(document.querySelector('.AsSubMenu.menu_menuStyled--compass')).toBeInTheDocument();
    });

    test('a phone tap (compatibility mouseEnter followed by click) opens a Compass submenu instead of opening and immediately closing it', async () => {
        const mobileState = {
            views: {
                browser: {
                    windowSize: WindowSizes.MOBILE_VIEW,
                },
                modals: {
                    modalState: {},
                    showLaunchingWorkspace: false,
                },
            },
        };

        renderWithContext(
            <Menu
                menuButton={{
                    id: 'mobile-compass-parent-button',
                    'aria-label': 'mobile compass parent button',
                    children: 'Open',
                }}
                menu={{
                    id: 'mobile-compass-parent-menu',
                    'aria-label': 'mobile compass parent menu',
                    compass: true,
                }}
            >
                <SubMenu
                    id='mobile-compass-sub-trigger'
                    menuId='mobile-compass-sub-menu'
                    labels={<span>{'Skills'}</span>}
                >
                    <MenuItem labels={<span>{'Manage skills'}</span>}/>
                </SubMenu>
            </Menu>,
            mobileState,
        );

        await userEvent.click(screen.getByLabelText('mobile compass parent button'));
        const trigger = await screen.findByRole('menuitem', {name: 'Skills'});

        // Touch browsers can dispatch a compatibility mouseenter immediately before click.
        await userEvent.hover(trigger);
        await userEvent.click(trigger);

        expect(await screen.findByRole('menuitem', {name: 'Manage skills'})).toBeVisible();
        expect(trigger).toHaveAttribute('aria-expanded', 'true');

        // A second tap closes the submenu.
        await userEvent.click(trigger);
        expect(trigger).toHaveAttribute('aria-expanded', 'false');
    });
});

describe('Menu — submenu keyboard navigation', () => {
    test('a letter typed in a submenu moves focus within the submenu, not the parent menu', async () => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'submenu-keys-button',
                    'aria-label': 'submenu keys button',
                    children: 'Open',
                }}
                menu={{
                    id: 'submenu-keys-menu',
                    'aria-label': 'submenu keys menu',
                }}
            >
                <MenuItem labels={<span>{'Mute'}</span>}/>
                <SubMenu
                    id='submenu-keys-trigger'
                    menuId='submenu-keys-submenu'
                    labels={<span>{'Move to'}</span>}
                >
                    <MenuItem labels={<span>{'Favorites'}</span>}/>
                    <MenuItem labels={<span>{'New Category'}</span>}/>
                </SubMenu>
                <MenuItem labels={<span>{'Notification Preferences'}</span>}/>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('submenu keys button'));
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Mute'})).toHaveFocus());

        await userEvent.keyboard('{ArrowDown}{ArrowRight}');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Favorites'})).toHaveFocus());

        await userEvent.keyboard('n');
        expect(screen.getByRole('menuitem', {name: 'New Category'})).toHaveFocus();

        await userEvent.keyboard('{End}{Home}');
        expect(screen.getByRole('menuitem', {name: 'Favorites'})).toHaveFocus();
    });

    test('Enter on a submenu trigger opens the submenu and keeps the parent menu open', async () => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'submenu-enter-button',
                    'aria-label': 'submenu enter button',
                    children: 'Open',
                }}
                menu={{
                    id: 'submenu-enter-menu',
                    'aria-label': 'submenu enter menu',
                }}
            >
                <SubMenu
                    id='submenu-enter-trigger'
                    menuId='submenu-enter-submenu'
                    labels={<span>{'Move to'}</span>}
                >
                    <MenuItem labels={<span>{'Favorites'}</span>}/>
                </SubMenu>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('submenu enter button'));
        const trigger = await screen.findByRole('menuitem', {name: 'Move to'});
        await waitFor(() => expect(trigger).toHaveFocus());

        await userEvent.keyboard('{Enter}');

        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Favorites'})).toHaveFocus());
        expect(trigger).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByLabelText('submenu enter button', {selector: 'button'})).toHaveAttribute('aria-expanded', 'true');
    });
});

describe('Menu — compass keyboard navigation', () => {
    test('focuses the first item on open and moves between enabled items with the arrow keys, Home, End and a letter', async () => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'compass-keys-button',
                    'aria-label': 'compass keys button',
                    children: 'Open',
                }}
                menu={{
                    id: 'compass-keys-menu',
                    'aria-label': 'compass keys menu',
                    compass: true,
                }}
            >
                <MenuItem labels={<span>{'Alpha'}</span>}/>
                <MenuItem
                    labels={<span>{'Beta'}</span>}
                    disabled={true}
                />
                <MenuItem labels={<span>{'Gamma'}</span>}/>
                <MenuItem labels={<span>{'Delta'}</span>}/>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('compass keys button'));
        const alpha = await screen.findByRole('menuitem', {name: 'Alpha'});
        const gamma = screen.getByRole('menuitem', {name: 'Gamma'});
        const delta = screen.getByRole('menuitem', {name: 'Delta'});

        await waitFor(() => expect(alpha).toHaveFocus());

        await userEvent.keyboard('{ArrowDown}');
        expect(gamma).toHaveFocus();

        await userEvent.keyboard('{ArrowDown}{ArrowDown}');
        expect(alpha).toHaveFocus();

        await userEvent.keyboard('{ArrowUp}');
        expect(delta).toHaveFocus();

        await userEvent.keyboard('{Home}');
        expect(alpha).toHaveFocus();

        await userEvent.keyboard('{End}');
        expect(delta).toHaveFocus();

        await userEvent.keyboard('g');
        expect(gamma).toHaveFocus();
    });

    test('a compass submenu focuses its first item on open and moves between its own items', async () => {
        renderWithContext(
            <Menu
                menuButton={{
                    id: 'compass-submenu-keys-button',
                    'aria-label': 'compass submenu keys button',
                    children: 'Open',
                }}
                menu={{
                    id: 'compass-submenu-keys-menu',
                    'aria-label': 'compass submenu keys menu',
                    compass: true,
                }}
            >
                <MenuItem labels={<span>{'Mute'}</span>}/>
                <SubMenu
                    id='compass-submenu-keys-trigger'
                    menuId='compass-submenu-keys-submenu'
                    labels={<span>{'Move to'}</span>}
                >
                    <MenuItem labels={<span>{'Favorites'}</span>}/>
                    <MenuItem
                        labels={<span>{'Archived'}</span>}
                        disabled={true}
                    />
                    <MenuItem labels={<span>{'New Category'}</span>}/>
                </SubMenu>
                <MenuItem labels={<span>{'Notification Preferences'}</span>}/>
            </Menu>,
        );

        await userEvent.click(screen.getByLabelText('compass submenu keys button'));
        const mute = await screen.findByRole('menuitem', {name: 'Mute'});
        await waitFor(() => expect(mute).toHaveFocus());

        await userEvent.keyboard('{ArrowDown}{ArrowRight}');
        const favorites = await screen.findByRole('menuitem', {name: 'Favorites'});
        const newCategory = screen.getByRole('menuitem', {name: 'New Category'});
        await waitFor(() => expect(favorites).toHaveFocus());

        await userEvent.keyboard('{ArrowDown}');
        expect(newCategory).toHaveFocus();

        await userEvent.keyboard('{ArrowDown}');
        expect(favorites).toHaveFocus();

        await userEvent.keyboard('{End}');
        expect(newCategory).toHaveFocus();

        await userEvent.keyboard('{Home}');
        expect(favorites).toHaveFocus();

        await userEvent.keyboard('n');
        expect(newCategory).toHaveFocus();
    });
});
