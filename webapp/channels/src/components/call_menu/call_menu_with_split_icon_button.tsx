// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState} from 'react';
import {useIntl} from 'react-intl';

import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {Spinner} from '@mattermost/compass-ui/components/spinner';
import {SplitButtonTrigger, SplitIconButton} from '@mattermost/compass-ui/components/split-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu/menu';

import {getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuButtonProps} from './call_menu_items';

const SIZE = 'small';

// The icon size of a small IconButton, which it would give its own spinner.
const SPINNER_SIZE = '16';

/**
 * The call button, as in the channel header and the profile popover: a phone that starts or joins the call, and,
 * when there is more to offer, a chevron beside it that opens the menu of other ways to call.
 */
export const CallMenuWithSplitIconButton = (props: CallMenuButtonProps) => {
    const {formatMessage} = useIntl();
    const [splitGroup, setSplitGroup] = useState<HTMLDivElement | null>(null);
    const items = getCallMenuItems(props.menuId, props.rows);
    const reason = props.startUnavailableReason;
    const reasonId = `${props.buttonId}-startUnavailableReason`;

    const callOptionsLabel = formatMessage({
        id: 'call_menu.call_options',
        defaultMessage: 'Call options',
        description: 'Accessible name and tooltip of the chevron button, beside the call button in the channel header and profile popover, that opens the menu of other ways to call.',
    });

    // While connecting, in a call, with no call to start or join, or for a moment after the right-hand sidebar closes,
    // the phone ignores clicks.
    const callAction = props.disabled || props.connecting ? undefined : props.onCall;

    let icon;
    if (props.connecting) {
        icon = (
            <Spinner
                size={SPINNER_SIZE}
                aria-hidden={true}
            />
        );
    } else {
        icon = <Icon glyph={props.callOngoing ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>;
    }

    // Both halves stay natively enabled, so they keep keyboard focus as they become unavailable. Through asChild, the
    // phone is aria-disabled with Compass's disabled style instead. It draws the spinner itself, since a loading
    // IconButton would disable the chevron. The phone stays the same element whatever its state, and the SplitIconButton
    // stays around it when the chevron goes, so it keeps focus through both.
    // TODO(compass-design#454): once compass-ui includes #456, pass loading={props.connecting} to IconButton and drop
    // asChild, the inner <button> and the hand-placed Spinner: loading then keeps focus and leaves the chevron usable.
    return (
        <>
            <SplitIconButton
                ref={setSplitGroup}
                size={SIZE}
            >
                <WithTooltip title={reason || props.label}>
                    <IconButton
                        asChild={true}
                        aria-label={props.label}
                        icon={icon}
                        disabled={!callAction}
                    >
                        <button
                            id={props.buttonId}
                            type='button'
                            aria-busy={props.connecting || undefined}
                            aria-pressed={props.inCall || undefined}
                            aria-describedby={reason ? reasonId : undefined}
                            onClick={callAction}
                        />
                    </IconButton>
                </WithTooltip>
                {items.length > 0 && (
                    <Menu.Container
                        menuButton={{
                            id: `${props.buttonId}-options`,
                            as: CallOptionsTrigger,
                            'aria-label': callOptionsLabel,
                            'aria-disabled': props.disabled,
                        }}
                        menuButtonTooltip={{text: callOptionsLabel}}

                        // Opens under the whole split button, not under the chevron alone.
                        anchorEl={splitGroup}
                        menu={getCallMenuListProps(props.menuId, callOptionsLabel)}
                        anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                        transformOrigin={{vertical: 'top', horizontal: 'right'}}
                    >
                        {items}
                    </Menu.Container>
                )}
            </SplitIconButton>

            {/* Outside SplitIconButton, which lays out every span inside it, hidden or not. */}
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

// The split button's chevron, as the menu's trigger. SplitButtonTrigger sets aria-expanded from open, so pass the
// menu's open state through. It draws its own chevron. When the menu makes it aria-disabled, just after the right-hand
// sidebar closes, the menu leaves out its click handler, so it ignores clicks, Enter and the arrow keys but keeps focus;
// call_menu.scss styles it as disabled.
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- dropped: SplitButtonTrigger takes none of them
function CallOptionsTrigger({children, count, className, ...props}: MenuButtonComponentProps) {
    const open = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
    return (
        <SplitButtonTrigger
            {...props}
            className={classNames('CallMenu__optionsTrigger', className)}
            open={open}
        />
    );
}
