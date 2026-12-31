// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PropertyFieldOption} from '@mattermost/types/properties';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import type {RowTarget, TargetSection} from './channel_attribute_target';
import GraphValueCell from './graph_value_cell';
import MultiValueSelector from './multi_value_selector_menu';
import SingleValueSelector from './single_value_selector_menu';

import type {Party, TargetParty} from '../recipient';
import {isMultiValueOperator} from '../shared';

export interface TableRow {
    attribute: string;

    // 'user' | 'session'; drives the CEL namespace. Defaults to user.
    attribute_object_type?: string;
    operator: string;
    values: string[];
    attribute_type: string;
    hasMaskedValues: boolean;

    // Whose attribute the left side is: the requesting user's (the default) or,
    // in a direct and group message policy, the recipient's (context.other_user).
    party?: Party;

    // When set, the right-hand side of the condition is another attribute
    // rather than a literal value; `values` is then ignored. By default it is
    // the accessed channel's (resource.attributes.<targetAttribute>), only
    // meaningful for comparison operators and the multiselect list operators
    // (has any of / has all of). targetParty names a person instead: the
    // recipient's attribute on a user's row, or the user's on a recipient's.
    targetAttribute?: string;
    targetParty?: TargetParty;

    // A person target that is a built-in attribute (context.other_user.email).
    targetIsNative?: boolean;

    // Native user attributes are referenced as `user.<name>` (vs `user.attributes.<name>`).
    isNative?: boolean;

    // Native boolean attributes (e.g. user.verified) emit unquoted true/false literals.
    isBoolean?: boolean;
}

// The attribute a row compares against, or undefined for literal values.
export function rowTarget(row: TableRow): RowTarget | undefined {
    if (!row.targetAttribute) {
        return undefined;
    }
    return {party: row.targetParty ?? 'channel', name: row.targetAttribute, isNative: row.targetIsNative};
}

export interface ValueSelectorMenuProps {
    row: TableRow;
    disabled: boolean;
    updateValues: (values: string[]) => void;
    options?: PropertyFieldOption[];
    allowCreateValue?: boolean;
    placeholder?: string;

    // Attributes offered as the right-hand side alongside literal values (the
    // consolidated VALUES + CHANNEL / RECIPIENT / USER ATTRIBUTES dropdown), one
    // section per party. Empty/undefined when the operator or attribute type has
    // no target. When one is picked, the row switches to that attribute.
    targetSections?: TargetSection[];
    onSelectTarget?: (party: TargetParty, field: UserPropertyField) => void;

    field?: UserPropertyField;
    rowIndex?: number;
}

const ValueSelectorMenu = ({
    row,
    disabled,
    updateValues,
    options = [],
    allowCreateValue = false,
    placeholder,
    targetSections = [],
    onSelectTarget,
    field,
    rowIndex = 0,
}: ValueSelectorMenuProps) => {
    const isMultiOperator = isMultiValueOperator(row.operator);

    if (field?.type === 'graph' && isMultiOperator && !row.targetAttribute) {
        return (
            <GraphValueCell
                field={field}
                row={row}
                disabled={disabled}
                updateValues={updateValues}
                placeholder={placeholder}
                targetSections={targetSections}
                onSelectTarget={onSelectTarget}
                rowIndex={rowIndex}
            />
        );
    }

    if (isMultiOperator) {
        return (
            <MultiValueSelector
                values={row.values}
                disabled={disabled}
                updateValues={updateValues}
                options={options}
                allowCreateValue={allowCreateValue}
                placeholder={placeholder}
                hasMaskedValues={row.hasMaskedValues}
                targetSections={targetSections}
                target={rowTarget(row)}
                onSelectTarget={onSelectTarget}
            />
        );
    }

    return (
        <SingleValueSelector
            value={row.values[0] || ''}
            disabled={disabled}
            updateValue={(value) => updateValues([value])}
            options={options}
            allowCreateValue={allowCreateValue}
            placeholder={placeholder}
            hasMaskedValues={row.hasMaskedValues}
            targetSections={targetSections}
            target={rowTarget(row)}
            onSelectTarget={onSelectTarget}
        />
    );
};

export default ValueSelectorMenu;
