// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import CellphoneIcon from '@mattermost/compass-icons/components/cellphone';
import CogOutlineIcon from '@mattermost/compass-icons/components/cog-outline';
import LinkVariantIcon from '@mattermost/compass-icons/components/link-variant';

import * as Menu from 'components/menu';

import type {DialablePhone} from './use_phone_call_options';

// What the call menu offers beside the call button, and what each row does. A row whose action is missing is left
// out. Starting or joining the call is the button's own action, so it has no row.
export type CallMenuRows = {
    phones: DialablePhone[];
    pluginItems: React.ReactElement[];
    onPhoneCall: (phone: DialablePhone) => void;

    // Left out where a call can't be started, as in an archived channel: the link couldn't be used.
    onCopyCallLink?: () => void;
    onOpenCallSettings?: () => void;
};

// What the call button takes from CallMenu.
export type CallMenuButtonProps = {
    menuId: string;
    buttonId: string;

    // The call's state as the button names it, such as Start call or Joining call…
    label: string;

    // Starts or joins the call. Missing where the button can do neither now: while connecting, in the call, or where
    // a call can't be started or joined.
    onCall?: () => void;

    // This user is in the call, which the button shows as pressed.
    inCall: boolean;

    // There is a call to be in or join, which rings the button's phone.
    callOngoing: boolean;
    disabled?: boolean;
    connecting: boolean;

    // Why the button can't start or join a call, as in an archived channel, with a deactivated user, or without
    // Mattermost Calls. The button shows it as its tooltip.
    startUnavailableReason?: string;
    rows: CallMenuRows;
};

type MenuListProps = React.ComponentProps<typeof Menu.Container>['menu'];

// getCallMenuListProps is the menu list behind the call button's chevron, labelled for the chevron.
export function getCallMenuListProps(menuId: string, ariaLabel: string): MenuListProps {
    return {
        id: menuId,
        'aria-label': ariaLabel,
        minWidth: '240px',
    };
}

/**
 * getCallMenuItems builds the call menu's rows. It returns an array, not a component: MUI's menu list treats its
 * direct children as its rows and gives the first one focus, which a wrapping component or fragment would swallow.
 */
export function getCallMenuItems(menuId: string, rows: CallMenuRows): React.ReactElement[] {
    const {phones, pluginItems, onCopyCallLink, onOpenCallSettings} = rows;
    const hasMattermostItems = Boolean(onCopyCallLink);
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
