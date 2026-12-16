// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {useIntl} from 'react-intl';

import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SplitButton, SplitButtonTrigger} from '@mattermost/compass-ui/components/split-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu/menu';

import {CallButtonReason, getCallButtonReasonId, getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuRows} from './call_menu_items';
import {callMenuMessages} from './call_menu_messages';

type Props = {
    menuId: string;
    buttonId: string;

    // The call's state as the left half names it, such as Start call or Joining call…
    label: string;
    disabled?: boolean;
    connecting: boolean;

    // Why a call can't be started here, as in an archived channel or with a deactivated user. The disabled left
    // half shows it as its tooltip.
    startUnavailableReason?: React.ReactNode;
    rows: CallMenuRows;
};

/**
 * The call menu behind a split button, as in the channel header: the left half starts or joins the call, and the
 * chevron beside it opens the menu.
 */
export const CallMenuWithSplitButton = (props: Props) => {
    const {formatMessage} = useIntl();
    const [splitGroup, setSplitGroup] = useState<HTMLDivElement | null>(null);
    const {inCall, canJoin, onJoinCall, onStartCall} = props.rows;
    const startReason = props.startUnavailableReason;
    const items = getCallMenuItems(props.menuId, props.rows);

    // The left half takes the call state, so the chevron only names the menu.
    const callOptionsLabel = formatMessage(callMenuMessages.callOptions);

    // In call or Start call unavailable, the left half is disabled; the chevron still opens the menu, where the In call
    // row can be reached and read. While connecting, SplitButton shows its spinner on the left half and disables both
    // halves.
    const primaryAction = props.connecting || inCall ? undefined : onJoinCall ?? onStartCall;

    let primary = (
        <Button
            id={`${props.buttonId}-primary`}
            leadingIcon={<Icon glyph={inCall || canJoin ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>}
            disabled={!primaryAction}

            // A reason Start call is unavailable belongs to the left half, the button it explains.
            aria-describedby={startReason ? getCallButtonReasonId(props.buttonId) : undefined}
            onClick={primaryAction}
        >
            {props.label}
        </Button>
    );

    // A disabled button gets no pointer events, so the tooltip listens on a span around it. SplitButton styles a
    // button inside a span as its left half.
    if (startReason) {
        primary = (
            <WithTooltip title={startReason}>
                <span>{primary}</span>
            </WithTooltip>
        );
    }

    return (
        <>
            <SplitButton
                ref={setSplitGroup}
                emphasis='quaternary'
                size='small'
                disabled={props.disabled}
                loading={props.connecting}
            >
                {primary}
                <Menu.Container
                    menuButton={{
                        id: props.buttonId,
                        as: CallOptionsTrigger,
                        'aria-label': callOptionsLabel,

                        // With Start call unavailable and nothing else to offer, there is no menu to open.
                        disabled: props.disabled || items.length === 0,
                    }}
                    menuButtonTooltip={{text: callOptionsLabel}}

                    // Opens under the whole split button, where it opens without one, not under the chevron alone.
                    anchorEl={splitGroup}
                    menu={getCallMenuListProps(props.menuId, callOptionsLabel, props.rows)}
                    anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                    transformOrigin={{vertical: 'top', horizontal: 'right'}}
                >
                    {items}
                </Menu.Container>
            </SplitButton>
            <CallButtonReason
                buttonId={props.buttonId}
                reason={startReason}
            />
        </>
    );
};

// The split button's chevron, as the menu's trigger. SplitButtonTrigger sets aria-expanded from open, so pass the
// menu's open state through. It draws its own chevron, and SplitButton handles loading.
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- dropped: SplitButtonTrigger takes none of them
function CallOptionsTrigger({children, count, loading, ...props}: MenuButtonComponentProps) {
    const open = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
    return (
        <SplitButtonTrigger
            {...props}
            open={open}
        />
    );
}
