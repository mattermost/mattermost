// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {IntlShape} from 'react-intl';

import {CheckIcon, ChevronRightIcon} from '@mattermost/compass-icons/components';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import * as Menu from 'components/menu';

import {getUserPropertyFieldLabel} from 'utils/properties';

import {AttributeIcon} from './attribute_selector_menu';
import {partyLabelMessages} from './selected_target_label';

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

// Renders the comparison part of the consolidated right-hand-side dropdown:
// one "Compare with another attribute" heading, then a single-select radio list
// of every party's attributes the row may compare against, each named the way
// the chip will read ("Recipient: Program"), with a checkmark on the current
// target. Attributes that can't be used close the list in one "Not available
// (n)" step, each with why; a reason they all share shows once, on the step.
// Selecting one switches the row from literal values to that attribute (the
// caller clears the values).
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
    if (!hasTargets(sections)) {
        return items;
    }

    const nameFor = (party: TargetParty, field: UserPropertyField) => formatMessage(partyLabelMessages[party], {name: getUserPropertyFieldLabel(field)});
    const title = formatMessage({id: 'admin.access_control.table_editor.rhs.compare_section', defaultMessage: 'Compare with another attribute', description: 'Section heading in the value dropdown of the access rule table editor, above the attributes (of the user, the recipient or the channel) that a rule can be compared against instead of literal values.'});

    items.push(
        <Menu.Separator key='target-separator'/>,
        <Menu.Title
            key='target-title'
            role='presentation'
        >
            {title}
        </Menu.Title>,
    );

    const unavailable: Array<{party: TargetParty; field: UserPropertyField; reason: string}> = [];
    for (const section of sections) {
        const {party, available} = section;
        const prefix = itemIdPrefix[party];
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
                    labels={<span>{nameFor(party, field)}</span>}
                    trailingElements={isSelected && <CheckIcon/>}
                />,
            );
        }
        unavailable.push(...section.unavailable.map((u) => ({party, ...u})));
    }

    if (unavailable.length > 0) {
        const sharedReason = unavailable.every((u) => u.reason === unavailable[0].reason) ? unavailable[0].reason : undefined;
        const notAvailable = formatMessage({
            id: 'admin.access_control.table_editor.rhs.not_available',
            defaultMessage: 'Not available ({count})',
        }, {count: unavailable.length});
        items.push(
            <Menu.SubMenu
                id='target-unavailable'
                key='target-unavailable'
                menuId='target-unavailable-menu'
                menuAriaLabel={title}
                labels={sharedReason ? (
                    <>
                        <span>{notAvailable}</span>
                        <span>{sharedReason}</span>
                    </>
                ) : <span>{notAvailable}</span>}
                trailingElements={<ChevronRightIcon size={18}/>}
            >
                {unavailable.map(({party, field, reason}) => (
                    <Menu.Item
                        id={`${itemIdPrefix[party]}-unavailable-${field.id}`}
                        key={`${itemIdPrefix[party]}-unavailable-${field.id}`}
                        disabled={true}
                        leadingElement={
                            <AttributeIcon
                                attribute={field}
                                size={18}
                            />
                        }
                        labels={sharedReason ? <span>{nameFor(party, field)}</span> : (
                            <>
                                <span>{nameFor(party, field)}</span>
                                <span>{reason}</span>
                            </>
                        )}
                    />
                ))}
            </Menu.SubMenu>,
        );
    }

    return items;
}
