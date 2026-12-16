// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import PhoneIcon from '@mattermost/compass-icons/components/phone';

import * as Menu from 'components/menu';

import Constants from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import type {CallButtonAction} from 'types/store/plugins';

// getOtherPluginItems builds the rows under "Others": one for each calling plugin other than Mattermost Calls.
export function getOtherPluginItems(menuId: string, buttons: CallButtonAction[], onSelect: (button: CallButtonAction) => void) {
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
                onKeyDownCapture={text || button.startCallAction ? undefined : clickPluginButtonOnEnterOrSpace}
            />
        );
    });
}

// A plugin that registered only `button`, with no start action, starts its call from that control's own click
// handler. The menu row holds keyboard focus, so Enter or Space clicks the control while it is still mounted; the
// click then bubbles to the row, which closes the menu and selects the row. The key is handled before the row's own
// handlers and goes no further: MUI's row also clicks on Enter, which would select the row a second time.
function clickPluginButtonOnEnterOrSpace(event: React.KeyboardEvent<HTMLElement>) {
    if (!isKeyPressed(event, Constants.KeyCodes.ENTER) && !isKeyPressed(event, Constants.KeyCodes.SPACE)) {
        return;
    }
    event.preventDefault();
    event.stopPropagation();
    const labels = event.currentTarget.querySelector('.label-elements');
    const control = labels?.querySelector<HTMLElement>('button, a[href], [role="button"]') ?? labels?.firstElementChild;
    if (control instanceof HTMLElement) {
        control.click();
    }
}
