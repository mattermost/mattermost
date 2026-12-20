// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import type {ComponentType} from 'react';

import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import type {IconButtonPadding, IconButtonSize, IconButtonStyle} from '@mattermost/compass-ui/components/icon-button';

import type {MenuButtonComponentProps} from './menu';

export type MenuIconButtonTriggerOptions = {
    size?: IconButtonSize;
    style?: IconButtonStyle;
    padding?: IconButtonPadding;
    rounded?: boolean;
    destructive?: boolean;
    className?: string;
};

/**
 * Builds a Compass IconButton trigger for `Menu.Container`'s `menuButton.as`.
 * Call at module scope so the component identity stays stable across renders.
 * Pass the icon as `menuButton.children` (e.g. `<Icon glyph={<DotsVerticalIcon/>}/>`).
 * Icon-only triggers must also set `menuButton['aria-label']` and `menuButtonTooltip.text`.
 *
 * @example
 * const SidebarMenuTrigger = createMenuIconButtonTrigger({size: 'small', padding: 'compact', style: 'inverted'});
 * <Menu.Container menuButton={{id, as: SidebarMenuTrigger, 'aria-label': label, children: <Icon glyph={<DotsVerticalIcon/>}/>}} .../>
 */
export function createMenuIconButtonTrigger(options: MenuIconButtonTriggerOptions = {}): ComponentType<MenuButtonComponentProps> {
    function MenuIconButtonTrigger({children, className, count, loading, ref, type, ...props}: MenuButtonComponentProps) {
        const expanded = props['aria-expanded'] === true || props['aria-expanded'] === 'true';
        const shared = {
            className: classNames(options.className, className) || undefined,
            size: options.size,
            style: options.style,
            padding: options.padding,
            rounded: options.rounded,
            destructive: options.destructive,
            active: expanded,
            count,
            icon: children,
        };

        // A native IconButton disables itself while loading, which drops keyboard focus to the page, and a trigger
        // often has focus just as loading starts, such as right after an item in its menu was chosen. Through asChild,
        // IconButton shows the same spinner and disabled style but is only aria-disabled: it ignores clicks and keeps
        // focus. Both render the same <button>, so React keeps the element, and its focus, when loading starts. An
        // aria-disabled trigger (`menuButton['aria-disabled']`) gets the disabled style the same way.
        // TODO(compass-design#454): once compass-ui includes #456, drop this asChild branch: a native IconButton with
        // loading keeps focus, and aria-disabled gets Compass's disabled style. Keep passing aria-disabled and leaving
        // out onClick while unavailable, since Compass doesn't block clicks for a bare aria-disabled.
        const ariaDisabled = props['aria-disabled'] === true || props['aria-disabled'] === 'true';
        if (loading || ariaDisabled) {
            return (
                <IconButton
                    {...props}
                    {...shared}
                    aria-label={props['aria-label'] ?? ''}
                    loading={loading}
                    disabled={ariaDisabled}
                    asChild={true}
                >
                    <button
                        ref={ref}
                        type='button'
                    />
                </IconButton>
            );
        }

        return (
            <IconButton
                {...props}
                {...shared}
                ref={ref}
                type={type}
            />
        );
    }

    return MenuIconButtonTrigger;
}
