// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import MuiMenuList from '@mui/material/MenuList';
import MuiPopover from '@mui/material/Popover';
import type {PopoverOrigin} from '@mui/material/Popover';
import classNames from 'classnames';
import React, {
    useState,
    useEffect,
    useMemo,
    useCallback,
    useContext,
    useRef,
} from 'react';
import type {
    ReactNode,
    MouseEvent,
    KeyboardEvent} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import {PopoverMenu} from '@mattermost/compass-ui/components/popover-menu';
import {GenericModal} from '@mattermost/components';

import {getTheme} from 'mattermost-redux/selectors/entities/preferences';

import {openModal, closeModal} from 'actions/views/modals';
import {getIsMobileView} from 'selectors/views/browser';
import {isAnyModalOpen} from 'selectors/views/modals';

import CompassDesignProvider from 'components/compass_design_provider';

import Constants, {A11yClassNames} from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import {getCompassItems, moveCompassFocus} from './compass_menu_focus';
import {compassSurfaceOriginClass, useCompassMenuPresence} from './compass_menu_motion';
import {InsideMenuListContext, MenuContext, SubMenuContext, useMenuContextValue} from './menu_context';
import {MenuItem} from './menu_item';
import type {FirstMenuItemProps, Props as MenuItemProps} from './menu_item';

import './menu.scss';

interface Props extends FirstMenuItemProps {
    id: MenuItemProps['id'];
    leadingElement?: MenuItemProps['leadingElement'];
    labels: MenuItemProps['labels'];
    trailingElements?: MenuItemProps['trailingElements'];
    isDestructive?: MenuItemProps['isDestructive'];
    role?: MenuItemProps['role'];

    // Menu props
    menuId: string;
    menuAriaLabel?: string;
    menuAriaDescribedBy?: string;
    forceOpenOnLeft?: boolean; // Most of the times this is not needed, since submenu position is calculated and placed

    subMenuHeader?: ReactNode;
    children: ReactNode;
}

export function SubMenu(props: Props) {
    const {
        id,
        leadingElement,
        labels,
        trailingElements,
        isDestructive,
        role,
        menuId,
        menuAriaLabel,
        menuAriaDescribedBy,
        forceOpenOnLeft,
        children,
        subMenuHeader,
        ...rest
    } = props;

    const parentMenu = useContext(MenuContext);
    const compass = Boolean(parentMenu.compass);

    const [anchorElement, setAnchorElement] = useState<null | HTMLElement>(null);
    const isSubMenuOpen = Boolean(anchorElement);
    const closeTimerRef = useRef<number | null>(null);
    const lastAnchorRef = useRef<HTMLElement | null>(null);
    if (anchorElement) {
        lastAnchorRef.current = anchorElement;
    }

    const isMobileScreen = useSelector(getIsMobileView);
    const isMobileView = isMobileScreen && !compass;
    const anyModalOpen = useSelector(isAnyModalOpen);

    const dispatch = useDispatch();

    const clearCloseTimer = useCallback(() => {
        if (closeTimerRef.current !== null) {
            window.clearTimeout(closeTimerRef.current);
            closeTimerRef.current = null;
        }
    }, []);

    useEffect(() => clearCloseTimer, [clearCloseTimer]);

    useEffect(() => {
        if (anyModalOpen && !isMobileView) {
            setAnchorElement(null);
        }
    }, [anyModalOpen, isMobileView]);

    const effectiveAnchor = anchorElement ?? (compass ? lastAnchorRef.current : null);
    const originOfAnchorAndTransform = useMemo(() => {
        return getOriginOfAnchorAndTransform(forceOpenOnLeft, effectiveAnchor);
    }, [effectiveAnchor, forceOpenOnLeft]);

    // Handler function injected in the menu items to close the submenu
    const closeSubMenu = useCallback(() => {
        clearCloseTimer();
        setAnchorElement(null);
    }, [clearCloseTimer]);

    // MUI's MenuList focuses only its own MenuItems, and Compass menu items are native buttons.
    const [compassList, setCompassList] = useState<HTMLElement | null>(null);
    useEffect(() => {
        if (compassList && isSubMenuOpen) {
            getCompassItems(compassList)[0]?.focus();
        }
    }, [compassList, isSubMenuOpen]);

    const providerValue = useMenuContextValue(closeSubMenu, isSubMenuOpen, compass);
    const {present: compassPresent, onExited: compassExited} = useCompassMenuPresence(isSubMenuOpen);

    const hasSubmenuItems = Boolean(children);
    if (!hasSubmenuItems) {
        return null;
    }

    function handleMouseEnter(event: MouseEvent<HTMLLIElement>) {
        event.preventDefault();
        clearCloseTimer();
        setAnchorElement(event.currentTarget);
    }

    function handleMouseLeave(event: MouseEvent<HTMLLIElement>) {
        event.preventDefault();
        if (compass) {
            // Compass MenuItem renders its children as siblings, so the submenu popover
            // does not bubble mouseenter to this trigger. Delay close briefly so the pointer
            // can cross into the submenu surface.
            clearCloseTimer();
            closeTimerRef.current = window.setTimeout(() => {
                closeTimerRef.current = null;
                setAnchorElement(null);
            }, 80);
            return;
        }
        setAnchorElement(null);
    }

    function handleKeyDown(event: KeyboardEvent<HTMLLIElement>) {
        if (
            isKeyPressed(event, Constants.KeyCodes.ENTER) ||
            isKeyPressed(event, Constants.KeyCodes.SPACE) ||
            isKeyPressed(event, Constants.KeyCodes.RIGHT)
        ) {
            event.preventDefault();
            clearCloseTimer();
            setAnchorElement(event.currentTarget);
        }
    }

    function handleSubMenuKeyDown(event: KeyboardEvent<HTMLUListElement>) {
        if (compass && moveCompassFocus(event.currentTarget, event)) {
            event.preventDefault();
        }

        const isTypeahead = event.key.length === 1 && event.key !== ' ' && !event.ctrlKey && !event.metaKey && !event.altKey;
        if (
            isKeyPressed(event, Constants.KeyCodes.UP) ||
            isKeyPressed(event, Constants.KeyCodes.DOWN) ||
            isKeyPressed(event, Constants.KeyCodes.HOME) ||
            isKeyPressed(event, Constants.KeyCodes.END) ||
            isTypeahead
        ) {
            // The submenu renders in a portal, but React still bubbles its keys to the parent menu, which would
            // move focus too
            event.stopPropagation();
        } else if (isKeyPressed(event, Constants.KeyCodes.ESCAPE) || isKeyPressed(event, Constants.KeyCodes.LEFT)) {
            event.preventDefault();
            clearCloseTimer();
            setAnchorElement(null);
        }
    }

    // This is used in MobileView to open the submenu in a modal (or toggle popover in Compass mode)
    function handleOnClick(event: MouseEvent<HTMLLIElement> | KeyboardEvent<HTMLLIElement>) {
        if (compass) {
            event.preventDefault();
            event.stopPropagation();
            clearCloseTimer();
            setAnchorElement((prev) => (prev ? null : event.currentTarget));
            return;
        }
        dispatch(openModal<SubMenuModalProps>({
            modalId: menuId,
            dialogType: SubMenuModal,
            dialogProps: {
                menuId,
                menuAriaLabel,
                children,
                subMenuHeader,
            },
        }));
    }

    const passedInTriggerButtonProps = {
        id,
        'aria-controls': menuId,
        'aria-haspopup': true,
        'aria-expanded': isSubMenuOpen,
        disableRipple: true,
        disableCloseOnSelect: compass || undefined,
        leadingElement,
        labels,
        trailingElements,
        isDestructive,
        role,
        onClick: (isMobileView || (compass && isMobileScreen)) ? handleOnClick : undefined,
    };

    if (isMobileView) {
        return (<MenuItem {...passedInTriggerButtonProps}/>);
    }

    const menuList = (
        <InsideMenuListContext.Provider value={true}>
            <MuiMenuList
                id={menuId}
                aria-label={menuAriaLabel}
                aria-describedby={menuAriaDescribedBy}
                component={compass ? 'div' : 'ul'}
                className={classNames(A11yClassNames.POPUP, {
                    'menu_menuStyled__list--compass': compass,
                })}
                ref={compass ? setCompassList : undefined}
                onKeyDown={handleSubMenuKeyDown}
                autoFocusItem={isSubMenuOpen}
                sx={{
                    py: 0,
                    pointerEvents: 'auto',
                }}
            >
                {children}
            </MuiMenuList>
        </InsideMenuListContext.Provider>
    );

    const useHover = !(compass && isMobileScreen);

    return (
        <MenuItem
            {...rest} // pass through other props which might be coming in from the material-ui
            {...passedInTriggerButtonProps}
            onMouseEnter={useHover ? handleMouseEnter : undefined}
            onMouseLeave={useHover ? handleMouseLeave : undefined}
            onKeyDown={handleKeyDown}
        >
            <SubMenuContext.Provider value={providerValue}>
                <MuiPopover
                    anchorEl={effectiveAnchor}
                    open={compass ? compassPresent : isSubMenuOpen}
                    anchorOrigin={originOfAnchorAndTransform.anchorOrigin}
                    transformOrigin={originOfAnchorAndTransform.transformOrigin}
                    className={classNames('menu_menuStyled AsSubMenu', {
                        'menu_menuStyled--compass': compass,
                    })}
                    transitionDuration={compass ? 0 : undefined}
                    slotProps={{
                        paper: compass && useHover ? {
                            onMouseEnter: clearCloseTimer,
                            onMouseLeave: () => {
                                clearCloseTimer();
                                closeTimerRef.current = window.setTimeout(() => {
                                    closeTimerRef.current = null;
                                    setAnchorElement(null);
                                }, 80);
                            },
                        } : undefined,
                    }}

                    // When every item is disabled, focus lands on the popover rather than the list, so
                    // the list's own Escape handling never runs.
                    onClose={closeSubMenu}
                >
                    {compass ? (
                        <PopoverMenu
                            variant='child'
                            open={isSubMenuOpen}
                            onExited={compassExited}
                            className={classNames('menu_menuStyled__surface', compassSurfaceOriginClass(originOfAnchorAndTransform.transformOrigin))}
                        >
                            {subMenuHeader}
                            {menuList}
                        </PopoverMenu>
                    ) : (
                        <>
                            {subMenuHeader}
                            {menuList}
                        </>
                    )}
                </MuiPopover>
            </SubMenuContext.Provider>
        </MenuItem>
    );
}

interface SubMenuModalProps {
    menuId: Props['menuId'];
    menuAriaLabel?: Props['menuAriaLabel'];
    children: Props['children'];
    subMenuHeader?: ReactNode;
}

function SubMenuModal(props: SubMenuModalProps) {
    const dispatch = useDispatch();

    const theme = useSelector(getTheme);

    function handleModalClose() {
        dispatch(closeModal(props.menuId));
    }

    return (
        <CompassDesignProvider theme={theme}>
            <GenericModal
                id={props.menuId}
                ariaLabel={props.menuAriaLabel}
                onExited={handleModalClose}
                backdrop={true}
                className='menuModal'
            >
                <InsideMenuListContext.Provider value={true}>
                    <MuiMenuList
                        component={'div'}
                        aria-hidden={true}
                        onClick={handleModalClose}
                    >
                        {props.subMenuHeader}
                        {props.children}
                    </MuiMenuList>
                </InsideMenuListContext.Provider>
            </GenericModal>
        </CompassDesignProvider>
    );
}

const openAtLeft = {
    anchorOrigin: {
        vertical: 'top',
        horizontal: 'left',
    } as PopoverOrigin,
    transformOrigin: {
        vertical: 'top',
        horizontal: 'right',
    } as PopoverOrigin,
};

const openAtRight = {
    anchorOrigin: {
        vertical: 'top',
        horizontal: 'right',
    } as PopoverOrigin,
    transformOrigin: {
        vertical: 'top',
        horizontal: 'left',
    } as PopoverOrigin,
};

function getOriginOfAnchorAndTransform(forceOpenOnLeft = false, anchorElement: HTMLElement | null): {anchorOrigin: PopoverOrigin; transformOrigin: PopoverOrigin} {
    if (!anchorElement) {
        return openAtRight;
    }

    if (forceOpenOnLeft) {
        return openAtLeft;
    }

    if (window && window.innerWidth) {
        const windowWidth = window.innerWidth;
        const anchorElementLeft = anchorElement?.getBoundingClientRect()?.left ?? 0;
        const anchorElementRight = anchorElement?.getBoundingClientRect()?.right ?? 0;

        const leftSpace = anchorElementLeft;
        const rightSpace = windowWidth - anchorElementRight;

        if (rightSpace < leftSpace) {
            return openAtLeft;
        }

        return openAtRight;
    }

    return openAtRight;
}
