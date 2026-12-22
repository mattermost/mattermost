// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {compileConditions, compileRoleRules, parseConditions, parseRoleRules} from './policy_expressions';

describe('policy expressions', () => {
    test.each([
        ['"system_admin" in user.roles', [{operator: 'is', value: 'system_admin'}]],
        ['"system_user" in user.roles && !("system_guest" in user.roles)', [{operator: 'is', value: 'system_user'}, {operator: 'is_not', value: 'system_guest'}]],
        ['"a\\" || \\"b" in user.roles', [{operator: 'is', value: 'a" || "b'}]],
    ])('role rules read back as written: %s', (expression, rules) => {
        const parsed = parseRoleRules(expression);
        expect(parsed).toEqual(rules.map((rule) => expect.objectContaining(rule)));
        expect(compileRoleRules(parsed!)).toBe(expression);
    });

    test.each([
        'user.attributes.Department == "Engineering"',
        '"system_admin" in user.roles || "system_user" in user.roles',
        '"system_admin" in user.roles && user.email_domain == "example.com"',
        '!("a" in user.roles && "b" in user.roles)',
        '',
    ])('other expressions are not shown as role rules: %s', (expression) => {
        expect(parseRoleRules(expression)).toBeUndefined();
    });

    test.each([
        ['signin.ip_address.inCIDR("10.0.0.0/8")', {field: 'ip', operator: 'in', value: '10.0.0.0/8'}],
        ['!signin.ip_address.inCIDR("10.0.0.0/8")', {field: 'ip', operator: 'not_in', value: '10.0.0.0/8'}],
        ['signin.client == "mobile"', {field: 'client', operator: 'in', value: 'mobile'}],
        ['signin.client != "web"', {field: 'client', operator: 'not_in', value: 'web'}],
        ['signin.client == "toaster"', {field: 'expression', value: 'signin.client == "toaster"'}],
        ['signin.client == "web" && signin.browser == "Firefox"', {field: 'expression', value: 'signin.client == "web" && signin.browser == "Firefox"'}],
    ])('conditions read back as written: %s', (expression, row) => {
        const conditions = [{expression, outcome: 'refuse' as const}];
        const rows = parseConditions(conditions);
        expect(rows).toEqual([expect.objectContaining({...row, outcome: 'refuse'})]);
        expect(compileConditions(rows)).toEqual(conditions);
    });
});
