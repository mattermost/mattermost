// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Agent} from '@mattermost/types/agents';
import type {DeepPartial} from '@mattermost/types/utilities';

import {getAgents as getAgentsAction} from 'mattermost-redux/actions/agents';
import {savePreferences} from 'mattermost-redux/actions/preferences';
import {Client4} from 'mattermost-redux/client';

import type TextboxClass from 'components/textbox/textbox';

import {act, renderHookWithContext, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';

import type {GlobalState} from 'types/store';
import type {PostDraft} from 'types/store/draft';

import {RewriteAction} from './rewrite_action';
import useRewrite from './use_rewrite';

jest.mock('mattermost-redux/actions/agents', () => ({
    getAgents: jest.fn(() => ({type: 'GET_AGENTS'})),
}));

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: jest.fn(() => ({type: 'SAVE_PREFERENCES'})),
}));

jest.mock('mattermost-redux/client', () => ({
    Client4: {
        getAIRewrittenMessage: jest.fn(),
        getProfilePictureUrl: jest.fn(() => ''),
    },
}));

const CURRENT_USER_ID = 'current_user_id';

describe('useRewrite', () => {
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

    const mockDraft: PostDraft = {
        message: 'Test message',
        fileInfos: [],
        uploadsInProgress: [],
        createAt: 0,
        updateAt: 0,
        channelId: 'channel_id',
        rootId: '',
    };

    const mockHandleDraftChange = jest.fn();
    const mockFocusTextbox = jest.fn();
    const mockSetServerError = jest.fn();
    const mockTextboxRef = React.createRef<TextboxClass>();
    const mockGetInputBox = jest.fn(() => {
        const input = document.createElement('textarea');
        const wrapper = document.createElement('div');
        document.body.appendChild(wrapper);
        wrapper.appendChild(input);
        return input;
    });

    const mockTextbox: Partial<TextboxClass> = {
        getInputBox: mockGetInputBox,
    };

    beforeEach(() => {
        jest.clearAllMocks();
        document.body.innerHTML = '';
        try {
            Object.defineProperty(mockTextboxRef, 'current', {
                value: mockTextbox as TextboxClass,
                writable: true,
                configurable: true,
            });
        } catch {
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            (mockTextboxRef as any).current = mockTextbox as TextboxClass;
        }
        (getAgentsAction as jest.Mock).mockReturnValue({type: 'GET_AGENTS'});
        (Client4.getAIRewrittenMessage as jest.Mock).mockResolvedValue('Rewritten message');
    });

    afterEach(() => {
        document.body.innerHTML = '';
    });

    function getBaseState(agents: Agent[] = mockAgents, selectedAgentPref?: string): DeepPartial<GlobalState> {
        const myPreferences: Record<string, {category: string; name: string; user_id: string; value: string}> = {};
        if (selectedAgentPref) {
            myPreferences[`${Preferences.CATEGORY_AGENTS}--${Preferences.SELECTED_AGENT}`] = {
                category: Preferences.CATEGORY_AGENTS,
                name: Preferences.SELECTED_AGENT,
                user_id: CURRENT_USER_ID,
                value: selectedAgentPref,
            };
        }

        return {
            entities: {
                agents: {
                    agents,
                },
                users: {
                    currentUserId: CURRENT_USER_ID,
                },
                preferences: {
                    myPreferences,
                },
            },
        };
    }

    function renderHookWithProps(draft: PostDraft = mockDraft, overrides?: Partial<typeof mockDraft>, state: DeepPartial<GlobalState> = getBaseState()) {
        return renderHookWithContext(
            () => useRewrite(
                {...draft, ...overrides},
                mockHandleDraftChange,
                mockTextboxRef,
                mockFocusTextbox,
                mockSetServerError,
            ),
            state,
        );
    }

    describe('initialization', () => {
        it('should dispatch getAgents action on mount', () => {
            renderHookWithProps();
            expect(getAgentsAction).toHaveBeenCalledTimes(1);
        });

        it('should fall back to the first agent when there is no preference or default', () => {
            const {result} = renderHookWithProps();
            const props = result.current.rewriteMenuProps;
            expect(props.selectedAgentId).toBe('agent1');
        });

        it('should select the system default agent when no preference is set', () => {
            const agentsWithDefault: Agent[] = [
                mockAgents[0],
                {...mockAgents[1], is_default: true},
            ];
            const {result} = renderHookWithProps(mockDraft, undefined, getBaseState(agentsWithDefault));
            const props = result.current.rewriteMenuProps;
            expect(props.selectedAgentId).toBe('agent2');
        });

        it('should restore the saved preference agent over the default', () => {
            const agentsWithDefault: Agent[] = [
                {...mockAgents[0], is_default: true},
                mockAgents[1],
            ];
            const {result} = renderHookWithProps(mockDraft, undefined, getBaseState(agentsWithDefault, 'agent2'));
            const props = result.current.rewriteMenuProps;
            expect(props.selectedAgentId).toBe('agent2');
        });

        it('should ignore a saved preference that is no longer available', () => {
            const agentsWithDefault: Agent[] = [
                mockAgents[0],
                {...mockAgents[1], is_default: true},
            ];
            const {result} = renderHookWithProps(mockDraft, undefined, getBaseState(agentsWithDefault, 'missing_agent'));
            const props = result.current.rewriteMenuProps;
            expect(props.selectedAgentId).toBe('agent2');
        });

        it('should fall back to the first agent when the saved preference is stale and there is no default', () => {
            const {result} = renderHookWithProps(mockDraft, undefined, getBaseState(mockAgents, 'missing_agent'));
            const props = result.current.rewriteMenuProps;
            expect(props.selectedAgentId).toBe('agent1');
        });

        it('should not persist a preference during auto-resolution', () => {
            renderHookWithProps();
            expect(savePreferences).not.toHaveBeenCalled();
        });

        it('should persist the preference on an explicit selection', () => {
            const {result} = renderHookWithProps();

            act(() => {
                result.current.rewriteMenuProps.setSelectedAgentId('agent2');
            });

            expect(savePreferences).toHaveBeenCalledWith(CURRENT_USER_ID, [{
                category: Preferences.CATEGORY_AGENTS,
                name: Preferences.SELECTED_AGENT,
                user_id: CURRENT_USER_ID,
                value: 'agent2',
            }]);
        });
    });

    describe('handleRewrite', () => {
        it('should successfully rewrite message', async () => {
            const {result} = renderHookWithProps();
            const props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            await waitFor(() => {
                expect(Client4.getAIRewrittenMessage).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.SHORTEN,
                    undefined,
                    '',
                );
            });

            await waitFor(() => {
                expect(mockHandleDraftChange).toHaveBeenCalledWith(
                    expect.objectContaining({
                        message: 'Rewritten message',
                    }),
                    {instant: true},
                );
            });

            expect(mockSetServerError).toHaveBeenCalledWith(null);
        });

        it('should handle rewrite with custom prompt', async () => {
            const {result, rerender} = renderHookWithProps();
            const rewritePromise = Client4.getAIRewrittenMessage as jest.Mock;
            rewritePromise.mockResolvedValue('Custom rewritten message');

            let props = result.current.rewriteMenuProps;
            props.setPrompt('Custom prompt');

            rerender();

            props = result.current.rewriteMenuProps;
            const mockEvent = {
                key: 'Enter',
                nativeEvent: {isComposing: false},
                stopPropagation: jest.fn(),
            } as unknown as React.KeyboardEvent<HTMLInputElement>;

            props.onCustomPromptKeyDown(mockEvent);

            await waitFor(() => {
                expect(rewritePromise).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.CUSTOM,
                    'Custom prompt',
                    '',
                );
            });
        });

        it('should not rewrite if already processing', async () => {
            const {result, rerender} = renderHookWithProps();
            const rewritePromise = Client4.getAIRewrittenMessage as jest.Mock;
            rewritePromise.mockImplementation(() => new Promise((resolve) => setTimeout(() => resolve('Response'), 100)));

            let props = result.current.rewriteMenuProps;
            const actionHandler1 = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler1();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(true);
            });

            rerender();
            props = result.current.rewriteMenuProps;
            const actionHandler2 = props.onMenuAction(RewriteAction.ELABORATE);
            actionHandler2();

            expect(rewritePromise).toHaveBeenCalledTimes(1);
        });

        it('should handle rewrite error', async () => {
            const error = new Error('Rewrite failed');
            (Client4.getAIRewrittenMessage as jest.Mock).mockRejectedValue(error);

            const {result} = renderHookWithProps();
            const props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            await waitFor(() => {
                expect(mockSetServerError).toHaveBeenCalledWith(error);
            });

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });
        });

        it('should ignore stale promise responses', async () => {
            const {result, rerender} = renderHookWithProps();

            let resolveFirst: (value: string) => void;
            const rewritePromise1 = new Promise<string>((resolve) => {
                resolveFirst = resolve;
            });

            const mockClient = Client4.getAIRewrittenMessage as jest.Mock;
            mockClient.mockImplementationOnce(() => rewritePromise1);
            mockClient.mockImplementationOnce(() => Promise.resolve('Second response'));

            let props = result.current.rewriteMenuProps;
            const actionHandler1 = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler1();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(true);
            });

            await waitFor(() => {
                expect(mockClient).toHaveBeenCalledTimes(1);
            });

            rerender();
            props = result.current.rewriteMenuProps;
            props.onCancelProcessing();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });

            rerender();
            props = result.current.rewriteMenuProps;
            const actionHandler2 = props.onMenuAction(RewriteAction.ELABORATE);
            actionHandler2();

            await waitFor(() => {
                expect(mockHandleDraftChange).toHaveBeenCalledWith(
                    expect.objectContaining({
                        message: 'Second response',
                    }),
                    {instant: true},
                );
            });

            const callCountAfterSecond = mockHandleDraftChange.mock.calls.length;

            resolveFirst!('First response');
            await new Promise((resolve) => setTimeout(resolve, 200));

            expect(mockHandleDraftChange.mock.calls.length).toBe(callCountAfterSecond);
        });
    });

    describe('undoMessage', () => {
        it('should restore original message and focus textbox', async () => {
            const {result} = renderHookWithProps();
            let props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            // isProcessing starts false, so waiting on it alone is satisfied by the
            // initial render — and renderHook publishes result.current from an effect,
            // so props would still close over the pre-rewrite originalMessage.
            await waitFor(() => {
                expect(result.current.rewriteMenuProps.originalMessage).toBe('Test message');
            });

            props = result.current.rewriteMenuProps;

            props.onUndoMessage();

            expect(mockHandleDraftChange).toHaveBeenCalledWith(
                expect.objectContaining({
                    message: 'Test message',
                }),
                {instant: true},
            );
            expect(mockFocusTextbox).toHaveBeenCalled();
        });
    });

    describe('regenerateMessage', () => {
        it('should regenerate message with last action', async () => {
            const {result} = renderHookWithProps();
            let props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });

            props = result.current.rewriteMenuProps;
            const mockClient = Client4.getAIRewrittenMessage as jest.Mock;
            mockClient.mockResolvedValueOnce('Regenerated message');
            props.onRegenerateMessage();

            await waitFor(() => {
                expect(Client4.getAIRewrittenMessage).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.SHORTEN,
                    undefined,
                    '',
                );
            });
        });

        it('should regenerate with custom prompt if last action was custom', async () => {
            const {result, rerender} = renderHookWithProps();
            let props = result.current.rewriteMenuProps;
            props.setPrompt('Custom prompt');

            rerender();
            props = result.current.rewriteMenuProps;
            const mockEvent = {
                key: 'Enter',
                nativeEvent: {isComposing: false},
                stopPropagation: jest.fn(),
            } as unknown as React.KeyboardEvent<HTMLInputElement>;

            props.onCustomPromptKeyDown(mockEvent);

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });

            rerender();
            props = result.current.rewriteMenuProps;
            const mockClient = Client4.getAIRewrittenMessage as jest.Mock;
            mockClient.mockResolvedValueOnce('Regenerated custom message');
            props.onRegenerateMessage();

            await waitFor(() => {
                expect(Client4.getAIRewrittenMessage).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.CUSTOM,
                    'Custom prompt',
                    '',
                );
            });
        });
    });

    describe('cancelProcessing', () => {
        it('should cancel processing and reset state', async () => {
            let resolveSlowPromise: (value: string) => void;
            const slowPromise = new Promise<string>((resolve) => {
                resolveSlowPromise = resolve;
            });
            (Client4.getAIRewrittenMessage as jest.Mock).mockReturnValue(slowPromise);

            const {result, rerender} = renderHookWithProps();

            let props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(true);
            });

            rerender();
            props = result.current.rewriteMenuProps;
            props.onCancelProcessing();

            rerender();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });

            // Resolve the stale promise — the hook should ignore it
            resolveSlowPromise!('Slow response');
            await slowPromise;

            expect(mockHandleDraftChange).not.toHaveBeenCalled();
        });
    });

    describe('handleCustomPromptKeyDown', () => {
        it('should stop propagation for space key', () => {
            const {result} = renderHookWithProps();
            const props = result.current.rewriteMenuProps;
            const mockEvent = {
                key: ' ',
                stopPropagation: jest.fn(),
            } as unknown as React.KeyboardEvent<HTMLInputElement>;

            props.onCustomPromptKeyDown(mockEvent);

            expect(mockEvent.stopPropagation).toHaveBeenCalled();
            expect(Client4.getAIRewrittenMessage).not.toHaveBeenCalled();
        });

        it('should trigger rewrite on Enter key', async () => {
            const {result, rerender} = renderHookWithProps();
            let props = result.current.rewriteMenuProps;
            props.setPrompt('Custom prompt');

            rerender();
            props = result.current.rewriteMenuProps;
            const mockEvent = {
                key: 'Enter',
                nativeEvent: {isComposing: false},
                stopPropagation: jest.fn(),
            } as unknown as React.KeyboardEvent<HTMLInputElement>;

            props.onCustomPromptKeyDown(mockEvent);

            await waitFor(() => {
                expect(mockEvent.stopPropagation).toHaveBeenCalled();
                expect(Client4.getAIRewrittenMessage).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.CUSTOM,
                    'Custom prompt',
                    '',
                );
            });
        });

        it('should not trigger rewrite on Enter key during IME composition', () => {
            const {result, rerender} = renderHookWithProps();
            let props = result.current.rewriteMenuProps;
            props.setPrompt('Custom prompt');

            rerender();
            props = result.current.rewriteMenuProps;
            const mockEvent = {
                key: 'Enter',
                nativeEvent: {isComposing: true},
                stopPropagation: jest.fn(),
            } as unknown as React.KeyboardEvent<HTMLInputElement>;

            props.onCustomPromptKeyDown(mockEvent);

            expect(mockEvent.stopPropagation).not.toHaveBeenCalled();
            expect(Client4.getAIRewrittenMessage).not.toHaveBeenCalled();
        });
    });

    describe('handleMenuAction', () => {
        it('should return function that calls handleRewrite with action', async () => {
            const {result} = renderHookWithProps();
            const props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.IMPROVE_WRITING);
            actionHandler();

            await waitFor(() => {
                expect(Client4.getAIRewrittenMessage).toHaveBeenCalledWith(
                    'agent1',
                    'Test message',
                    RewriteAction.IMPROVE_WRITING,
                    undefined,
                    '',
                );
            });
        });
    });

    describe('effects', () => {
        it('should reset state when draft message becomes empty', async () => {
            let currentDraft = mockDraft;
            const {result, rerender} = renderHookWithContext(
                () => useRewrite(
                    currentDraft,
                    mockHandleDraftChange,
                    mockTextboxRef,
                    mockFocusTextbox,
                    mockSetServerError,
                ),
                getBaseState(),
            );

            let props = result.current.rewriteMenuProps;
            const actionHandler = props.onMenuAction(RewriteAction.SHORTEN);
            actionHandler();

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(false);
            });

            rerender();

            props = result.current.rewriteMenuProps;
            expect(props.originalMessage).toBe('Test message');

            // Change draft to empty message on the same hook instance
            currentDraft = {...mockDraft, message: ''};
            rerender();

            props = result.current.rewriteMenuProps;
            expect(props.originalMessage).toBe('');
        });
    });

    describe('rewrite popover anchor', () => {
        function setRect(element: HTMLElement, top: number, left: number) {
            element.getBoundingClientRect = () => ({
                top,
                left,
                right: left + 32,
                bottom: top + 32,
                width: 32,
                height: 32,
                x: left,
                y: top,
                toJSON: () => '',
            });
        }

        function popoverPaper(): HTMLElement {
            const paper = document.querySelector<HTMLElement>('.MuiPopover-paper');
            if (!paper) {
                throw new Error('rewrite popover paper was not rendered');
            }
            return paper;
        }

        it('shows Drafting while a new message is in flight and anchors to plusAnchor', async () => {
            const root = document.createElement('div');
            root.className = 'AdvancedTextEditor';
            const plusWrapper = document.createElement('div');
            setRect(plusWrapper, 200, 40);
            root.appendChild(plusWrapper);
            document.body.appendChild(root);

            let resolveRewrite: (value: string) => void = () => {};
            (Client4.getAIRewrittenMessage as jest.Mock).mockReturnValue(new Promise((resolve) => {
                resolveRewrite = resolve;
            }));

            let currentDraft: PostDraft = {...mockDraft, message: ''};
            const {result, rerender} = renderHookWithContext(
                () => useRewrite(
                    currentDraft,
                    mockHandleDraftChange,
                    mockTextboxRef,
                    mockFocusTextbox,
                    mockSetServerError,
                    plusWrapper,
                ),
                getBaseState(),
            );

            act(() => {
                result.current.rewriteMenuProps.openMenu(null);
            });

            let props = result.current.rewriteMenuProps;
            act(() => {
                props.setPrompt('Write a hello');
            });
            rerender();

            props = result.current.rewriteMenuProps;
            act(() => {
                props.onCustomPromptKeyDown({
                    key: 'Enter',
                    nativeEvent: {isComposing: false},
                    stopPropagation: jest.fn(),
                } as unknown as React.KeyboardEvent<HTMLInputElement>);
            });

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(true);
            });

            const view = renderWithContext(result.current.rewritePopover);

            expect(screen.getByText('Drafting')).toBeInTheDocument();
            expect(screen.queryByText('Rewriting')).not.toBeInTheDocument();
            await waitFor(() => {
                expect(popoverPaper().style.top).toBe('200px');
                expect(popoverPaper().style.left).toBe('40px');
            });

            // When the composer grows, re-measure in place against the stable anchor.
            setRect(plusWrapper, 360, 40);
            currentDraft = {...currentDraft, message: 'Hello there'};
            rerender();
            await waitFor(() => {
                expect(popoverPaper().style.top).toBe('360px');
            });

            await act(async () => {
                resolveRewrite('Hello there');
            });
            view.unmount();
            root.remove();
        });

        it('stays on the AI Actions button it was opened from instead of moving to the plus', async () => {
            const root = document.createElement('div');
            root.className = 'AdvancedTextEditor';
            const plus = document.createElement('button');
            plus.id = 'agentComposerMenuButton';
            setRect(plus, 200, 40);
            const aiButton = document.createElement('button');
            aiButton.id = 'ai-actions-button';
            setRect(aiButton, 200, 400);
            root.append(plus, aiButton);
            document.body.appendChild(root);

            const {result} = renderHookWithProps();

            act(() => {
                result.current.rewriteMenuProps.openMenu(aiButton);
            });

            const view = renderWithContext(result.current.rewritePopover);

            await waitFor(() => {
                expect(popoverPaper().style.left).toBe('400px');
                expect(popoverPaper().style.top).toBe('200px');
            });
            view.unmount();
        });

        it('does not overwrite newer draft edits when an in-flight rewrite resolves', async () => {
            let resolveRewrite!: (v: string) => void;
            (Client4.getAIRewrittenMessage as jest.Mock).mockReturnValue(
                new Promise<string>((r) => {
                    resolveRewrite = r;
                }),
            );

            let currentDraft: PostDraft = {...mockDraft, message: 'Original text'};
            const handleDraftChange = jest.fn();
            const {result, rerender} = renderHookWithContext(
                () => useRewrite(
                    currentDraft,
                    handleDraftChange,
                    mockTextboxRef,
                    mockFocusTextbox,
                    mockSetServerError,
                ),
                getBaseState(),
            );

            act(() => {
                result.current.rewriteMenuProps.openMenu(null);
            });

            act(() => {
                result.current.rewriteMenuProps.onMenuAction(RewriteAction.IMPROVE_WRITING)();
            });

            await waitFor(() => {
                expect(result.current.isProcessing).toBe(true);
            });

            // User closes popover and keeps editing the draft while the request is still in flight.
            act(() => {
                result.current.rewritePopover.props.onClose();
            });
            currentDraft = {...currentDraft, message: 'User kept typing something newer'};
            rerender();

            await act(async () => {
                resolveRewrite('Stale rewritten text');
            });

            expect(handleDraftChange).not.toHaveBeenCalled();
            expect(result.current.isProcessing).toBe(false);
        });

        it('applies regenerated response when regenerateMessage restores originalMessage before rewrite completes', async () => {
            let resolveSecond!: (v: string) => void;
            (Client4.getAIRewrittenMessage as jest.Mock).
                mockResolvedValueOnce('First rewrite').
                mockReturnValueOnce(new Promise<string>((r) => {
                    resolveSecond = r;
                }));

            let currentDraft: PostDraft = {...mockDraft, message: 'Original text'};
            const handleDraftChange = jest.fn((next: PostDraft) => {
                currentDraft = next;
            });
            const {result, rerender} = renderHookWithContext(
                () => useRewrite(
                    currentDraft,
                    handleDraftChange,
                    mockTextboxRef,
                    mockFocusTextbox,
                    mockSetServerError,
                ),
                getBaseState(),
            );

            await act(async () => {
                result.current.rewriteMenuProps.onMenuAction(RewriteAction.IMPROVE_WRITING)();
            });
            rerender();

            expect(currentDraft.message).toBe('First rewrite');

            // Clicking Regenerate restores originalMessage and starts a new request in the same tick.
            act(() => {
                result.current.rewriteMenuProps.onRegenerateMessage();
            });
            rerender();

            expect(currentDraft.message).toBe('Original text');
            expect(Client4.getAIRewrittenMessage).toHaveBeenLastCalledWith(
                'agent1',
                'Original text',
                RewriteAction.IMPROVE_WRITING,
                undefined,
                '',
            );

            await act(async () => {
                resolveSecond('Second rewrite');
            });

            expect(handleDraftChange).toHaveBeenLastCalledWith(
                expect.objectContaining({message: 'Second rewrite'}),
                {instant: true},
            );
        });
    });
});
