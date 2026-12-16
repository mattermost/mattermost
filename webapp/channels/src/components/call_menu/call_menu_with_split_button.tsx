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

    // While connecting, in a call, with Start call unavailable, or for a moment after the right-hand sidebar closes, the
    // left half ignores clicks. Except while connecting or just after the sidebar closes, the chevron still opens the
    // menu, where the In call row can be reached and read.
    const primaryAction = props.disabled || props.connecting || inCall ? undefined : onJoinCall ?? onStartCall;
    const startReasonId = `${props.buttonId}-startUnavailableReason`;

    // Neither half is ever natively disabled, so SplitButton isn't either: a disabled button drops keyboard focus to the
    // page, and either half can have it when it turns unavailable, such as right after it is pressed or a menu row is
    // chosen, or when the sidebar closes from the keyboard. Through asChild, Button is aria-disabled instead, with the
    // same disabled style. It shows the spinner itself, as the SplitButton's loading would natively disable the
    // chevron. The reason a call can't be started is its tooltip, which keyboard focus opens too, and its description,
    // which a screen reader reads with it. The tooltip wraps the button even without a reason, so the button isn't
    // remounted, losing focus, when a reason comes or goes.
    const primary = (
        <WithTooltip
            title={startReason ?? ''}
            disabled={!startReason}
        >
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
        </WithTooltip>
    );

    return (
        <>
            <SplitButton
                ref={setSplitGroup}
                emphasis='quaternary'
                size='small'
            >
                {primary}
                <Menu.Container
                    menuButton={{
                        id: props.buttonId,
                        as: CallOptionsTrigger,
                        'aria-label': callOptionsLabel,

                        // With Start call unavailable and nothing else to offer, there is no menu to open.
                        'aria-disabled': props.disabled || props.connecting || items.length === 0,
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
// menu's open state through. It draws its own chevron. When the menu makes it aria-disabled, as while the call connects,
// the menu leaves out its click handler, so it ignores clicks, Enter and the arrow keys but keeps focus; call_menu.scss
// styles it as disabled.
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- dropped: SplitButtonTrigger takes none of them
function CallOptionsTrigger({children, count, loading, className, ...props}: MenuButtonComponentProps) {
    const open = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
    return (
        <SplitButtonTrigger
            {...props}
            className={classNames('CallMenu__optionsTrigger', className)}
            open={open}
        />
    );
}
