// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createContext, useMemo, useRef} from 'react';

interface MenuSubmenuContextType {
    close?: () => void;
    isOpen: boolean;

    // Composer menus opt in. Items and separators then render Compass menu rows.
    compass?: boolean;

    addOnClosedListener: (listener: () => void) => void;
    handleClosed: () => void;
}

export const MenuContext = createContext<MenuSubmenuContextType>({
    isOpen: false,
    addOnClosedListener: () => {},
    handleClosed: () => {},
});
MenuContext.displayName = 'MenuContext';

export const SubMenuContext = createContext<MenuSubmenuContextType>({
    isOpen: false,
    addOnClosedListener: () => {},
    handleClosed: () => {},
});
SubMenuContext.displayName = 'SubMenuContext';

export function useMenuContextValue(close: () => void, isOpen: boolean, compass = false): MenuSubmenuContextType {
    const onClosedListeners = useRef(new Set<() => void>());

    return useMemo(() => ({
        close,
        isOpen,
        compass,
        addOnClosedListener: (listener: () => void) => {
            onClosedListeners.current.add(listener);
        },
        handleClosed: () => {
            onClosedListeners.current.forEach((listener) => listener());
            onClosedListeners.current.clear();
        },
    }), [close, isOpen, compass]);
}

// MUI's MenuItem throws unless it is rendered inside a MUI MenuList. Every MenuList we render provides this
// context so that MenuItem can supply a MenuList of its own when it is rendered elsewhere, such as by a plugin or
// inside one of the legacy widgets/menu menus.
export const InsideMenuListContext = createContext(false);
InsideMenuListContext.displayName = 'InsideMenuListContext';
