// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import userEvent from '@testing-library/user-event';
import React from 'react';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import AIActionsMenu from './ai_actions_menu';
import {RewriteAction} from './rewrite_action';
import type {RewriteMenuProps} from './rewrite_menu';

// These tests use the real menu, not a mock, because what they check is whether
// the menu actually closes.
function getRewriteMenuProps(openMenu: RewriteMenuProps['openMenu']): RewriteMenuProps {
    return {
        isProcessing: false,
        isMenuOpen: false,
        setIsMenuOpen: jest.fn(),
        draftMessage: 'Test message',
        prompt: '',
        setPrompt: jest.fn(),
        selectedAgentId: 'agent1',
        setSelectedAgentId: jest.fn(),
        agents: [],
        originalMessage: '',
        lastAction: RewriteAction.CUSTOM,
        onMenuAction: jest.fn(() => () => {}),
        onCustomPromptKeyDown: jest.fn(),
        onCancelProcessing: jest.fn(),
        onUndoMessage: jest.fn(),
        onRegenerateMessage: jest.fn(),
        customPromptRef: React.createRef<HTMLInputElement>(),
        openMenu,
    };
}

const state = {
    entities: {
        general: {config: {}},
        preferences: {myPreferences: {}},
        users: {currentUserId: 'user1'},
    },
    plugins: {
        components: {
            AIActionMenuItem: [],
        },
    },
} as any;

describe('AIActionsMenu rewrite', () => {
    test('closes the AI Actions menu when Rewrite is chosen, then opens the rewrite menu', async () => {
        const openMenu = jest.fn();

        renderWithContext(
            <AIActionsMenu
                draft={{
                    message: 'Test message',
                    fileInfos: [],
                    uploadsInProgress: [],
                    createAt: 0,
                    updateAt: 0,
                    channelId: 'channel1',
                    rootId: '',
                    metadata: {},
                }}
                getSelectedText={jest.fn(() => ({start: 0, end: 0}))}
                updateText={jest.fn()}
                channelId='channel1'
                isRHS={false}
                aiRewriteEnabled={true}
                rewriteMenuProps={getRewriteMenuProps(openMenu)}
            />,
            state,
        );

        await userEvent.click(screen.getByRole('button', {name: 'AI Actions'}));
        await userEvent.click(await screen.findByRole('menuitem', {name: 'Rewrite'}));

        await waitFor(() => {
            expect(screen.queryByRole('menu', {name: 'AI Actions'})).not.toBeInTheDocument();
            expect(openMenu).toHaveBeenCalledTimes(1);
        });
    });
});
