// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState} from 'react';
import {defineMessage, FormattedMessage, useIntl} from 'react-intl';

import CellphoneIcon from '@mattermost/compass-icons/components/cellphone';
import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import CogOutlineIcon from '@mattermost/compass-icons/components/cog-outline';
import LinkVariantIcon from '@mattermost/compass-icons/components/link-variant';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {Spinner} from '@mattermost/compass-ui/components/spinner';

import * as Menu from 'components/menu';
import {createMenuIconButtonTrigger} from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu/menu';

import type {DialablePhone} from './use_phone_call_options';

import './call_options_menu.scss';

const startCallButtonMessage = defineMessage({
    id: 'start_call_menu.button',
    defaultMessage: 'Start call',
    description: 'Label of the channel header button that starts a Mattermost call, and the accessible name and tooltip of the profile popover button that opens the call menu.',
});

const callOptionsMessage = defineMessage({
    id: 'start_call_menu.call_options',
    defaultMessage: 'Call options',
    description: 'Accessible name and tooltip of the chevron button, beside Start call in the channel header, that opens the menu of ways to call.',
});

const inCallMessage = defineMessage({
    id: 'start_call_menu.in_call',
    defaultMessage: 'In call',
    description: 'Label for the call button or menu item once the user has started or joined a Mattermost call, including while it still rings the other person.',
});

const joinCallButtonMessage = defineMessage({
    id: 'start_call_menu.join_call',
    defaultMessage: 'Join call',
    description: 'Call button and menu item when a call is already going in the channel and this user has not joined it.',
});

const startingCallMessage = defineMessage({
    id: 'start_call_menu.starting_call',
    defaultMessage: 'Starting call…',
    description: 'Call button label and tooltip, shown with a spinner, while a Mattermost call is being started and has not connected yet.',
});

const joiningCallMessage = defineMessage({
    id: 'start_call_menu.joining_call',
    defaultMessage: 'Joining call…',
    description: 'Call button label and tooltip, shown with a spinner, while the user is joining a Mattermost call that has not connected yet.',
});

export type CallConnecting = 'start' | 'join';

type Props = {
    menuId: string;
    buttonId: string;

    // Splits the button in two: the left half starts or joins the call, and a chevron beside it opens the menu.
    // Without it, one button opens the menu.
    split?: boolean;
    disabled?: boolean;
    phones: DialablePhone[];
    pluginItems: React.ReactElement[];
    inCall: boolean;
    canJoin: boolean;

    // Set while Mattermost Calls is starting or joining a call here. The button shows a spinner and can't be opened.
    connecting?: CallConnecting;
    showStartCall: boolean;
    showCopyCallLink: boolean;
    showCallSettings: boolean;
    onStartCall?: () => void;
    onJoinCall?: () => void;

    // Why Start call is disabled, shown under the row.
    startUnavailableReason?: React.ReactNode;
    onPhoneCall: (phone: DialablePhone) => void;
    onCopyCallLink: () => void;
    onOpenCallSettings: () => void;
};

const StartCallMenu = ({
    menuId,
    buttonId,
    split = false,
    disabled,
    phones,
    pluginItems,
    inCall,
    canJoin,
    connecting,
    showStartCall,
    showCopyCallLink,
    showCallSettings,
    onStartCall,
    onJoinCall,
    startUnavailableReason,
    onPhoneCall,
    onCopyCallLink,
    onOpenCallSettings,
}: Props) => {
    const {formatMessage} = useIntl();
    let buttonMessage = startCallButtonMessage;
    if (connecting === 'start') {
        buttonMessage = startingCallMessage;
    } else if (connecting === 'join') {
        buttonMessage = joiningCallMessage;
    } else if (inCall) {
        buttonMessage = inCallMessage;
    } else if (canJoin) {
        buttonMessage = joinCallButtonMessage;
    }
    const label = formatMessage(buttonMessage);
    const hasMattermostItems = Boolean(showStartCall || onStartCall || onJoinCall || showCopyCallLink || inCall);
    const showMattermostHeading = hasMattermostItems;
    const mattermostHeadingId = `${menuId}-mattermostCallHeading`;
    const mattermostDescribedBy = showMattermostHeading ? mattermostHeadingId : undefined;
    const showPhoneHeading = phones.length > 0;
    const phoneHeadingId = `${menuId}-phoneCallHeading`;
    const phoneDescribedBy = showPhoneHeading ? phoneHeadingId : undefined;
    const showPhoneSeparator = phones.length > 0 && hasMattermostItems;
    const showSettingsSeparator = showCallSettings && (hasMattermostItems || phones.length > 0);
    const showStartRow = (showStartCall || Boolean(onStartCall)) && !inCall && !canJoin;
    const startDisabled = showStartRow && !onStartCall;
    const startReason = startDisabled ? startUnavailableReason : undefined;
    const startReasonId = `${menuId}-startCallUnavailable`;

    // The button carries the reason too, from a hidden copy outside the menu, so it is read before the menu opens.
    const buttonReasonId = `${buttonId}-startCallUnavailable`;

    // MUI never focuses a disabled row on open. Without this, a menu whose first row is disabled (In call, or Start
    // call with its reason) would open with nothing focused, and the arrow keys would do nothing when that row is
    // the only one. That row takes focus itself instead, so it is read.
    const focusFirstRow = startDisabled || inCall;

    // With only other plugins' rows, a heading over them would be the menu's only heading and add nothing.
    const showPluginHeading = pluginItems.length > 0 && (hasMattermostItems || phones.length > 0 || showCallSettings);
    const showPluginSeparator = pluginItems.length > 0 && (hasMattermostItems || phones.length > 0 || showCallSettings);
    const otherCallsHeadingId = `${menuId}-otherCallsHeading`;

    const callOptionsLabel = formatMessage(callOptionsMessage);
    const stateClass = getButtonClass(inCall, connecting);
    const [splitGroup, setSplitGroup] = useState<HTMLSpanElement | null>(null);

    // In a split button the left half takes the call state, so the chevron only names the menu. A reason Start
    // call is unavailable belongs to the left half, the button it explains.
    const menuButton = split ? {
        id: buttonId,
        as: CallOptionsButton,
        'aria-label': callOptionsLabel,
        disabled,
        loading: Boolean(connecting),
        class: classNames('StartCallMenu__options', stateClass),
        children: (
            <Icon
                className='StartCallMenu__chevron'
                glyph={<ChevronDownIcon/>}
            />
        ),
    } : {
        id: buttonId,
        as: StartCallMenuButton,
        'aria-label': label,
        'aria-describedby': startReason ? buttonReasonId : undefined,
        disabled,

        // Shows a spinner and ignores clicks while connecting, without disabling the button: a disabled
        // button drops keyboard focus, and it has focus here right after Start or Join call is chosen.
        loading: Boolean(connecting),
        class: stateClass,
        children: (
            <>
                <Icon glyph={inCall || canJoin ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>
                <Icon
                    className='StartCallMenu__chevron'
                    glyph={<ChevronDownIcon/>}
                />
            </>
        ),
    };

    const menu = (
        <Menu.Container
            menuButton={menuButton}
            menuButtonTooltip={{text: split ? callOptionsLabel : label}}

            // Opens under the whole split button, where it opens without one, not under the chevron alone.
            anchorEl={split ? splitGroup : undefined}
            menu={{
                id: menuId,
                'aria-label': split ? callOptionsLabel : label,
                className: 'StartCallMenu__list',
                minWidth: '240px',
                disabledItemsFocusable: true,
                autoFocusItem: !focusFirstRow,
            }}
            anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
            transformOrigin={{vertical: 'top', horizontal: 'right'}}
        >
            {showMattermostHeading && (
                <Menu.Title role='presentation'>
                    <span id={mattermostHeadingId}>
                        <FormattedMessage
                            id='start_call_menu.mattermost_call'
                            defaultMessage='Mattermost call'
                            description='Heading of the Start call menu group with ways to call someone within Mattermost.'
                        />
                    </span>
                </Menu.Title>
            )}
            {showStartRow && (
                <Menu.Item
                    id={`${menuId}-startCall`}
                    autoFocus={startDisabled}
                    disableCloseOnSelect={startDisabled}
                    aria-describedby={joinIds(mattermostDescribedBy, startReason ? startReasonId : undefined)}
                    leadingElement={<PhoneIcon size={18}/>}
                    labels={withReason(
                        <FormattedMessage
                            id='start_call_menu.start_call'
                            defaultMessage='Start call'
                            description='Start call menu item that starts a Mattermost call in the channel or direct message.'
                        />,
                        startReason,
                        startReasonId,
                    )}
                    disabled={!onStartCall}
                    onClick={onStartCall}
                />
            )}
            {inCall && (
                <Menu.Item
                    id={`${menuId}-inCall`}
                    autoFocus={true}
                    disableCloseOnSelect={true}
                    aria-describedby={mattermostDescribedBy}
                    leadingElement={<PhoneInTalkIcon size={18}/>}
                    labels={<FormattedMessage {...inCallMessage}/>}
                    disabled={true}
                />
            )}
            {canJoin && (
                <Menu.Item
                    id={`${menuId}-joinCall`}
                    aria-describedby={mattermostDescribedBy}
                    leadingElement={<PhoneInTalkIcon size={18}/>}
                    labels={
                        <FormattedMessage
                            id='start_call_menu.join_call'
                            defaultMessage='Join call'
                            description='Call button and menu item when a call is already going in the channel and this user has not joined it.'
                        />
                    }
                    disabled={!onJoinCall}
                    onClick={onJoinCall}
                />
            )}
            {showCopyCallLink && (
                <Menu.Item
                    id={`${menuId}-copyCallLink`}
                    aria-describedby={mattermostDescribedBy}
                    leadingElement={<LinkVariantIcon size={18}/>}
                    labels={
                        <FormattedMessage
                            id='start_call_menu.copy_call_link'
                            defaultMessage='Copy call link'
                            description='Start call menu item, in a channel, direct message, group message, or profile popover, that copies a link to join a call there without starting the call.'
                        />
                    }
                    onClick={onCopyCallLink}
                />
            )}
            {showPhoneSeparator && <Menu.Separator/>}
            {showPhoneHeading && (
                <Menu.Title role='presentation'>
                    <span id={phoneHeadingId}>
                        <FormattedMessage
                            id='start_call_menu.phone_call'
                            defaultMessage='Phone call'
                            description='Heading of the Start call menu group listing the phone numbers the other person can be called on.'
                        />
                    </span>
                </Menu.Title>
            )}
            {phones.map((phone) => (
                <Menu.Item
                    key={phone.fieldId}
                    id={`${menuId}-phone-${phone.fieldId}`}
                    aria-describedby={phoneDescribedBy}
                    leadingElement={<CellphoneIcon size={18}/>}
                    labels={
                        <>
                            <span>
                                <FormattedMessage
                                    id='call_options.phone'
                                    defaultMessage='Call {label}'
                                    description='Call options menu item that phones the user on one of their numbers; {label} is the name of the profile attribute holding the number, such as "Mobile" or "Work phone".'
                                    values={{label: phone.label}}
                                />
                            </span>
                            <span>{phone.number}</span>
                        </>
                    }
                    onClick={() => onPhoneCall(phone)}
                />
            ))}
            {showSettingsSeparator && <Menu.Separator/>}
            {showCallSettings && (
                <Menu.Item
                    id={`${menuId}-callSettings`}
                    aria-describedby={mattermostDescribedBy}
                    leadingElement={<CogOutlineIcon size={18}/>}
                    labels={
                        <FormattedMessage
                            id='start_call_menu.call_settings'
                            defaultMessage='Call settings'
                            description='Menu item that opens the Calls tab of the user settings.'
                        />
                    }
                    onClick={onOpenCallSettings}
                />
            )}
            {showPluginSeparator && <Menu.Separator/>}
            {showPluginHeading && (
                <Menu.Title role='presentation'>
                    <span id={otherCallsHeadingId}>
                        <FormattedMessage
                            id='start_call_menu.other_calls'
                            defaultMessage='Other calls'
                            description='Heading of the Start call menu group listing calls from other plugins, such as Zoom or Google Meet.'
                        />
                    </span>
                </Menu.Title>
            )}
            {pluginItems.map((item) => {
                if (!showPluginHeading) {
                    return item;
                }

                // Plugin rows are built as menu items. Name the heading so a screen reader ties each row to "Other calls".
                return React.cloneElement(
                    item as React.ReactElement<{'aria-describedby'?: string}>,
                    {'aria-describedby': otherCallsHeadingId},
                );
            })}
        </Menu.Container>
    );

    const reason = startReason && (
        <span
            id={buttonReasonId}
            className='sr-only'
        >
            {startReason}
        </span>
    );

    if (!split) {
        return (
            <>
                {menu}
                {reason}
            </>
        );
    }

    // In call, connecting, or Start call unavailable: the left half stays focusable, so it is still read, but does
    // nothing. It is the same element in every state, so it keeps focus as the call starts.
    const primaryAction = connecting || inCall ? undefined : onJoinCall ?? onStartCall;

    // Smaller than IconButton's own icon size, to sit beside the 12px label. The spinner matches it, so the label
    // doesn't shift when the call starts connecting.
    let primaryIcon = (
        <Icon
            size='16'
            glyph={inCall || canJoin ? <PhoneInTalkIcon/> : <PhoneIcon/>}
        />
    );
    if (connecting) {
        primaryIcon = <Spinner size='16'/>;
    }

    return (
        <span
            ref={setSplitGroup}
            role='group'
            className='StartCallMenu__split'
        >
            <IconButton
                id={`${buttonId}-primary`}
                size='small'
                className={classNames('StartCallMenu__button', 'StartCallMenu__primary', stateClass, {
                    'StartCallMenu__primary--unavailable': !primaryAction && !inCall && !connecting,
                })}
                disabled={disabled}

                // IconButton hides its icon slot, label included, from screen readers, so name it with that label.
                aria-label={label}
                aria-disabled={(!disabled && !primaryAction) || undefined}
                aria-describedby={startReason ? buttonReasonId : undefined}
                onClick={primaryAction}
                icon={
                    <span className='StartCallMenu__primaryContent'>
                        {primaryIcon}
                        <span className='StartCallMenu__label'>{label}</span>
                    </span>
                }
            />
            {menu}
            {reason}
        </span>
    );
};

function getButtonClass(inCall: boolean, connecting?: CallConnecting) {
    if (connecting) {
        return 'StartCallMenu__button--connecting';
    }
    return inCall ? 'StartCallMenu__button--inCall' : undefined;
}

function joinIds(...ids: Array<string | undefined>) {
    return ids.filter(Boolean).join(' ') || undefined;
}

// withReason puts the reason a row is disabled on a second line, the way phone rows show the number.
function withReason(label: React.ReactElement, reason: React.ReactNode, reasonId: string): React.ReactElement {
    if (!reason) {
        return label;
    }
    return (
        <>
            <span>{label}</span>
            <span id={reasonId}>{reason}</span>
        </>
    );
}

const IconButtonTrigger = createMenuIconButtonTrigger({size: 'small', className: 'StartCallMenu__button'});

// IconButton disables itself while loading, which would drop focus to the page. This trigger draws the spinner itself
// and marks the button aria-disabled instead, so focus stays on it while the call connects.
function StartCallMenuButton({loading, onClick, children, ...props}: MenuButtonComponentProps) {
    return (
        <IconButtonTrigger
            {...props}
            aria-disabled={loading || undefined}
            onClick={loading ? undefined : onClick}
        >
            {loading ? <Spinner size='16'/> : children}
        </IconButtonTrigger>
    );
}

// The split button's chevron. While the call connects the left half shows the spinner, so this only stops opening
// the menu, marked aria-disabled rather than disabled so it keeps focus.
function CallOptionsButton({loading, onClick, ...props}: MenuButtonComponentProps) {
    return (
        <IconButtonTrigger
            {...props}
            aria-disabled={loading || undefined}
            onClick={loading ? undefined : onClick}
        />
    );
}

export default StartCallMenu;
