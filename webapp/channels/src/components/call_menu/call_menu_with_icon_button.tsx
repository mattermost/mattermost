// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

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
    const icons = (
        <>
            <Icon glyph={getCallIcon(props.rows)}/>
            <Icon
                className='CallMenu__chevron'
                glyph={<ChevronDownIcon/>}
            />
        </>
    );

    // With Start call unavailable and nothing else to offer, there is no menu to open. The button ignores clicks but,
    // unlike a disabled one, still takes keyboard focus, which opens its tooltip; a screen reader reads why with it.
    if (items.length === 0) {
        const reasonId = `${props.buttonId}-startUnavailableReason`;
        return (
            <>
                <WithTooltip title={props.startUnavailableReason || props.label}>
                    <IconButton
                        asChild={true}
                        size='small'
                        className='CallMenu__button'
                        icon={icons}
                        aria-label={props.label}
                        disabled={true}
                    >
                        <button
                            id={props.buttonId}
                            type='button'
                            aria-describedby={props.startUnavailableReason ? reasonId : undefined}
                        />
                    </IconButton>
                </WithTooltip>
                {props.startUnavailableReason && (
                    <span
                        id={reasonId}
                        hidden={true}
                    >
                        {props.startUnavailableReason}
                    </span>
                )}
            </>
        );
    }

    return (
        <Menu.Container
            menuButton={{
                id: props.buttonId,
                as: IconButtonTrigger,
                'aria-label': props.label,
                disabled: props.disabled,

                // While the call connects, the trigger shows its spinner in place of the icons and ignores clicks, but
                // keeps the focus it has right after Start or Join call was chosen.
                loading: props.connecting,
                children: icons,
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
