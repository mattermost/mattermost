// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import CogOutlineIcon from '@mattermost/compass-icons/components/cog-outline';
import LinkVariantIcon from '@mattermost/compass-icons/components/link-variant';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneOutlineIcon from '@mattermost/compass-icons/components/phone-outline';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';
import {createMenuIconButtonTrigger} from 'components/menu';

import {inCallMessage} from './in_call_button';
import type {DialablePhone} from './use_phone_call_options';

import './call_options_menu.scss';

type Props = {
    menuId: string;
    buttonId: string;
    disabled?: boolean;
    phones: DialablePhone[];
    pluginItems: React.ReactElement[];
    inCall: boolean;
    showCopyCallLink: boolean;
    showCallSettings: boolean;
    onStartCall?: () => void;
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
    showCopyCallLink,
    showCallSettings,
    onStartCall,
    onPhoneCall,
    onCopyCallLink,
    onOpenCallSettings,
}: Props) => {
    const {formatMessage} = useIntl();
    const label = formatMessage({
        id: 'start_call_menu.button',
        defaultMessage: 'Start call',
        description: 'Accessible name and tooltip of the button that opens the call menu in a channel header or profile popover.',
    });

    return (
        <Menu.Container
            menuButton={{
                id: buttonId,
                as: StartCallMenuButton,
                'aria-label': label,
                disabled,
                children: startCallMenuButtonIcons,
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: menuId,
                'aria-label': label,
            }}
            anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
            transformOrigin={{vertical: 'top', horizontal: 'right'}}
        >
            {onStartCall && (
                <Menu.Item
                    id={`${menuId}-startCall`}
                    leadingElement={<PhoneIcon size={18}/>}
                    labels={inCall ? <FormattedMessage {...inCallMessage}/> : (
                        <FormattedMessage
                            id='start_call_menu.start_call'
                            defaultMessage='Start call'
                            description='Start call menu item that starts a Mattermost call in the channel or direct message.'
                        />
                    )}
                    disabled={inCall}
                    onClick={onStartCall}
                />
            )}
            {showCopyCallLink && (
                <Menu.Item
                    id={`${menuId}-copyCallLink`}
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
            {onStartCall && pluginItems.length > 0 && <Menu.Separator/>}
            {pluginItems}
            {phones.length > 0 && <Menu.Separator/>}
            {phones.map((phone) => (
                <Menu.Item
                    key={phone.fieldId}
                    id={`${menuId}-phone-${phone.fieldId}`}
                    leadingElement={<PhoneOutlineIcon size={18}/>}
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
            {showCallSettings && <Menu.Separator/>}
            {showCallSettings && (
                <Menu.Item
                    id={`${menuId}-callSettings`}
                    leadingElement={<CogOutlineIcon size={18}/>}
                    labels={
                        <FormattedMessage
                            id='start_call_menu.call_settings'
                            defaultMessage='Call settings'
                            description='Last item of the Start call menu, which opens the Calls tab of the user settings.'
                        />
                    }
                    onClick={onOpenCallSettings}
                />
            )}
        </Menu.Container>
    );
};

const StartCallMenuButton = createMenuIconButtonTrigger({size: 'small', className: 'StartCallMenu__button'});

const startCallMenuButtonIcons = (
    <>
        <Icon glyph={<PhoneIcon/>}/>
        <Icon
            className='StartCallMenu__chevron'
            size='12'
            glyph={<ChevronDownIcon/>}
        />
    </>
);

export default StartCallMenu;
