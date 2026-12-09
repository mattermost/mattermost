// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import * as modalActions from 'actions/views/modals';
import * as rhsActions from 'actions/views/rhs';
import {clearLoggedChannelMembersModalOverrideErrors, getChannelMembersModalOverride} from 'selectors/channel_members_modal_override';

import AddChannelMembers from 'components/channel_header_menu/menu_items/add_channel_members';
import OpenMembersRHS from 'components/channel_header_menu/menu_items/open_members_rhs';
import {WithTestMenuContext} from 'components/menu/menu_context_test';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';
import type {ChannelMembersModalOverrideProps, ChannelMembersModalOverrideRegistration} from 'types/store/plugins';

const BoardShareModal = ({onExited}: ChannelMembersModalOverrideProps) => (
    <div data-testid='board-share-modal'>
        <button onClick={onExited}>{'Close'}</button>
    </div>
);

// Boards channels have type 'O' or 'P'; the plugin identifies its channels via a matcher, not channel.type.
const boardChannel = TestHelper.getChannelMock({id: 'board-channel-id'});
const normalChannel = TestHelper.getChannelMock({id: 'normal-channel-id'});

// Matcher that approximates a boards-plugin matcher using a channel id allowlist
const boardMatcher = (_: GlobalState, channel: typeof boardChannel) => channel.id === boardChannel.id;

const boardOverrideRegistration: ChannelMembersModalOverrideRegistration = {
    id: 'override-1',
    pluginId: 'com.mattermost.boards',
    matcher: boardMatcher,
    component: BoardShareModal,
};

function makeStateWithOverride(overrides: ChannelMembersModalOverrideRegistration[]): DeepPartial<GlobalState> {
    return {
        plugins: {
            components: {
                ChannelMembersModalOverride: overrides,
            },
        },
    } as unknown as DeepPartial<GlobalState>;
}

describe('getChannelMembersModalOverride selector', () => {
    beforeEach(() => {
        clearLoggedChannelMembersModalOverrideErrors();
    });

    it('returns undefined when no overrides are registered', () => {
        const state = {plugins: {components: {ChannelMembersModalOverride: []}}} as unknown as GlobalState;
        expect(getChannelMembersModalOverride(state, boardChannel)).toBeUndefined();
    });

    it('returns the registration when matcher returns true', () => {
        const state = {plugins: {components: {ChannelMembersModalOverride: [boardOverrideRegistration]}}} as unknown as GlobalState;
        expect(getChannelMembersModalOverride(state, boardChannel)).toBe(boardOverrideRegistration);
    });

    it('returns undefined when no matcher matches the channel', () => {
        const state = {plugins: {components: {ChannelMembersModalOverride: [boardOverrideRegistration]}}} as unknown as GlobalState;
        expect(getChannelMembersModalOverride(state, normalChannel)).toBeUndefined();
    });

    it('returns the first matching registration when multiple plugins match', () => {
        const secondRegistration: ChannelMembersModalOverrideRegistration = {
            ...boardOverrideRegistration,
            id: 'override-2',
            pluginId: 'com.other.plugin',
        };
        const state = {
            plugins: {
                components: {
                    ChannelMembersModalOverride: [boardOverrideRegistration, secondRegistration],
                },
            },
        } as unknown as GlobalState;
        expect(getChannelMembersModalOverride(state, boardChannel)).toBe(boardOverrideRegistration);
    });

    it('returns undefined when the matcher throws', () => {
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
        const throwingRegistration: ChannelMembersModalOverrideRegistration = {
            ...boardOverrideRegistration,
            matcher: () => {
                throw new Error('boom');
            },
        };
        const state = {plugins: {components: {ChannelMembersModalOverride: [throwingRegistration]}}} as unknown as GlobalState;
        expect(getChannelMembersModalOverride(state, boardChannel)).toBeUndefined();
        consoleSpy.mockRestore();
    });
});

describe('AddChannelMembers with channel members modal override', () => {
    beforeEach(() => {
        jest.spyOn(modalActions, 'openModal');
    });

    afterEach(() => {
        jest.clearAllMocks();
    });

    it('opens the override modal when matcher returns true', async () => {
        renderWithContext(
            <WithTestMenuContext>
                <AddChannelMembers channel={boardChannel}/>
            </WithTestMenuContext>,
            makeStateWithOverride([boardOverrideRegistration]),
        );

        await userEvent.click(screen.getByText('Add Members'));

        expect(modalActions.openModal).toHaveBeenCalledTimes(1);
        expect(modalActions.openModal).toHaveBeenCalledWith(
            expect.objectContaining({
                modalId: ModalIdentifiers.CHANNEL_MEMBERS_MODAL_OVERRIDE,
                dialogType: BoardShareModal,
                dialogProps: {channel: boardChannel},
            }),
        );
    });

    it('opens the native ChannelInviteModal when no override matches', async () => {
        const ChannelInviteModal = require('components/channel_invite_modal').default;

        renderWithContext(
            <WithTestMenuContext>
                <AddChannelMembers channel={normalChannel}/>
            </WithTestMenuContext>,
            makeStateWithOverride([boardOverrideRegistration]),
        );

        await userEvent.click(screen.getByText('Add Members'));

        expect(modalActions.openModal).toHaveBeenCalledTimes(1);
        expect(modalActions.openModal).toHaveBeenCalledWith(
            expect.objectContaining({
                modalId: ModalIdentifiers.CHANNEL_INVITE,
                dialogType: ChannelInviteModal,
            }),
        );
    });
});

describe('OpenMembersRHS with channel members modal override', () => {
    beforeEach(() => {
        jest.spyOn(modalActions, 'openModal');
        jest.spyOn(rhsActions, 'showChannelMembers').mockReturnValue(() => Promise.resolve({data: true}));
    });

    afterEach(() => {
        jest.clearAllMocks();
    });

    it('opens the override modal instead of RHS when matcher returns true', async () => {
        renderWithContext(
            <WithTestMenuContext>
                <OpenMembersRHS
                    id='test-open-members'
                    channel={boardChannel}
                    text={<span>{'Members'}</span>}
                />
            </WithTestMenuContext>,
            makeStateWithOverride([boardOverrideRegistration]),
        );

        await userEvent.click(screen.getByText('Members'));

        expect(modalActions.openModal).toHaveBeenCalledTimes(1);
        expect(modalActions.openModal).toHaveBeenCalledWith(
            expect.objectContaining({
                modalId: ModalIdentifiers.CHANNEL_MEMBERS_MODAL_OVERRIDE,
                dialogType: BoardShareModal,
                dialogProps: {channel: boardChannel},
            }),
        );
        expect(rhsActions.showChannelMembers).not.toHaveBeenCalled();
    });

    it('opens the RHS when no override matches', async () => {
        renderWithContext(
            <WithTestMenuContext>
                <OpenMembersRHS
                    id='test-open-members'
                    channel={normalChannel}
                    text={<span>{'Members'}</span>}
                />
            </WithTestMenuContext>,
            makeStateWithOverride([boardOverrideRegistration]),
        );

        await userEvent.click(screen.getByText('Members'));

        expect(modalActions.openModal).not.toHaveBeenCalled();
        expect(rhsActions.showChannelMembers).toHaveBeenCalledTimes(1);
        expect(rhsActions.showChannelMembers).toHaveBeenCalledWith(normalChannel.id, false);
    });
});
