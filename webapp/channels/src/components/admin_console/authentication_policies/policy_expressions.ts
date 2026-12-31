// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AuthenticationPolicyCondition, AuthenticationPolicyOutcomeType} from '@mattermost/types/authentication_policies';

// The expressions the policy editor writes and reads back. Anything else is
// kept and shown as it is written.

export type RoleRule = {
    id: string;
    operator: 'is' | 'is_not';
    value: string;
};

export type ConditionRow = {
    id: string;
    outcome: AuthenticationPolicyOutcomeType;
} & ({
    field: 'ip' | 'client';
    operator: 'in' | 'not_in';
    value: string;
} | {
    field: 'expression';
    value: string;
});

export const CLIENT_TYPES = ['web', 'desktop', 'mobile'];

const STRING = '"(?:[^"\\\\]|\\\\.)*"';
const ROLE_IS = new RegExp(`^(${STRING}) in user\\.roles$`);
const ROLE_IS_NOT = new RegExp(`^!\\((${STRING}) in user\\.roles\\)$`);
const ROLE_RULE = new RegExp(`!\\(${STRING} in user\\.roles\\)|${STRING} in user\\.roles`, 'g');
const IP_IN = new RegExp(`^(!?)signin\\.ip_address\\.inCIDR\\((${STRING})\\)$`);
const CLIENT_IS = new RegExp(`^signin\\.client (==|!=) (${STRING})$`);

let nextRowId = 0;
export function newRowId(): string {
    nextRowId += 1;
    return `row-${nextRowId}`;
}

function parseString(literal: string): string | undefined {
    try {
        return JSON.parse(literal);
    } catch {
        return undefined;
    }
}

export function compileRoleRules(rules: RoleRule[]): string {
    return rules.map((rule) => {
        const expression = `${JSON.stringify(rule.value.trim())} in user.roles`;
        return rule.operator === 'is_not' ? `!(${expression})` : expression;
    }).join(' && ');
}

// parseRoleRules returns undefined for an expression the simple editor cannot
// show without changing it.
export function parseRoleRules(who: string): RoleRule[] | undefined {
    const rules: RoleRule[] = [];
    for (const part of who.match(ROLE_RULE) ?? []) {
        const literal = (part.match(ROLE_IS) ?? part.match(ROLE_IS_NOT))?.[1];
        const value = literal && parseString(literal);
        if (!value) {
            return undefined;
        }
        rules.push({id: newRowId(), operator: part.startsWith('!') ? 'is_not' : 'is', value});
    }
    return rules.length > 0 && compileRoleRules(rules) === who ? rules : undefined;
}

function compileCondition(row: ConditionRow): string {
    const value = JSON.stringify(row.value.trim());
    switch (row.field) {
    case 'ip':
        return `${row.operator === 'not_in' ? '!' : ''}signin.ip_address.inCIDR(${value})`;
    case 'client':
        return `signin.client ${row.operator === 'not_in' ? '!=' : '=='} ${value}`;
    default:
        return row.value;
    }
}

export function compileConditions(rows: ConditionRow[]): AuthenticationPolicyCondition[] {
    return rows.map((row) => ({expression: compileCondition(row), outcome: row.outcome}));
}

function parseCondition({expression, outcome}: AuthenticationPolicyCondition): ConditionRow {
    const raw: ConditionRow = {id: newRowId(), field: 'expression', value: expression, outcome};
    const ip = expression.match(IP_IN);
    const client = expression.match(CLIENT_IS);
    const value = parseString(ip?.[2] ?? client?.[2] ?? '');
    if (!value || (client && !CLIENT_TYPES.includes(value))) {
        return raw;
    }
    const isNot = ip ? ip[1] === '!' : client?.[1] === '!=';
    const row: ConditionRow = {id: raw.id, field: ip ? 'ip' : 'client', operator: isNot ? 'not_in' : 'in', value, outcome};
    return compileCondition(row) === expression ? row : raw;
}

export function parseConditions(conditions: AuthenticationPolicyCondition[] | null | undefined): ConditionRow[] {
    return (conditions ?? []).map(parseCondition);
}
