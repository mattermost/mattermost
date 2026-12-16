// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, renderHook} from '@testing-library/react';
import React from 'react';
import {Provider} from 'react-redux';

import type {PostType} from '@mattermost/types/posts';

import {PostTypes} from 'mattermost-redux/constants/posts';

import {
    isBurnOnReadEnabled,
    getBurnOnReadDurationMinutes,
    isBurnOnReadAllowedInChannel,
} from 'selectors/burn_on_read';

import {useCreateBurnOnReadAccess} from 'components/common/hooks/useCreateBurnOnReadAccess';

import type {GlobalState} from 'types/store';
import type {PostDraft} from 'types/store/draft';

import useBurnOnRead from './use_burn_on_read';

// Mock the selectors
jest.mock('selectors/burn_on_read', () => ({
    isBurnOnReadEnabled: jest.fn(),
    getBurnOnReadDurationMinutes: jest.fn(),
    isBurnOnReadAllowedInChannel: jest.fn(),
}));

// Mocked rather than driven through redux state: the hook's own test file covers the
// fetch/cache plumbing, and what matters here is how this hook composes the decision.
jest.mock('components/common/hooks/useCreateBurnOnReadAccess', () => ({
    useCreateBurnOnReadAccess: jest.fn(),
}));

// Import mocked selectors

describe('useBurnOnRead', () => {
    const mockHandleDraftChange = jest.fn();
    const mockFocusTextbox = jest.fn();

    const createMockStore = (state: Partial<GlobalState> = {}) => ({
        getState: () => state,
        dispatch: jest.fn(),
        subscribe: jest.fn(),
        replaceReducer: jest.fn(),
        [Symbol.observable]: jest.fn(),
    });


    const createMockDraft = (type?: PostType): PostDraft => ({
        message: 'test message',
        fileInfos: [],
        uploadsInProgress: [],
        channelId: 'channel-id',
        rootId: '',
        type,
        props: {},
        createAt: 0,
        updateAt: 0,
        show: true,
    });

    const wrapper = ({children}: {children: React.ReactNode}) => (
        <Provider store={createMockStore()}>
            {children}
        </Provider>
    );

    beforeEach(() => {
        jest.clearAllMocks();
        (isBurnOnReadEnabled as jest.Mock).mockReturnValue(true);
        (getBurnOnReadDurationMinutes as jest.Mock).mockReturnValue(10);
        (isBurnOnReadAllowedInChannel as jest.Mock).mockReturnValue(true);
        (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(true);
    });

    describe('button visibility from channel allowance', () => {
        it('should show burn-on-read button when the channel allows it', () => {
            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeDefined();
        });

        it('should hide burn-on-read button when the channel forbids it', () => {
            (isBurnOnReadAllowedInChannel as jest.Mock).mockReturnValue(false);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
        });
    });

    describe('button visibility with feature flags', () => {
        it('should hide button when burn-on-read is disabled', () => {
            (isBurnOnReadEnabled as jest.Mock).mockReturnValue(false);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
        });

        it('should hide button when the ABAC policy denies the action', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
        });

        it('should show button when the ABAC policy allows the action', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(true);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeDefined();
        });

    });

    describe('button visibility in threads', () => {
        it('should hide burn-on-read button in thread replies', () => {

            const draftWithRootId: PostDraft = {
                ...createMockDraft(),
                rootId: 'root-post-id',
            };

            const {result} = renderHook(
                () => useBurnOnRead(
                    draftWithRootId,
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
        });
    });

    describe('edge cases', () => {
        it('should hide button when the shared channel selector denies it (fail-closed)', () => {
            (isBurnOnReadAllowedInChannel as jest.Mock).mockReturnValue(false);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
        });
    });

    describe('label visibility', () => {
        it('should show label when burn-on-read is active', () => {

            const draftWithBoR = createMockDraft(PostTypes.BURN_ON_READ);

            const {result} = renderHook(
                () => useBurnOnRead(
                    draftWithBoR,
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.labels).toBeDefined();
        });

        // The policy gates the button but deliberately not the label. A draft already
        // marked burn-on-read keeps showing it, and UnifiedLabelsWrapper's remove-all
        // clears it, so a denied user is never stuck with an invisible marking.
        it('should still show the label when the policy denies the action', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(PostTypes.BURN_ON_READ),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.additionalControl).toBeUndefined();
            expect(result.current.labels).toBeDefined();
        });

        it('should hide label in thread replies even if burn-on-read is active', () => {

            const draftWithBoRAndRootId: PostDraft = {
                ...createMockDraft(PostTypes.BURN_ON_READ),
                rootId: 'root-post-id',
            };

            const {result} = renderHook(
                () => useBurnOnRead(
                    draftWithBoRAndRootId,
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.labels).toBeUndefined();
        });
    });

    // All this hook owes useCreateBurnOnReadAccess is the channel. The action, the feature
    // flag and the fail-closed default are that hook's business — see its own tests.
    describe('render permission request', () => {
        it('asks about the draft channel', () => {

            renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(useCreateBurnOnReadAccess).toHaveBeenCalledWith('channel-id');
        });
    });

    // isBurnOnReadSendable gates the send button and the Enter key. It must block only a
    // burn-on-read draft the policy has denied — blocking whenever the policy denies would stop
    // ordinary messages too, which is the plausible way to get this wrong.
    describe('send gating', () => {
        const renderSendable = (draftType?: PostType) => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(draftType),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            return result.current.isBurnOnReadSendable;
        };

        it('blocks a burn-on-read draft when the policy denies', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);
            expect(renderSendable(PostTypes.BURN_ON_READ)).toBe(false);
        });

        it('allows a burn-on-read draft when the policy allows', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(true);
            expect(renderSendable(PostTypes.BURN_ON_READ)).toBe(true);
        });

        it('allows an ordinary draft even when the policy denies', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);
            expect(renderSendable(undefined)).toBe(true);
        });

        it('allows an ordinary draft when the policy allows', () => {
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(true);
            expect(renderSendable(undefined)).toBe(true);
        });

        // hasBurnOnReadSet is `isEnabled && draft.type === BURN_ON_READ`, so a burn-on-read draft
        // with the feature switched off is sendable: submitPost drops the type and it posts as an
        // ordinary message. Surprising enough to pin, so it is not "fixed" later.
        it('allows a burn-on-read draft when the feature is disabled, despite the policy', () => {
            (isBurnOnReadEnabled as jest.Mock).mockReturnValue(false);
            (useCreateBurnOnReadAccess as jest.Mock).mockReturnValue(false);
            expect(renderSendable(PostTypes.BURN_ON_READ)).toBe(true);
        });
    });

    describe('handlers', () => {
        it('should provide handleBurnOnReadApply handler', () => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.handleBurnOnReadApply).toBeDefined();
            expect(typeof result.current.handleBurnOnReadApply).toBe('function');
        });

        it('should provide handleRemoveBurnOnRead handler', () => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            expect(result.current.handleRemoveBurnOnRead).toBeDefined();
            expect(typeof result.current.handleRemoveBurnOnRead).toBe('function');
        });

        it('does not turn burn-on-read on while it is blocked, from any caller', () => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                    'Remove the attributes to use burn-on-read',
                ),
                {wrapper},
            );

            act(() => result.current.handleBurnOnReadApply(true));

            expect(mockHandleDraftChange).not.toHaveBeenCalled();
        });

        it('still turns burn-on-read off while it is blocked', () => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(PostTypes.BURN_ON_READ),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                    'Remove the attributes to use burn-on-read',
                ),
                {wrapper},
            );

            act(() => result.current.handleRemoveBurnOnRead());

            expect(mockHandleDraftChange).toHaveBeenCalledWith(expect.objectContaining({type: undefined}), {instant: true});
        });

        it('turns burn-on-read on when nothing blocks it', () => {

            const {result} = renderHook(
                () => useBurnOnRead(
                    createMockDraft(),
                    mockHandleDraftChange,
                    mockFocusTextbox,
                    false,
                    true,
                ),
                {wrapper},
            );

            act(() => result.current.handleBurnOnReadApply(true));

            expect(mockHandleDraftChange).toHaveBeenCalledWith(expect.objectContaining({type: PostTypes.BURN_ON_READ}), {instant: true});
        });
    });
});
