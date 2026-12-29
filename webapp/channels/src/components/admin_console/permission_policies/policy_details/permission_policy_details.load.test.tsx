// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import PermissionPolicyDetails from './permission_policy_details';
import {
    E,
    LDAP_TEAMS,
    MockedCELEditor,
    MockedTableEditor,
    NATIVE_FIELDS,
    TERNARY_E,
    baseProps,
    customField,
    lastCELProps,
    lastTableProps,
    mockFetchPolicy,
    mockUseEnabledSessionAttributeFields,
    renderBotPolicy,
    renderWithExpression,
    renderWithPolicy,
    selectScope,
    selectorText,
    setUpPolicyDetailsMocks,
    switchToAdvanced,
    useFields,
} from './test_utils';

const mockHistoryPush = jest.fn();
jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: mockHistoryPush}),
}));

jest.mock('hooks/useEnabledSessionAttributeFields', () => ({
    useEnabledSessionAttributeFields: jest.fn(() => []),
}));

// Render the editors as identifiable stand-ins. The real CELEditor boots
// Monaco (unavailable in JSDOM) and the real TableEditor parses CEL via an
// async action, neither of which is relevant here: these tests assert which
// editor the parent chooses on load. The shared isSimpleExpression helper is
// intentionally left unmocked so the real classification runs.
jest.mock('../../access_control/editors/table_editor/table_editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'table-editor'}));
});

jest.mock('../../access_control/editors/cel_editor/editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'cel-editor'}));
});

jest.mock('components/admin_console/access_control/modals/simulate_access/simulate_access_modal', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'simulate-modal'}));
});

jest.mock('hooks/useChannelAccessControlActions', () => ({
    useChannelAccessControlActions: jest.fn(),
}));

describe('components/admin_console/permission_policies/policy_details/PermissionPolicyDetails load', () => {
    let checkExpressionSpy: jest.SpyInstance;

    beforeEach(() => {
        checkExpressionSpy = setUpPolicyDetailsMocks();
    });

    afterEach(() => {
        checkExpressionSpy.mockRestore();
        jest.clearAllMocks();
    });

    const D1 = '"a" in user.attributes.Tags || "b" in user.attributes.Tags';
    const HAS_ANY_OF = '"a" in user.attributes.teams || "b" in user.attributes.teams';
    const BOT_HELP_TEXT = 'Each row is a single condition that must be met for a bot to comply with the policy. All rules are combined with logical AND operator (`&&`).';
    const BOT_EMPTY_STATE_TEXT = 'Select a bot attribute and values to create a rule';
    const CPA_EMAIL = customField('cpa-email', 'email', {managed: 'admin', display_name: 'Work email'});
    const MEMBERS_DESCRIPTION = 'Applies to regular members, including bot accounts. System administrators and bot accounts fall back to this rule if no role specific policy with the same permission exists';
    const BOT_DESCRIPTION = 'Applies only to bot accounts';

    const nativeCELNames = () => lastCELProps().userAttributes.filter((a) => a.isNative).map((a) => a.attribute);

    describe('load failure', () => {
        test('shows the load failure and hides the editor when fetchPolicy errors, even with a store-copy policy prop', async () => {
            mockFetchPolicy.mockResolvedValue({error: {message: 'failed'}});

            renderWithContext(
                <PermissionPolicyDetails
                    {...baseProps}
                    policy={{
                        id: 'policy1',
                        name: 'Policy 1',
                        roles: ['system_user'],
                        rules: [{actions: ['download_file_attachment'], expression: 'user.attributes.teams == "engineering"'}],
                        type: 'permission',
                    }}
                />,
            );

            expect(await screen.findByText('Failed to load policy')).toBeInTheDocument();
            expect(screen.getByText('failed')).toBeInTheDocument();
            expect(screen.queryByTestId('table-editor')).not.toBeInTheDocument();
            expect(screen.queryByTestId('cel-editor')).not.toBeInTheDocument();
        });
    });

    describe('editor attributes', () => {
        test('merges the fetched enabled session attributes into the table-mode picker', async () => {
            renderWithContext(<PermissionPolicyDetails {...baseProps}/>);

            await waitFor(() => {
                expect(screen.getByTestId('table-editor')).toBeInTheDocument();
            });

            expect(mockUseEnabledSessionAttributeFields).toHaveBeenCalledWith(true);

            const lastCall = MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
            const passedNames = lastCall.userAttributes.map((attr) => attr.name);
            expect(passedNames).toContain('department');
            expect(passedNames).toContain('network_name');
        });

        test('includes session attributes in CEL mode even when user-managed attributes are disabled, carrying the object type', async () => {
            renderWithContext(<PermissionPolicyDetails {...baseProps}/>);

            await waitFor(() => {
                expect(screen.getByTestId('table-editor')).toBeInTheDocument();
            });

            await userEvent.click(screen.getByText('Switch to Advanced Mode'));

            await waitFor(() => {
                expect(screen.getByTestId('cel-editor')).toBeInTheDocument();
            });

            const lastCall = MockedCELEditor.mock.calls[MockedCELEditor.mock.calls.length - 1][0];
            const sessionEntry = lastCall.userAttributes.find((attr) => attr.attribute === 'network_name');
            expect(sessionEntry).toBeDefined();
            expect(sessionEntry?.objectType).toBe('session');
        });

        test('shows no session attributes when SessionAttributes is off', async () => {
            mockUseEnabledSessionAttributeFields.mockReturnValue([]);

            renderWithContext(
                <PermissionPolicyDetails
                    {...baseProps}
                    sessionAttributesEnabled={false}
                />,
            );

            await waitFor(() => {
                expect(screen.getByTestId('table-editor')).toBeInTheDocument();
            });

            expect(mockUseEnabledSessionAttributeFields).toHaveBeenCalledWith(false);

            const lastCall = MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
            const passedNames = lastCall.userAttributes.map((attr) => attr.name);
            expect(passedNames).toEqual(['teams', 'department']);
        });

        test('the table editor gets every field in Bot accounts and hides the built-ins only from its picker', async () => {
            useFields([...NATIVE_FIELDS, CPA_EMAIL, LDAP_TEAMS]);
            renderBotPolicy([E]);
            await screen.findByTestId('table-editor');

            expect(lastTableProps().hiddenPickerAttributeNames).toEqual(['email', 'verified', 'isbot']);
            expect(lastTableProps().userAttributes.map((a) => a.id)).toEqual(expect.arrayContaining([
                'native_user_attribute_email', 'native_user_attribute_isbot', 'native_user_attribute_verified', 'cpa-email',
            ]));
        });

        test('CEL autocomplete drops the native built-ins in Bot accounts but keeps the custom email and session fields', async () => {
            useFields([...NATIVE_FIELDS, CPA_EMAIL, LDAP_TEAMS]);
            renderBotPolicy([E]);
            await screen.findByTestId('table-editor');
            await switchToAdvanced();

            const attrs = lastCELProps().userAttributes;
            expect(nativeCELNames()).toEqual(['createat']);
            expect(attrs.filter((a) => a.attribute === 'email')).toEqual([expect.objectContaining({attribute: 'email', isNative: false})]);
            expect(attrs.map((a) => a.attribute)).toEqual(expect.arrayContaining(['teams', 'network_name']));
            expect(attrs.find((a) => a.attribute === 'network_name')?.objectType).toBe('session');
        });

        test('CEL autocomplete keeps every built-in in Members', async () => {
            useFields([...NATIVE_FIELDS, CPA_EMAIL, LDAP_TEAMS]);
            renderWithExpression(E);
            await screen.findByTestId('table-editor');
            await switchToAdvanced();

            expect(nativeCELNames()).toEqual(['email', 'verified', 'isbot', 'createat']);
        });

        test('a scope switch while in CEL mode re-filters in both directions', async () => {
            useFields([...NATIVE_FIELDS, CPA_EMAIL, LDAP_TEAMS]);
            renderWithExpression(E);
            await screen.findByTestId('table-editor');
            await switchToAdvanced();

            await selectScope('pp-role-option-system_bot');
            expect(nativeCELNames()).toEqual(['createat']);

            await selectScope('pp-role-option-system_user');
            expect(nativeCELNames()).toEqual(['email', 'verified', 'isbot', 'createat']);
        });
    });

    describe('editor mode', () => {
        // MM-69527: editing an existing rule must default to Simple (table) mode
        // for every expression the simple editor can represent. The two named
        // cases below are the original regression: a parenthesized multiselect
        // "has any of" OR-group and a ranked-operator condition were misclassified
        // as complex by a stale local helper and forced the editor into Advanced
        // mode.
        test('opens a multiselect "has any of" group in Simple mode (MM-69527)', async () => {
            renderWithExpression('user.attributes.department == "engineering" && ("engineering" in user.attributes.teams || "sales" in user.attributes.teams)');

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(screen.queryByTestId('cel-editor')).not.toBeInTheDocument();
            expect(screen.getByText('Switch to Advanced Mode')).toBeInTheDocument();
        });

        test('opens a ranked-operator rule in Simple mode (MM-69527)', async () => {
            renderWithExpression('user.attributes.level >= "Senior"');

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(screen.queryByTestId('cel-editor')).not.toBeInTheDocument();
            expect(screen.getByText('Switch to Advanced Mode')).toBeInTheDocument();
        });

        describe('opens simple expressions in Simple (table) mode', () => {
            const simpleExpressions: Array<[string, string]> = [
                ['empty expression (new rule)', ''],
                ['equality', 'user.attributes.teams == "engineering"'],
                ['inequality', 'user.attributes.teams != "engineering"'],
                ['ranked is at most (<=)', 'user.attributes.level <= "Senior"'],
                ['ranked greater than (>)', 'user.attributes.level > "Junior"'],
                ['ranked less than (<)', 'user.attributes.level < "Lead"'],
                ['has all of (&&-joined "in")', '"engineering" in user.attributes.teams && "sales" in user.attributes.teams'],
                ['attribute in list', 'user.attributes.teams in ["engineering", "sales"]'],
                ['startsWith', 'user.attributes.email.startsWith("admin")'],
                ['endsWith', 'user.attributes.email.endsWith("@acme.com")'],
                ['contains', 'user.attributes.email.contains("acme")'],

                // MM-64357: values containing a quote character must stay simple so
                // reopening the policy lands in Simple mode instead of trapping the
                // admin in Advanced mode. These affect the Permission Policy surface
                // too, since it shares isSimpleExpression with the Membership editor.
                ['equality with an apostrophe value (MM-64357)', 'user.attributes.department == "Matt\'s Department"'],
                ['in-list with apostrophe values (MM-64357)', 'user.attributes.teams in ["Matt\'s", "sales"]'],
                ['multiselect "has any of" apostrophe group (MM-64357)', '("Matt\'s" in user.attributes.teams || "sales" in user.attributes.teams)'],
            ];

            test.each(simpleExpressions)('%s', async (_label, expression) => {
                renderWithExpression(expression);

                expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
                expect(screen.queryByTestId('cel-editor')).not.toBeInTheDocument();
            });
        });

        describe('opens complex expressions in Advanced (CEL) mode', () => {
            const complexExpressions: Array<[string, string]> = [
                ['top-level OR of equalities', 'user.attributes.a == "x" || user.attributes.b == "y"'],
                ['parenthesized OR of equalities', 'user.attributes.a == "x" && (user.attributes.b == "y" || user.attributes.c == "z")'],
                ['has-any-of group without parens followed by &&', '"a" in user.attributes.teams || "b" in user.attributes.teams && user.attributes.level == "Senior"'],
            ];

            test.each(complexExpressions)('%s', async (_label, expression) => {
                renderWithExpression(expression);

                expect(await screen.findByTestId('cel-editor')).toBeInTheDocument();
                expect(screen.queryByTestId('table-editor')).not.toBeInTheDocument();
            });
        });

        test('a Members has-any-of group without parens opens in table mode', async () => {
            renderWithExpression(HAS_ANY_OF);

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe(HAS_ANY_OF);
        });

        test('a has-any-of group without parens can switch from CEL to table', async () => {
            renderWithExpression('');
            await screen.findByTestId('table-editor');

            await userEvent.click(screen.getByText('Switch to Advanced Mode'));
            await screen.findByTestId('cel-editor');
            await act(() => lastCELProps().onChange(HAS_ANY_OF));

            const toggle = screen.getByText('Switch to Simple Mode').closest('button')!;
            expect(toggle).toBeEnabled();
            await userEvent.click(toggle);

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe(HAS_ANY_OF);
        });
    });

    describe('role detection', () => {
        test('lists the four roles with Guest users second to last and Bot accounts last', async () => {
            renderWithExpression(E);
            await screen.findByTestId('table-editor');

            await userEvent.click(document.querySelector('#pp-role-selector-btn')!);

            expect(screen.getAllByRole('menuitem').map((el) => el.id)).toEqual([
                'pp-role-option-system_user',
                'pp-role-option-system_admin',
                'pp-role-option-system_guest',
                'pp-role-option-system_bot',
            ]);
            expect(screen.getByText(BOT_DESCRIPTION)).toBeInTheDocument();
            expect(screen.getByText(MEMBERS_DESCRIPTION)).toBeInTheDocument();
        });

        test('seeds Bot accounts from a store-copy system_bot policy without waiting for fetchPolicy', async () => {
            renderWithContext(
                <PermissionPolicyDetails
                    {...baseProps}
                    policyId={undefined}
                    policy={{id: 'policy1', name: 'Policy 1', type: 'permission', roles: ['system_bot'], rules: []}}
                />,
            );
            await screen.findByTestId('table-editor');

            expect(mockFetchPolicy).not.toHaveBeenCalled();
            expect(selectorText()).toContain('Bot accounts');
        });

        test('a system_bot policy loads as Bot accounts with its rule as is in table mode', async () => {
            renderBotPolicy([E]);

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe(E);
            expect(selectorText()).toContain('Bot accounts');
        });

        test('a system_bot has-any-of group without parens opens in table mode', async () => {
            renderBotPolicy([D1]);

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe(D1);
        });

        test('a system_bot ternary opens CEL mode verbatim', async () => {
            renderBotPolicy([TERNARY_E]);

            expect(await screen.findByTestId('cel-editor')).toBeInTheDocument();
            expect(screen.queryByTestId('table-editor')).not.toBeInTheDocument();
            expect(lastCELProps().value).toBe(TERNARY_E);
            expect(selectorText()).toContain('Bot accounts');
        });

        test('a system_bot policy with several rules loads the first rule', async () => {
            renderWithPolicy({roles: ['system_bot'], expressions: [E, TERNARY_E]});

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe(E);
            expect(selectorText()).toContain('Bot accounts');
        });

        test('a policy with no rules loads as Members with an empty table', async () => {
            renderWithPolicy({expressions: []});

            expect(await screen.findByTestId('table-editor')).toBeInTheDocument();
            expect(lastTableProps().value).toBe('');
            expect(selectorText()).toContain('Members');
        });

        test('a policy with no roles falls back to Members', async () => {
            renderWithPolicy({roles: [], expressions: [E]});

            await screen.findByTestId('table-editor');
            expect(selectorText()).toContain('Members');
        });

        test('an unknown stored role shows the Select a role placeholder', async () => {
            renderWithPolicy({roles: ['custom_role'], expressions: [E]});

            await screen.findByTestId('table-editor');
            expect(selectorText()).toContain('Select a role');
            expect(screen.getByText('Define rules based on user attributes and values')).toBeInTheDocument();
        });
    });

    describe('unverified attributes warning', () => {
        const TITLE = 'Some attributes in these rules aren\'t verified';
        const ADVICE = 'Consider including other limiting attributes to ensure that only intended users are granted the permission listed below.';
        const NETWORK_NAME_BULLET = 'Session attributes reported by the device: network_name';
        const NICKNAME_BULLET = 'User-managed attributes that users can change themselves: Nickname';
        const USER_MANAGED_FIELDS = [
            LDAP_TEAMS,
            customField('u-dept', 'department', {managed: 'admin'}),
            customField('u-nick', 'nickname', {display_name: 'Nickname'}),
            customField('u-color', 'color', {display_name: 'Favorite color'}),
        ];

        beforeEach(() => {
            useFields(USER_MANAGED_FIELDS);
        });

        test.each([
            ['a single session attribute', 'user.session.network_name == "office"', [NETWORK_NAME_BULLET]],
            ['several session attributes, falling back to the name when the field is not enabled', 'user.session.network_name == "office" && user.session.os_platform == "macos"', ['Session attributes reported by the device: network_name, os_platform']],
            ['a client-reported session attribute OR-ed with the server-measured IP address', 'user.session.ip_address.inCIDR("10.0.0.0/8") || user.session.network_name == "office"', [NETWORK_NAME_BULLET]],
            ['user agent attributes, which the client sets', 'user.session.user_agent_browser_name == "Desktop App"', ['Session attributes reported by the device: user_agent_browser_name']],
            ['session and channel attributes', 'user.session.network_name == resource.attributes.network', [NETWORK_NAME_BULLET]],
            ['a user-managed attribute', 'user.attributes.nickname == "boss"', [NICKNAME_BULLET]],
            ['several user-managed attributes', 'user.attributes.nickname == "boss" && user.attributes["color"] == "red"', ['User-managed attributes that users can change themselves: Nickname, Favorite color']],
            ['session and user-managed attributes', 'user.attributes.nickname == "boss" && user.session.network_name == "office"', [NETWORK_NAME_BULLET, NICKNAME_BULLET]],
            ['a session attribute OR-ed with an admin-managed attribute', 'user.session.network_name == "office" || user.attributes.department == "sales"', [NETWORK_NAME_BULLET]],
            ['a session presence test OR-ed with an admin-managed attribute', '"network_name" in user.session || user.attributes.department == "sales"', [NETWORK_NAME_BULLET]],
            ['a user-managed attribute OR-ed with a synced attribute', 'user.attributes.nickname == "boss" || user.attributes.teams == "eng"', [NICKNAME_BULLET]],
            ['a negated AND with a trusted side', '!(user.attributes.department == "sales" && user.session.network_name == "office")', [NETWORK_NAME_BULLET]],
            ['a ternary on a session attribute with a user-managed branch', 'user.session.network_name == "office" ? user.attributes.teams == "eng" : user.attributes.nickname == "boss"', [NETWORK_NAME_BULLET, NICKNAME_BULLET]],
        ])('shows when the rules only use %s', async (_label, expression, expectedBullets) => {
            renderWithExpression(expression);
            await screen.findByTestId(/editor/);

            const attributesPanel = document.querySelector('#permission_policy_attributes')!;
            expect(attributesPanel).toHaveTextContent(TITLE);
            expect(attributesPanel).toHaveTextContent(ADVICE);
            const items = Array.from(attributesPanel.querySelectorAll('.pp-unverified-notice li')).map((li) => li.textContent?.trim());
            expect(items).toEqual(expectedBullets);
        });

        test.each([
            ['no rules', ''],
            ['only a synced attribute', E],
            ['a session and a synced attribute', 'user.session.network_name == "office" && user.attributes.teams == "engineering"'],
            ['a session and a built-in attribute', 'user.session.network_name == "office" && user.email.endsWith("@acme.com")'],
            ['a user-managed and an admin-managed attribute', 'user.attributes.nickname == "boss" && user.attributes.department == "sales"'],
            ['an attribute that is not in the field list', 'user.session.network_name == "office" && user.attributes.unknown == "x"'],
            ['only the server-measured IP address', 'user.session.ip_address.inCIDR("10.0.0.0/8")'],
            ['a client-reported session attribute AND-ed with the server-measured IP address', 'user.session.network_name == "office" && user.session.ip_address.inCIDR("10.0.0.0/8")'],
            ['a user-managed attribute AND-ed with the server-measured IP address', 'user.attributes.nickname == "boss" && user.session.ip_address == "10.0.0.1"'],
            ['an OR of unverified attributes AND-ed with a trusted one', '(user.session.network_name == "office" || user.attributes.nickname == "boss") && user.attributes.department == "sales"'],
            ['a session attribute AND-ed with an OR of trusted attributes', 'user.session.network_name == "office" && (user.attributes.department == "sales" || user.attributes.teams == "eng")'],
            ['a ternary where both branches need a trusted attribute', 'user.session.network_name == "office" ? user.attributes.teams == "eng" : user.attributes.department == "sales"'],
        ])('hides when the rules use %s', async (_label, expression) => {
            renderWithExpression(expression);
            await screen.findByTestId(/editor/);

            expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
        });

        test('skips session attributes when the scope is Bot accounts', async () => {
            renderBotPolicy(['user.session.network_name == "office"']);
            await screen.findByTestId(/editor/);
            expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
        });

        test('still warns on user-managed attributes in Bot accounts without the session bullet', async () => {
            renderBotPolicy(['user.session.network_name == "office" && user.attributes.nickname == "boss"']);
            await screen.findByTestId(/editor/);

            expect(screen.getByText(TITLE)).toBeInTheDocument();
            const items = Array.from(document.querySelectorAll('.pp-unverified-notice li')).map((li) => li.textContent?.trim());
            expect(items).toEqual([NICKNAME_BULLET]);
        });

        test('names session attributes by their display name', async () => {
            mockUseEnabledSessionAttributeFields.mockReturnValue([customField('s1', 'network_name', {display_name: 'Network name'})]);
            renderWithExpression('user.session.network_name == "office"');
            await screen.findByTestId('table-editor');

            const items = Array.from(document.querySelectorAll('.pp-unverified-notice li')).map((li) => li.textContent?.trim());
            expect(items).toEqual(['Session attributes reported by the device: Network name']);
        });

        test('appears and disappears as the rules change', async () => {
            renderWithExpression(E);
            await screen.findByTestId('table-editor');
            expect(screen.queryByText(TITLE)).not.toBeInTheDocument();

            await act(() => lastTableProps().onChange('user.session.network_name == "office"'));
            expect(screen.getByText(TITLE)).toBeInTheDocument();

            await act(() => lastTableProps().onChange(`user.session.network_name == "office" && ${E}`));
            expect(screen.queryByText(TITLE)).not.toBeInTheDocument();
        });
    });

    describe('copy', () => {
        test('switching to Bot accounts swaps the copy', async () => {
            renderWithExpression(E);
            await screen.findByTestId('table-editor');
            expect(screen.getByText('Define rules based on user attributes and values')).toBeInTheDocument();

            await selectScope('pp-role-option-system_bot');

            expect(screen.getByText('Define rules based on bot attributes and values')).toBeInTheDocument();
            expect(screen.queryByText('Define rules based on user attributes and values')).not.toBeInTheDocument();
            expect(screen.getByText('Bot attribute requirements')).toBeInTheDocument();
            expect(lastTableProps().helpText).toBe(BOT_HELP_TEXT);
            expect(lastTableProps().emptyStateText).toBe(BOT_EMPTY_STATE_TEXT);
        });

        test('switching back to Members restores the user copy', async () => {
            renderWithExpression(E);
            await screen.findByTestId('table-editor');

            await selectScope('pp-role-option-system_bot');
            await selectScope('pp-role-option-system_user');

            expect(screen.getByText('Define rules based on user attributes and values')).toBeInTheDocument();
            expect(screen.queryByText('Bot attribute requirements')).not.toBeInTheDocument();
            expect(lastTableProps().helpText).not.toBe(BOT_HELP_TEXT);
        });
    });

    describe('policy switch while a load is pending', () => {
        test('a response for the previous policy never seeds the editor of the current one', async () => {
            const pending: Record<string, (value: unknown) => void> = {};
            mockFetchPolicy.mockImplementation((id: string) => new Promise((resolve) => {
                pending[id] = resolve;
            }));
            const policyData = (id: string) => ({data: {id, name: `Policy ${id}`, type: 'permission', roles: ['system_user'], rules: [{actions: ['upload_file_attachment'], expression: E}]}});

            const {rerender} = renderWithContext(<PermissionPolicyDetails {...baseProps}/>);
            rerender(
                <PermissionPolicyDetails
                    {...baseProps}
                    policyId='policy2'
                />,
            );
            expect(mockFetchPolicy).toHaveBeenCalledWith('policy1');
            expect(mockFetchPolicy).toHaveBeenCalledWith('policy2');

            // The earlier policy answers first; the page keeps waiting for policy2.
            await act(async () => pending.policy1(policyData('policy1')));
            expect(screen.queryByPlaceholderText('Add a unique policy name')).not.toBeInTheDocument();

            await act(async () => pending.policy2(policyData('policy2')));
            expect(await screen.findByPlaceholderText('Add a unique policy name')).toHaveValue('Policy policy2');
        });
    });
});
