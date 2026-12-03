// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {IntlShape} from 'react-intl';

import {CheckIcon} from '@mattermost/compass-icons/components';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import * as Menu from 'components/menu';

import {getUserPropertyFieldLabel} from 'utils/properties';

import {AttributeIcon} from './attribute_selector_menu';

import type {TargetParty} from '../recipient';

// The attributes of one party a row may compare against, offered as the
// right-hand side alongside literal values. `unavailable` lists the party's
// attributes that can't be compared here, each with the reason, so the admin
// sees why an attribute they expected is missing.
export interface TargetSection {
    party: TargetParty;
    available: UserPropertyField[];
    unavailable: Array<{field: UserPropertyField; reason: string}>;
}

// The attribute a row compares against, when not literal values.
export interface RowTarget {
    party: TargetParty;
    name: string;
    isNative?: boolean;
}

export function hasTargets(sections: TargetSection[] = []): boolean {
    return sections.some((section) => section.available.length > 0 || section.unavailable.length > 0);
}

export function isSelectedTarget(target: RowTarget | undefined, party: TargetParty, field: UserPropertyField): boolean {
    return Boolean(target) && target!.party === party && target!.name === field.name && Boolean(target!.isNative) === Boolean(field.attrs?.native);
}

export function findTargetField(sections: TargetSection[] = [], target?: RowTarget): UserPropertyField | undefined {
    if (!target) {
        return undefined;
    }
    for (const section of sections) {
        if (section.party !== target.party) {
            continue;
        }
        const field = [...section.available, ...section.unavailable.map((u) => u.field)].find((f) => isSelectedTarget(target, section.party, f));
        if (field) {
            return field;
        }
    }
    return undefined;
}

// The ids channel targets have always used, kept so existing tests and
// selectors still find them.
const itemIdPrefix: Record<TargetParty, string> = {
    channel: 'channel-attr',
    recipient: 'recipient-attr',
    user: 'user-attr',
};

function sectionTitle(party: TargetParty, formatMessage: IntlShape['formatMessage']): string {
    switch (party) {
    case 'recipient':
        return formatMessage({id: 'admin.access_control.table_editor.rhs.recipient_attributes_section', defaultMessage: 'Recipient attributes'});
    case 'user':
        return formatMessage({id: 'admin.access_control.table_editor.rhs.user_attributes_section', defaultMessage: 'User attributes'});
    default:
        return formatMessage({id: 'admin.access_control.table_editor.rhs.channel_attributes_section', defaultMessage: 'Channel attributes'});
    }
}

// Renders each party's section of the consolidated right-hand-side dropdown: a
// single-select radio list of the attributes the row may compare against, with
// a checkmark on the current target, then a "Not available (n)" submenu of the
// party's other attributes and why each can't be used. Selecting one switches
// the row from literal values to that attribute (the caller clears the values).
//
// Returned as a flat array (not a wrapper component) so the items stay direct
// children of the MUI menu list — matching the option-list render — which keeps
// keyboard navigation working.
export function targetMenuItems(
    sections: TargetSection[],
    selected: RowTarget | undefined,
    onSelect: (party: TargetParty, field: UserPropertyField) => void,
    formatMessage: IntlShape['formatMessage'],
): React.ReactNode[] {
    const items: React.ReactNode[] = [];

    for (const section of sections) {
        const {party, available, unavailable} = section;
        if (available.length === 0 && unavailable.length === 0) {
            continue;
        }
        const prefix = itemIdPrefix[party];

        items.push(
            <Menu.Separator key={`${prefix}-separator`}/>,
            <Menu.Title
                key={`${prefix}-title`}
                role='presentation'
            >
                {sectionTitle(party, formatMessage)}
            </Menu.Title>,
        );

        for (const field of available) {
            const isSelected = isSelectedTarget(selected, party, field);
            items.push(
                <Menu.Item
                    id={`${prefix}-${field.id}`}
                    key={`${prefix}-${field.id}`}
                    role='menuitemradio'
                    forceCloseOnSelect={true}
                    aria-checked={isSelected}
                    onClick={() => onSelect(party, field)}
                    leadingElement={
                        <AttributeIcon
                            attribute={field}
                            size={18}
                        />
                    }
                    labels={<span>{getUserPropertyFieldLabel(field)}</span>}
                    trailingElements={isSelected && <CheckIcon/>}
                />,
            );
        }

        if (unavailable.length > 0) {
            items.push(
                <Menu.SubMenu
                    id={`${prefix}-unavailable`}
                    key={`${prefix}-unavailable`}
                    menuId={`${prefix}-unavailable-menu`}
                    menuAriaLabel={sectionTitle(party, formatMessage)}
                    labels={
                        <span>
                            {formatMessage({
                                id: 'admin.access_control.table_editor.rhs.not_available',
                                defaultMessage: 'Not available ({count})',
                            }, {count: unavailable.length})}
                        </span>
                    }
                >
                    {unavailable.map(({field, reason}) => (
                        <Menu.Item
                            id={`${prefix}-unavailable-${field.id}`}
                            key={`${prefix}-unavailable-${field.id}`}
                            disabled={true}
                            leadingElement={
                                <AttributeIcon
                                    attribute={field}
                                    size={18}
                                />
                            }
                            labels={
                                <>
                                    <span>{getUserPropertyFieldLabel(field)}</span>
                                    <span>{reason}</span>
                                </>
                            }
                        />
                    ))}
                </Menu.SubMenu>,
            );
        }
    }

    return items;
}
