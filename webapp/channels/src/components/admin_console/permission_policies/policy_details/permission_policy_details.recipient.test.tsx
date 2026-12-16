// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import PermissionPolicyDetails from './permission_policy_details';
import {baseProps, lastTableProps, mockCreatePolicy, mockFetchPolicy, setUpPolicyDetailsMocks} from './test_utils';

jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: jest.fn()}),
}));

jest.mock('hooks/useEnabledSessionAttributeFields', () => ({
    useEnabledSessionAttributeFields: jest.fn(() => []),
}));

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

const RECIPIENT = 'user.attributes.teams == context.other_user.attributes.teams';
const CHANNEL = 'user.attributes.teams == resource.attributes.teams';

const flagsOn = {
    entities: {
        general: {
            config: {
                FeatureFlagPermissionPolicies: 'true',
                FeatureFlagChannelPermissionActions: 'true',
            },
        },
    },
};

const render = (expression: string, actions: string[], state = flagsOn) => {
    mockFetchPolicy.mockResolvedValue({
        data: {id: 'policy1', name: 'Policy 1', type: 'permission', roles: ['system_user'], rules: [{actions, expression}]},
    });
    return renderWithContext(<PermissionPolicyDetails {...baseProps}/>, state);
};

describe('PermissionPolicyDetails — recipient rules', () => {
    let checkExpressionSpy: jest.SpyInstance;

    beforeEach(() => {
        checkExpressionSpy = setUpPolicyDetailsMocks();
        mockCreatePolicy.mockResolvedValue({data: {id: 'policy1'}});
    });

    afterEach(() => {
        checkExpressionSpy.mockRestore();
        jest.clearAllMocks();
    });

    test('a direct and group message policy offers the recipient and rules out channel attributes', async () => {
        render(RECIPIENT, ['dm_gm_write_access']);
        await screen.findByTestId('table-editor');

        await waitFor(() => expect(lastTableProps().enableRecipientAttributes).toBe(true));
        expect(lastTableProps().recipientUnavailableReason).toBeUndefined();
        expect(lastTableProps().channelAttributesUnavailableReason).toBe('Channel attributes don\'t apply to direct and group message permissions');
        expect(screen.getByText('Recipient rules check everyone in the conversation')).toBeInTheDocument();
    });

    test('a channel permission rules out the recipient', async () => {
        render('user.attributes.teams == "a"', ['download_file_attachment']);
        await screen.findByTestId('table-editor');

        await waitFor(() => expect(lastTableProps().recipientUnavailableReason).toBe('Recipient attributes only work with the direct and group message permissions'));
        expect(lastTableProps().channelAttributesUnavailableReason).toBeUndefined();
    });

    test('recipient rules list the other permissions as not available', async () => {
        render(RECIPIENT, ['dm_gm_start']);
        await screen.findByText('Add permission');
        await userEvent.click(document.getElementById('pp-add-permission-btn')!);

        expect(document.getElementById('pp-add-permission-dm_gm_read_access')).toBeInTheDocument();
        expect(document.getElementById('pp-add-permission-download_file_attachment')).not.toBeInTheDocument();
        expect(screen.getByText('Not available (6)')).toBeInTheDocument();
    });

    test('channel attribute rules list the direct and group message permissions as not available', async () => {
        render(CHANNEL, ['download_file_attachment']);
        await screen.findByText('Add permission');
        await userEvent.click(document.getElementById('pp-add-permission-btn')!);

        expect(document.getElementById('pp-add-permission-dm_gm_start')).not.toBeInTheDocument();
        expect(screen.getByText('Not available (3)')).toBeInTheDocument();
    });

    test('recipient rules with a channel permission block saving', async () => {
        render(RECIPIENT, ['dm_gm_write_access', 'download_file_attachment']);
        expect(await screen.findByText('This policy can\'t be saved')).toBeInTheDocument();
        expect(screen.getByText(/Remove Download Files, or the recipient attributes/)).toBeInTheDocument();

        await act(() => lastTableProps().onChange(RECIPIENT));
        await userEvent.click(screen.getByText('Save'));

        await waitFor(() => expect(screen.getAllByText(/Remove Download Files, or the recipient attributes/).length).toBeGreaterThan(1));
        expect(mockCreatePolicy).not.toHaveBeenCalled();
    });

    test('mixing recipient and channel attributes blocks saving', async () => {
        render(`${RECIPIENT} && ${CHANNEL}`, ['dm_gm_write_access']);
        expect(await screen.findByText(/use both recipient attributes and channel attributes/)).toBeInTheDocument();

        await act(() => lastTableProps().onChange(`${RECIPIENT} && ${CHANNEL}`));
        await userEvent.click(screen.getByText('Save'));

        await waitFor(() => expect(screen.getAllByText(/use both recipient attributes and channel attributes/).length).toBeGreaterThan(1));
        expect(mockCreatePolicy).not.toHaveBeenCalled();
    });

    test('with the flag off the recipient isn\'t offered', async () => {
        render('user.attributes.teams == "a"', ['download_file_attachment'], {entities: {general: {config: {FeatureFlagPermissionPolicies: 'true'}}}} as typeof flagsOn);
        await screen.findByTestId('table-editor');
        await waitFor(() => expect(lastTableProps().enableRecipientAttributes).toBe(false));
    });
});
