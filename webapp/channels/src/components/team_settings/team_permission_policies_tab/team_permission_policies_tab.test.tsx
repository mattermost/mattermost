// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';

import {getTeamAccessControlPolicy} from 'mattermost-redux/actions/access_control';

import CELEditor from 'components/admin_console/access_control/editors/cel_editor/editor';
import TableEditor from 'components/admin_console/access_control/editors/table_editor/table_editor';
import SimulateAccessModal from 'components/admin_console/access_control/modals/simulate_access/simulate_access_modal';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import TeamPermissionPoliciesTab from './team_permission_policies_tab';

jest.mock('mattermost-redux/actions/access_control', () => ({
    ...jest.requireActual('mattermost-redux/actions/access_control'),
    getTeamAccessControlPolicy: jest.fn(),
}));

jest.mock('hooks/useChannelAccessControlActions', () => ({
    useChannelAccessControlActions: jest.fn(),
}));

jest.mock('hooks/useEnabledSessionAttributeFields', () => ({
    useEnabledSessionAttributeFields: jest.fn(() => []),
}));

jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: jest.fn()}),
}));

// The real TableEditor parses CEL through an async action; the real CELEditor boots Monaco.
jest.mock('components/admin_console/access_control/editors/table_editor/table_editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'table-editor'}));
});

jest.mock('components/admin_console/access_control/editors/cel_editor/editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'cel-editor'}));
});

// The modal turns these props into the /cel/simulate_users request (its own tests cover that).
jest.mock('components/admin_console/access_control/modals/simulate_access/simulate_access_modal', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'simulate-modal'}));
});

const mockGetTeamPolicy = getTeamAccessControlPolicy as jest.MockedFunction<typeof getTeamAccessControlPolicy>;
const mockUseActions = useChannelAccessControlActions as jest.MockedFunction<typeof useChannelAccessControlActions>;
const MockedTableEditor = TableEditor as jest.MockedFunction<typeof TableEditor>;
const MockedCELEditor = CELEditor as jest.MockedFunction<typeof CELEditor>;
const MockedSimulateModal = SimulateAccessModal as jest.MockedFunction<typeof SimulateAccessModal>;

const team = TestHelper.getTeamMock({id: 'team1', display_name: 'Program ALPHA'});

const SECRET = 'user.attributes.Clearance == "Secret"';

const membershipRule: AccessControlPolicyRule = {
    actions: ['membership'],
    expression: 'user.attributes.Program == "alpha"',
    metadata: {auto_add: 'always'},
};

function permissionRule(name: string, role = 'team_user', actions = ['channel_write_access'], expression = SECRET): AccessControlPolicyRule {
    return {name, role, actions, expression};
}

function teamPolicy(rules: AccessControlPolicyRule[], imports: string[] = []): AccessControlPolicy {
    return {id: team.id, name: team.display_name, type: 'team', version: 'v0.4', rules, imports};
}

function mockStoredPolicy(...policies: Array<AccessControlPolicy | null>) {
    let call = 0;
    mockGetTeamPolicy.mockImplementation(() => (() => {
        const policy = policies[Math.min(call++, policies.length - 1)];
        return Promise.resolve({data: {policy, enforced: false}});
    }) as never);
}

const actions = {
    getAccessControlFields: jest.fn(),
    getVisualAST: jest.fn(),
    searchUsers: jest.fn(),
    getChannelPolicy: jest.fn(),
    saveChannelPolicy: jest.fn(),
    deleteChannelPolicy: jest.fn(),
    getChannelMembers: jest.fn(),
    createJob: jest.fn(),
    createAccessControlSyncJob: jest.fn(),
    validateExpressionAgainstRequester: jest.fn(),
    simulatePolicyForUsers: jest.fn(),
    updateAccessControlPoliciesActive: jest.fn(),
};

const config = {
    EnableAttributeBasedAccessControl: 'true',
    FeatureFlagPermissionPolicies: 'true',
    FeatureFlagTeamPermissionPolicies: 'true',
    FeatureFlagChannelPermissionActions: 'true',
    FeatureFlagPolicySimulation: 'true',
};

function stateWith(overrides: Record<string, unknown> = {}) {
    return {
        entities: {
            general: {config},
            users: {
                currentUserId: 'admin',
                profiles: {admin: TestHelper.getUserMock({id: 'admin', roles: 'system_user'})},
            },
            channels: {
                currentChannelId: 'other_team_channel',
                channels: {
                    other_team_channel: TestHelper.getChannelMock({id: 'other_team_channel', team_id: 'team2', type: 'O'}),
                    team_dm: TestHelper.getChannelMock({id: 'team_dm', team_id: '', type: 'D'}),
                    team_channel: TestHelper.getChannelMock({id: 'team_channel', team_id: team.id, type: 'P'}),
                },
                channelsInTeam: {[team.id]: new Set(['team_channel']), team2: new Set(['other_team_channel'])},
            },
            ...overrides,
        },
    };
}

const setAreThereUnsavedChanges = jest.fn();

function renderTab(props: {showTabSwitchError?: boolean; initialRuleName?: string} = {}, state = stateWith()) {
    return renderWithContext(
        <TeamPermissionPoliciesTab
            team={team}
            setAreThereUnsavedChanges={setAreThereUnsavedChanges}
            {...props}
        />,
        state,
    );
}

const lastTableProps = () => MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
const editTable = (value: string) => act(() => lastTableProps().onChange(value));
const clickSave = () => userEvent.click(screen.getByTestId('saveSetting'));

async function openAddPolicy() {
    await userEvent.click(await screen.findByRole('button', {name: 'Add policy'}));
    await screen.findByTestId('table-editor');
}

// Menu items run their onClick only after the menu's close transition.
async function chooseMenuItem(buttonId: string, menuId: string, optionId: string) {
    await userEvent.click(document.querySelector(`#${buttonId}`)!);
    await userEvent.click(document.querySelector(`#${optionId}`)!);
    await waitFor(() => expect(document.querySelector(`#${menuId}`)).not.toBeInTheDocument());
}

type RuleFill = {name?: string; role?: string; expression?: string; actions?: string[]};

async function fillRule({name, role, expression, actions: perms}: RuleFill) {
    if (name !== undefined) {
        const input = screen.getByLabelText('Access policy name:');
        await userEvent.clear(input);
        await userEvent.type(input, name);
    }
    if (role) {
        await chooseMenuItem('pp-role-selector-btn', 'pp-role-selector-menu', `pp-role-option-${role}`);
    }
    if (expression !== undefined) {
        await editTable(expression);
    }

    // One menu at a time: each pick closes the menu.
    await (perms || []).reduce<Promise<void>>((previous, perm) => previous.then(() => chooseMenuItem('pp-add-permission-btn', 'pp-add-permission-menu', `pp-add-permission-${perm}`)), Promise.resolve());
}

async function openRowMenu(name: string) {
    await screen.findByText(name);
    await userEvent.click(document.getElementById(`policy-menu-${name}`)!);
}

const savedPolicy = () => actions.saveChannelPolicy.mock.calls[actions.saveChannelPolicy.mock.calls.length - 1][0] as AccessControlPolicy;

describe('components/team_settings/TeamPermissionPoliciesTab', () => {
    // jsdom lays nothing out: the list's DataGrid hides every column after a resize event at width 0.
    beforeAll(() => {
        Object.defineProperty(HTMLElement.prototype, 'clientWidth', {configurable: true, get: () => 1200});
    });

    afterAll(() => {
        delete (HTMLElement.prototype as {clientWidth?: number}).clientWidth;
    });

    beforeEach(() => {
        jest.clearAllMocks();
        actions.getAccessControlFields.mockResolvedValue({data: [{id: 'f1', name: 'Clearance', attrs: {}}]});
        actions.saveChannelPolicy.mockImplementation((policy: AccessControlPolicy) => Promise.resolve({data: policy}));
        actions.deleteChannelPolicy.mockResolvedValue({data: true});
        mockUseActions.mockReturnValue(actions as unknown as ReturnType<typeof useChannelAccessControlActions>);
    });

    describe('list', () => {
        test('shows only the permission rules, never the membership rule', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin')]));

            renderTab();

            expect(await screen.findByText('Channel posting')).toBeInTheDocument();
            expect(screen.getByText('Admin posting')).toBeInTheDocument();
            expect(screen.getByText('Team administrators')).toBeInTheDocument();
            expect(screen.getAllByText('Channel Write Access')).toHaveLength(2);
            expect(screen.queryByText(/Program == "alpha"/)).not.toBeInTheDocument();
            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
        });

        test('shows the team description with the team name and the heading', async () => {
            mockStoredPolicy(null);

            renderTab();

            expect(await screen.findByText('These policies can restrict permissions across all channels in Program ALPHA. They can\'t grant permissions.')).toBeInTheDocument();
            expect(screen.getByRole('heading', {name: 'Permission Policies'})).toBeInTheDocument();
            expect(screen.queryByText(/override/)).not.toBeInTheDocument();
        });

        test('shows "No permission policies found" for a team with only a membership rule', async () => {
            mockStoredPolicy(teamPolicy([membershipRule]));

            renderTab();

            expect(await screen.findByText('No permission policies found')).toBeInTheDocument();
        });

        test('shows the load error when the team policy fails to load', async () => {
            mockGetTeamPolicy.mockImplementation(() => (() => Promise.resolve({error: {message: 'boom'}})) as never);

            renderTab();

            expect(await screen.findByText('Something went wrong. Try again')).toBeInTheDocument();
        });

        test('searches by name', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting'), permissionRule('Uploads', 'team_user', ['upload_file_attachment'])]));

            renderTab();
            await screen.findByText('Uploads');

            await userEvent.type(screen.getByRole('textbox'), 'upload');

            await waitFor(() => expect(screen.queryByText('Channel posting')).not.toBeInTheDocument());
            expect(screen.getByText('Uploads')).toBeInTheDocument();
            expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
        });

        test('pages ten rules at a time', async () => {
            const rules = Array.from({length: 12}, (_, i) => permissionRule(`Rule ${String(i + 1).padStart(2, '0')}`));
            mockStoredPolicy(teamPolicy(rules));

            renderTab();
            await screen.findByText('Rule 01');
            expect(screen.getByText('1 - 10 of 12')).toBeInTheDocument();
            expect(screen.queryByText('Rule 11')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: /next page/i}));

            expect(await screen.findByText('Rule 11')).toBeInTheDocument();
            expect(screen.getByText('Rule 12')).toBeInTheDocument();
            expect(screen.getByText('11 - 12 of 12')).toBeInTheDocument();
            expect(screen.queryByText('Rule 01')).not.toBeInTheDocument();
        });

        test('Delete in the row menu asks for the System Console confirmation, then saves the row without the rule', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin')], ['parent1']));

            renderTab();
            await openRowMenu('Channel posting');
            expect(screen.getByRole('menuitem', {name: 'Edit'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));

            expect(await screen.findByText('Confirm Policy Deletion')).toBeInTheDocument();
            expect(screen.getByText('Are you sure you want to delete this policy? This action cannot be undone.')).toBeInTheDocument();
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();

            await userEvent.click(screen.getByRole('button', {name: 'Delete Policy'}));

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(savedPolicy()).toEqual({
                id: team.id,
                name: 'Program ALPHA',
                type: 'team',
                version: 'v0.4',
                rules: [membershipRule, permissionRule('Admin posting', 'team_admin')],
                imports: ['parent1'],
            });
            await waitFor(() => expect(screen.queryByText('Channel posting')).not.toBeInTheDocument());
        });

        // Each save rewrites the whole row, so a second delete confirmed while the first is still
        // saving must start from the row the first one wrote, or it puts that rule back.
        test('a second delete waits for the first, so both rules stay deleted', async () => {
            let stored: AccessControlPolicy | null = teamPolicy([permissionRule('First'), permissionRule('Second'), permissionRule('Third')]);
            mockGetTeamPolicy.mockImplementation(() => (() => Promise.resolve({data: {policy: stored, enforced: false}})) as never);
            let releaseFirst: () => void = () => undefined;
            actions.saveChannelPolicy.mockImplementation((policy: AccessControlPolicy) => {
                const write = () => {
                    stored = policy;
                    return {data: policy};
                };
                if (actions.saveChannelPolicy.mock.calls.length === 1) {
                    return new Promise((resolve) => {
                        releaseFirst = () => resolve(write());
                    });
                }
                return Promise.resolve(write());
            });

            renderTab();
            await openRowMenu('First');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));
            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));

            await openRowMenu('Second');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));
            expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1);

            await act(async () => releaseFirst());

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(2));
            expect(stored?.rules).toEqual([permissionRule('Third')]);
            await waitFor(() => expect(screen.queryByText('First')).not.toBeInTheDocument());
            expect(screen.queryByText('Second')).not.toBeInTheDocument();
        });

        test('cancelling the delete confirmation keeps the rule', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Cancel'}));

            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();
            expect(actions.deleteChannelPolicy).not.toHaveBeenCalled();
            expect(screen.getByText('Channel posting')).toBeInTheDocument();
        });

        test('deleting the last permission rule of a row with no membership rule and no imports deletes the row', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));

            await waitFor(() => expect(actions.deleteChannelPolicy).toHaveBeenCalledWith(team.id));
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();
            expect(await screen.findByText('No permission policies found')).toBeInTheDocument();
        });

        test('deleting the last permission rule keeps a row that still imports a parent policy', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')], ['parent1']));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(savedPolicy()).toMatchObject({rules: [], imports: ['parent1'], version: 'v0.4'});
            expect(actions.deleteChannelPolicy).not.toHaveBeenCalled();
        });

        test('shows the server error when a delete is refused', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Admin read', 'team_admin', ['channel_read_access'], 'true'), permissionRule('Members read', 'team_user', ['channel_read_access'])]));
            actions.saveChannelPolicy.mockResolvedValue({error: {server_error_id: 'app.pap.save_policy.self_exclusion', message: 'You do not satisfy one or more conditions in this policy.'}});

            renderTab();
            await openRowMenu('Admin read');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));

            expect(await screen.findByText('Error deleting policy: You do not satisfy one or more conditions in this policy.')).toBeInTheDocument();
            expect(screen.getByText('Admin read')).toBeInTheDocument();
        });
    });

    describe('editor', () => {
        test('opens the policy it is given, once the team policy loads', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin')]));

            renderTab({initialRuleName: 'Admin posting'});

            expect(await screen.findByDisplayValue('Admin posting')).toBeInTheDocument();
            expect(screen.getByTestId('table-editor')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Add policy'})).not.toBeInTheDocument();
        });

        test('shows the list when the policy it is given no longer exists', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab({initialRuleName: 'Gone'});

            expect(await screen.findByText('Channel posting')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Add policy'})).toBeInTheDocument();
            expect(screen.queryByTestId('table-editor')).not.toBeInTheDocument();
        });

        test('passes the team to both expression editors, so a team admin can check expressions', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin', ['channel_write_access'], 'true')]));

            const {unmount} = renderTab();
            await openAddPolicy();
            expect(lastTableProps().teamId).toBe(team.id);
            unmount();

            // An expression the table can't show opens in the CEL editor.
            renderTab();
            await openRowMenu('Admin posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('cel-editor');
            expect(MockedCELEditor.mock.calls[MockedCELEditor.mock.calls.length - 1][0].teamId).toBe(team.id);
        });

        test('shows the team roles with their descriptions, the team copy with the team name and no override text', async () => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();

            expect(screen.getByText('Select a role from the predefined list of team roles')).toBeInTheDocument();
            expect(screen.getByText('People who don\'t meet the conditions lose these permissions. A policy can\'t grant a permission that the scheme doesn\'t allow.')).toBeInTheDocument();
            expect(screen.getByText('System and team permission schemes are checked first. System, team and channel policies can only restrict what the schemes allow.')).toBeInTheDocument();

            // A team admin can't open the System Console attributes page.
            expect(screen.getByText('Please add user attributes and values to use Attribute-Based Access Control')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Configure user attributes'})).not.toBeInTheDocument();

            await userEvent.click(document.getElementById('pp-role-selector-btn')!);
            const options = Array.from(document.querySelectorAll('[id^="pp-role-option-"]')).map((el) => el.id.replace('pp-role-option-', ''));
            expect(options).toEqual(['team_user', 'team_admin', 'team_guest', 'system_bot']);
            expect(screen.getByText('Applies only to team administrators')).toBeInTheDocument();
            expect(screen.getByText('Applies only to guest users')).toBeInTheDocument();
            expect(screen.getByText('Applies only to bot accounts')).toBeInTheDocument();
            expect(screen.queryByText(/override/)).not.toBeInTheDocument();
        });

        test.each(['team_user', 'team_admin', 'team_guest', 'system_bot'])('offers the six permission actions to %s', async (role) => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule({role});
            await userEvent.click(document.getElementById('pp-add-permission-btn')!);

            const offered = Array.from(document.querySelectorAll('[id^="pp-add-permission-"]')).
                map((el) => el.id.replace('pp-add-permission-', '')).
                filter((id) => id !== 'btn' && id !== 'menu');
            expect(offered).toEqual([
                'download_file_attachment',
                'upload_file_attachment',
                'channel_read_access',
                'channel_write_access',
                'channel_management_access',
                'create_burn_on_read_post',
            ]);
        });

        test('hides the channel actions while ChannelPermissionActions is off', async () => {
            mockStoredPolicy(null);

            renderTab({}, stateWith({general: {config: {...config, FeatureFlagChannelPermissionActions: 'false'}}}));
            await openAddPolicy();
            await fillRule({role: 'system_bot'});
            await userEvent.click(document.getElementById('pp-add-permission-btn')!);

            const offered = Array.from(document.querySelectorAll('[id^="pp-add-permission-"]')).
                map((el) => el.id.replace('pp-add-permission-', '')).
                filter((id) => id !== 'btn' && id !== 'menu');
            expect(offered).toEqual(['download_file_attachment', 'upload_file_attachment', 'create_burn_on_read_post']);
        });

        test('shows the bot attribute heading for Bot accounts', async () => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            expect(screen.getByText('User attribute requirements')).toBeInTheDocument();

            await fillRule({role: 'system_bot'});

            expect(screen.getByText('Bot attribute requirements')).toBeInTheDocument();
        });

        test.each<[string, RuleFill, string]>([
            ['no name', {expression: SECRET, actions: ['upload_file_attachment']}, 'Please add a name to the policy'],
            ['no expression', {name: 'R', actions: ['upload_file_attachment']}, 'Please add an expression to the policy'],
            ['no permission', {name: 'R', expression: SECRET}, 'Please select at least one permission'],
        ])('blocks a save with %s using the System Console error', async (_, rule, message) => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule(rule);
            if (rule.expression === undefined) {
                await editTable(' ');
            }
            await clickSave();

            expect(await screen.findByText(new RegExp(message))).toBeInTheDocument();
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();
        });

        test('rejects a duplicate name with the existing error and saves nothing', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'Channel posting', expression: 'true', actions: ['upload_file_attachment']});
            await clickSave();

            expect(await screen.findByText(/A policy with this name already exists. Please choose a different name./)).toBeInTheDocument();
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();
        });

        test('adding a rule refetches the row and saves it with the membership rule, its metadata and imports unchanged', async () => {
            const changedMembership = {...membershipRule, expression: 'user.attributes.Program == "beta"'};

            // The Team Membership tab saved a new membership rule after this tab loaded.
            mockStoredPolicy(
                teamPolicy([membershipRule, permissionRule('Channel posting')], ['parent1']),
                teamPolicy([changedMembership, permissionRule('Channel posting')], ['parent1']),
            );

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'Admin posting', role: 'team_admin', expression: 'true', actions: ['channel_write_access']});
            await clickSave();

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockGetTeamPolicy).toHaveBeenCalledTimes(2);
            expect(savedPolicy()).toEqual({
                id: team.id,
                name: 'Program ALPHA',
                type: 'team',
                version: 'v0.4',
                rules: [changedMembership, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin', ['channel_write_access'], 'true')],
                imports: ['parent1'],
            });

            // Back on the list with the saved row.
            expect(await screen.findByText('Admin posting')).toBeInTheDocument();
            expect(setAreThereUnsavedChanges).toHaveBeenLastCalledWith(false);
        });

        test('editing a rule replaces it in place, renamed', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Uploads', 'team_user', ['upload_file_attachment'])]));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('table-editor');
            expect(screen.getByLabelText('Access policy name:')).toHaveValue('Channel posting');

            await fillRule({name: 'Secret posting'});
            await clickSave();

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(savedPolicy().rules).toEqual([
                membershipRule,
                permissionRule('Secret posting'),
                permissionRule('Uploads', 'team_user', ['upload_file_attachment']),
            ]);
        });

        test('deleting from the editor removes the rule after the confirmation', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting')]));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('table-editor');
            await userEvent.click(screen.getByRole('button', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(savedPolicy().rules).toEqual([membershipRule]);
            expect(await screen.findByText('No permission policies found')).toBeInTheDocument();
        });

        test('deleting the last rule of a page from the editor returns to the first page', async () => {
            const rules = Array.from({length: 11}, (_, i) => permissionRule(`Rule ${String(i + 1).padStart(2, '0')}`));
            mockStoredPolicy(teamPolicy(rules), teamPolicy(rules), teamPolicy(rules.slice(0, 10)));

            renderTab();
            await screen.findByText('Rule 01');
            await userEvent.click(screen.getByRole('button', {name: /next page/i}));
            await openRowMenu('Rule 11');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('table-editor');
            await userEvent.click(screen.getByRole('button', {name: 'Delete'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Delete Policy'}));

            expect(await screen.findByText('Rule 01')).toBeInTheDocument();
            expect(screen.getByText('1 - 10 of 10')).toBeInTheDocument();
        });

        test('shows the self-exclusion error from the server and stays in the editor', async () => {
            mockStoredPolicy(null);
            actions.saveChannelPolicy.mockResolvedValue({error: {server_error_id: 'app.pap.save_policy.self_exclusion', message: 'You do not satisfy one or more conditions in this policy.'}});

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'Members read', expression: SECRET, actions: ['upload_file_attachment']});
            await clickSave();

            expect(await screen.findByText('There are errors in the form above: You do not satisfy one or more conditions in this policy.')).toBeInTheDocument();
            expect(screen.getByTestId('table-editor')).toBeInTheDocument();
            expect(actions.deleteChannelPolicy).not.toHaveBeenCalled();
        });

        test('Cancel goes back to the list and clears the unsaved state', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'Draft'});
            expect(setAreThereUnsavedChanges).toHaveBeenLastCalledWith(true);

            await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));

            expect(await screen.findByText('Channel posting')).toBeInTheDocument();
            expect(setAreThereUnsavedChanges).toHaveBeenLastCalledWith(false);
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();
        });

        test('warns about unsaved changes when a tab switch is blocked', async () => {
            mockStoredPolicy(null);

            const {rerender} = renderTab();
            await openAddPolicy();
            await fillRule({name: 'Draft'});
            expect(screen.queryByText('You have unsaved changes')).not.toBeInTheDocument();

            rerender(
                <TeamPermissionPoliciesTab
                    team={team}
                    setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                    showTabSwitchError={true}
                />,
            );

            expect(screen.getByRole('alert')).toHaveTextContent('You have unsaved changes');
        });
    });

    describe('save confirmation', () => {
        test.each([
            ['channel_read_access', 'This policy controls Channel Read Access across every channel in Program ALPHA.'],
            ['channel_management_access', 'This policy controls Manage Channel across every channel in Program ALPHA.'],
        ])('%s asks for confirmation with the team sentence before saving', async (action, sentence) => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'R', expression: 'true', actions: [action]});
            await clickSave();

            expect(await screen.findByText(sentence)).toBeInTheDocument();
            expect(screen.queryByText(/workspace/)).not.toBeInTheDocument();
            expect(actions.saveChannelPolicy).not.toHaveBeenCalled();

            await userEvent.click(screen.getByRole('button', {name: 'Save policy'}));

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
        });

        test('a rule with both actions shows both sections', async () => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'R', expression: 'true', actions: ['channel_read_access', 'channel_management_access']});
            await clickSave();

            expect(await screen.findByText('This policy controls Channel Read Access across every channel in Program ALPHA.')).toBeInTheDocument();
            expect(screen.getByText('This policy controls Manage Channel across every channel in Program ALPHA.')).toBeInTheDocument();
        });

        test('Upload Files saves without a confirmation', async () => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'Uploads', expression: 'true', actions: ['upload_file_attachment']});
            await clickSave();

            await waitFor(() => expect(actions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(screen.queryByText(/This policy controls/)).not.toBeInTheDocument();
        });
    });

    describe('simulate access', () => {
        const lastSimulateProps = () => MockedSimulateModal.mock.calls[MockedSimulateModal.mock.calls.length - 1][0];

        test('sends the team ID and the team row with the edited rule in place, and no channel', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin', ['channel_write_access'], 'true')], ['parent1']));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('table-editor');
            await editTable('user.attributes.Clearance == "Top"');
            await act(() => lastTableProps().onTestClick!());

            await screen.findByTestId('simulate-modal');
            const props = lastSimulateProps();
            expect(props.teamId).toBe(team.id);
            expect(props.channelId).toBeUndefined();
            expect(props.targetScope).toBe('team');
            expect(props.policy).toEqual({
                id: team.id,
                name: 'Program ALPHA',
                type: 'team',
                version: 'v0.4',
                rules: [
                    membershipRule,
                    permissionRule('Admin posting', 'team_admin', ['channel_write_access'], 'true'),
                    permissionRule('Channel posting', 'team_user', ['channel_write_access'], 'user.attributes.Clearance == "Top"'),
                ],
                imports: ['parent1'],
            });
        });

        // The rule is saved under its trimmed name, and "This rule only" matches it by name.
        test('sends the trimmed rule name', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await openRowMenu('Channel posting');
            await userEvent.click(screen.getByRole('menuitem', {name: 'Edit'}));
            await screen.findByTestId('table-editor');
            await fillRule({name: ' Channel posting '});
            await act(() => lastTableProps().onTestClick!());

            await screen.findByTestId('simulate-modal');
            expect(lastSimulateProps().ruleName).toBe('Channel posting');
        });

        test('adds a channel of this team when the draft reads channel attributes', async () => {
            mockStoredPolicy(null);

            renderTab();
            await openAddPolicy();
            await fillRule({name: 'R', expression: 'resource.attributes.Level == "high"', actions: ['channel_write_access']});
            await act(() => lastTableProps().onTestClick!());

            await screen.findByTestId('simulate-modal');
            expect(lastSimulateProps().teamId).toBe(team.id);
            expect(lastSimulateProps().channelId).toBe('team_channel');
        });

        test('prefers the channel in view when it belongs to the team', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel read', 'team_user', ['channel_read_access'], 'resource.attributes.Level == "high"')]));
            const state = stateWith();
            state.entities.channels = {
                ...state.entities.channels,
                currentChannelId: 'team_open',
                channels: {
                    ...state.entities.channels.channels,
                    team_open: TestHelper.getChannelMock({id: 'team_open', team_id: team.id, type: 'O'}),
                },
                channelsInTeam: {[team.id]: new Set(['team_channel', 'team_open'])},
            } as unknown as typeof state.entities.channels;

            renderTab({}, state);
            await openAddPolicy();

            // The new rule doesn't read channel attributes, a stored one does.
            await fillRule({name: 'Uploads', expression: 'true', actions: ['upload_file_attachment']});
            await act(() => lastTableProps().onTestClick!());

            await screen.findByTestId('simulate-modal');
            expect(lastSimulateProps().channelId).toBe('team_open');
        });
    });

    describe('accessibility', () => {
        test('the list, row menu and editor are keyboard-operable with labelled controls', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting')]));

            renderTab();
            await screen.findByText('Channel posting');

            const menuButton = screen.getByRole('button', {name: 'Policy actions menu'});
            menuButton.focus();
            await userEvent.keyboard('{Enter}');
            expect(await screen.findByRole('menu', {name: 'Policy actions menu'})).toBeInTheDocument();
            await userEvent.keyboard('{Escape}');

            const addButton = screen.getByRole('button', {name: 'Add policy'});
            addButton.focus();
            await userEvent.keyboard('{Enter}');
            await screen.findByTestId('table-editor');

            const nameInput = screen.getByLabelText('Access policy name:');
            expect(nameInput).toHaveFocus();
            await userEvent.keyboard('By keyboard');
            expect(nameInput).toHaveValue('By keyboard');

            const cancel = screen.getByRole('button', {name: 'Cancel'});
            cancel.focus();
            await userEvent.keyboard('{Enter}');
            expect(await screen.findByText('Channel posting')).toBeInTheDocument();
        });
    });
});
