// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import CellphoneIcon from '@mattermost/compass-icons/components/cellphone';
import CogOutlineIcon from '@mattermost/compass-icons/components/cog-outline';
import LinkVariantIcon from '@mattermost/compass-icons/components/link-variant';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';

import * as Menu from 'components/menu';

import type {DialablePhone} from './use_phone_call_options';

// What the call menu offers, and what each row does. Both button menus fill their list from it. A row whose action is
// missing is left out.
export type CallMenuRows = {
    phones: DialablePhone[];
    pluginItems: React.ReactElement[];
    inCall: boolean;

    // Set only where a call can be started now. Where it can't, as in an archived channel or with a deactivated
    // user, the menu leaves the Start call row out, and the call button explains why.
    onStartCall?: () => void;
    onJoinCall?: () => void;
    onPhoneCall: (phone: DialablePhone) => void;
    onCopyCallLink?: () => void;
    onOpenCallSettings?: () => void;
};

// What both button menus take from CallMenu.
export type CallMenuButtonProps = {
    menuId: string;
    buttonId: string;

    // The call's state as the button names it, such as Start call or Joining call…
    label: string;
    disabled?: boolean;
    connecting: boolean;

    // Why a call can't be started here, as in an archived channel or with a deactivated user. The button shows it as
    // its tooltip.
    startUnavailableReason?: string;
    rows: CallMenuRows;
};

// getCallIcon is the call button's phone: ringing once there's a call to be in or join.
export function getCallIcon(rows: CallMenuRows) {
    return rows.inCall || rows.onJoinCall ? <PhoneInTalkIcon/> : <PhoneIcon/>;
}

type MenuListProps = React.ComponentProps<typeof Menu.Container>['menu'];

// getCallMenuListProps is the menu list both button menus open, labelled for the button that opens it.
export function getCallMenuListProps(menuId: string, ariaLabel: string, rows: CallMenuRows): MenuListProps {
    // MUI never focuses a disabled row on open. Without this, a menu whose first row is In call, which is disabled,
    // would open with nothing focused, and the arrow keys would do nothing when that row is the only one. That row
    // takes focus itself instead, so it is read.
    return {
        id: menuId,
        'aria-label': ariaLabel,
        minWidth: '240px',
        disabledItemsFocusable: true,
        autoFocusItem: !rows.inCall,
    };
}

/**
 * getCallMenuItems builds the call menu's rows. It returns an array, not a component: MUI's menu list treats its
 * direct children as its rows and gives the first one focus, which a wrapping component or fragment would swallow.
 */
export function getCallMenuItems(menuId: string, rows: CallMenuRows): React.ReactElement[] {
    const {phones, pluginItems, inCall, onStartCall, onJoinCall, onCopyCallLink, onOpenCallSettings} = rows;
    const hasMattermostItems = Boolean(onStartCall || inCall || onJoinCall || onCopyCallLink);
    const mattermostHeadingId = `${menuId}-mattermostCallHeading`;
    const mattermostDescribedBy = hasMattermostItems ? mattermostHeadingId : undefined;
    const phoneHeadingId = `${menuId}-phoneCallHeading`;
    const phoneDescribedBy = phones.length > 0 ? phoneHeadingId : undefined;

    // With only other plugins' rows, a heading over them would be the menu's only heading and add nothing.
    const showPluginHeading = pluginItems.length > 0 && (hasMattermostItems || phones.length > 0 || Boolean(onOpenCallSettings));
    const othersHeadingId = `${menuId}-othersHeading`;

    const items: React.ReactElement[] = [];

    if (hasMattermostItems) {
        items.push(
            <Menu.Title
                key='mattermostCallHeading'
                role='presentation'
            >
                <span id={mattermostHeadingId}>
                    <FormattedMessage
                        id='call_menu.mattermost_call'
                        defaultMessage='Mattermost call'
                        description='Heading of the call menu group with ways to call someone within Mattermost.'
                    />
                </span>
            </Menu.Title>,
        );
    }

    if (onStartCall) {
        items.push(
            <Menu.Item
                key='startCall'
                id={`${menuId}-startCall`}
                aria-describedby={mattermostDescribedBy}
                leadingElement={<PhoneIcon size={18}/>}
                labels={
                    <FormattedMessage
                        id='call_menu.start_call'
                        defaultMessage='Start call'
                        description='Call menu item that starts a Mattermost call in the channel or direct message.'
                    />
                }
                onClick={onStartCall}
            />,
        );
    }

    if (inCall) {
        items.push(
            <Menu.Item
                key='inCall'
                id={`${menuId}-inCall`}
                autoFocus={true}
                disableCloseOnSelect={true}
                aria-describedby={mattermostDescribedBy}
                leadingElement={<PhoneInTalkIcon size={18}/>}
                labels={
                    <FormattedMessage
                        id='call_menu.in_call_item'
                        defaultMessage='In call'
                        description='Label of the call menu item once the user has started or joined a Mattermost call, including while it still rings the other person.'
                    />
                }
                disabled={true}
            />,
        );
    }

    if (onJoinCall) {
        items.push(
            <Menu.Item
                key='joinCall'
                id={`${menuId}-joinCall`}
                aria-describedby={mattermostDescribedBy}
                leadingElement={<PhoneInTalkIcon size={18}/>}
                labels={
                    <FormattedMessage
                        id='call_menu.join_call_item'
                        defaultMessage='Join call'
                        description='Label of the call menu item when a call is already going in the channel and this user has not joined it.'
                    />
                }
                onClick={onJoinCall}
            />,
        );
    }

    if (onCopyCallLink) {
        items.push(
            <Menu.Item
                key='copyCallLink'
                id={`${menuId}-copyCallLink`}
                aria-describedby={mattermostDescribedBy}
                leadingElement={<LinkVariantIcon size={18}/>}
                labels={
                    <FormattedMessage
                        id='call_menu.copy_call_link'
                        defaultMessage='Copy call link'
                        description='Call menu item, in a channel, direct message, group message, or profile popover, that copies a link to join a call there without starting the call.'
                    />
                }
                onClick={onCopyCallLink}
            />,
        );
    }

    if (phones.length > 0) {
        if (hasMattermostItems) {
            items.push(<Menu.Separator key='phoneSeparator'/>);
        }
        items.push(
            <Menu.Title
                key='phoneCallHeading'
                role='presentation'
            >
                <span id={phoneHeadingId}>
                    <FormattedMessage
                        id='call_menu.phone_call'
                        defaultMessage='Phone call'
                        description='Heading of the call menu group listing the phone numbers the other person can be called on.'
                    />
                </span>
            </Menu.Title>,
        );
        for (const phone of phones) {
            items.push(
                <Menu.Item
                    key={`phone-${phone.fieldId}`}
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
                    onClick={() => rows.onPhoneCall(phone)}
                />,
            );
        }
    }

    if (onOpenCallSettings) {
        if (hasMattermostItems || phones.length > 0) {
            items.push(<Menu.Separator key='settingsSeparator'/>);
        }
        items.push(
            <Menu.Item
                key='callSettings'
                id={`${menuId}-callSettings`}
                aria-describedby={mattermostDescribedBy}
                leadingElement={<CogOutlineIcon size={18}/>}
                labels={
                    <FormattedMessage
                        id='call_menu.call_settings'
                        defaultMessage='Call settings'
                        description='Menu item that opens the Calls tab of the user settings.'
                    />
                }
                onClick={onOpenCallSettings}
            />,
        );
    }

    if (showPluginHeading) {
        items.push(
            <Menu.Separator key='pluginSeparator'/>,
            <Menu.Title
                key='othersHeading'
                role='presentation'
            >
                <span id={othersHeadingId}>
                    <FormattedMessage
                        id='call_menu.others'
                        defaultMessage='Others'
                        description="Heading of the call menu group listing other plugins' rows, such as a Zoom or Google Meet meeting. Not all of them are calls."
                    />
                </span>
            </Menu.Title>,
        );

        // Plugin rows are built as menu items. Name the heading so a screen reader ties each row to "Others".
        for (const item of pluginItems) {
            items.push(React.cloneElement(
                item as React.ReactElement<{'aria-describedby'?: string}>,
                {'aria-describedby': othersHeadingId},
            ));
        }
    } else {
        items.push(...pluginItems);
    }

    return items;
}
