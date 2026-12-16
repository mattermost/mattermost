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
    const reason = props.startUnavailableReason;
    const reasonId = `${props.buttonId}-startUnavailableReason`;

    // The trigger is never natively disabled, as that drops keyboard focus to the page when it has it. With Start call
    // unavailable and nothing else to offer, there is no menu to open, and for a moment after the right-hand sidebar
    // closes it ignores clicks: either way it is aria-disabled, so it keeps focus and its tooltip still opens. The
    // button stays the same element whether or not there are rows or a reason, so it doesn't lose focus as they change.
    // A screen reader reads the reason a call can't be started with the button, rows or not.
    return (
        <>
            <Menu.Container
                menuButton={{
                    id: props.buttonId,
                    as: IconButtonTrigger,
                    'aria-label': props.label,
                    'aria-describedby': reason ? reasonId : undefined,
                    'aria-disabled': props.disabled || items.length === 0,

                    // While the call connects, the trigger shows its spinner in place of the icons and ignores clicks,
                    // but keeps the focus it has right after Start or Join call was chosen.
                    loading: props.connecting,
                    children: (
                        <>
                            <Icon glyph={getCallIcon(props.rows)}/>
                            <Icon
                                className='CallMenu__chevron'
                                size='12'
                                glyph={<ChevronDownIcon/>}
                            />
                        </>
                    ),
                }}
                menuButtonTooltip={{text: reason || props.label}}
                menu={getCallMenuListProps(props.menuId, props.label, props.rows)}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            >
                {items}
            </Menu.Container>
            {reason && (
                <span
                    id={reasonId}
                    hidden={true}
                >
                    {reason}
                </span>
            )}
        </>
    );
};

const IconButtonTrigger = createMenuIconButtonTrigger({size: 'small', className: 'CallMenu__button'});
