// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import PhoneIcon from '@mattermost/compass-icons/components/phone';

import * as Menu from 'components/menu';

import {suitePluginIds} from 'utils/constants';

import type {CallButtonAction} from 'types/store/plugins';

// getCallMenuProviders splits the registrations into Mattermost Calls, which fills the "Mattermost call" group, and
// every other calling plugin, which gets its own row under "Other calls", even when it is the only one installed.
export function getCallMenuProviders(buttons: CallButtonAction[] = []) {
    const primary = buttons.find((button) => button.pluginId === suitePluginIds.calls);
    return {primary, others: buttons.filter((button) => button !== primary)};
}

export function getCallPluginItems(menuId: string, buttons: CallButtonAction[], onSelect: (button: CallButtonAction) => void, nativeCallButton?: CallButtonAction) {
    return (nativeCallButton ? [nativeCallButton, ...buttons] : buttons).flatMap((button) => {
        // The Calls plugin's own row handles Join call and restricted channels.
        const text = button === nativeCallButton && button.dropdownButton ? undefined : button.dropdownText;
        if (!text && !button.dropdownButton) {
            return [];
        }

        return (
            <Menu.Item
                key={button.id}
                id={`${menuId}-plugin-${button.id}`}
                className={text ? undefined : 'StartCallMenu__customPluginItem'}
                leadingElement={text ? (button.icon || (
                    <PhoneIcon
                        size={18}
                        aria-hidden='true'
                    />
                )) : undefined}
                labels={text ? <span>{text}</span> : <>{button.dropdownButton}</>}
                onClick={() => onSelect(button)}
            />
        );
    });
}
