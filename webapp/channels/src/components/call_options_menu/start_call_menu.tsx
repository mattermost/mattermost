// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage, FormattedMessage, useIntl} from 'react-intl';

import CellphoneIcon from '@mattermost/compass-icons/components/cellphone';
import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import CogOutlineIcon from '@mattermost/compass-icons/components/cog-outline';
import LinkVariantIcon from '@mattermost/compass-icons/components/link-variant';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';
import {createMenuIconButtonTrigger} from 'components/menu';

import {inCallMessage} from './in_call_button';
import type {DialablePhone} from './use_phone_call_options';

import './call_options_menu.scss';

const startCallButtonMessage = defineMessage({
    id: 'start_call_menu.button',
    defaultMessage: 'Start call',
    description: 'Accessible name and tooltip of the button that opens the call menu in a channel header or profile popover.',
});

const joinCallButtonMessage = defineMessage({
    id: 'start_call_menu.join_call',
    defaultMessage: 'Join call',
    description: 'Call button and menu item when a call is already going in the channel and this user has not joined it.',
});

type Props = {
    menuId: string;
    buttonId: string;
    disabled?: boolean;
    phones: DialablePhone[];
    pluginItems: React.ReactElement[];
    inCall: boolean;
    canJoin: boolean;
    showStartCall: boolean;
    showCopyCallLink: boolean;
    showCallSettings: boolean;
    onStartCall?: () => void;
    onJoinCall?: () => void;
    onPhoneCall: (phone: DialablePhone) => void;
    onCopyCallLink: () => void;
    onOpenCallSettings: () => void;
};

const StartCallMenu = ({
    menuId,
    buttonId,
    disabled,
    phones,
    pluginItems,
    inCall,
    canJoin,
    showStartCall,
    showCopyCallLink,
    showCallSettings,
    onStartCall,
    onJoinCall,
    onPhoneCall,
    onCopyCallLink,
    onOpenCallSettings,
}: Props) => {
    const {formatMessage} = useIntl();
    let buttonMessage = startCallButtonMessage;
    if (inCall) {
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
    const showPluginHeading = pluginItems.length > 0;
    const showPluginSeparator = pluginItems.length > 0 && (hasMattermostItems || phones.length > 0 || showCallSettings);
    const otherCallsHeadingId = `${menuId}-otherCallsHeading`;

    return (
        <Menu.Container
            menuButton={{
                id: buttonId,
                as: StartCallMenuButton,
                'aria-label': label,
                disabled,
                class: inCall ? 'StartCallMenu__button--inCall' : undefined,
                children: (
                    <>
                        <Icon glyph={inCall || canJoin ? <PhoneInTalkIcon/> : <PhoneIcon/>}/>
                        <Icon
                            className='StartCallMenu__chevron'
                            size='12'
                            glyph={<ChevronDownIcon/>}
                        />
                    </>
                ),
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: menuId,
                'aria-label': label,
                minWidth: '240px',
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
            {(showStartCall || onStartCall) && !inCall && !canJoin && (
                <Menu.Item
                    id={`${menuId}-startCall`}
                    aria-describedby={mattermostDescribedBy}
                    leadingElement={<PhoneIcon size={18}/>}
                    labels={
                        <FormattedMessage
                            id='start_call_menu.start_call'
                            defaultMessage='Start call'
                            description='Start call menu item that starts a Mattermost call in the channel or direct message.'
                        />
                    }
                    disabled={!onStartCall}
                    onClick={onStartCall}
                />
            )}
            {inCall && (
                <Menu.Item
                    id={`${menuId}-inCall`}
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
                            description='Start call menu item, in channels, that copies a link to a call in the channel without starting the call.'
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
};

const StartCallMenuButton = createMenuIconButtonTrigger({size: 'small', className: 'StartCallMenu__button'});

export default StartCallMenu;
