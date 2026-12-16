// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState} from 'react';
import {useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Spinner} from '@mattermost/compass-ui/components/spinner';
import {SplitButton, SplitButtonTrigger} from '@mattermost/compass-ui/components/split-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu/menu';

import {getCallIcon, getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuButtonProps} from './call_menu_items';

/**
 * The call menu behind a split button, as in the channel header: the left half starts or joins the call, and the
 * chevron beside it opens the menu.
 */
export const CallMenuWithSplitButton = (props: CallMenuButtonProps) => {
    const {formatMessage} = useIntl();
    const [splitGroup, setSplitGroup] = useState<HTMLDivElement | null>(null);
    const {inCall, onJoinCall, onStartCall} = props.rows;
    const startReason = props.startUnavailableReason;
    const items = getCallMenuItems(props.menuId, props.rows);

    // The left half takes the call state, so the chevron only names the menu.
    const callOptionsLabel = formatMessage({
        id: 'call_menu.call_options',
        defaultMessage: 'Call options',
        description: 'Accessible name and tooltip of the chevron button, beside Start call in the channel header, that opens the menu of ways to call.',
    });

    // While connecting, in a call, or with Start call unavailable, the left half ignores clicks. Except while connecting,
    // the chevron still opens the menu, where the In call row can be reached and read.
    const primaryAction = props.connecting || inCall ? undefined : onJoinCall ?? onStartCall;
    const startReasonId = `${props.buttonId}-startUnavailableReason`;

    // Neither half is ever natively disabled while it could have focus: a disabled button drops keyboard focus to the
    // page, and the left half has it right after it is pressed, as the chevron has it once a menu row is chosen. Through
    // asChild, Button is aria-disabled instead, with the same disabled style. It shows the spinner itself, as the
    // SplitButton's loading would natively disable the chevron. The reason a call can't be started is its tooltip, which
    // keyboard focus opens too, and its description, which a screen reader reads with it.
    let primary = (
        <Button
            asChild={true}
            leadingIcon={props.connecting ? (
                <Spinner
                    size='12'
                    aria-hidden={true}
                />
            ) : <Icon glyph={getCallIcon(props.rows)}/>}
            disabled={!primaryAction}
        >
            <button
                id={`${props.buttonId}-primary`}
                type='button'
                aria-busy={props.connecting || undefined}

                // Only In call is a state the button shows pressed.
                aria-pressed={inCall || undefined}
                aria-describedby={startReason ? startReasonId : undefined}
                onClick={primaryAction}
            >
                {props.label}
            </button>
        </Button>
    );

    if (startReason) {
        primary = (
            <WithTooltip title={startReason}>
                {primary}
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
            >
                {primary}
                <Menu.Container
                    menuButton={{
                        id: props.buttonId,
                        as: CallOptionsTrigger,
                        'aria-label': callOptionsLabel,

                        // With Start call unavailable and nothing else to offer, there is no menu to open.
                        disabled: props.disabled || items.length === 0,
                        loading: props.connecting,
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

            {/* Outside SplitButton, which lays out every span inside it, hidden or not. */}
            {startReason && (
                <span
                    id={startReasonId}
                    hidden={true}
                >
                    {startReason}
                </span>
            )}
        </>
    );
};

// The split button's chevron, as the menu's trigger. SplitButtonTrigger sets aria-expanded from open, so pass the
// menu's open state through. It draws its own chevron. While the call connects it ignores clicks, Enter and the arrow
// keys, but keeps focus: it is aria-disabled, which call_menu.scss styles as disabled, not disabled.
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- dropped: SplitButtonTrigger takes neither of them
function CallOptionsTrigger({children, count, loading, className, onClick, ...props}: MenuButtonComponentProps) {
    const open = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
    return (
        <SplitButtonTrigger
            {...props}
            className={classNames('CallMenu__optionsTrigger', className)}
            aria-disabled={loading || undefined}
            onClick={loading ? undefined : onClick}
            open={open}
        />
    );
}
