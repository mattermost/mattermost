// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useContext} from 'react';
import {useDispatch} from 'react-redux';

import {closeModal} from 'actions/views/modals';

import {MenuContext} from 'components/menu/menu_context';

import {COMPOSER_PLUS_MENU_ID} from './composer_submenu_hover';

/**
 * Closes the composer's + menu, whether it is a popover (desktop) or a modal.
 * `after` runs once the menu has closed. Without it, the menu just closes.
 */
export default function useClosePlusMenu() {
    const menu = useContext(MenuContext);
    const dispatch = useDispatch();

    return useCallback((after?: () => void) => {
        if (menu.close) {
            if (after) {
                menu.addOnClosedListener(after);
            }
            menu.close();
            return;
        }
        dispatch(closeModal(COMPOSER_PLUS_MENU_ID));
        after?.();
    }, [menu, dispatch]);
}
