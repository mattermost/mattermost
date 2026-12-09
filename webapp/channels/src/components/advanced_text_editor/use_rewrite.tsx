// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PopoverActions} from '@mui/material/Popover';
import React, {useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {ServerError} from '@mattermost/types/errors';

import {getAgents as getAgentsAction} from 'mattermost-redux/actions/agents';
import {Client4} from 'mattermost-redux/client';
import {getAgents} from 'mattermost-redux/selectors/entities/agents';

import {useSelectedAgent} from 'components/common/agents';
import type TextboxClass from 'components/textbox/textbox';

import type {PostDraft} from 'types/store/draft';

import {RewriteAction} from './rewrite_action';
import {RewriteMenuPopover} from './rewrite_menu';

const useRewrite = (
    draft: PostDraft,
    handleDraftChange: (draft: PostDraft, options: {instant?: boolean; show?: boolean}) => void,
    textboxRef: React.RefObject<TextboxClass | null>,
    focusTextbox: (keepFocus?: boolean) => void,
    setServerError: React.Dispatch<
        React.SetStateAction<
            | (ServerError & {
                  submittedMessage?: string;
              })
            | null
        >
    >,
    plusAnchor: HTMLElement | null = null,
) => {
    const dispatch = useDispatch();
    const agents = useSelector(getAgents);
    const [selectedAgentId, setSelectedAgentId] = useSelectedAgent(agents);

    const [prompt, setPrompt] = useState('');

    const [isProcessing, setIsProcessing] = useState(false);
    const [isMenuOpen, setIsMenuOpen] = useState(false);
    const [menuAnchor, setMenuAnchor] = useState<HTMLElement | null>(null);
    const popoverActionsRef = useRef<PopoverActions | null>(null);

    const [originalMessage, setOriginalMessage] = useState('');
    const [lastAction, setLastAction] = useState<RewriteAction>(RewriteAction.CUSTOM);
    const [lastPrompt, setLastPrompt] = useState('');

    const currentPromiseRef = useRef<Promise<string>>(undefined);
    const customPromptRef = useRef<HTMLInputElement | null>(null);
    const latestMessageRef = useRef(draft.message);
    latestMessageRef.current = draft.message;

    const handleRewrite = useCallback(
        async (action?: RewriteAction, prompt?: string, messageOverride?: string) => {
            if (isProcessing) {
                return;
            }

            const startedMessage = messageOverride ?? draft.message;
            latestMessageRef.current = startedMessage;
            setServerError(null);
            setIsProcessing(true);
            setOriginalMessage(startedMessage);
            setLastPrompt(prompt || '');
            if (action) {
                setLastAction(action);
            }

            const promise = Client4.getAIRewrittenMessage(selectedAgentId, startedMessage, action, prompt, draft.rootId);
            currentPromiseRef.current = promise;

            try {
                const response = await promise;

                if (currentPromiseRef.current === promise && latestMessageRef.current === startedMessage) {
                    const updatedDraft = {
                        ...draft,
                        message: response,
                    };

                    handleDraftChange(updatedDraft, {instant: true});

                    setPrompt('');
                }
            } catch (error) {
                if (currentPromiseRef.current === promise) {
                    setServerError(error);
                    setOriginalMessage('');
                    setLastAction(RewriteAction.CUSTOM);
                }
            } finally {
                if (currentPromiseRef.current === promise) {
                    setIsProcessing(false);
                    currentPromiseRef.current = undefined;
                }
            }
        },
        [draft, handleDraftChange, isProcessing, selectedAgentId, setServerError],
    );

    const resetState = useCallback(() => {
        setOriginalMessage('');
        setLastAction(RewriteAction.CUSTOM);
        setPrompt('');
        setLastPrompt('');
    }, []);

    const undoMessage = useCallback(() => {
        handleDraftChange(
            {
                ...draft,
                message: originalMessage,
            },
            {instant: true},
        );
        focusTextbox();
        resetState();
    }, [draft, focusTextbox, handleDraftChange, originalMessage, resetState]);

    const regenerateMessage = useCallback(() => {
        setPrompt(lastPrompt);
        handleDraftChange(
            {
                ...draft,
                message: originalMessage,
            },
            {instant: true},
        );
        if (lastAction) {
            handleRewrite(lastAction, lastAction === RewriteAction.CUSTOM ? lastPrompt : undefined, originalMessage);
        }
    }, [draft, handleDraftChange, handleRewrite, lastAction, lastPrompt, originalMessage]);

    const cancelProcessing = useCallback(() => {
        setIsProcessing(false);
        setOriginalMessage('');
        currentPromiseRef.current = undefined;
    }, []);

    const handleCustomPromptKeyDown = useCallback(
        (e: React.KeyboardEvent<HTMLInputElement>) => {
            if (e.key === ' ') {
                e.stopPropagation();
                return;
            }
            if (e.key === 'Enter') {
                if (e.nativeEvent.isComposing) {
                    return;
                }
                e.stopPropagation();
                handleRewrite(RewriteAction.CUSTOM, prompt);
            }
        },
        [handleRewrite, prompt],
    );

    const handleMenuAction = useCallback(
        (action: RewriteAction) => {
            return () => handleRewrite(action);
        },
        [handleRewrite],
    );

    const openMenu = useCallback(
        (anchor: HTMLElement | null = null) => {
            setMenuAnchor(anchor ?? plusAnchor);
            setIsMenuOpen(true);
        },
        [plusAnchor],
    );

    const activeAnchor = menuAnchor?.isConnected ? menuAnchor : plusAnchor;

    useLayoutEffect(() => {
        if (!isMenuOpen) {
            return;
        }
        popoverActionsRef.current?.updatePosition();
    }, [draft.message, isMenuOpen, isProcessing]);

    useEffect(() => {
        if (!isMenuOpen || typeof ResizeObserver === 'undefined') {
            return undefined;
        }
        const root = activeAnchor?.closest('.AdvancedTextEditor');
        if (!root) {
            return undefined;
        }
        const observer = new ResizeObserver(() => {
            popoverActionsRef.current?.updatePosition();
        });
        observer.observe(root);
        return () => observer.disconnect();
    }, [activeAnchor, isMenuOpen]);

    const closeMenu = useCallback(() => {
        setIsMenuOpen(false);
        focusTextbox(true);
    }, [focusTextbox]);

    useEffect(() => {
        dispatch(getAgentsAction());
    }, [dispatch]);

    useEffect(() => {
        if (isMenuOpen && !draft.message.trim()) {
            customPromptRef.current?.focus();
        }
    }, [isMenuOpen, draft.message]);

    useEffect(() => {
        if (isProcessing || draft.message.trim()) {
            return;
        }
        resetState();
    }, [draft.message, isProcessing, resetState]);

    const rewriteMenuProps = useMemo(
        () => ({
            isProcessing,
            isMenuOpen,
            draftMessage: draft.message,
            prompt,
            setPrompt,
            selectedAgentId,
            setSelectedAgentId,
            agents: agents || [],
            originalMessage,
            lastAction,
            onMenuAction: handleMenuAction,
            onCustomPromptKeyDown: handleCustomPromptKeyDown,
            onCancelProcessing: cancelProcessing,
            onUndoMessage: undoMessage,
            onRegenerateMessage: regenerateMessage,
            customPromptRef,
            openMenu,
        }),
        [
            isProcessing,
            isMenuOpen,
            draft.message,
            prompt,
            setPrompt,
            selectedAgentId,
            setSelectedAgentId,
            agents,
            originalMessage,
            lastAction,
            handleMenuAction,
            handleCustomPromptKeyDown,
            cancelProcessing,
            undoMessage,
            regenerateMessage,
            customPromptRef,
            openMenu,
        ],
    );

    const rewritePopover = (
        <RewriteMenuPopover
            {...rewriteMenuProps}
            anchor={activeAnchor}
            onClose={closeMenu}
            popoverActionsRef={popoverActionsRef}
        />
    );

    return {
        openRewriteMenu: openMenu,
        rewriteMenuProps,
        rewritePopover,
        isProcessing,
    };
};

export default useRewrite;
