// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {
    ACCESS_CONTROL_ACTION_DOWNLOAD_FILE,
    ACCESS_CONTROL_ACTION_UPLOAD_FILE,
    ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS,
    ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS,
    ACCESS_CONTROL_CHANNEL_ROLE_ADMIN,
    ACCESS_CONTROL_CHANNEL_ROLE_USER,
} from '@mattermost/types/access_control';
import type {AccessControlPolicyRule} from '@mattermost/types/access_control';
import type {Channel} from '@mattermost/types/channels';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import TableEditor from 'components/admin_console/access_control/editors/table_editor/table_editor';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {useEnabledSessionAttributeFields} from 'hooks/useEnabledSessionAttributeFields';
import {useParentPermissionPolicies} from 'hooks/useParentPermissionPolicies';
import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {act, renderWithContext, screen, waitFor, within, userEvent} from 'tests/react_testing_utils';
import {boardChannelsState} from 'utils/channel_kind_test_utils';
import {TestHelper} from 'utils/test_helper';

import ChannelSettingsPermissionsPolicyTab from './channel_settings_permissions_policy_tab';

jest.mock('hooks/useChannelAccessControlActions');
jest.mock('hooks/useParentPermissionPolicies');
jest.mock('hooks/useEnabledSessionAttributeFields', () => ({
    useEnabledSessionAttributeFields: jest.fn(() => []),
}));

// TableEditor renders the "User attribute conditions" expression. The mock
// exposes the current `value` so the test can assert the expression survives a
// failed save, and the `onChange` prop is used (via mock.calls) to populate it.
jest.mock('components/admin_console/access_control/editors/table_editor/table_editor', () => {
    const React = require('react');
    return jest.fn((props: {value: string}) => React.createElement(
        'div',
        {'data-testid': 'table-editor'},
        React.createElement('span', {'data-testid': 'table-editor-value'}, props.value),
    ));
});

// Render the dropdown menus inline so their items can be clicked directly.
jest.mock('components/menu', () => {
    const React = require('react');
    return {
        createMenuIconButtonTrigger: () => 'button',
        Container: ({children, menuButton}: any) => {
            const {class: className, dataTestId, children: btnChildren, as, ...rest} = menuButton || {}; // eslint-disable-line @typescript-eslint/no-unused-vars
            return React.createElement(
                'div',
                null,
                React.createElement('button', {className, 'data-testid': dataTestId, ...rest}, btnChildren),
                children,
            );
        },
        Item: ({id, onClick, labels}: any) => React.createElement('button', {'data-testid': id, onClick}, labels),
    };
});

const mockUseChannelAccessControlActions = useChannelAccessControlActions as jest.MockedFunction<typeof useChannelAccessControlActions>;
const mockUseParentPermissionPolicies = useParentPermissionPolicies as jest.MockedFunction<typeof useParentPermissionPolicies>;
const mockUseEnabledSessionAttributeFields = useEnabledSessionAttributeFields as jest.MockedFunction<typeof useEnabledSessionAttributeFields>;
const MockedTableEditor = TableEditor as jest.MockedFunction<typeof TableEditor>;

const SESSION_GROUP_UUID = 'session_attributes';

const makeSessionField = (id: string, name: string): UserPropertyField => ({
    id,
    name,
    type: 'text',
    group_id: SESSION_GROUP_UUID,
    target_id: '',
    target_type: 'system',
    object_type: 'session',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        enabled: true,
    } as UserPropertyField['attrs'],
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
});

const EXPRESSION = 'user.attributes.department == "Engineering"';

describe('components/channel_settings_modal/ChannelSettingsPermissionsPolicyTab', () => {
    const mockActions = {
        getAccessControlFields: jest.fn(),
        getVisualAST: jest.fn(),
        searchUsers: jest.fn(),
        getChannelPolicy: jest.fn(),
        saveChannelPolicy: jest.fn(),
        deleteChannelPolicy: jest.fn(),
        getChannelMembers: jest.fn(),
        createJob: jest.fn(),
        createAccessControlSyncJob: jest.fn(),
        updateAccessControlPoliciesActive: jest.fn(),
        validateExpressionAgainstRequester: jest.fn(),
        simulatePolicyForUsers: jest.fn(),
    };

    const mockUserAttributes: UserPropertyField[] = [
        {
            id: 'attr1',
            name: 'department',
            type: 'select',
            group_id: 'custom_profile_attributes',
            create_at: 1736541716295,
            update_at: 1736541716295,
            delete_at: 0,
            attrs: {
                sort_order: 0,
                visibility: 'when_set',
                value_type: '',
                options: [
                    {id: 'eng', name: 'Engineering'},
                    {id: 'sales', name: 'Sales'},
                ],
            },
        } as unknown as UserPropertyField,
    ];

    const baseProps = {
        channel: TestHelper.getChannelMock({
            id: 'channel_id',
            name: 'test-channel',
            display_name: 'Test Channel',
            type: 'P',
        }),
        setAreThereUnsavedChanges: jest.fn(),
        showTabSwitchError: false,
    };

    const initialState = {
        entities: {
            general: {
                config: {},
            },
            users: {
                currentUserId: 'current_user_id',
                profiles: {
                    current_user_id: TestHelper.getUserMock({id: 'current_user_id', roles: 'system_admin'}),
                },
            },
        },
    };

    beforeEach(() => {
        jest.clearAllMocks();
        mockUseChannelAccessControlActions.mockReturnValue(mockActions);
        mockUseParentPermissionPolicies.mockReturnValue(false);
        mockUseEnabledSessionAttributeFields.mockReturnValue([]);
        mockActions.getAccessControlFields.mockResolvedValue({data: mockUserAttributes});

        // No existing policy: exercise the first-time-create path.
        mockActions.getChannelPolicy.mockResolvedValue({error: {status_code: 404}});
        mockActions.saveChannelPolicy.mockResolvedValue({data: {rules: []}});

        console.error = jest.fn();
        console.warn = jest.fn();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    const latestTableEditorProps = () => {
        const {calls} = MockedTableEditor.mock;
        return calls[calls.length - 1][0];
    };

    const openNewRuleEditor = async () => {
        const view = renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => expect(addRuleButton).toBeEnabled());
        await userEvent.click(addRuleButton);

        await screen.findByTestId('permissions-policy-editor');

        return view;
    };

    const openExistingRuleEditor = async (props = baseProps) => {
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                rules: [{
                    name: 'Existing rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.team == "eng"',
                }],
            },
        });

        const view = renderWithContext(<ChannelSettingsPermissionsPolicyTab {...props}/>, initialState);

        await userEvent.click(await screen.findByText('Existing rule'));
        await screen.findByTestId('permissions-policy-editor');

        return view;
    };

    const openNewRuleEditorWithFields = async () => {
        await openNewRuleEditor();
        await screen.findByTestId('table-editor');

        // Populate the expression via TableEditor's onChange.
        act(() => {
            latestTableEditorProps().onChange(EXPRESSION);
        });

        // Switch the role away from the default and add both file permissions so
        // every field carries a non-default value.
        await userEvent.click(screen.getByTestId(`cpp-role-option-${ACCESS_CONTROL_CHANNEL_ROLE_ADMIN}`));
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`));
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`));
    };

    test('says board rather than channel for a board', async () => {
        renderWithContext(
            <ChannelSettingsPermissionsPolicyTab {...baseProps}/>,
            mergeObjects(initialState, boardChannelsState(baseProps.channel.id)),
        );

        expect(await screen.findByText('Board permission rules')).toBeInTheDocument();
        expect(screen.queryByText('Channel permission rules')).not.toBeInTheDocument();

        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => expect(addRuleButton).toBeEnabled());
        await userEvent.click(addRuleButton);
        await screen.findByTestId('permissions-policy-editor');

        expect(screen.getByText('Applies only to guest accounts in this board')).toBeInTheDocument();
        expect(screen.getByText('Allow users to attach files to messages in this board')).toBeInTheDocument();
        expect(screen.getByText('Allow users to download attached files from this board')).toBeInTheDocument();
        expect(screen.queryByText('Applies only to guest accounts in this channel')).not.toBeInTheDocument();
        expect(screen.queryByText('Allow users to attach files to messages in this channel')).not.toBeInTheDocument();
        expect(screen.queryByText('Allow users to download attached files from this channel')).not.toBeInTheDocument();
    });

    describe('team and system permission policies line', () => {
        const CHANNEL_LINE = 'System and team permission policies may also influence access decisions for this channel.';
        const BOARD_LINE = 'System and team permission policies may also influence access decisions for this board.';

        test('shows the channel line when parent permission policies apply', async () => {
            mockUseParentPermissionPolicies.mockReturnValue(true);
            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

            expect(await screen.findByText(CHANNEL_LINE)).toBeInTheDocument();
            expect(screen.queryByText(BOARD_LINE)).not.toBeInTheDocument();
            expect(mockUseParentPermissionPolicies).toHaveBeenCalledWith(baseProps.channel.id);
        });

        test('shows the board line for a board', async () => {
            mockUseParentPermissionPolicies.mockReturnValue(true);
            renderWithContext(
                <ChannelSettingsPermissionsPolicyTab {...baseProps}/>,
                mergeObjects(initialState, boardChannelsState(baseProps.channel.id)),
            );

            expect(await screen.findByText(BOARD_LINE)).toBeInTheDocument();
            expect(screen.queryByText(CHANNEL_LINE)).not.toBeInTheDocument();
        });

        test('shows no line when no parent permission policy applies (also while loading or on error)', async () => {
            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

            expect(await screen.findByText('Channel permission rules')).toBeInTheDocument();
            expect(screen.queryByTestId('parent-permission-policies-notice')).not.toBeInTheDocument();
            expect(screen.queryByText(/System-wide permission policies/)).not.toBeInTheDocument();
        });

        test('is not driven by membership policy imports', async () => {
            const channel = {...baseProps.channel, policy_enforced: true};
            mockActions.getChannelPolicy.mockResolvedValue({
                data: {
                    id: channel.id,
                    type: 'channel',
                    imports: ['parent_membership_policy'],
                    rules: [{actions: ['membership'], expression: 'true'}],
                },
            });

            renderWithContext(
                <ChannelSettingsPermissionsPolicyTab
                    {...baseProps}
                    channel={channel}
                />,
                initialState,
            );

            expect(await screen.findByText('Channel permission rules')).toBeInTheDocument();
            await waitFor(() => expect(mockActions.getChannelPolicy).toHaveBeenCalled());
            expect(screen.queryByTestId('parent-permission-policies-notice')).not.toBeInTheDocument();
            expect(screen.queryByText(/System-wide permission policies/)).not.toBeInTheDocument();
        });

        test('leaves the rest of the tab unchanged when the line shows', async () => {
            mockUseParentPermissionPolicies.mockReturnValue(true);
            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

            expect(await screen.findByText(CHANNEL_LINE)).toBeInTheDocument();
            expect(screen.getByText('Channel permission rules')).toBeInTheDocument();
            expect(screen.getByTestId('permissions-policy-add-rule')).toBeInTheDocument();
            expect(await screen.findByText('No permission rules yet. Click "Add rule" to create one.')).toBeInTheDocument();
        });
    });

    test('merges the fetched enabled session attributes into the rule editor picker', async () => {
        mockActions.getAccessControlFields.mockResolvedValue({
            data: [
                {id: 'u1', name: 'department', group_id: 'custom_profile_attributes', object_type: 'user', attrs: {managed: 'admin'}},
            ],
        });
        mockUseEnabledSessionAttributeFields.mockReturnValue([makeSessionField('s1', 'network_name')]);

        renderWithContext(
            <ChannelSettingsPermissionsPolicyTab {...baseProps}/>,
            initialState,
        );

        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => {
            expect(addRuleButton).not.toBeDisabled();
        });

        await userEvent.click(addRuleButton);

        await waitFor(() => {
            expect(screen.getByTestId('table-editor')).toBeInTheDocument();
        });

        const lastCall = MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
        const passedNames = lastCall.userAttributes.map((attr) => attr.name);
        expect(passedNames).toContain('department');
        expect(passedNames).toContain('network_name');
    });

    test('shows no session attributes when none are enabled', async () => {
        mockActions.getAccessControlFields.mockResolvedValue({
            data: [
                {id: 'u1', name: 'department', group_id: 'custom_profile_attributes', object_type: 'user', attrs: {managed: 'admin'}},
            ],
        });
        mockUseEnabledSessionAttributeFields.mockReturnValue([]);

        renderWithContext(
            <ChannelSettingsPermissionsPolicyTab {...baseProps}/>,
            initialState,
        );

        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => {
            expect(addRuleButton).not.toBeDisabled();
        });

        await userEvent.click(addRuleButton);

        await waitFor(() => {
            expect(screen.getByTestId('table-editor')).toBeInTheDocument();
        });

        const lastCall = MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
        const passedNames = lastCall.userAttributes.map((attr) => attr.name);
        expect(passedNames).toEqual(['department']);
    });

    test('new rule starts with no permissions selected', async () => {
        await openNewRuleEditor();

        // The permissions table must start empty rather than pre-selecting a
        // permission (regression guard for MM-69505 where "Upload files" was
        // selected by default).
        expect(screen.getByText('Add a permission to this rule')).toBeInTheDocument();
        expect(screen.queryByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).not.toBeInTheDocument();
    });

    test('new rule offers both file permissions to add since none are pre-selected', async () => {
        await openNewRuleEditor();

        await userEvent.click(await screen.findByTestId('permissions-policy-editor-add-permission'));

        // Assert on the option descriptions, which only render inside the
        // "Add permission" dropdown (the selected-permission table rows show
        // the label alone). This keeps the assertion a true guard: if upload
        // were pre-selected again, it would drop out of the dropdown here.
        expect(await screen.findByText('Allow users to attach files to messages in this channel')).toBeInTheDocument();
        expect(screen.getByText('Allow users to download attached files from this channel')).toBeInTheDocument();
    });

    test('a new rule with no permissions selected fails validation on save', async () => {
        await openNewRuleEditor();

        await userEvent.type(await screen.findByTestId('permissions-policy-editor-name'), 'My rule');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        // The empty default now makes the "at least one permission" rule
        // reachable for brand-new rules; saving without one is rejected.
        expect(await screen.findByTestId('permissions-policy-editor-error')).toHaveTextContent('Select at least one permission action for each rule.');
    });

    test('adding the upload permission shows it in the rule', async () => {
        await openNewRuleEditor();

        await userEvent.click(await screen.findByTestId('permissions-policy-editor-add-permission'));
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`));

        expect(await screen.findByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
    });

    test('preserves all field values when saving a new rule with an empty name', async () => {
        await openNewRuleEditorWithFields();

        // Sanity: the form is fully populated before saving.
        expect(screen.getByTestId('table-editor-value')).toHaveTextContent(EXPRESSION);
        expect(within(screen.getByTestId('permissions-policy-editor-role')).getByText('Channel admin')).toBeInTheDocument();
        expect(screen.getByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
        expect(screen.getByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`)).toBeInTheDocument();

        // Save with the Name field left empty.
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        // The validation error is surfaced...
        expect(await screen.findByTestId('permissions-policy-editor-error')).toHaveTextContent('Each permission rule needs a unique name.');

        // ...and the editor stays open with every previously entered value intact.
        expect(screen.getByTestId('permissions-policy-editor')).toBeInTheDocument();
        expect(screen.getByTestId('table-editor-value')).toHaveTextContent(EXPRESSION);
        expect(within(screen.getByTestId('permissions-policy-editor-role')).getByText('Channel admin')).toBeInTheDocument();
        expect(screen.getByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
        expect(screen.getByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`)).toBeInTheDocument();

        // Nothing was persisted because the rule never validated.
        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
    });

    test('commits the rule to the list once a name is provided', async () => {
        await openNewRuleEditorWithFields();

        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Block uploads');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        // The editor closes and the new rule appears in the list with both permissions.
        expect(await screen.findByText('Block uploads')).toBeInTheDocument();
        expect(screen.getByText('2 permissions')).toBeInTheDocument();
        expect(screen.queryByTestId('permissions-policy-editor')).not.toBeInTheDocument();
    });

    test('reseeds defaults when the new-rule editor is reopened after cancel', async () => {
        await openNewRuleEditorWithFields();

        // Abandon the half-filled draft.
        await userEvent.click(screen.getByTestId('permissions-policy-editor-cancel'));

        // Reopen the new-rule editor.
        await userEvent.click(await screen.findByTestId('permissions-policy-add-rule'));
        await screen.findByTestId('table-editor');

        // A fresh editor shows defaults, not the abandoned draft.
        expect(screen.getByTestId('table-editor-value')).toBeEmptyDOMElement();
        expect(within(screen.getByTestId('permissions-policy-editor-role')).getByText('Channel member')).toBeInTheDocument();
        expect(screen.getByText('Add a permission to this rule')).toBeInTheDocument();
        expect(screen.queryByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).not.toBeInTheDocument();
        expect(screen.queryByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`)).not.toBeInTheDocument();
    });

    test('deletes the channel policy when saving after removing the only permission rule', async () => {
        // A channel whose policy holds a single permission rule and nothing
        // else (no membership rule, no imports). Removing that rule would leave
        // an empty policy, which the server rejects with
        // "Unable to save access control policy." (MM-70153).
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                rules: [{
                    name: 'Only rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.department == "eng"',
                }],
                imports: [],
            },
        });
        mockActions.deleteChannelPolicy.mockResolvedValue({data: true});

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        // Delete the only rule from the list.
        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        expect(await screen.findByText('No permission rules yet. Click "Add rule" to create one.')).toBeInTheDocument();

        // Save the now-empty rule set.
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        // The empty policy is removed rather than saved, so no error appears.
        await waitFor(() => {
            expect(mockActions.deleteChannelPolicy).toHaveBeenCalledWith('channel_id');
        });
        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
        expect(screen.queryByText('Unable to save access control policy.')).not.toBeInTheDocument();
        expect(await screen.findByText('Settings saved')).toBeInTheDocument();
    });

    test('does not resurrect auto-add when recreating a policy after empty delete', async () => {
        // Regression: after deleting a channel policy via the empty-rules path,
        // adding a rule and saving again (without closing the tab) must create a
        // policy carrying nothing from the deleted one. Auto-add now rides on the
        // membership rule, so stale rules would silently re-enable membership
        // sync — and the deprecated active flag on the fetched policy must not
        // turn into auto-add either.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                active: true,
                rules: [{
                    name: 'Only rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.department == "eng"',
                }],
                imports: [],
            },
        });
        mockActions.deleteChannelPolicy.mockResolvedValue({data: true});
        mockActions.saveChannelPolicy.mockResolvedValue({
            data: {
                rules: [{
                    name: 'Recreated rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: EXPRESSION,
                }],
            },
        });

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        // Delete the only rule and persist (triggers channel-policy delete).
        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));
        await waitFor(() => {
            expect(mockActions.deleteChannelPolicy).toHaveBeenCalledWith('channel_id');
        });
        expect(await screen.findByText('Settings saved')).toBeInTheDocument();

        // Without closing the tab, add a new rule and save again.
        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => expect(addRuleButton).toBeEnabled());
        await userEvent.click(addRuleButton);
        await screen.findByTestId('table-editor');
        act(() => {
            latestTableEditorProps().onChange(EXPRESSION);
        });
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`));
        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Recreated rule');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        expect(await screen.findByText('Recreated rule')).toBeInTheDocument();
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        await waitFor(() => {
            expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1);
        });
        const recreated = mockActions.saveChannelPolicy.mock.calls[0][0];
        expect(recreated.rules).toEqual([expect.objectContaining({name: 'Recreated rule'})]);
        expect(recreated.rules.some((rule: AccessControlPolicyRule) => rule.metadata?.auto_add)).toBe(false);
    });

    test('saves the remaining membership rule when the last permission rule is removed', async () => {
        // When a membership rule remains, removing the last permission rule must
        // still save the policy (keeping the membership rule) rather than delete
        // the whole channel policy.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                rules: [
                    {actions: ['membership'], expression: 'user.attributes.team == "ops"'},
                    {
                        name: 'Only permission rule',
                        role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                        actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                        expression: 'user.attributes.department == "eng"',
                    },
                ],
                imports: [],
            },
        });
        mockActions.saveChannelPolicy.mockResolvedValue({data: {rules: [{actions: ['membership'], expression: 'user.attributes.team == "ops"'}]}});

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        // Remove the single permission rule (the membership rule is not listed here).
        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        expect(await screen.findByText('No permission rules yet. Click "Add rule" to create one.')).toBeInTheDocument();

        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        // The policy is saved with only the membership rule; it is not deleted.
        await waitFor(() => {
            expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1);
        });
        const savedPolicy = mockActions.saveChannelPolicy.mock.calls[0][0];
        expect(savedPolicy.rules).toEqual([{actions: ['membership'], expression: 'user.attributes.team == "ops"'}]);
        expect(mockActions.deleteChannelPolicy).not.toHaveBeenCalled();
    });

    test('treats a 404 from the delete as success when removing the only permission rule', async () => {
        // The rule may have been added and removed before any policy was
        // persisted, so a 404 on delete means "already gone" — an effective
        // success, not an error.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                rules: [{
                    name: 'Only rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.department == "eng"',
                }],
                imports: [],
            },
        });
        mockActions.deleteChannelPolicy.mockResolvedValue({error: {status_code: 404}});

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        expect(await screen.findByText('Settings saved')).toBeInTheDocument();
        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
    });

    test('saves (not deletes) the policy when imports remain after removing the last permission rule', async () => {
        // Imports keep the policy valid even with no rules, so the policy must be
        // saved (preserving its imports) rather than deleted.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                rules: [{
                    name: 'Only rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.department == "eng"',
                }],
                imports: ['parent-policy-id'],
            },
        });
        mockActions.saveChannelPolicy.mockResolvedValue({data: {rules: [], imports: ['parent-policy-id']}});

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        await waitFor(() => {
            expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1);
        });
        const savedPolicy = mockActions.saveChannelPolicy.mock.calls[0][0];
        expect(savedPolicy.rules).toEqual([]);
        expect(savedPolicy.imports).toEqual(['parent-policy-id']);
        expect(mockActions.deleteChannelPolicy).not.toHaveBeenCalled();
    });

    test('surfaces an error when deleting the emptied channel policy fails', async () => {
        // If the backend delete fails for a real reason (not a 404), the tab must
        // surface the error instead of silently reporting success.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                id: 'channel_id',
                rules: [{
                    name: 'Only rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.department == "eng"',
                }],
                imports: [],
            },
        });
        mockActions.deleteChannelPolicy.mockResolvedValue({error: {message: 'boom', status_code: 500}});

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        await userEvent.click(await screen.findByTestId(/^permissions-policy-row-delete-/));
        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        expect(await screen.findByText('boom')).toBeInTheDocument();
        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
    });

    test('preserves in-progress edits to an existing rule when validation fails', async () => {
        // Seed an existing permission rule so the non-404 load branch and the
        // edit path are exercised.
        mockActions.getChannelPolicy.mockResolvedValue({
            data: {
                rules: [{
                    name: 'Existing rule',
                    role: ACCESS_CONTROL_CHANNEL_ROLE_USER,
                    actions: [ACCESS_CONTROL_ACTION_UPLOAD_FILE],
                    expression: 'user.attributes.team == "eng"',
                }],
            },
        });

        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

        // Open the existing rule from the list.
        await userEvent.click(await screen.findByText('Existing rule'));
        await screen.findByTestId('table-editor');

        // Make an in-progress edit, then clear the name to fail validation.
        const newExpression = 'user.attributes.team == "ops"';
        act(() => {
            latestTableEditorProps().onChange(newExpression);
        });
        await userEvent.clear(screen.getByTestId('permissions-policy-editor-name'));
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        // Error surfaces, editor stays open, and the in-progress edit survives.
        expect(await screen.findByTestId('permissions-policy-editor-error')).toHaveTextContent('Each permission rule needs a unique name.');
        expect(screen.getByTestId('permissions-policy-editor')).toBeInTheDocument();
        expect(screen.getByTestId('table-editor-value')).toHaveTextContent(newExpression);
        expect(screen.getByTestId(`permissions-policy-editor-action-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
    });

    describe('when the channel is read-only', () => {
        // A channel_management_access denial refuses the policy fetch too, so this tab used
        // to surface the raw 403 in an error style no other tab uses. It has to show the
        // same notice the rest of the modal shows.
        const managementDenied = {status_code: 403, message: 'You do not currently have permission to manage this channel.'};

        it('shows the shared read-only notice instead of the refused fetch', async () => {
            mockActions.getChannelPolicy.mockResolvedValue({error: managementDenied});

            renderWithContext(
                <ChannelSettingsPermissionsPolicyTab
                    {...baseProps}
                    isReadOnly={true}
                />,
                initialState,
            );

            expect(await screen.findByTestId('permissions-policy-read-only')).toBeInTheDocument();
            expect(screen.getByText('Editing is restricted')).toBeInTheDocument();
            expect(screen.queryByTestId('permissions-policy-load-error')).not.toBeInTheDocument();
            expect(screen.queryByText(managementDenied.message)).not.toBeInTheDocument();
        });

        it('still shows the team and system permission policies line when they apply', async () => {
            mockActions.getChannelPolicy.mockResolvedValue({error: managementDenied});
            mockUseParentPermissionPolicies.mockReturnValue(true);

            renderWithContext(
                <ChannelSettingsPermissionsPolicyTab
                    {...baseProps}
                    isReadOnly={true}
                />,
                initialState,
            );

            const readOnly = await screen.findByTestId('permissions-policy-read-only');
            expect(within(readOnly).getByTestId('parent-permission-policies-notice')).toBeInTheDocument();
        });

        it('still reports a genuine load failure when not read-only', async () => {
            mockActions.getChannelPolicy.mockResolvedValue({error: {status_code: 500, message: 'boom'}});

            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, initialState);

            expect(await screen.findByTestId('permissions-policy-load-error')).toBeInTheDocument();
            expect(screen.queryByTestId('permissions-policy-read-only')).not.toBeInTheDocument();
        });
    });

    test('reports unsaved changes to the modal while a rule is open in the editor', async () => {
        const setAreThereUnsavedChanges = jest.fn();

        await openExistingRuleEditor({...baseProps, setAreThereUnsavedChanges});

        // An open editor holds a draft the modal cannot save for the user, so it
        // counts as unsaved even before the rule is edited — that is what makes
        // the modal block section switches.
        await waitFor(() => {
            expect(setAreThereUnsavedChanges).toHaveBeenLastCalledWith(true);
        });

        await userEvent.click(screen.getByTestId('permissions-policy-editor-cancel'));

        await waitFor(() => {
            expect(setAreThereUnsavedChanges).toHaveBeenLastCalledWith(false);
        });
    });

    test('explains the blocked section switch while the rule editor is open', async () => {
        const {rerender} = await openExistingRuleEditor();

        expect(screen.queryByText('You have unsaved changes')).not.toBeInTheDocument();

        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={true}
            />,
        );

        // The same floating footer the rest of the modal uses, in its error state.
        expect(await screen.findByText('You have unsaved changes')).toBeInTheDocument();
        expect(screen.getByTestId('SaveChangesPanel__save-btn')).toBeDisabled();

        // The modal clears the flag on a timeout.
        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={false}
            />,
        );

        await waitFor(() => {
            expect(screen.queryByText('You have unsaved changes')).not.toBeInTheDocument();
        });
    });

    test('explains the blocked section switch while a new rule is being added', async () => {
        const {rerender} = await openNewRuleEditor();

        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={true}
            />,
        );

        expect(await screen.findByText('You have unsaved changes')).toBeInTheDocument();
    });

    test('leaves the rule editor when the blocked-switch footer is cancelled', async () => {
        const {rerender} = await openExistingRuleEditor();

        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={true}
            />,
        );

        await userEvent.click(await screen.findByTestId('SaveChangesPanel__cancel-btn'));

        // Back on the rules list, with the rule the editor was showing intact.
        expect(screen.queryByTestId('permissions-policy-editor')).not.toBeInTheDocument();
        expect(screen.getByText('Existing rule')).toBeInTheDocument();
    });

    test('keeps the in-progress draft when a section switch is blocked', async () => {
        const {rerender} = await openExistingRuleEditor();
        await screen.findByTestId('table-editor');

        const newExpression = 'user.attributes.team == "ops"';
        await userEvent.clear(screen.getByTestId('permissions-policy-editor-name'));
        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Renamed rule');
        act(() => {
            latestTableEditorProps().onChange(newExpression);
        });

        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={true}
            />,
        );

        expect(await screen.findByText('You have unsaved changes')).toBeInTheDocument();

        // The message asks the user to save the rule, so the rule has to survive it.
        expect(screen.getByTestId('permissions-policy-editor-name')).toHaveValue('Renamed rule');
        expect(screen.getByTestId('table-editor-value')).toHaveTextContent(newExpression);
    });

    test('keeps a save validation error visible when a section switch is blocked', async () => {
        const {rerender} = await openExistingRuleEditor();

        await userEvent.clear(screen.getByTestId('permissions-policy-editor-name'));
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));
        expect(await screen.findByTestId('permissions-policy-editor-error')).toHaveTextContent('Each permission rule needs a unique name.');

        // A blocked section switch must not overwrite the reason the rule
        // cannot be saved in the first place.
        rerender(
            <ChannelSettingsPermissionsPolicyTab
                {...baseProps}
                showTabSwitchError={true}
            />,
        );

        expect(screen.getByTestId('permissions-policy-editor-error')).toHaveTextContent('Each permission rule needs a unique name.');
        expect(screen.getByText('You have unsaved changes')).toBeInTheDocument();
    });
});

describe('components/channel_settings_modal/ChannelSettingsPermissionsPolicyTab — Channel Read Access', () => {
    const baseProps = {
        channel: TestHelper.getChannelMock({
            id: 'channel_id',
            name: 'test-channel',
            display_name: 'Test Channel',
            type: 'P',
        }),
        setAreThereUnsavedChanges: jest.fn(),
        showTabSwitchError: false,
    };

    const baseState = {
        entities: {
            general: {
                config: {
                    FeatureFlagPermissionPolicies: 'true',
                    FeatureFlagChannelPermissionActions: 'true',
                },
            },
            users: {
                currentUserId: 'current_user_id',
                profiles: {
                    current_user_id: TestHelper.getUserMock({id: 'current_user_id', roles: 'system_admin'}),
                },
            },
        },
    };

    const mockActions = {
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

    beforeEach(() => {
        jest.clearAllMocks();
        (useChannelAccessControlActions as jest.Mock).mockReturnValue(mockActions);
        (useParentPermissionPolicies as jest.Mock).mockReturnValue(false);
        (useEnabledSessionAttributeFields as jest.Mock).mockReturnValue([]);
        mockActions.getAccessControlFields.mockResolvedValue({
            data: [{id: 'u1', name: 'department', group_id: 'custom_profile_attributes', object_type: 'user', attrs: {managed: 'admin'}}],
        });
        mockActions.getChannelPolicy.mockResolvedValue({error: {status_code: 404}});
        mockActions.saveChannelPolicy.mockResolvedValue({data: {rules: []}});

        mockActions.simulatePolicyForUsers.mockResolvedValue({
            data: {
                results: [{
                    user: {id: 'current_user_id'},
                    decisions: {[ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS]: {decision: true}},
                }],
                total: 1,
            },
        });

        console.error = jest.fn();
        console.warn = jest.fn();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    const openEditor = async (state: typeof baseState = baseState) => {
        renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, state);
        const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
        await waitFor(() => expect(addRuleButton).toBeEnabled());
        await userEvent.click(addRuleButton);
        await screen.findByTestId('permissions-policy-editor');
        await screen.findByTestId('table-editor');
    };

    test('offers the Channel Read Access row in the permission picker', async () => {
        await openEditor();

        expect(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS}`)).toBeInTheDocument();
        expect(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
    });

    test('does not offer the channel access actions while the ChannelPermissionActions flag is off', async () => {
        await openEditor({
            ...baseState,
            entities: {...baseState.entities, general: {config: {FeatureFlagPermissionPolicies: 'true', FeatureFlagChannelPermissionActions: 'false'}}},
        });

        expect(screen.queryByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS}`)).not.toBeInTheDocument();
        expect(screen.queryByTestId('cpp-add-permission-channel_write_access')).not.toBeInTheDocument();
        expect(screen.queryByTestId('cpp-add-permission-channel_management_access')).not.toBeInTheDocument();
        expect(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_UPLOAD_FILE}`)).toBeInTheDocument();
    });

    test('a channel_read_access rule requires confirmation before saving', async () => {
        await openEditor();

        act(() => {
            const {calls} = (TableEditor as unknown as jest.Mock).mock;
            calls[calls.length - 1][0].onChange('user.attributes.department == "eng"');
        });
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS}`));
        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Managed devices only');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        // Nothing is persisted until the dialog is confirmed.
        expect(await screen.findByText('Save this policy?')).toBeInTheDocument();
        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Save policy'}));

        await waitFor(() => {
            expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1);
        });
        const saved = mockActions.saveChannelPolicy.mock.calls[0][0];
        expect(saved.rules[0].actions).toContain(ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS);
    });

    test('cancelling the confirmation leaves the policy unsaved', async () => {
        await openEditor();

        act(() => {
            const {calls} = (TableEditor as unknown as jest.Mock).mock;
            calls[calls.length - 1][0].onChange('user.attributes.department == "eng"');
        });
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS}`));
        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Managed devices only');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));
        await screen.findByText('Save this policy?');
        await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));

        expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
    });

    test('a file-only rule saves without the confirmation', async () => {
        await openEditor();

        act(() => {
            const {calls} = (TableEditor as unknown as jest.Mock).mock;
            calls[calls.length - 1][0].onChange('user.attributes.department == "eng"');
        });
        await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`));
        await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Downloads');
        await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

        await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

        await waitFor(() => {
            expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1);
        });
        expect(screen.queryByText('Save this policy?')).not.toBeInTheDocument();
    });

    // ── Pre-save self-lockout guard ───────────────────────────────────────
    describe('self-lockout guard', () => {
        const stateWith = ({simulation = true, roles = 'system_admin'} = {}) => ({
            entities: {
                general: {
                    config: {
                        FeatureFlagPermissionPolicies: 'true',
                        FeatureFlagPolicySimulation: simulation ? 'true' : 'false',
                        FeatureFlagChannelPermissionActions: 'true',
                    },
                },
                users: {
                    currentUserId: 'current_user_id',
                    profiles: {
                        current_user_id: TestHelper.getUserMock({id: 'current_user_id', roles}),
                    },
                },
            },
        });

        const selfDecision = (decision: boolean, action = ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS) => ({
            data: {
                results: [{
                    user: {id: 'current_user_id'},
                    decisions: {[action]: {decision}},
                }],
                total: 1,
            },
        });

        // Authors a rule carrying the given channel-access actions (channel_read_access
        // by default) and clicks through to the confirmation.
        const authorAccessChannelRule = async (state: object, channel?: Channel, ruleActions = [ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS]) => {
            const props = channel ? {...baseProps, channel} : baseProps;
            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...props}/>, state);

            const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
            await waitFor(() => expect(addRuleButton).toBeEnabled());
            await userEvent.click(addRuleButton);
            await screen.findByTestId('table-editor');

            act(() => {
                const {calls} = (TableEditor as unknown as jest.Mock).mock;
                calls[calls.length - 1][0].onChange('user.attributes.department == "eng"');
            });
            for (const action of ruleActions) {
                // eslint-disable-next-line no-await-in-loop
                await userEvent.click(screen.getByTestId(`cpp-add-permission-${action}`));
            }
            await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Managed devices only');
            await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));

            await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));
            await screen.findByText('Save this policy?');
            await userEvent.click(screen.getByRole('button', {name: 'Save policy'}));
        };

        test('blocks the save when the author would lose access', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(false));

            await authorAccessChannelRule(stateWith());

            expect(await screen.findByText('Cannot save permission rules')).toBeInTheDocument();
            expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
            expect(screen.queryByText('Save this policy?')).not.toBeInTheDocument();
        });

        // evaluation_scope must be 'all'. With the server's default of 'this_rule'
        // and no rule_name, the response filter flips a deny back to allowed and the
        // guard can never fire.
        test('asks the simulator about channel_read_access across the whole policy', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(true));

            await authorAccessChannelRule(stateWith());

            await waitFor(() => expect(mockActions.simulatePolicyForUsers).toHaveBeenCalled());
            const params = mockActions.simulatePolicyForUsers.mock.calls[0][0];
            expect(params.evaluation_scope).toBe('all');
            expect(params.rule_name).toBeUndefined();
            expect(params.actions).toEqual([ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS]);
            expect(params.users).toEqual([{user_id: 'current_user_id'}]);
            expect(params.policy.type).toBe('channel');
        });

        test('simulates the same rules the save would persist', async () => {
            mockActions.getChannelPolicy.mockResolvedValue({
                data: {
                    rules: [{actions: ['membership'], expression: 'user.attributes.team == "eng"'}],
                    imports: ['parent_policy_id'],
                    active: true,
                },
            });
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(true));

            await authorAccessChannelRule(stateWith());

            await waitFor(() => expect(mockActions.simulatePolicyForUsers).toHaveBeenCalled());
            const {policy} = mockActions.simulatePolicyForUsers.mock.calls[0][0];
            expect(policy.imports).toEqual(['parent_policy_id']);
            expect(policy.rules.some((r: AccessControlPolicyRule) => r.actions?.includes('membership'))).toBe(true);
            expect(policy.rules.some((r: AccessControlPolicyRule) => r.actions?.includes(ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS))).toBe(true);
        });

        test('saves when the author keeps access', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(true));

            await authorAccessChannelRule(stateWith());

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockActions.simulatePolicyForUsers).toHaveBeenCalledTimes(1);
            expect(screen.queryByText('Cannot save permission rules')).not.toBeInTheDocument();
        });

        // Deliberate regression guard: the Membership tab skips its self-check for public
        // channels (channel_settings_access_rules_tab.tsx), since membership rules never
        // remove anyone from one. Copying that exemption here would let an author hide a
        // public channel from themselves.
        test('guards a public channel too', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(false));

            await authorAccessChannelRule(stateWith(), TestHelper.getChannelMock({
                id: 'channel_id',
                type: 'O',
                display_name: 'Public Channel',
            }));

            expect(await screen.findByText('Cannot save permission rules')).toBeInTheDocument();
            expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
        });

        test('does not simulate for a policy without channel_read_access', async () => {
            renderWithContext(<ChannelSettingsPermissionsPolicyTab {...baseProps}/>, stateWith());

            const addRuleButton = await screen.findByTestId('permissions-policy-add-rule');
            await waitFor(() => expect(addRuleButton).toBeEnabled());
            await userEvent.click(addRuleButton);
            await screen.findByTestId('table-editor');

            act(() => {
                const {calls} = (TableEditor as unknown as jest.Mock).mock;
                calls[calls.length - 1][0].onChange('user.attributes.department == "eng"');
            });
            await userEvent.click(screen.getByTestId(`cpp-add-permission-${ACCESS_CONTROL_ACTION_DOWNLOAD_FILE}`));
            await userEvent.type(screen.getByTestId('permissions-policy-editor-name'), 'Downloads');
            await userEvent.click(screen.getByTestId('permissions-policy-editor-save'));
            await userEvent.click(await screen.findByTestId('SaveChangesPanel__save-btn'));

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockActions.simulatePolicyForUsers).not.toHaveBeenCalled();
        });

        // A check that ran and failed is not evidence of safety.
        test('blocks the save when the simulation fails', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue({error: {status_code: 500, message: 'boom'}});

            await authorAccessChannelRule(stateWith());

            expect(await screen.findByText('Could not confirm that you would keep access to this channel. Please try again.')).toBeInTheDocument();
            expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
        });

        // 501 is a configuration answer, not a failure: blocking would leave the
        // admin no way to save at all.
        test('allows the save when simulation is unavailable', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue({error: {status_code: 501}});

            await authorAccessChannelRule(stateWith());

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(screen.queryByText('Cannot save permission rules')).not.toBeInTheDocument();
        });

        test('does not call the simulator at all when the flag is off', async () => {
            await authorAccessChannelRule(stateWith({simulation: false}));

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockActions.simulatePolicyForUsers).not.toHaveBeenCalled();
        });

        // A transient failure must leave Save usable: the admin has nothing in the
        // form to fix, so blocking through an inline error would strand them.
        test('leaves the save retryable after a failed check', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue({error: {status_code: 500}});

            await authorAccessChannelRule(stateWith());
            await screen.findByText('Could not confirm that you would keep access to this channel. Please try again.');
            await userEvent.click(screen.getByRole('button', {name: 'Back to editing'}));

            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(true));
            await userEvent.click(screen.getByTestId('SaveChangesPanel__save-btn'));
            await userEvent.click(await screen.findByRole('button', {name: 'Save policy'}));

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
        });

        // A Manage channel rule the author fails locks them out of this very tab.
        test('blocks the save when a channel_management_access rule would lock the author out', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue(selfDecision(false, ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS));

            await authorAccessChannelRule(stateWith({roles: 'system_user'}), undefined, [ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]);

            expect(await screen.findByText('You cannot save these rules because they would remove your own ability to manage this channel. Update the Manage channel rules so that you still satisfy them, then try again.')).toBeInTheDocument();
            expect(mockActions.saveChannelPolicy).not.toHaveBeenCalled();
            const params = mockActions.simulatePolicyForUsers.mock.calls[0][0];
            expect(params.actions).toEqual([ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]);
        });

        test('checks both actions in one simulation when the rules carry both', async () => {
            mockActions.simulatePolicyForUsers.mockResolvedValue({
                data: {
                    results: [{
                        user: {id: 'current_user_id'},
                        decisions: {
                            [ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS]: {decision: true},
                            [ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]: {decision: true},
                        },
                    }],
                    total: 1,
                },
            });

            await authorAccessChannelRule(stateWith({roles: 'system_user'}), undefined, [ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS, ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]);

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockActions.simulatePolicyForUsers).toHaveBeenCalledTimes(1);
            const params = mockActions.simulatePolicyForUsers.mock.calls[0][0];
            expect(params.actions).toEqual([ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS, ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]);
        });

        // channel_management_access never binds system admins, so there is nothing to
        // lock them out of; the confirmation still shows.
        test('does not simulate channel_management_access for a system admin', async () => {
            await authorAccessChannelRule(stateWith(), undefined, [ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]);

            await waitFor(() => expect(mockActions.saveChannelPolicy).toHaveBeenCalledTimes(1));
            expect(mockActions.simulatePolicyForUsers).not.toHaveBeenCalled();
        });
    });
});
