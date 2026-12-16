// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';
import {createMenuIconButtonTrigger} from 'components/menu';

import {getCallIcon, getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuButtonProps} from './call_menu_items';

/**
 * The call menu behind one icon button, a phone beside a chevron, as in the profile popover. The header uses it too
 * when Mattermost Calls isn't offered there, so there is no call for a split button to start.
 */
export const CallMenuWithIconButton = (props: CallMenuButtonProps) => {
    const items = getCallMenuItems(props.menuId, props.rows);

    return (
        <Menu.Container
            menuButton={{
                id: props.buttonId,
                as: IconButtonTrigger,
                'aria-label': props.label,

                // With Start call unavailable and nothing else to offer, there is no menu to open.
                disabled: props.disabled || items.length === 0,

                // IconButton shows its spinner in place of the icons and disables itself while the call connects.
                loading: props.connecting,
                children: (
                    <>
                        <Icon glyph={getCallIcon(props.rows)}/>
                        <Icon
                            className='CallMenu__chevron'
                            glyph={<ChevronDownIcon/>}
                        />
                    </>
                ),
            }}
            menuButtonTooltip={{text: props.startUnavailableReason || props.label}}
            menu={getCallMenuListProps(props.menuId, props.label, props.rows)}
            anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
            transformOrigin={{vertical: 'top', horizontal: 'right'}}
        >
            {items}
        </Menu.Container>
    );
};

const IconButtonTrigger = createMenuIconButtonTrigger({size: 'small', className: 'CallMenu__button'});
