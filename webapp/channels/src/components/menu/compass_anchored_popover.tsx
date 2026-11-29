// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import MuiPopover from '@mui/material/Popover';
import type {PopoverActions} from '@mui/material/Popover';
import classNames from 'classnames';
import React, {useContext} from 'react';
import type {ComponentProps, ReactNode, Ref} from 'react';
import {useSelector} from 'react-redux';

import {PopoverMenu} from '@mattermost/compass-ui/components/popover-menu';

import {getTheme} from 'mattermost-redux/selectors/entities/preferences';

import CompassDesignProvider from 'components/compass_design_provider';

import {compassSurfaceOriginClass} from './compass_menu_motion';
import {MenuContext} from './menu_context';

const ORIGIN = {vertical: 'bottom', horizontal: 'left'} as const;

type Props = {

    // The element the menu opens above, lined up to its left edge.
    anchor: HTMLElement;

    // Whether the menu is open. It stays mounted until `onExited`, so it can close with its animation.
    open: boolean;
    onClose: () => void;
    onExited: () => void;
    menuContext: ComponentProps<typeof MenuContext.Provider>['value'];
    popoverActions?: Ref<PopoverActions>;
    children: ReactNode;
};

/**
 * A compass menu that replaces another menu and opens above the element that menu opened
 * from, such as Message priority and Rewrite from the composer's + button. Its surface and
 * open and close motion are Compass'; the popover around it only places it.
 */
export default function CompassAnchoredPopover({anchor, open, onClose, onExited, menuContext, popoverActions, children}: Props) {
    const theme = useSelector(getTheme);

    return (
        <CompassDesignProvider theme={theme}>
            <MuiPopover
                action={popoverActions}
                open={true}
                anchorEl={anchor}
                anchorOrigin={{vertical: 'top', horizontal: 'left'}}
                transformOrigin={ORIGIN}
                className='menu_menuStyled menu_menuStyled--compass menu_menuStyled--above'
                transitionDuration={0}
                onClose={onClose}
            >
                <MenuContext.Provider value={menuContext}>
                    <PopoverMenu
                        variant='parent'
                        open={open}
                        onExited={onExited}
                        className={classNames('menu_menuStyled__surface', compassSurfaceOriginClass(ORIGIN))}
                    >
                        {children}
                    </PopoverMenu>
                </MenuContext.Provider>
            </MuiPopover>
        </CompassDesignProvider>
    );
}
