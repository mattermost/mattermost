// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import type {UserPropertyField} from '@mattermost/types/properties_user';
import {isSessionAttributeField} from '@mattermost/types/properties_user';

import {OperatorLabel, graphOptionOwner, isGraphOperator, isNativeField, isRankOperator} from './shared';

// The person a row's attribute belongs to. A permission policy about direct and
// group messages may read the other participant of the conversation, the
// recipient, as `context.other_user`; everywhere else a rule is about the user.
export type Party = 'user' | 'recipient';

// What a row compares its attribute with, when not literal values: the
// accessed channel (resource.attributes.*), or the other person.
export type TargetParty = 'channel' | Party;

export const OTHER_USER_CEL_ROOT = 'context.other_user';
export const OTHER_USER_ATTRIBUTE_CEL_PREFIX = `${OTHER_USER_CEL_ROOT}.attributes.`;

const ROOTS: Record<Party, string> = {
    user: 'user',
    recipient: OTHER_USER_CEL_ROOT,
};

// The CEL selector for a person's attribute: `<root>.attributes.<name>` for a
// custom profile attribute, `<root>.<name>` for a built-in one.
export function personPathFor(name: string, isNative: boolean, party: Party = 'user'): string {
    const root = ROOTS[party];
    return isNative ? `${root}.${name}` : `${root}.attributes.${name}`;
}

export interface PersonPath {
    party: Party;
    name: string;
    isNative: boolean;
}

// Reads a user.* or context.other_user.* attribute selector. Session attributes
// (user.session.*) are not a person's attribute and are not matched.
export function parsePersonPath(path: string): PersonPath | undefined {
    for (const party of ['recipient', 'user'] as Party[]) {
        const root = ROOTS[party] + '.';
        if (!path.startsWith(root)) {
            continue;
        }
        const rest = path.slice(root.length);
        if (rest.startsWith('attributes.')) {
            const name = rest.slice('attributes.'.length);
            return name && !name.includes('.') ? {party, name, isNative: false} : undefined;
        }
        if (rest && !rest.includes('.') && rest !== 'session' && rest !== 'attributes') {
            return {party, name: rest, isNative: true};
        }
        return undefined;
    }
    return undefined;
}

// The attributes a recipient has: every user attribute except the session ones,
// which describe the requesting user's client.
export function recipientFields(fields: UserPropertyField[]): UserPropertyField[] {
    return fields.filter((field) => !isSessionAttributeField(field));
}

// Operators whose right-hand side may be the other person's attribute.
export function operatorSupportsPersonTarget(op: string): boolean {
    return op === OperatorLabel.IS ||
        op === OperatorLabel.IS_NOT ||
        op === OperatorLabel.IN ||
        op === OperatorLabel.HAS_ANY_OF ||
        op === OperatorLabel.HAS_ALL_OF ||
        isRankOperator(op) ||
        isGraphOperator(op);
}

export type PersonTargetUnavailableReason = 'type' | 'same_field' | 'graph' | 'native' | 'operator';

const isScalar = (type?: string) => type === 'text' || type === 'select';

// Whether `left <operator> target` compares a user's attribute with the
// recipient's (or the other way round). Mirrors comparableFieldTypes in the
// enterprise cel_utils/other_user.go, which refuses the rest on save:
//   - text and select mix with each other, with is / is not;
//   - a text or select value can be tested in a multiselect ("is one of");
//   - multiselect compares with multiselect through has any of / has all of;
//   - rank compares only with the same attribute;
//   - built-in attributes compare only with the same built-in, with is / is not;
//   - graph compares with a graph sharing its options, through the hierarchy
//     operators or has any of / has all of.
// Returns undefined when comparable, or why not.
export function personTargetUnavailableReason(left: UserPropertyField, target: UserPropertyField, operator: string): PersonTargetUnavailableReason | undefined {
    if (isNativeField(left) || isNativeField(target)) {
        if (!(isNativeField(left) && isNativeField(target) && left.name === target.name) || left.name === 'createat') {
            return 'native';
        }
        return operator === OperatorLabel.IS || operator === OperatorLabel.IS_NOT ? undefined : 'operator';
    }
    if (left.type === 'graph' || target.type === 'graph') {
        if (left.type !== target.type || graphOptionOwner(left) !== graphOptionOwner(target)) {
            return 'graph';
        }
        return isGraphOperator(operator) || operator === OperatorLabel.HAS_ANY_OF || operator === OperatorLabel.HAS_ALL_OF ? undefined : 'operator';
    }
    if (left.type === 'rank' || target.type === 'rank') {
        if (left.type !== target.type || left.id !== target.id) {
            return 'same_field';
        }
        return isRankOperator(operator) || operator === OperatorLabel.IS_NOT ? undefined : 'operator';
    }
    switch (operator) {
    case OperatorLabel.IN:
        return isScalar(left.type) && target.type === 'multiselect' ? undefined : 'type';
    case OperatorLabel.HAS_ANY_OF:
    case OperatorLabel.HAS_ALL_OF:
        return left.type === 'multiselect' && target.type === 'multiselect' ? undefined : 'type';
    case OperatorLabel.IS:
    case OperatorLabel.IS_NOT:
        return isScalar(left.type) && isScalar(target.type) ? undefined : 'type';
    default:
        return 'operator';
    }
}

export const personTargetReasonMessages: Record<PersonTargetUnavailableReason, MessageDescriptor> = defineMessages({
    type: {
        id: 'admin.access_control.table_editor.rhs.unavailable.type',
        defaultMessage: 'Its type can\'t be compared with this attribute using this operator',
    },
    same_field: {
        id: 'admin.access_control.table_editor.rhs.unavailable.same_field',
        defaultMessage: 'Ranked attributes compare only with the same attribute',
    },
    graph: {
        id: 'admin.access_control.table_editor.rhs.unavailable.graph',
        defaultMessage: 'Hierarchy attributes compare only with one that shares their options',
    },
    native: {
        id: 'admin.access_control.table_editor.rhs.unavailable.native',
        defaultMessage: 'Built-in attributes compare only with the same attribute',
    },
    operator: {
        id: 'admin.access_control.table_editor.rhs.unavailable.operator',
        defaultMessage: 'Not comparable using this operator',
    },
});

export const recipientChannelMixMessages = defineMessages({
    recipientUnavailable: {
        id: 'admin.access_control.table_editor.recipient.unavailable_with_channel',
        defaultMessage: 'Recipient attributes can\'t be used alongside channel attributes',
    },
    channelUnavailable: {
        id: 'admin.access_control.table_editor.channel.unavailable_with_recipient',
        defaultMessage: 'Channel attributes can\'t be used alongside recipient attributes',
    },
});
