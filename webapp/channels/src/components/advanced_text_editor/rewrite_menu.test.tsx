// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Agent} from '@mattermost/types/agents';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import {RewriteAction} from './rewrite_action';
import type {RewriteMenuProps} from './rewrite_menu';
import {RewriteMenuPopover} from './rewrite_menu';

jest.mock('components/common/agents/agent_dropdown', () => ({
    __esModule: true,
    default: ({selectedBotId, onBotSelect, bots, disabled}: any) => (
        <div data-testid='agent-dropdown'>
            <select
                data-testid='agent-select'
                value={selectedBotId || ''}
                onChange={(e) => onBotSelect(e.target.value)}
                disabled={disabled}
            >
                {bots.map((bot: Agent) => (
                    <option
                        key={bot.id}
                        value={bot.id}
                    >
                        {bot.displayName}
                    </option>
                ))}
            </select>
        </div>
    ),
}));

jest.mock('components/widgets/inputs/input/input', () => {
    const ReactLocal = require('react');
    const ForwardRefComponent = ReactLocal.forwardRef(({placeholder, label, value, onChange, onKeyDown, disabled, inputPrefix}: any, ref: any) => (
        <div data-testid='prompt-input'>
            {inputPrefix}
            <input
                ref={ref}
                placeholder={placeholder}
                data-label={label}
                value={value}
                onChange={onChange}
                onKeyDown={onKeyDown}
                disabled={disabled}
                data-testid='prompt-input-field'
            />
        </div>
    ));
    return {
        __esModule: true,
        default: ForwardRefComponent,
    };
});

describe('RewriteMenuPopover', () => {
    let anchor: HTMLButtonElement;

    beforeEach(() => {
        anchor = document.createElement('button');
        document.body.appendChild(anchor);
    });

    afterEach(() => {
        anchor.remove();
    });

    const mockAgents: Agent[] = [
        {
            id: 'agent1',
            displayName: 'Agent 1',
            username: 'agent1',
            service_id: 'service1',
            service_type: 'openai',
        },
        {
            id: 'agent2',
            displayName: 'Agent 2',
            username: 'agent2',
            service_id: 'service2',
            service_type: 'anthropic',
        },
    ];

    const baseProps: RewriteMenuProps = {
        isProcessing: false,
        isMenuOpen: true,
        draftMessage: 'Test message',
        prompt: '',
        setPrompt: jest.fn(),
        selectedAgentId: 'agent1',
        setSelectedAgentId: jest.fn(),
        agents: mockAgents,
        originalMessage: '',
        lastAction: RewriteAction.CUSTOM,
        onMenuAction: jest.fn(() => () => {}),
        onCustomPromptKeyDown: jest.fn(),
        onCancelProcessing: jest.fn(),
        onUndoMessage: jest.fn(),
        onRegenerateMessage: jest.fn(),
        customPromptRef: React.createRef<HTMLInputElement>(),
        openMenu: jest.fn(),
    };

    const renderPopover = (overrides: Partial<RewriteMenuProps> = {}) =>
        renderWithContext(
            <RewriteMenuPopover
                {...baseProps}
                {...overrides}
                anchor={anchor}
                onClose={jest.fn()}
            />,
        );

    test('renders rewrite options, prompt input, and agent dropdown when open', () => {
        renderPopover();
        expect(screen.getByTestId('prompt-input')).toBeInTheDocument();
        expect(screen.getByTestId('agent-dropdown')).toBeInTheDocument();
        expect(screen.getByText('Shorten')).toBeInTheDocument();
        expect(screen.getByText('Fix spelling and grammar')).toBeInTheDocument();
    });

    test('hides agent dropdown when no agents and hides menu items when draft is empty', () => {
        renderPopover({agents: [], draftMessage: ''});
        expect(screen.queryByTestId('agent-dropdown')).not.toBeInTheDocument();
        expect(screen.queryByText('Shorten')).not.toBeInTheDocument();
    });

    test('shows Drafting for empty draft and Rewriting for existing draft while processing', async () => {
        const onCancelProcessing = jest.fn();
        const {rerender} = renderPopover({isProcessing: true, draftMessage: '', onCancelProcessing});
        expect(screen.getByText('Drafting')).toBeInTheDocument();
        expect(screen.queryByText('Rewriting')).not.toBeInTheDocument();
        expect(screen.queryByTestId('prompt-input')).not.toBeInTheDocument();
        expect(screen.queryByTestId('agent-dropdown')).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Stop generating'));
        expect(onCancelProcessing).toHaveBeenCalledTimes(1);

        rerender(
            <RewriteMenuPopover
                {...baseProps}
                isProcessing={true}
                draftMessage='Hello'
                anchor={anchor}
                onClose={jest.fn()}
            />,
        );
        expect(screen.getByText('Rewriting')).toBeInTheDocument();
    });

    test('renders discard and regenerate footer when originalMessage exists and not processing', async () => {
        const onUndoMessage = jest.fn();
        const onRegenerateMessage = jest.fn();
        renderPopover({
            originalMessage: 'Original message',
            lastAction: RewriteAction.SHORTEN,
            onUndoMessage,
            onRegenerateMessage,
        });

        await userEvent.click(screen.getByText('Discard'));
        expect(onUndoMessage).toHaveBeenCalledTimes(1);
        await userEvent.click(screen.getByText('Regenerate'));
        expect(onRegenerateMessage).toHaveBeenCalledTimes(1);
    });

    test('shows placeholder text based on draft and originalMessage state', () => {
        const {rerender} = renderPopover({draftMessage: 'Test message'});
        expect(screen.getByTestId('prompt-input-field')).toHaveAttribute('placeholder', 'Ask AI to edit message...');

        rerender(
            <RewriteMenuPopover
                {...baseProps}
                draftMessage=''
                anchor={anchor}
                onClose={jest.fn()}
            />,
        );
        expect(screen.getByTestId('prompt-input-field')).toHaveAttribute('placeholder', 'Create a new message...');

        rerender(
            <RewriteMenuPopover
                {...baseProps}
                draftMessage='Test message'
                originalMessage='Original message'
                anchor={anchor}
                onClose={jest.fn()}
            />,
        );
        expect(screen.getByTestId('prompt-input-field')).toHaveAttribute('placeholder', 'What would you like AI to do next?');
    });

    test('invokes callbacks for prompt typing, enter, agent selection, and menu actions', async () => {
        const setPrompt = jest.fn();
        const onCustomPromptKeyDown = jest.fn();
        const setSelectedAgentId = jest.fn();
        const actionHandler = jest.fn();
        const onMenuAction = jest.fn(() => actionHandler);

        renderPopover({setPrompt, onCustomPromptKeyDown, setSelectedAgentId, onMenuAction});

        const input = screen.getByTestId('prompt-input-field');
        await userEvent.type(input, 'hi{Enter}');
        expect(setPrompt).toHaveBeenCalled();
        expect(onCustomPromptKeyDown).toHaveBeenCalled();

        await userEvent.selectOptions(screen.getByTestId('agent-select'), 'agent2');
        expect(setSelectedAgentId).toHaveBeenCalledWith('agent2');

        await userEvent.click(screen.getByText('Shorten'));
        expect(actionHandler).toHaveBeenCalledTimes(1);
    });
});
