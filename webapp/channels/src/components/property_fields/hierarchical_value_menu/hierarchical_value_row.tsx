// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MenuItemProps as MuiMenuItemProps} from '@mui/material/MenuItem';
import classNames from 'classnames';
import React from 'react';
import {defineMessages, useIntl} from 'react-intl';

import {
    CheckboxBlankOutlineIcon,
    CheckboxMarkedIcon,
    ChevronDownIcon,
    ChevronRightIcon,
} from '@mattermost/compass-icons/components';

import * as Menu from 'components/menu';

const messages = defineMessages({
    nSelected: {
        id: 'property_fields.hierarchical_value_menu.selected_count',
        defaultMessage: '{count, plural, one {# selected} other {# selected}}',
    },
});

const ROW_BASE_INSET = 20;
const ROW_DEPTH_INSET = 16;

/**
 * MUI turns Enter and Space on a menu item into a click. Such a click has no pointer
 * position, so its detail (the click count) is 0.
 */
const isKeyboardClick = (event: React.MouseEvent) => event.detail === 0;

// MenuList clones the active child and injects these; they must reach Menu.Item.
type ForwardedMuiItemProps = Partial<Pick<MuiMenuItemProps, 'tabIndex' | 'autoFocus'>>;

export type HierarchicalValueRowProps = {
    rowId: string;
    label: string;
    hint: string | null;
    depth: number;
    isBranch: boolean;
    isExpanded: boolean;
    isSelected: boolean;
    insideCount: number;
    isFirstRow: boolean;
    onToggleSelect: () => void;
    onToggleExpand: () => void;
    onFocusSearch: (seedChar: string) => void;
    innerRef: (element: HTMLLIElement | null) => void;
} & ForwardedMuiItemProps;

export default function HierarchicalValueRow({
    rowId,
    label,
    hint,
    depth,
    isBranch,
    isExpanded,
    isSelected,
    insideCount,
    isFirstRow,
    onToggleSelect,
    onToggleExpand,
    onFocusSearch,
    innerRef,
    ...rest
}: HierarchicalValueRowProps) {
    const {formatMessage} = useIntl();
    const showInsideCount = isBranch && !isExpanded && insideCount > 0;
    const insideCountId = `${rowId}-inside`;

    const activate = (event: React.MouseEvent<HTMLLIElement>) => {
        // From the keyboard, a row selects; a branch expands with the arrow keys instead.
        if (isKeyboardClick(event)) {
            onToggleSelect();
            return;
        }

        const target = event.target as HTMLElement | null;
        if (target?.closest('[data-hit="select"]')) {
            onToggleSelect();
            return;
        }

        // Label, chevron, and the rest of a branch row expand. A leaf still selects.
        if (isBranch) {
            onToggleExpand();
            return;
        }

        onToggleSelect();
    };

    const handleKeyDown = (event: React.KeyboardEvent<HTMLLIElement>) => {
        // MUI activates the row with a click; keep the key from the menu's own handlers.
        if (event.key === 'Enter' || event.key === ' ') {
            event.stopPropagation();
            return;
        }

        if (event.key === 'ArrowRight') {
            if (isBranch && !isExpanded) {
                event.preventDefault();
                event.stopPropagation();
                onToggleExpand();
            }
            return;
        }

        if (event.key === 'ArrowLeft') {
            if (isBranch && isExpanded) {
                event.preventDefault();
                event.stopPropagation();
                onToggleExpand();
            }
            return;
        }

        if (event.key === 'ArrowUp' && isFirstRow) {
            event.preventDefault();
            event.stopPropagation();
            onFocusSearch('');
            return;
        }

        // Stop MenuList typeahead so the character goes to search instead.
        if (event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) {
            event.preventDefault();
            event.stopPropagation();
            onFocusSearch(event.key);
        }
    };

    return (
        <Menu.Item
            id={rowId}
            ref={innerRef}
            role='menuitemcheckbox'
            forceCloseOnSelect={false}
            aria-checked={isSelected}
            aria-expanded={isBranch ? isExpanded : undefined}
            aria-label={label}
            aria-describedby={showInsideCount ? insideCountId : undefined}
            className={classNames('hierarchical-value-menu__row', {
                'hierarchical-value-menu__row--selected': isSelected,
            })}
            style={{paddingInlineStart: `${ROW_BASE_INSET + ((depth - 1) * ROW_DEPTH_INSET)}px`}}
            onClick={activate}
            onKeyDown={handleKeyDown}
            isLabelsRowLayout={true}
            leadingElement={
                <span
                    className={classNames('hierarchical-value-menu__checkbox', {
                        'hierarchical-value-menu__checkbox--selected': isSelected,
                    })}
                    data-hit='select'
                    aria-hidden={true}
                >
                    {isSelected ? <CheckboxMarkedIcon size={16}/> : <CheckboxBlankOutlineIcon size={16}/>}
                </span>
            }
            labels={
                <span
                    className='hierarchical-value-menu__content'
                    data-hit={isBranch ? 'expand' : undefined}
                >
                    <span className='hierarchical-value-menu__labels'>
                        <span className='hierarchical-value-menu__label'>{label}</span>
                        {hint ? <span className='hierarchical-value-menu__hint'>{hint}</span> : null}
                    </span>
                    {(showInsideCount || isBranch) ? (
                        <span className='hierarchical-value-menu__trailing'>
                            {showInsideCount ? (
                                <span
                                    className='hierarchical-value-menu__count'
                                    id={insideCountId}
                                >
                                    {formatMessage(messages.nSelected, {count: insideCount})}
                                </span>
                            ) : null}
                            {isBranch ? (
                                <span
                                    className='hierarchical-value-menu__chevron'
                                    aria-hidden={true}
                                >
                                    {isExpanded ? <ChevronDownIcon size={16}/> : <ChevronRightIcon size={16}/>}
                                </span>
                            ) : null}
                        </span>
                    ) : null}
                </span>
            }
            {...rest}
        />
    );
}
