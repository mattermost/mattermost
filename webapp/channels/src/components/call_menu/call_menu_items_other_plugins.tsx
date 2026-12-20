// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useLayoutEffect, useRef, useState} from 'react';
import {createPortal} from 'react-dom';

import PhoneIcon from '@mattermost/compass-icons/components/phone';

import * as Menu from 'components/menu';

import type {CallButtonAction} from 'types/store/plugins';

import {getCallsMenuItemOtherPlugins} from './call_menu_item_other_plugins';
import type {PluginRow} from './call_menu_item_other_plugins';

// hasPluginCallRow is whether a calling plugin can have a row: it can start a call and drew something to read the row
// from. A plugin whose markup turns out to have no label still shows none.
export const hasPluginCallRow = (plugin: CallButtonAction) => Boolean(plugin.startCallAction && (plugin.icon || plugin.labels));

// getOtherPluginItems builds the rows under "Others": one for each calling plugin other than Mattermost Calls.
export function getOtherPluginItems(menuId: string, otherPluginItems: CallButtonAction[], onSelect: (button: CallButtonAction) => void) {
    return otherPluginItems.
        filter(hasPluginCallRow).
        map((plugin) => (
            <PluginCallMenuItem
                key={plugin.id}
                id={`${menuId}-plugin-${plugin.id}`}
                plugin={plugin}
                onSelect={onSelect}
            />
        ));
}

type Props = Omit<React.ComponentProps<typeof Menu.Item>, 'labels' | 'leadingElement' | 'onClick' | 'onSelect'> & {
    plugin: CallButtonAction;
    onSelect: (button: CallButtonAction) => void;
};

/**
 * PluginCallMenuItem is a calling plugin's row, drawn by Mattermost from the plugin's own markup. It renders the plugin's
 * icon and labels elements into elements that are never put on the page, so they aren't seen, focused or read
 * aloud, then reads the row from them before the menu paints. The menu passes it the props of its rows, such as
 * autoFocus and aria-describedby, which go on to the row.
 */
export function PluginCallMenuItem({plugin, onSelect, ...menuItemProps}: Props) {
    const [hosts] = useState(() => ({icon: document.createElement('div'), labels: document.createElement('div')}));
    const [row, setRow] = useState<PluginRow>();

    useLayoutEffect(() => {
        setRow(getCallsMenuItemOtherPlugins(hosts.icon, hosts.labels));
    }, [hosts, plugin.icon, plugin.labels]);

    return (
        <>
            {createPortal(plugin.icon, hosts.icon)}
            {createPortal(plugin.labels, hosts.labels)}
            {row && (
                <Menu.Item
                    {...menuItemProps}
                    leadingElement={row.icon ? <PluginIcon icon={row.icon}/> : (
                        <PhoneIcon
                            size={18}
                            aria-hidden='true'
                        />
                    )}
                    labels={row.secondaryLabel ? (
                        <>
                            <span>{row.label}</span>
                            <span>{row.secondaryLabel}</span>
                        </>
                    ) : <span>{row.label}</span>}
                    disabled={row.disabled}
                    onClick={() => onSelect(plugin)}
                />
            )}
        </>
    );
}

// PluginIcon shows a copy of the plugin's icon, which stays in the plugin's markup. The copy is decorative, since the
// row's label names it, so it loses anything that would make it a target: ids, tab stops and test ids.
function PluginIcon({icon}: {icon: Element}) {
    const ref = useRef<HTMLSpanElement>(null);

    useLayoutEffect(() => {
        const copy = icon.cloneNode(true) as Element;
        for (const element of [copy, ...copy.querySelectorAll('*')]) {
            element.removeAttribute('id');
            element.removeAttribute('tabindex');
            element.removeAttribute('data-testid');
        }

        // The menu sets the icon's size, which the plugin's own would override.
        if (copy instanceof HTMLElement || copy instanceof SVGElement) {
            copy.removeAttribute('width');
            copy.removeAttribute('height');
            copy.style.removeProperty('width');
            copy.style.removeProperty('height');
        }
        copy.setAttribute('aria-hidden', 'true');
        copy.setAttribute('focusable', 'false');
        ref.current?.replaceChildren(copy);
    }, [icon]);

    return (
        <span
            ref={ref}
            className='CallMenu__pluginIcon'
        />
    );
}
