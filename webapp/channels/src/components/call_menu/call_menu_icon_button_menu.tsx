// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';
import {createMenuIconButtonTrigger} from 'components/menu';

import {CallButtonReason, getCallButtonReasonId, getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuRows} from './call_menu_items';

type Props = {
    menuId: string;
    buttonId: string;

    // The call's state as the button names it, such as Start call or Joining call…
    label: string;
    disabled?: boolean;
    connecting: boolean;

    // Why a call can't be started here, as in an archived channel or with a deactivated user.
    startUnavailableReason?: React.ReactNode;
    rows: CallMenuRows;
};

/**
 * The call menu behind one icon button, a phone beside a chevron, as in the profile popover. The header uses it too
 * when Mattermost Calls isn't offered there, so there is no call for a split button to start.
 */
export const CallMenuIconButtonMenu = (props: Props) => {
    const startReason = props.startUnavailableReason;
    const items = getCallMenuItems(props.menuId, props.rows);

    return (
        <>
            <Menu.Container
                menuButton={{
                    id: props.buttonId,
                    as: IconButtonTrigger,
                    'aria-label': props.label,
                    'aria-describedby': startReason ? getCallButtonReasonId(props.buttonId) : undefined,

                    // With Start call unavailable and nothing else to offer, there is no menu to open.
                    disabled: props.disabled || items.length === 0,

                    // IconButton shows its spinner in place of the icons and disables itself while the call connects.
                    loading: props.connecting,
                    children: (
                        <>
                            <Icon glyph={props.rows.inCall || props.rows.canJoin ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>
                            <Icon
                                className='CallMenu__chevron'
                                glyph={<ChevronDownIcon/>}
                            />
                        </>
                    ),
                }}
                menuButtonTooltip={{text: props.label}}
                menu={getCallMenuListProps(props.menuId, props.label, props.rows)}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            >
                {items}
            </Menu.Container>
            <CallButtonReason
                buttonId={props.buttonId}
                reason={startReason}
            />
        </>
    );
};

const IconButtonTrigger = createMenuIconButtonTrigger({size: 'small', className: 'CallMenu__button'});
