// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyBoundsRule, PropertyField, PropertyFieldMutability} from '@mattermost/types/properties';
import {
    PROPERTY_BOUNDS_OPERATOR_AT_OR_ABOVE,
    PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW,
    PROPERTY_BOUNDS_REFERENCE_PARENT,
    PROPERTY_BOUNDS_REFERENCE_SELF,
} from '@mattermost/types/properties';

// "Limit" is the parent rule: what the value may be compared with its container.
// 'custom' is any stored set of parent rules the menu can't show.
export type LimitChoice = 'none' | 'at_or_below_parent' | 'custom';

// "Changing the value" combines mutability and the self rules into one choice,
// so the combinations the server refuses (raise-only with write-once, raise-only
// with lower-only) can't be picked. 'custom' is anything else that is stored.
export type ChangeChoice = 'mutable' | 'raise_only' | 'lower_only' | 'write_once' | 'set_on_create' | 'custom';

export type ValueRules = {
    limit: LimitChoice;
    change: ChangeChoice;

    // The field's settings as loaded. A row left at 'custom' sends its part of
    // these back, and rules neither row describes always go back, so opening and
    // saving an attribute never drops a rule set through the API.
    storedBounds: PropertyBoundsRule[];
    storedMutability: PropertyFieldMutability;
};

export type ValueRulesPayload = {
    bounds: PropertyBoundsRule[];
    mutability: PropertyFieldMutability;
};

export const DEFAULT_VALUE_RULES: ValueRules = {
    limit: 'none',
    change: 'mutable',
    storedBounds: [],
    storedMutability: 'mutable',
};

const isParentRule = (rule: PropertyBoundsRule) => rule.reference === PROPERTY_BOUNDS_REFERENCE_PARENT;
const isSelfRule = (rule: PropertyBoundsRule) => rule.reference === PROPERTY_BOUNDS_REFERENCE_SELF;

const KNOWN_MUTABILITIES: readonly string[] = ['mutable', 'write_once', 'set_on_create'];

function parseLimit(parentRules: PropertyBoundsRule[]): LimitChoice {
    if (parentRules.length === 0) {
        return 'none';
    }
    if (parentRules.length === 1 && parentRules[0].operator === PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW) {
        return 'at_or_below_parent';
    }
    return 'custom';
}

function parseChange(selfRules: PropertyBoundsRule[], mutability: string): ChangeChoice {
    if (!KNOWN_MUTABILITIES.includes(mutability)) {
        return 'custom';
    }
    if (selfRules.length === 0) {
        return mutability as ChangeChoice;
    }
    if (selfRules.length === 1 && mutability === 'mutable') {
        switch (selfRules[0].operator) {
        case PROPERTY_BOUNDS_OPERATOR_AT_OR_ABOVE:
            return 'raise_only';
        case PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW:
            return 'lower_only';
        }
    }
    return 'custom';
}

export function parseValueRules(field: Pick<PropertyField, 'bounds' | 'mutability'>): ValueRules {
    const storedBounds = field.bounds ?? [];
    const storedMutability = field.mutability || 'mutable';
    return {
        limit: parseLimit(storedBounds.filter(isParentRule)),
        change: parseChange(storedBounds.filter(isSelfRule), storedMutability),
        storedBounds,
        storedMutability,
    };
}

/**
 * The field's bounds and mutability as the two rows describe them. Always both
 * keys, explicitly: the server keeps a stored setting for an omitted key, so
 * `mutable` and `[]` are the only way to unlock and to clear.
 */
export function buildValueRulesPayload(rules: ValueRules): ValueRulesPayload {
    let parentRules: PropertyBoundsRule[] = [];
    if (rules.limit === 'custom') {
        parentRules = rules.storedBounds.filter(isParentRule);
    } else if (rules.limit === 'at_or_below_parent') {
        parentRules = [{operator: PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW, reference: PROPERTY_BOUNDS_REFERENCE_PARENT}];
    }

    let selfRules: PropertyBoundsRule[] = [];
    let mutability: PropertyFieldMutability = 'mutable';
    switch (rules.change) {
    case 'custom':
        selfRules = rules.storedBounds.filter(isSelfRule);
        mutability = rules.storedMutability;
        break;
    case 'raise_only':
        selfRules = [{operator: PROPERTY_BOUNDS_OPERATOR_AT_OR_ABOVE, reference: PROPERTY_BOUNDS_REFERENCE_SELF}];
        break;
    case 'lower_only':
        selfRules = [{operator: PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW, reference: PROPERTY_BOUNDS_REFERENCE_SELF}];
        break;
    case 'write_once':
    case 'set_on_create':
        mutability = rules.change;
        break;
    }

    const otherRules = rules.storedBounds.filter((rule) => !isParentRule(rule) && !isSelfRule(rule));

    return {bounds: [...parentRules, ...selfRules, ...otherRules], mutability};
}

const RANK_OPERATORS: readonly string[] = [PROPERTY_BOUNDS_OPERATOR_AT_OR_ABOVE, PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW];

/**
 * Drops the rules that compare ranks, for an attribute that is no longer a
 * rank. The server refuses them on any other type. Every operator the server
 * has today compares ranks, but a stored rule or mutability this client doesn't
 * know stays, read again as 'custom' without the rank rules beside it.
 */
export function withoutRankRules(rules: ValueRules): ValueRules {
    const storedBounds = rules.storedBounds.filter((rule) => !RANK_OPERATORS.includes(rule.operator));
    const stored = parseValueRules({bounds: storedBounds, mutability: rules.storedMutability});

    let limit = rules.limit;
    if (limit === 'at_or_below_parent') {
        limit = 'none';
    } else if (limit === 'custom') {
        limit = stored.limit;
    }

    let change = rules.change;
    if (change === 'raise_only' || change === 'lower_only') {
        change = 'mutable';
    } else if (change === 'custom') {
        change = stored.change;
    }

    return {...rules, limit, change, storedBounds};
}
