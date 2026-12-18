// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {KeyboardEvent} from 'react';

export function getCompassItems(list: HTMLElement) {
    return Array.from(list.querySelectorAll<HTMLElement>('[role^="menuitem"]')).filter((item) => (
        item.closest('[role="menu"]') === list && !item.matches(':disabled, [aria-disabled="true"]')
    ));
}

// Moves focus between Compass menu items for the arrow keys, Home, End and a typed first letter, as MUI's
// MenuList does for its own MenuItems. Returns whether it moved focus.
export function moveCompassFocus(list: HTMLElement, event: KeyboardEvent) {
    const items = getCompassItems(list);
    const current = items.indexOf(document.activeElement as HTMLElement);

    let next: HTMLElement | undefined;
    switch (event.key) {
    case 'ArrowDown':
        next = items[(current + 1) % items.length];
        break;
    case 'ArrowUp':
        next = items[current <= 0 ? items.length - 1 : current - 1];
        break;
    case 'Home':
        next = items[0];
        break;
    case 'End':
        next = items[items.length - 1];
        break;
    default:
        if (event.key.length === 1 && event.key !== ' ' && !event.ctrlKey && !event.metaKey && !event.altKey) {
            const letter = event.key.toLowerCase();
            const fromCurrent = [...items.slice(current + 1), ...items.slice(0, current + 1)];
            next = fromCurrent.find((item) => item.textContent?.trim().toLowerCase().startsWith(letter));
        }
    }

    next?.focus();
    return Boolean(next);
}
