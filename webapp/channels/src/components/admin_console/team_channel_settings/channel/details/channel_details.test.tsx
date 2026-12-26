// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';
import type {Group} from '@mattermost/types/groups';
import type {Scheme} from '@mattermost/types/schemes';

import type {ActionResult} from 'mattermost-redux/types/actions';

import useRequiredChannelAttributesToAsk from 'components/common/hooks/useRequiredChannelAttributesToAsk';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import ChannelDetails from './channel_details';

jest.mock('utils/browser_history', () => ({
    getHistory: jest.fn(() => ({push: jest.fn(), listen: jest.fn()})),
}));

jest.mock('components/common/hooks/useRequiredChannelAttributesToAsk');
const mockUseRequiredChannelAttributesToAsk = jest.mocked(useRequiredChannelAttributesToAsk);

type FormProps = {
    fields: Array<{id: string}>;
    onChange: (fieldId: string, value: string | string[] | undefined) => void;
};
jest.mock('components/channel_attributes/channel_attributes_form', () => (props: FormProps) => (
    <div>
        {props.fields.map((field) => (
            <button
                key={field.id}
                onClick={() => props.onChange(field.id, 'dialogValue')}
            >
                {`Fill ${field.id}`}
            </button>
        ))}
    </div>
));

jest.mock('./channel_members', () => () => <div>{'ChannelMembers'}</div>);

type MockAttributesProps = {
    onChange: (values: Record<string, string | null>) => void;
    onMissingRequiredChange?: (missing: Array<{fieldId: string; label: string; cleared: boolean}>) => void;
    onRequiredCheckFailedChange?: (failed: boolean) => void;
    restoring?: boolean;
};
jest.mock('./channel_attributes_settings', () => (props: MockAttributesProps) => (
    <>
        {props.restoring && <span>{'RestoringChannelAttributes'}</span>}
        <button onClick={() => props.onChange({field1: 'value1'})}>{'EditChannelAttribute'}</button>
        <button
            onClick={() => {
                props.onChange({field1: null});
                props.onMissingRequiredChange?.([{fieldId: 'field1', label: 'Program', cleared: true}]);
            }}
        >
            {'ClearRequiredAttribute'}
        </button>
        <button
            onClick={() => {
                props.onChange({field2: 'value2'});
                props.onMissingRequiredChange?.([{fieldId: 'field1', label: 'Program', cleared: false}]);
            }}
        >
            {'EditWithRequiredNeverSet'}
        </button>
        <button
            onClick={() => {
                props.onChange({field1: 'value1'});
                props.onMissingRequiredChange?.([]);
            }}
        >
            {'FillRequiredAttribute'}
        </button>
        <button onClick={() => props.onRequiredCheckFailedChange?.(true)}>{'FailRequiredCheck'}</button>
    </>
));

const mockChannelLevelAccessRules = jest.fn();
jest.mock('./channel_level_access_rules', () => {
    const reactLib = require('react');
    return (props: any) => {
        mockChannelLevelAccessRules(props);
        return reactLib.createElement('div', {'data-testid': 'channel-level-access-rules'});
    };
});

describe('admin_console/team_channel_settings/channel/ChannelDetails', () => {
    beforeEach(() => {
        mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [], cannotSet: [], createOnly: [], enabled: false, loading: false});
    });

    const groups: Group[] = [{
        id: '123',
        name: 'name',
        display_name: 'DN',
        description: 'descript',
        source: 'A',
        remote_id: 'id',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        has_syncables: false,
        member_count: 3,
        scheme_admin: false,
        allow_reference: false,
    }];
    const allGroups = {
        123: groups[0],
    };
    const testChannel: Channel & {team_name: string} = {
        id: '123',
        team_name: 'team',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        team_id: 'id_123',
        type: 'O',
        display_name: 'name',
        name: 'DN',
        header: 'header',
        purpose: 'purpose',
        last_post_at: 0,
        last_root_post_at: 0,
        creator_id: 'id',
        scheme_id: 'id',
        group_constrained: false,
    };
    const team = TestHelper.getTeamMock({
        display_name: 'test',
    });
    const teamScheme: Scheme = {
        id: 'asdf',
        name: 'asdf',
        description: 'asdf',
        display_name: 'asdf',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        scope: 'team',
        default_team_admin_role: 'asdf',
        default_team_user_role: 'asdf',
        default_team_guest_role: 'asdf',
        default_channel_admin_role: 'asdf',
        default_channel_user_role: 'asdf',
        default_channel_guest_role: 'asdf',
        default_playbook_admin_role: 'asdf',
        default_playbook_member_role: 'asdf',
        default_run_member_role: 'asdf',
    };

    const actions = {
        getChannel: jest.fn().mockResolvedValue([]),
        getTeam: jest.fn().mockResolvedValue([]),
        linkGroupSyncable: jest.fn(),
        conver: jest.fn(),
        patchChannel: jest.fn(),
        setNavigationBlocked: jest.fn(),
        unlinkGroupSyncable: jest.fn(),
        getGroups: jest.fn().mockResolvedValue([]),
        membersMinusGroupMembers: jest.fn(),
        updateChannelPrivacy: jest.fn(),
        patchGroupSyncable: jest.fn(),
        getChannelModerations: jest.fn().mockResolvedValue([]),
        patchChannelModerations: jest.fn(),
        loadScheme: jest.fn(),
        addChannelMember: jest.fn(),
        removeChannelMember: jest.fn(),
        updateChannelMemberSchemeRoles: jest.fn(),
        deleteChannel: jest.fn(),
        unarchiveChannel: jest.fn(),
        getAccessControlPolicy: jest.fn().mockResolvedValue({data: null}),
        deleteAccessControlPolicy: jest.fn(),
        assignChannelToAccessControlPolicy: jest.fn(),
        unassignChannelsFromAccessControlPolicy: jest.fn(),
        searchPolicies: jest.fn(),

        // Channel-level access rules actions
        getAccessControlFields: jest.fn().mockResolvedValue({data: []}),
        getVisualAST: jest.fn().mockResolvedValue({data: {}}),
        saveChannelAccessPolicy: jest.fn().mockResolvedValue({data: {}}),
        validateChannelExpression: jest.fn().mockResolvedValue({data: {}}),
        createAccessControlSyncJob: jest.fn().mockResolvedValue({data: {}}),
        updateAccessControlPoliciesActive: jest.fn().mockResolvedValue({data: {}}),
        searchUsersForExpression: jest.fn().mockResolvedValue({data: {users: [], total: 0}}),
        getChannelMembers: jest.fn().mockResolvedValue({data: []}),
        getProfilesByIds: jest.fn().mockResolvedValue({data: []}),
        patchChannelAttributeValues: jest.fn().mockResolvedValue({data: []}),
    };

    test('excludes session attributes from the channel-level access rules editor', async () => {
        mockChannelLevelAccessRules.mockClear();

        const getAccessControlFields = jest.fn().mockResolvedValue({
            data: [
                {id: 'u1', name: 'department', group_id: 'cpa9q4w7m2x5c8v1b6n3k0jr5h', object_type: 'user', attrs: {managed: 'admin'}},
                {id: 's1', name: 'network_name', group_id: 'nkpkzni6yjrjt8uktpbwkagoth', object_type: 'session', target_type: 'system', attrs: {}},
            ],
        });

        const enforcedChannel = {...testChannel, policy_enforced: true};

        renderWithContext(
            <ChannelDetails
                teamScheme={teamScheme}
                groups={groups}
                team={team}
                totalGroups={groups.length}
                actions={{...actions, getAccessControlFields}}
                channel={enforcedChannel}
                channelID={enforcedChannel.id}
                allGroups={allGroups}
                channelPermissions={[]}
                guestAccountsEnabled={true}
                channelModerationEnabled={true}
                channelGroupsEnabled={false}
                abacSupported={true}
                isDisabled={false}
            />,
        );

        await waitFor(() => {
            const calls = mockChannelLevelAccessRules.mock.calls;
            const lastCall = calls[calls.length - 1][0];
            expect(lastCall.userAttributes.map((attr: {name: string}) => attr.name)).toContain('department');
        });

        const calls = mockChannelLevelAccessRules.mock.calls;
        const lastCall = calls[calls.length - 1][0];
        expect(lastCall.userAttributes.map((attr: {name: string}) => attr.name)).not.toContain('network_name');
    });

    test('stops the save at a failed attribute patch so later steps cannot replace its error', async () => {
        const patchChannelAttributeValues = jest.fn().mockResolvedValue({error: {message: 'attribute save failed'}});
        const patchChannel = jest.fn().mockResolvedValue({error: {message: 'channel patch failed'}});
        const setNavigationBlocked = jest.fn();

        renderWithContext(
            <ChannelDetails
                teamScheme={teamScheme}
                groups={groups}
                team={team}
                totalGroups={groups.length}
                actions={{...actions, patchChannelAttributeValues, patchChannel, setNavigationBlocked}}
                channel={testChannel}
                channelID={testChannel.id}
                allGroups={allGroups}
                channelPermissions={[]}
                guestAccountsEnabled={true}
                channelModerationEnabled={false}
                channelGroupsEnabled={false}
                abacSupported={false}
                channelAttributesEnabled={true}
                isDisabled={false}
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
        await userEvent.click(screen.getByTestId('saveSetting'));

        await waitFor(() => expect(screen.getByText('attribute save failed')).toBeInTheDocument());
        expect(patchChannelAttributeValues).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]);
        expect(patchChannel).not.toHaveBeenCalled();
        expect(setNavigationBlocked).toHaveBeenLastCalledWith(true);
    });

    describe('required channel attributes', () => {
        const renderDetails = (channel: Channel & {team_name: string}, overrides: Partial<typeof actions> = {}, requiredEnabled = true) => {
            const patchChannelAttributeValues = jest.fn().mockResolvedValue({data: []});
            const unarchiveChannel = jest.fn().mockResolvedValue({data: true});
            const patchChannel = jest.fn().mockResolvedValue({data: {}});
            const deleteAccessControlPolicy = jest.fn().mockResolvedValue({data: {}});
            renderWithContext(
                <ChannelDetails
                    teamScheme={teamScheme}
                    groups={groups}
                    team={team}
                    totalGroups={groups.length}
                    actions={{...actions, patchChannelAttributeValues, unarchiveChannel, patchChannel, deleteAccessControlPolicy, ...overrides}}
                    channel={channel}
                    channelID={channel.id}
                    allGroups={allGroups}
                    channelPermissions={[]}
                    guestAccountsEnabled={true}
                    channelModerationEnabled={false}
                    channelGroupsEnabled={false}
                    abacSupported={false}
                    channelAttributesEnabled={true}
                    channelAttributesRequiredEnabled={requiredEnabled}
                    isDisabled={false}
                />,
            );
            return {patchChannelAttributeValues, unarchiveChannel, patchChannel};
        };

        const missingMessage = 'Set a value for Program before saving. This attribute is required.';

        test('holds back Save while a cleared required attribute is empty', async () => {
            const {patchChannelAttributeValues} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'ClearRequiredAttribute'}));

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(screen.getByText(missingMessage)).toBeInTheDocument();
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
        });

        test('holds back other edits on an active channel that never had the required value', async () => {
            const {patchChannelAttributeValues} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'EditWithRequiredNeverSet'}));

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(screen.getByText(missingMessage)).toBeInTheDocument();
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
        });

        test('releases Save and the message once the required attribute is filled in', async () => {
            const {patchChannelAttributeValues} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'ClearRequiredAttribute'}));
            expect(screen.getByTestId('saveSetting')).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'FillRequiredAttribute'}));
            expect(screen.getByTestId('saveSetting')).toBeEnabled();
            expect(screen.queryByText(/before saving/)).not.toBeInTheDocument();

            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(patchChannelAttributeValues).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]));
        });

        test('holds back unarchive until the required attribute is filled in', async () => {
            const {patchChannelAttributeValues, unarchiveChannel} = renderDetails({...testChannel, delete_at: 1});

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'EditWithRequiredNeverSet'}));

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(screen.getByText(missingMessage)).toBeInTheDocument();
            expect(unarchiveChannel).not.toHaveBeenCalled();

            await userEvent.click(screen.getByRole('button', {name: 'FillRequiredAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(unarchiveChannel).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]));

            // The values went with the restore, so they are not written a second time.
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
        });

        test('checks the attributes as a restore fills them while unarchiving, and sends the values with it', async () => {
            const {unarchiveChannel} = renderDetails({...testChannel, delete_at: 1});

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            expect(screen.getByText('RestoringChannelAttributes')).toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(unarchiveChannel).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]));
        });

        test.each([
            ['an active channel', 0, true],
            ['an unarchive while required attributes are off', 1, false],
        ])('checks the attributes as an ordinary write on %s', async (_, deleteAt, requiredEnabled) => {
            renderDetails({...testChannel, delete_at: deleteAt}, {}, requiredEnabled);
            if (deleteAt) {
                await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            }

            expect(screen.getByRole('button', {name: 'EditChannelAttribute'})).toBeInTheDocument();
            expect(screen.queryByText('RestoringChannelAttributes')).not.toBeInTheDocument();
        });

        test('keeps the page\'s values and the error when the restore with values fails', async () => {
            const unarchiveChannel = jest.fn().mockResolvedValue({error: {message: 'restore refused'}});
            const {patchChannelAttributeValues} = renderDetails({...testChannel, delete_at: 1}, {unarchiveChannel});

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'EditWithRequiredNeverSet'}));
            await userEvent.click(screen.getByRole('button', {name: 'FillRequiredAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(screen.getByText('restore refused')).toBeInTheDocument());
            expect(unarchiveChannel).toHaveBeenCalledTimes(1);
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
            expect(screen.getByTestId('saveSetting')).toBeEnabled();
        });

        test('retries the restore with the values after it failed', async () => {
            const unarchiveChannel = jest.fn().
                mockResolvedValueOnce({error: {message: 'restore refused'}}).
                mockResolvedValueOnce({data: true});
            const {patchChannelAttributeValues} = renderDetails({...testChannel, delete_at: 1}, {unarchiveChannel});

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'EditWithRequiredNeverSet'}));
            await userEvent.click(screen.getByRole('button', {name: 'FillRequiredAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(screen.getByText('restore refused')).toBeInTheDocument());

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(unarchiveChannel).toHaveBeenCalledTimes(2));
            expect(unarchiveChannel).toHaveBeenLastCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]);
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
        });

        test('restores without values and patches them after while required attributes are off', async () => {
            const {patchChannelAttributeValues, unarchiveChannel} = renderDetails({...testChannel, delete_at: 1}, {}, false);

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(patchChannelAttributeValues).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]));
            expect(unarchiveChannel).toHaveBeenCalledWith(testChannel.id);
        });

        test('holds back unarchive while the required-value check has failed', async () => {
            const {unarchiveChannel} = renderDetails({...testChannel, delete_at: 1});

            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'FailRequiredCheck'}));

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(unarchiveChannel).not.toHaveBeenCalled();
        });

        test('a failed required-value check does not hold back edits on an active channel', async () => {
            const {patchChannelAttributeValues} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'FailRequiredCheck'}));
            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));

            expect(screen.getByTestId('saveSetting')).toBeEnabled();
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(patchChannelAttributeValues).toHaveBeenCalled());
        });

        test('archiving then unarchiving before saving drops the attribute edits the section no longer shows', async () => {
            const {patchChannelAttributeValues, patchChannel} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByRole('button', {name: 'Unarchive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(patchChannel).toHaveBeenCalled());
            expect(patchChannelAttributeValues).not.toHaveBeenCalled();
        });

        test('keeps a save error visible next to the required-attributes message', async () => {
            renderDetails(testChannel, {patchChannelAttributeValues: jest.fn().mockResolvedValue({error: {message: 'attribute save failed'}})});

            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(screen.getByText('attribute save failed')).toBeInTheDocument());

            await userEvent.click(screen.getByRole('button', {name: 'ClearRequiredAttribute'}));

            expect(screen.getByText('attribute save failed')).toBeInTheDocument();
            expect(screen.getByText(missingMessage)).toBeInTheDocument();
        });
    });

    describe('converting to private with required channel attributes', () => {
        const dialogIntro = 'This channel has no value for these required attributes:';

        const renderDetails = (channel: Channel & {team_name: string} = testChannel) => {
            const updateChannelPrivacy = jest.fn().mockResolvedValue({data: {}});
            const patchChannelAttributeValues = jest.fn().mockResolvedValue({data: []});
            const patchChannel = jest.fn().mockResolvedValue({data: {}});
            const deleteChannel = jest.fn().mockResolvedValue({data: true});
            renderWithContext(
                <ChannelDetails
                    teamScheme={teamScheme}
                    groups={groups}
                    team={team}
                    totalGroups={groups.length}
                    actions={{...actions, updateChannelPrivacy, patchChannelAttributeValues, patchChannel, deleteChannel, deleteAccessControlPolicy: jest.fn().mockResolvedValue({data: {}})}}
                    channel={channel}
                    channelID={channel.id}
                    allGroups={allGroups}
                    channelPermissions={[]}
                    guestAccountsEnabled={true}
                    channelModerationEnabled={false}
                    channelGroupsEnabled={false}
                    abacSupported={false}
                    channelAttributesEnabled={true}
                    channelAttributesRequiredEnabled={true}
                    isDisabled={false}
                />,
            );
            return {updateChannelPrivacy, patchChannelAttributeValues, deleteChannel};
        };

        const field = (id: string) => ({
            id,
            group_id: 'group1',
            name: id,
            type: 'select' as const,
            target_id: '',
            target_type: 'system',
            object_type: 'channel',
            attrs: {required: true, options: [{id: 'o1', name: 'One'}]},
            create_at: 0,
            update_at: 0,
            delete_at: 0,
            created_by: '',
            updated_by: '',
        });

        const startConversion = async () => {
            await userEvent.click(screen.getByRole('button', {name: /private/i}));
            await userEvent.click(screen.getByTestId('saveSetting'));
        };

        beforeEach(() => {
            mockUseRequiredChannelAttributesToAsk.mockReset();
        });

        test('keeps the privacy call and dialog as they are when nothing is missing', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy} = renderDetails();

            await startConversion();
            expect(screen.queryByText(dialogIntro)).not.toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));

            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P'));
        });

        test('counts the page\'s pending attribute edits as filled and saves them only once', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [field('field1')], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy, patchChannelAttributeValues} = renderDetails();

            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await startConversion();

            expect(screen.queryByText(dialogIntro)).not.toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));

            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P'));
            expect(patchChannelAttributeValues).toHaveBeenCalledTimes(1);
            expect(patchChannelAttributeValues).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]);
        });

        test('asks for the attributes the page has no edit for and sends them with the privacy call', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [field('field1'), field('field2')], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy, patchChannelAttributeValues} = renderDetails();

            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            await startConversion();

            expect(screen.getByText(dialogIntro)).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Fill field1'})).not.toBeInTheDocument();
            const confirm = screen.getByRole('button', {name: 'Yes, convert to private channel'});
            expect(confirm).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Fill field2'}));
            await userEvent.click(confirm);

            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P', [{field_id: 'field2', value: 'dialogValue'}]));
            expect(patchChannelAttributeValues).toHaveBeenCalledWith(testChannel.id, [{field_id: 'field1', value: 'value1'}]);
        });

        test('asks again after a refused conversion, without resending the earlier values', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [field('field2')], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy} = renderDetails();
            updateChannelPrivacy.mockResolvedValueOnce({error: {message: 'conversion refused'}});

            await startConversion();
            await userEvent.click(screen.getByRole('button', {name: 'Fill field2'}));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await waitFor(() => expect(screen.getByText('conversion refused')).toBeInTheDocument());

            // The conversion is still pending and the error still shown when the
            // admin changes something else and saves again.
            await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
            await userEvent.click(screen.getByRole('button', {name: 'EditChannelAttribute'}));
            expect(screen.getByText('conversion refused')).toBeInTheDocument();
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByText(dialogIntro)).toBeInTheDocument();
            const confirm = screen.getByRole('button', {name: 'Yes, convert to private channel'});
            expect(confirm).toBeDisabled();

            await userEvent.click(screen.getByRole('button', {name: 'Fill field2'}));
            await userEvent.click(confirm);

            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledTimes(2));
            expect(updateChannelPrivacy).toHaveBeenLastCalledWith(testChannel.id, 'P', [{field_id: 'field2', value: 'dialogValue'}]);
        });

        test('does not ask for required attributes when an archived channel becomes private', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [field('field1')], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy} = renderDetails({...testChannel, delete_at: 1});

            await startConversion();

            expect(screen.queryByText(dialogIntro)).not.toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P'));
        });

        test('asks for required attributes before a conversion saved together with archiving', async () => {
            mockUseRequiredChannelAttributesToAsk.mockReturnValue({fields: [field('field2')], cannotSet: [], createOnly: [], enabled: true, loading: false});
            const {updateChannelPrivacy, deleteChannel} = renderDetails();

            await userEvent.click(screen.getByRole('button', {name: /private/i}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(screen.getByText(dialogIntro)).toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Fill field2'}));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            expect(updateChannelPrivacy).not.toHaveBeenCalled();

            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));

            await waitFor(() => expect(deleteChannel).toHaveBeenCalledWith(testChannel.id));
            expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P', [{field_id: 'field2', value: 'dialogValue'}]);
            expect(updateChannelPrivacy.mock.invocationCallOrder[0]).toBeLessThan(deleteChannel.mock.invocationCallOrder[0]);
        });
    });

    describe('archived channels', () => {
        const renderDetails = (channel: Channel & {team_name: string}, overrides: Partial<typeof actions> = {}) => {
            let rerender: (ui: React.ReactElement) => void = () => {};
            const mocks = {

                // Like the real action, a successful change updates the channel the page is given.
                updateChannelPrivacy: jest.fn(async (channelId: string, privacy: string) => {
                    rerender(details({...channel, type: privacy as Channel['type']}));
                    return {data: {}};
                }),
                deleteChannel: jest.fn().mockResolvedValue({data: true}),
                unarchiveChannel: jest.fn().mockResolvedValue({data: true}),
                patchChannel: jest.fn().mockResolvedValue({data: {}}),
                ...overrides,
            };
            const details = (current: Channel & {team_name: string}) => (
                <ChannelDetails
                    teamScheme={teamScheme}
                    groups={groups}
                    team={team}
                    totalGroups={groups.length}
                    actions={{...actions, ...mocks}}
                    channel={current}
                    channelID={current.id}
                    allGroups={allGroups}
                    channelPermissions={[]}
                    guestAccountsEnabled={true}
                    channelModerationEnabled={false}
                    channelGroupsEnabled={false}
                    abacSupported={false}
                    isDisabled={false}
                />
            );
            ({rerender} = renderWithContext(details(channel)));
            return mocks;
        };

        test('changes the privacy of an archived channel without unarchiving it', async () => {
            const {updateChannelPrivacy, deleteChannel, unarchiveChannel, patchChannel} = renderDetails({...testChannel, delete_at: 1});

            expect(screen.getByRole('button', {name: 'Unarchive Channel'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Private'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));

            await waitFor(() => expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P'));
            expect(unarchiveChannel).not.toHaveBeenCalled();
            expect(deleteChannel).not.toHaveBeenCalled();
            expect(patchChannel).not.toHaveBeenCalled();
        });

        test('applies a privacy change saved together with archiving, before archiving', async () => {
            const {updateChannelPrivacy, deleteChannel} = renderDetails(testChannel);

            await userEvent.click(screen.getByRole('button', {name: 'Private'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));

            await waitFor(() => expect(deleteChannel).toHaveBeenCalledWith(testChannel.id));
            expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'P');
            expect(updateChannelPrivacy.mock.invocationCallOrder[0]).toBeLessThan(deleteChannel.mock.invocationCallOrder[0]);
        });

        test('warns that a private channel becomes public before archiving it', async () => {
            const {updateChannelPrivacy, deleteChannel} = renderDetails({...testChannel, type: 'P'});

            await userEvent.click(screen.getByRole('button', {name: 'Public'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(screen.queryByRole('button', {name: 'Save and Archive Channel'})).not.toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to public channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));

            await waitFor(() => expect(deleteChannel).toHaveBeenCalledWith(testChannel.id));
            expect(updateChannelPrivacy).toHaveBeenCalledWith(testChannel.id, 'O');
        });

        test('shows no channel management on an archived group-synced channel', () => {
            renderDetails({...testChannel, type: 'P', group_constrained: true, delete_at: 1});

            expect(screen.getByRole('button', {name: 'Unarchive Channel'})).toBeInTheDocument();
            expect(screen.queryByText('Channel Management')).not.toBeInTheDocument();
        });

        test('does not archive when the privacy change saved with it fails', async () => {
            const {deleteChannel} = renderDetails(testChannel, {updateChannelPrivacy: jest.fn().mockResolvedValue({error: {message: 'conversion refused'}})});

            await userEvent.click(screen.getByRole('button', {name: 'Private'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));

            expect(await screen.findByText('conversion refused')).toBeInTheDocument();
            expect(deleteChannel).not.toHaveBeenCalled();
        });

        test('does not repeat an applied privacy change when retrying a failed archive', async () => {
            const deleteChannel = jest.fn().
                mockResolvedValueOnce({error: {message: 'archive failed'}}).
                mockResolvedValueOnce({data: true});
            const {updateChannelPrivacy} = renderDetails(testChannel, {deleteChannel});

            await userEvent.click(screen.getByRole('button', {name: 'Private'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));
            expect(await screen.findByText('archive failed')).toBeInTheDocument();

            await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Save and Archive Channel'}));

            await waitFor(() => expect(deleteChannel).toHaveBeenCalledTimes(2));
            expect(updateChannelPrivacy).toHaveBeenCalledTimes(1);
        });

        test('keeps a privacy change made while the archive is saving', async () => {
            let failArchive: (result: ActionResult) => void = () => {};
            const deleteChannel = jest.fn().
                mockReturnValueOnce(new Promise((resolve) => {
                    failArchive = resolve;
                })).
                mockResolvedValueOnce({data: true});
            const {updateChannelPrivacy} = renderDetails(testChannel, {deleteChannel});

            await userEvent.click(screen.getByRole('button', {name: 'Private'}));
            await userEvent.click(screen.getByRole('button', {name: 'Archive Channel'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to private channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));
            await waitFor(() => expect(deleteChannel).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

            await userEvent.click(screen.getByRole('button', {name: 'Public'}));
            failArchive({error: {message: 'archive failed'}});
            expect(await screen.findByText('archive failed')).toBeInTheDocument();

            await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
            await userEvent.click(screen.getByTestId('saveSetting'));
            await userEvent.click(screen.getByRole('button', {name: 'Yes, convert to public channel'}));
            await userEvent.click(await screen.findByRole('button', {name: 'Save and Archive Channel'}));

            await waitFor(() => expect(deleteChannel).toHaveBeenCalledTimes(2));
            expect(updateChannelPrivacy).toHaveBeenCalledTimes(2);
            expect(updateChannelPrivacy).toHaveBeenLastCalledWith(testChannel.id, 'O');
            expect(updateChannelPrivacy.mock.invocationCallOrder[1]).toBeLessThan(deleteChannel.mock.invocationCallOrder[1]);
        });
    });
});
