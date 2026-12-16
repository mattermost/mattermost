// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import PhoneIcon from '@mattermost/compass-icons/components/phone';

import * as Menu from 'components/menu';

import {suitePluginIds} from 'utils/constants';

import type {CallButtonAction} from 'types/store/plugins';

// getPluginProvidedCallGroups groups the registrations into Mattermost Calls, which fills the "Mattermost call" group,
// and every other calling plugin, which gets its own row under "Others", even when it is the only one installed.
export function getPluginProvidedCallGroups(plugins: CallButtonAction[] = []) {
    const mattermostCallsPlugin = plugins.find((plugin) => plugin.pluginId === suitePluginIds.calls);
    return {mattermostCallsPlugin, otherPlugins: plugins.filter((plugin) => plugin !== mattermostCallsPlugin)};
}

export function getCallPluginItems(menuId: string, buttons: CallButtonAction[], onSelect: (button: CallButtonAction) => void) {
    return buttons.flatMap((button) => {
        const text = button.dropdownText;

        // A plugin that registered only `button` gets it as its row, since the header no longer shows it on its own.
        const custom = button.dropdownButton || button.button;
        if (!text && !custom) {
            return [];
        }

        return (
            <Menu.Item
                key={button.id}
                id={`${menuId}-plugin-${button.id}`}
                className={text ? undefined : 'CallMenu__customPluginItem'}
                leadingElement={text ? (button.icon || (
                    <PhoneIcon
                        size={18}
                        aria-hidden='true'
                    />
                )) : undefined}
                labels={text ? <span>{text}</span> : <>{custom}</>}
                onClick={() => onSelect(button)}

                // Spread rather than pass undefined: an undefined onKeyDown would replace Menu.Item's own key handler.
                {...(text || button.startCallAction ? {} : {onKeyDown: clickPluginButtonOnEnterOrSpace})}
            />
        );
    });
}

// A plugin that registered only `button`, with no start action, starts its call from that control's own click
// handler. The menu row holds keyboard focus, so Enter or Space clicks the control while it is still mounted; the
// click then bubbles to the row, which closes the menu.
function clickPluginButtonOnEnterOrSpace(event: React.KeyboardEvent<HTMLElement>) {
    if (event.key !== 'Enter' && event.key !== ' ') {
        return;
    }
    event.preventDefault();
    const labels = event.currentTarget.querySelector('.label-elements');
    const control = labels?.querySelector<HTMLElement>('button, a[href], [role="button"]') ?? labels?.firstElementChild;
    if (control instanceof HTMLElement) {
        control.click();
    }
}
