// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Editor} from '@tiptap/react';
import React from 'react';

import type {PostType} from '@mattermost/types/posts';
import {PostPriority} from '@mattermost/types/posts';
import type {PreferenceType} from '@mattermost/types/preferences';
import type {PropertyField} from '@mattermost/types/properties';

import {PreferenceTypes, PropertyTypes} from 'mattermost-redux/action_types';
import * as PreferenceActions from 'mattermost-redux/actions/preferences';
import {Client4} from 'mattermost-redux/client';
import Permissions from 'mattermost-redux/constants/permissions';

import {onSubmit} from 'actions/views/create_comment';
import type {OnSubmitOptions} from 'actions/views/create_comment';
import {quoteTextInDraft, removeDraft, updateDraft} from 'actions/views/drafts';

import type {FileUpload} from 'components/file_upload/file_upload';
import type Textbox from 'components/textbox/textbox';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {renderWithContext, userEvent, screen, act, createEvent, fireEvent, waitFor, within} from 'tests/react_testing_utils';
import Constants, {Locations, PostTypes, Preferences, StoragePrefixes} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {PostDraft} from 'types/store/draft';

import AdvancedTextEditor from './advanced_text_editor';
import type {Props} from './advanced_text_editor';
import {COMPOSER_PLUS_TOUR_TIP_PREFERENCE} from './composer_plus_tour_tip';
import {WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE} from './wysiwyg_editor/wysiwyg_editor_tour_tip';

jest.mock('actions/views/drafts', () => ({
    ...jest.requireActual('actions/views/drafts'),
    updateDraft: jest.fn((...args) => ({type: 'MOCK_UPDATE_DRAFT', args})),
    removeDraft: jest.fn((...args) => ({type: 'MOCK_REMOVE_DRAFT', args})),
}));

jest.mock('actions/views/create_comment', () => ({
    ...jest.requireActual('actions/views/create_comment'),
    onSubmit: jest.fn(() => () => Promise.resolve({data: true})),
}));

jest.mock('utils/exec_commands.ts', () => ({
    focusAndInsertText: (element: HTMLElement, text: string) => {
        element.focus();

        if ('value' in element && 'selectionStart' in element) {
            const textbox = element as HTMLTextAreaElement;
            const textBefore = textbox.value.substring(0, textbox.selectionStart);
            const textAfter = textbox.value.substring(textbox.selectionEnd);
            textbox.value = textBefore + text + textAfter;

            textbox.selectionStart = textBefore.length + text.length;
            textbox.selectionEnd = textbox.selectionStart;
        }
    },
    replaceTextboxValue: () => false,
}));

const mockedRemoveDraft = jest.mocked(removeDraft);
const mockedUpdateDraft = jest.mocked(updateDraft);
const mockedOnSubmit = jest.mocked(onSubmit);

const currentUserId = 'current_user_id';
const channelId = 'current_channel_id';
const otherChannelId = 'other_channel_id';

const initialState = {
    entities: {
        general: {
            config: {
                EnableConfirmNotificationsToChannel: 'false',
                EnableCustomGroups: 'false',
                PostPriority: 'false',
                ExperimentalTimezone: 'false',
                EnableCustomEmoji: 'false',
                AllowSyncedDrafts: 'false',
            },
            license: {
                IsLicensed: 'false',
                LDAPGroups: 'false',
            },
        },
        channels: {
            channels: {
                current_channel_id: TestHelper.getChannelMock({
                    id: 'current_channel_id',
                    team_id: 'current_team_id',
                    display_name: 'Test Channel',
                }),
                other_channel_id: TestHelper.getChannelMock({
                    id: 'other_channel_id',
                    team_id: 'current_team_id',
                    display_name: 'Other Channel',
                }),
            },
            stats: {
                current_channel_id: {
                    member_count: 1,
                },
                other_channel_id: {
                    member_count: 1,
                },
            },
            roles: {
                current_channel_id: new Set(['channel_roles']),
                other_channel_id: new Set(['channel_roles']),
            },
        },
        roles: {
            roles: {
                user_roles: {permissions: [Permissions.CREATE_POST]},
            },
        },
        teams: {
            currentTeamId: 'current_team_id',
            teams: {
                current_team_id: TestHelper.getTeamMock({id: 'current_team_id'}),
            },
            myMembers: {
                current_team_id: TestHelper.getTeamMembershipMock({roles: 'team_roles'}),
            },
        },
        users: {
            currentUserId: 'current_user_id',
            profiles: {
                current_user_id: TestHelper.getUserMock({
                    id: 'current_user_id',
                    roles: 'user_roles',
                    timezone: {
                        useAutomaticTimezone: 'true',
                        automaticTimezone: 'America/New_York',
                        manualTimezone: '',
                    }}),
            },
            statuses: {
                current_user_id: 'online',
            },
        },
    },
    websocket: {
        connectionId: 'connection_id',
    },
};

const emptyDraft: PostDraft = {
    message: '',
    uploadsInProgress: [],
    fileInfos: [],
    channelId,
    rootId: '',
    createAt: 0,
    updateAt: 0,
};

const baseProps = {
    location: 'CENTER',
    message: '',
    showEmojiPicker: false,
    uploadsProgressPercent: {},
    channelId,
    rootId: '',
    errorClass: null,
    serverError: null,
    postError: null,
    isFormattingBarHidden: false,
    draft: emptyDraft,
    badConnection: false,
    handleSubmit: jest.fn(),
    removePreview: jest.fn(),
    showSendTutorialTip: false,
    setShowPreview: jest.fn(),
    shouldShowPreview: false,
    maxPostSize: 100,
    canPost: true,
    applyMarkdown: jest.fn(),
    useChannelMentions: false,
    currentChannelTeammateUsername: '',
    currentUserId,
    canUploadFiles: true,
    enableEmojiPicker: true,
    enableGifPicker: true,
    handleBlur: jest.fn(),
    handlePostError: jest.fn(),
    emitTypingEvent: jest.fn(),
    handleMouseUpKeyUp: jest.fn(),
    postMsgKeyPress: jest.fn(),
    handleChange: jest.fn(),
    toggleEmojiPicker: jest.fn(),
    handleGifClick: jest.fn(),
    handleEmojiClick: jest.fn(),
    hideEmojiPicker: jest.fn(),
    toggleAdvanceTextEditor: jest.fn(),
    handleUploadProgress: jest.fn(),
    handleUploadError: jest.fn(),
    handleFileUploadComplete: jest.fn(),
    handleUploadStart: jest.fn(),
    handleFileUploadChange: jest.fn(),
    getFileUploadTarget: jest.fn(),
    fileUploadRef: React.createRef<FileUpload>(),
    prefillMessage: jest.fn(),
    textboxRef: React.createRef<Textbox>(),
    isThreadView: false,
    ctrlSend: true,
    codeBlockOnCtrlEnter: true,
    onMessageChange: jest.fn(),
    onEditLatestPost: jest.fn(),
    loadPrevMessage: jest.fn(),
    loadNextMessage: jest.fn(),
    replyToLastPost: jest.fn(),
};

// Opens the field picker from the + menu's Add attributes row. Both composers
// can be mounted at once, hence the index.
async function openAttributesPicker(composerIndex = 0) {
    await userEvent.click(screen.getAllByRole('button', {name: 'Message options'})[composerIndex]);
    await userEvent.click(await screen.findByRole('menuitem', {name: 'Add attributes'}));
    await screen.findByRole('menu', {name: 'Add an attribute'});
}

describe('components/avanced_text_editor/advanced_text_editor', () => {
    afterEach(() => {
        jest.useRealTimers();
    });

    describe('keyDown behavior', () => {
        it('ESC should blur the input', async () => {
            jest.useFakeTimers();
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(initialState, {
                    entities: {
                        roles: {
                            roles: {
                                user_roles: {permissions: [Permissions.CREATE_POST]},
                            },
                        },
                    },
                }),
            );
            const textbox = screen.getByTestId('post_textbox');

            await userEvent.type(textbox, 'something{escape}', {advanceTimers: jest.advanceTimersByTime});

            expect(textbox).not.toHaveFocus();
            expect(mockedUpdateDraft).not.toHaveBeenCalled();
        });

        it('ESC should blur the input and reset draft when in editing mode', async () => {
            jest.useFakeTimers();
            const props = {
                ...baseProps,
                isInEditMode: true,
            };
            renderWithContext(
                <AdvancedTextEditor
                    {...props}
                />,
                mergeObjects(initialState, {
                    entities: {
                        roles: {
                            roles: {
                                user_roles: {permissions: [Permissions.CREATE_POST]},
                            },
                        },
                    },
                }),
            );
            const textbox = screen.getByTestId('edit_textbox');
            await userEvent.type(textbox, 'something{escape}', {advanceTimers: jest.advanceTimersByTime});
            expect(textbox).not.toHaveFocus();

            // save is called with a short delayed after pressing escape key
            jest.advanceTimersByTime(Constants.SAVE_DRAFT_TIMEOUT + 50);
            expect(mockedRemoveDraft).toHaveBeenCalled();
            expect(mockedUpdateDraft).not.toHaveBeenCalled();
        });
    });

    it('should set the textbox value to an existing draft on mount and when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'original draft',
                            }),
                        },
                        [StoragePrefixes.DRAFT + otherChannelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'a different draft',
                            }),
                        },
                    },
                },
            }),
        );

        expect(screen.getByPlaceholderText('Write to Test Channel')).toHaveValue('original draft');

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(screen.getByPlaceholderText('Write to Other Channel')).toHaveValue('a different draft');
    });

    it('should mount and send when rootId is omitted, as plugins may do via window.Components', async () => {
        // Plugins reach AdvancedTextEditor through the untyped window.Components bridge, so
        // TypeScript cannot enforce the required rootId prop. An undefined rootId used to
        // mismatch the draft's '' on every render pass, throwing React error #301 on mount
        // and, once mounted, leaving the post-submit draft reset silently dropped.
        const message = 'a message sent from a composer without a rootId';

        renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
                rootId={undefined as unknown as string}
            />,
            mergeObjects(initialState, {
                entities: {
                    roles: {
                        roles: {
                            user_roles: {permissions: [Permissions.CREATE_POST]},
                        },
                    },
                },
            }),
        );

        const textbox = screen.getByTestId('post_textbox');

        // SuggestionBox listens to onInput, not onChange.
        fireEvent.input(textbox, {target: {value: message}});
        expect(textbox).toHaveValue(message);

        await act(async () => {
            fireEvent.click(screen.getByTestId('SendMessageButton'));
        });

        expect(mockedOnSubmit).toHaveBeenCalledWith(
            channelId,
            '',
            expect.objectContaining({message, channelId, rootId: ''}),
            expect.anything(),
            undefined,
        );
        expect(textbox).toHaveValue('');
    });

    it('should announce Message Sent after each successful submit without a literal &nbsp;', async () => {
        renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                entities: {
                    roles: {
                        roles: {
                            user_roles: {permissions: [Permissions.CREATE_POST]},
                        },
                    },
                },
            }),
        );
        const textbox = screen.getByTestId('post_textbox');
        const status = () => screen.getByTestId('message-status') as HTMLElement;

        fireEvent.input(textbox, {target: {value: 'first message'}});
        await act(async () => {
            fireEvent.click(screen.getByTestId('SendMessageButton'));
        });
        expect(status().textContent).toBe('Message Sent');

        fireEvent.input(textbox, {target: {value: 'second message'}});
        await act(async () => {
            fireEvent.click(screen.getByTestId('SendMessageButton'));
        });
        expect(status().textContent).not.toContain('&nbsp;');
        expect(status().textContent).toBe('Message Sent\u00a0');

        fireEvent.input(textbox, {target: {value: 'third message'}});
        await act(async () => {
            fireEvent.click(screen.getByTestId('SendMessageButton'));
        });
        expect(status().textContent).toBe('Message Sent');
    });

    it('should not announce Message Sent when submit fails', async () => {
        mockedOnSubmit.mockImplementationOnce((() => () => Promise.resolve({error: {message: 'failed', server_error_id: 'api.error'}})) as unknown as typeof onSubmit);

        renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                entities: {
                    roles: {
                        roles: {
                            user_roles: {permissions: [Permissions.CREATE_POST]},
                        },
                    },
                },
            }),
        );
        const textbox = screen.getByTestId('post_textbox');
        fireEvent.input(textbox, {target: {value: 'message that fails'}});
        await act(async () => {
            fireEvent.click(screen.getByTestId('SendMessageButton'));
        });

        const status = screen.getByTestId('message-status') as HTMLElement;
        expect(status.textContent).not.toContain('Message Sent');
    });

    it('should submit a destination-owned draft while the textbox still holds the previous channel value', async () => {
        const sourceDraft = 'stale draft from the source channel';
        const destinationMessage = 'new message composed for the destination channel';
        const sourceFileInfo = TestHelper.getFileInfoMock({id: 'source-file-id', name: 'source-file.txt'});
        const destinationFileInfo = TestHelper.getFileInfoMock({id: 'destination-file-id', name: 'destination-file.txt'});
        const sourceMetadata = {priority: {priority: PostPriority.URGENT}, files: [sourceFileInfo]};
        const destinationMetadata = {priority: {priority: PostPriority.IMPORTANT}, files: [destinationFileInfo]};
        const sourceProps = {sourceOnly: 'source-prop'};
        const destinationProps = {destinationOnly: 'destination-prop'};
        const typeOnSwitchRef = {current: false};

        function Harness({editorChannelId}: {editorChannelId: string}) {
            const [sendDestinationMessage, setSendDestinationMessage] = React.useState(false);

            // Cmd+K can focus the composer after channelId updates but before the
            // composer's effect replaces the local draft. Layout effects run before
            // that effect, so typing here lands in the window the user reported.
            React.useLayoutEffect(() => {
                if (!typeOnSwitchRef.current) {
                    return;
                }
                typeOnSwitchRef.current = false;

                const textbox = screen.getByPlaceholderText('Write to Other Channel');
                expect(textbox).toHaveValue(sourceDraft);

                // SuggestionBox listens to onInput, not onChange. Dispatched directly instead of
                // with fireEvent because fireEvent opens a nested act(...) scope, which React
                // rejects while it's already flushing this commit.
                textbox.dispatchEvent(createEvent.input(textbox, {target: {value: destinationMessage}}));
                setSendDestinationMessage(true);
            }, [editorChannelId]);

            // The typed message is applied on the next render, still before the
            // draft-swap effect, so sending from this layout effect submits while
            // draft.channelId is still the source channel.
            React.useLayoutEffect(() => {
                if (!sendDestinationMessage) {
                    return;
                }

                screen.getByTestId('SendMessageButton').click();
            }, [sendDestinationMessage]);

            return (
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={editorChannelId}
                />
            );
        }

        const {rerender} = renderWithContext(
            <Harness editorChannelId={channelId}/>,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: sourceDraft,
                                channelId,
                                metadata: sourceMetadata,
                                type: PostTypes.BURN_ON_READ as PostType,
                                props: sourceProps,
                            }),
                        },
                        [StoragePrefixes.DRAFT + otherChannelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: '',
                                channelId: otherChannelId,
                                metadata: destinationMetadata,
                                type: PostTypes.ME as PostType,
                                props: destinationProps,
                            }),
                        },
                    },
                },
            }),
        );

        expect(screen.getByPlaceholderText('Write to Test Channel')).toHaveValue(sourceDraft);

        typeOnSwitchRef.current = true;
        rerender(<Harness editorChannelId={otherChannelId}/>);

        await act(async () => {
            await Promise.resolve();
        });

        expect(mockedOnSubmit).toHaveBeenCalledWith(
            otherChannelId,
            '',
            expect.objectContaining({
                message: destinationMessage,
                channelId: otherChannelId,
                rootId: '',
                fileInfos: [destinationFileInfo],
                metadata: destinationMetadata,
                type: PostTypes.ME,
                props: destinationProps,
            }),
            expect.anything(),
            undefined,
        );
        expect(mockedOnSubmit).toHaveBeenCalledWith(
            otherChannelId,
            '',
            expect.not.objectContaining({
                fileInfos: [sourceFileInfo],
                metadata: sourceMetadata,
                type: PostTypes.BURN_ON_READ,
                props: sourceProps,
            }),
            expect.anything(),
            undefined,
        );
    });

    it('should persist text typed during a channel switch only under the destination draft', async () => {
        jest.useFakeTimers();

        const sourceDraft = 'stale draft from the source channel';
        const destinationMessage = 'new message composed for the destination channel';
        const sourceFileInfo = TestHelper.getFileInfoMock({id: 'source-file-id', name: 'source-file.txt'});
        const destinationFileInfo = TestHelper.getFileInfoMock({id: 'destination-file-id', name: 'destination-file.txt'});
        const sourceMetadata = {priority: {priority: PostPriority.URGENT}, files: [sourceFileInfo]};
        const destinationMetadata = {priority: {priority: PostPriority.IMPORTANT}, files: [destinationFileInfo]};
        const sourceProps = {sourceOnly: 'source-prop'};
        const destinationProps = {destinationOnly: 'destination-prop'};
        const typeOnSwitchRef = {current: false};

        function Harness({editorChannelId}: {editorChannelId: string}) {
            React.useLayoutEffect(() => {
                if (!typeOnSwitchRef.current) {
                    return;
                }
                typeOnSwitchRef.current = false;

                const textbox = screen.getByPlaceholderText('Write to Other Channel');
                expect(textbox).toHaveValue(sourceDraft);

                // Dispatched directly instead of with fireEvent because fireEvent opens a nested
                // act(...) scope, which React rejects while it's already flushing this commit.
                textbox.dispatchEvent(createEvent.input(textbox, {target: {value: destinationMessage}}));
            }, [editorChannelId]);

            return (
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={editorChannelId}
                />
            );
        }

        const {rerender} = renderWithContext(
            <Harness editorChannelId={channelId}/>,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: sourceDraft,
                                channelId,
                                metadata: sourceMetadata,
                                type: PostTypes.BURN_ON_READ as PostType,
                                props: sourceProps,
                            }),
                        },
                        [StoragePrefixes.DRAFT + otherChannelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: '',
                                channelId: otherChannelId,
                                metadata: destinationMetadata,
                                type: PostTypes.ME as PostType,
                                props: destinationProps,
                            }),
                        },
                    },
                },
            }),
        );

        mockedUpdateDraft.mockClear();
        typeOnSwitchRef.current = true;
        rerender(<Harness editorChannelId={otherChannelId}/>);

        await act(async () => {
            await Promise.resolve();
        });

        act(() => {
            jest.advanceTimersByTime(Constants.SAVE_DRAFT_TIMEOUT + 50);
        });

        expect(mockedUpdateDraft).toHaveBeenCalledWith(
            StoragePrefixes.DRAFT + otherChannelId,
            expect.objectContaining({
                message: destinationMessage,
                channelId: otherChannelId,
                rootId: '',
                fileInfos: [destinationFileInfo],
                metadata: destinationMetadata,
                type: PostTypes.ME,
                props: destinationProps,
            }),
            '',
        );
        expect(mockedUpdateDraft).not.toHaveBeenCalledWith(
            StoragePrefixes.DRAFT + channelId,
            expect.objectContaining({message: destinationMessage}),
            expect.anything(),
        );
        expect(mockedUpdateDraft).not.toHaveBeenCalledWith(
            StoragePrefixes.DRAFT + otherChannelId,
            expect.objectContaining({
                fileInfos: [sourceFileInfo],
                metadata: sourceMetadata,
                type: PostTypes.BURN_ON_READ,
                props: sourceProps,
            }),
            expect.anything(),
        );
    });

    describe('rich text editor tour tip', () => {
        const plusTourSeen = {
            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                name: currentUserId,
                user_id: currentUserId,
                value: '1',
            },
        };
        const stateWithPostPermission = mergeObjects(initialState, {
            entities: {
                roles: {
                    roles: {
                        user_roles: {permissions: [Permissions.CREATE_POST]},
                    },
                },
                preferences: {myPreferences: plusTourSeen},
            },
        });

        it('should show on the message box in the channel composer for markdown users', () => {
            const {container} = renderWithContext(<AdvancedTextEditor {...baseProps}/>, stateWithPostPermission);

            expect(container.querySelector('.AdvancedTextEditor__message')).toContainElement(screen.getByTestId('wysiwyg-editor-tour'));
        });

        it('should wait until the plus button tour has been seen', () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                mergeObjects(initialState, {
                    entities: {roles: {roles: {user_roles: {permissions: [Permissions.CREATE_POST]}}}},
                }),
            );

            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
        });

        it.each([
            ['thread replies', {rootId: 'root_post_id'}],
            ['post edits', {isInEditMode: true}],
        ])('should not show for %s', (_, props) => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    {...props}
                />,
                stateWithPostPermission,
            );

            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
        });

        it('should not show while message preview is active', async () => {
            renderWithContext(<AdvancedTextEditor {...baseProps}/>, stateWithPostPermission);

            await userEvent.type(screen.getByPlaceholderText('Write to Test Channel'), 'some text');
            expect(screen.getByTestId('wysiwyg-editor-tour')).toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'preview'}));
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
        });
    });

    describe('with the rich text editor', () => {
        // jsdom doesn't lay out ranges, which the editor measures to scroll on focus.
        beforeAll(() => {
            Range.prototype.getClientRects = () => [] as unknown as DOMRectList;
            Range.prototype.getBoundingClientRect = () => ({top: 0, right: 0, bottom: 0, left: 0, width: 0, height: 0}) as DOMRect;
        });

        afterAll(() => {
            delete (Range.prototype as Partial<Range>).getClientRects;
            delete (Range.prototype as Partial<Range>).getBoundingClientRect;
        });

        const renderRichTextEditor = () => {
            const result = renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                mergeObjects(initialState, {
                    entities: {
                        preferences: {
                            myPreferences: {
                                [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                    category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                    name: Preferences.WYSIWYG_EDITOR,
                                    user_id: currentUserId,
                                    value: 'true',
                                },
                            },
                        },
                    },
                }),
            );
            const typeInEditor = (text: string) => act(() => {
                const editor = (result.container.querySelector('.ProseMirror') as HTMLElement & {editor: Editor}).editor;
                editor.view.dispatch(editor.state.tr.insertText(text));
            });
            return {...result, typeInEditor};
        };

        it('should leave preview when the editor preference changes elsewhere', async () => {
            const {container, updateStoreState} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    rootId='root_post_id'
                />,
                mergeObjects(initialState, {
                    entities: {roles: {roles: {user_roles: {permissions: [Permissions.CREATE_POST]}}}},
                }),
            );

            await userEvent.type(screen.getByPlaceholderText('Reply to this thread...'), 'some text');
            await userEvent.click(screen.getByRole('button', {name: 'preview'}));
            expect(container.querySelector('.textarea-wrapper-preview')).toBeInTheDocument();

            updateStoreState({
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                name: Preferences.WYSIWYG_EDITOR,
                                user_id: currentUserId,
                                value: 'true',
                            },
                        },
                    },
                },
            });

            expect(container.querySelector('.WysiwygEditor .ProseMirror')).toBeInTheDocument();

            updateStoreState({
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                name: Preferences.WYSIWYG_EDITOR,
                                user_id: currentUserId,
                                value: 'false',
                            },
                        },
                    },
                },
            });

            expect(container.querySelector('.textarea-wrapper-preview')).not.toBeInTheDocument();
        });

        it('should save and show rich text typed right before a channel switch without waiting', () => {
            jest.useFakeTimers();
            const {rerender, typeInEditor} = renderRichTextEditor();

            typeInEditor('typed before leaving');
            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={otherChannelId}
                />,
            );

            expect(mockedUpdateDraft).toHaveBeenCalledWith(
                StoragePrefixes.DRAFT + channelId,
                expect.objectContaining({message: 'typed before leaving', show: true}),
                '',
                true,
            );
        });

        it('should save rich text typed right before a channel switch when the next channel changes too', () => {
            jest.useFakeTimers();
            const {rerender, typeInEditor} = renderRichTextEditor();

            typeInEditor('typed in the first channel');
            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={otherChannelId}
                />,
            );
            typeInEditor('typed in the next channel');
            act(() => {
                jest.advanceTimersByTime(Constants.SAVE_DRAFT_TIMEOUT + 50);
            });

            expect(mockedUpdateDraft).toHaveBeenCalledWith(
                StoragePrefixes.DRAFT + channelId,
                expect.objectContaining({message: 'typed in the first channel'}),
                '',
                true,
            );
        });

        it('should send rich text whose debounced change fired right before Enter', () => {
            jest.useFakeTimers();
            const {container, typeInEditor} = renderRichTextEditor();
            typeInEditor('sent right after the debounce');
            act(() => {
                jest.advanceTimersByTime(99);
            });

            // Like a browser, fire the 100 ms debounce and the key press outside act, with no render in between.
            const reactGlobals = globalThis as {IS_REACT_ACT_ENVIRONMENT?: boolean};
            const actEnvironment = reactGlobals.IS_REACT_ACT_ENVIRONMENT;
            reactGlobals.IS_REACT_ACT_ENVIRONMENT = false;
            try {
                jest.advanceTimersToNextTimer();
                (container.querySelector('.ProseMirror') as HTMLElement).dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true, cancelable: true}));
            } finally {
                reactGlobals.IS_REACT_ACT_ENVIRONMENT = actEnvironment;
            }

            expect(mockedOnSubmit).toHaveBeenCalledWith(
                channelId,
                '',
                expect.objectContaining({message: 'sent right after the debounce'}),
                expect.anything(),
                undefined,
            );
        });

        it('does not flip closed-bar WYSIWYG layout when plus-overlay padding changes', () => {
            const origGetComputedStyle = window.getComputedStyle;
            const origGetBoundingClientRect = Range.prototype.getBoundingClientRect;
            const origResizeObserver = global.ResizeObserver;

            const observers: Array<() => void> = [];
            global.ResizeObserver = class {
                private cb: ResizeObserverCallback;
                constructor(cb: ResizeObserverCallback) {
                    this.cb = cb;
                    observers.push(() => this.cb([], this as unknown as ResizeObserver));
                }
                observe() {}
                unobserve() {}
                disconnect() {}
            } as unknown as typeof ResizeObserver;

            // Text width (310) + base horizontal padding (32) = 342 < roomBesideButtons (350),
            // whereas text width (310) + plus-overlay padding (46 + 16 = 62) = 372 >= 350.
            // Without invariant padding measurement, toggling --plus-overlay oscillates.
            let mockedRangeWidth = 310;
            Range.prototype.getBoundingClientRect = () => ({
                width: mockedRangeWidth,
                height: 20,
                top: 0,
                left: 0,
                bottom: 20,
                right: mockedRangeWidth,
                x: 0,
                y: 0,
                toJSON: () => ({}),
            });

            jest.spyOn(window, 'getComputedStyle').mockImplementation((el: Element) => {
                const real = origGetComputedStyle(el);
                if (el.classList?.contains('ProseMirror')) {
                    const hasOverlay = Boolean(el.closest('.AdvancedTextEditor--plus-overlay'));
                    return {
                        ...real,
                        paddingLeft: hasOverlay ? '46px' : '16px',
                        paddingRight: '16px',
                    } as CSSStyleDeclaration;
                }
                return real;
            });

            try {
                const result = renderWithContext(
                    <AdvancedTextEditor {...baseProps}/>,
                    mergeObjects(initialState, {
                        entities: {
                            general: {config: {FeatureFlagWysiwygEditor: 'true'}},
                            preferences: {
                                myPreferences: {
                                    [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                        category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                        name: Preferences.WYSIWYG_EDITOR,
                                        user_id: currentUserId,
                                        value: 'true',
                                    },
                                    [`${Preferences.ADVANCED_TEXT_EDITOR}--post`]: {
                                        category: Preferences.ADVANCED_TEXT_EDITOR,
                                        name: 'post',
                                        user_id: currentUserId,
                                        value: 'true',
                                    },
                                },
                            },
                        },
                        storage: {
                            storage: {
                                [StoragePrefixes.DRAFT + channelId]: {
                                    value: TestHelper.getPostDraftMock({message: 'short line near threshold'}),
                                },
                            },
                        },
                    }),
                );

                const editorRoot = result.container.querySelector('.AdvancedTextEditor') as HTMLElement;
                const cell = result.container.querySelector('.AdvancedTextEditor__cell') as HTMLElement;
                const sendButton = result.getByTestId('SendMessageButton');
                const actions = Array.from(cell.children).find((el) => el.contains(sendButton)) as HTMLElement;

                // cell (500) - actions (104) - PLUS_ROW_CLEARANCE (46) = 350 roomBesideButtons
                Object.defineProperty(cell, 'offsetWidth', {configurable: true, value: 500});
                Object.defineProperty(actions, 'offsetWidth', {configurable: true, value: 104});

                // Trigger ResizeObserver measurements multiple times to verify stability.
                for (let i = 0; i < 3; i++) {
                    act(() => {
                        observers.forEach((cb) => cb());
                    });
                    expect(editorRoot).toHaveClass('AdvancedTextEditor--plus-overlay');
                }

                // Confirm the 350px threshold is genuinely exercised: 330 + 32 = 362 >= 350 drops --plus-overlay.
                mockedRangeWidth = 330;
                act(() => {
                    observers.forEach((cb) => cb());
                });
                expect(editorRoot).not.toHaveClass('AdvancedTextEditor--plus-overlay');
            } finally {
                jest.restoreAllMocks();
                Range.prototype.getBoundingClientRect = origGetBoundingClientRect;
                global.ResizeObserver = origResizeObserver;
            }
        });
    });

    it('should save a new draft when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            initialState,
        );

        await userEvent.type(screen.getByPlaceholderText('Write to Test Channel'), 'some text');

        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(mockedUpdateDraft).toHaveBeenCalled();
        expect(mockedUpdateDraft.mock.calls[0][1]).toMatchObject({
            message: 'some text',
            show: true,
        });
    });

    it('should not adopt the previous channel draft when a submit resolves after a channel switch', async () => {
        let resolveSubmit = () => {};
        mockedOnSubmit.mockImplementation((() => () => new Promise((resolve) => {
            resolveSubmit = () => resolve({data: true});
        })) as unknown as typeof onSubmit);

        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            initialState,
        );

        await userEvent.type(screen.getByPlaceholderText('Write to Test Channel'), 'first message');
        await userEvent.click(screen.getByTestId('SendMessageButton'));

        // The channel switches while that submit is still in flight, exactly as
        // /msg does when redirecting to a DM that already exists in the store.
        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        // Now the in-flight submit resolves and clears the origin channel's draft.
        await act(async () => {
            resolveSubmit();
        });

        await userEvent.type(screen.getByPlaceholderText('Write to Other Channel'), 'second message');

        // Switching away flushes the composer's draft, revealing which channel it
        // believes it belongs to. Before the fix this was the origin channel, so
        // the message would have posted there.
        mockedUpdateDraft.mockClear();
        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={channelId}
            />,
        );

        expect(mockedUpdateDraft).toHaveBeenCalled();
        expect(mockedUpdateDraft.mock.calls[0][1]).toMatchObject({
            message: 'second message',
            channelId: otherChannelId,
        });
    });

    it('should not adopt the previous thread draft when a submit resolves after a thread switch', async () => {
        let resolveSubmit = () => {};
        mockedOnSubmit.mockImplementation((() => () => new Promise((resolve) => {
            resolveSubmit = () => resolve({data: true});
        })) as unknown as typeof onSubmit);

        const firstThreadId = 'thread_1';
        const secondThreadId = 'thread_2';

        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
                rootId={firstThreadId}
            />,
            initialState,
        );

        await userEvent.type(screen.getByPlaceholderText('Reply to this thread...'), 'first reply');
        await userEvent.click(screen.getByTestId('SendMessageButton'));

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                rootId={secondThreadId}
            />,
        );

        await act(async () => {
            resolveSubmit();
        });

        await userEvent.type(screen.getByPlaceholderText('Reply to this thread...'), 'second reply');

        mockedUpdateDraft.mockClear();
        rerender(
            <AdvancedTextEditor
                {...baseProps}
                rootId={firstThreadId}
            />,
        );

        expect(mockedUpdateDraft).toHaveBeenCalled();
        expect(mockedUpdateDraft.mock.calls[0][1]).toMatchObject({
            message: 'second reply',
            channelId,
            rootId: secondThreadId,
        });
    });

    it('MM-60541 should not save an unmodified draft when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'original draft',
                            }),
                        },
                    },
                },
            }),
        );

        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(mockedUpdateDraft).not.toHaveBeenCalled();
    });

    it('should save an updated draft when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'original draft',
                            }),
                        },
                    },
                },
            }),
        );

        await userEvent.type(screen.getByPlaceholderText('Write to Test Channel'), ' plus some new text');

        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(mockedUpdateDraft).toHaveBeenCalled();
        expect(mockedUpdateDraft.mock.calls[0][1]).toMatchObject({
            message: 'original draft plus some new text',
            show: true,
        });
    });

    it('MM-69928 should not create a synced/visible draft when editing a post and unmounting', async () => {
        const editStorageKey = StoragePrefixes.EDIT_DRAFT + 'post_id_1';
        const {unmount} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
                postId='post_id_1'
                isInEditMode={true}
                storageKey={editStorageKey}
            />,
            mergeObjects(initialState, {
                entities: {
                    general: {
                        config: {
                            AllowSyncedDrafts: 'true',
                        },
                    },
                },
                storage: {
                    storage: {
                        [editStorageKey]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'original message',
                                channelId,
                            }),
                        },
                    },
                },
            }),
        );

        await userEvent.type(screen.getByTestId('edit_textbox'), ' edited');

        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        unmount();

        // The edit content may be persisted locally, but it must never be flagged
        // as visible (show) or synced to the server (save), which would surface it
        // as a draft in the drafts UI.
        mockedUpdateDraft.mock.calls.forEach((call) => {
            expect(call[1]).not.toMatchObject({show: true});
            expect(call[3]).toBeFalsy();
        });
    });

    it('should deleted a deleted draft when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'original draft',
                            }),
                        },
                    },
                },
            }),
        );

        await userEvent.clear(screen.getByPlaceholderText('Write to Test Channel'));

        expect(mockedRemoveDraft).not.toHaveBeenCalled();
        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(mockedRemoveDraft).toHaveBeenCalled();
        expect(mockedUpdateDraft).not.toHaveBeenCalled();
    });

    it('MM-60541 should not attempt to delete a non-existent draft when changing channels', async () => {
        const {rerender} = renderWithContext(
            <AdvancedTextEditor
                {...baseProps}
            />,
            initialState,
        );

        expect(mockedRemoveDraft).not.toHaveBeenCalled();
        expect(mockedUpdateDraft).not.toHaveBeenCalled();

        rerender(
            <AdvancedTextEditor
                {...baseProps}
                channelId={otherChannelId}
            />,
        );

        expect(mockedRemoveDraft).not.toHaveBeenCalled();
        expect(mockedUpdateDraft).not.toHaveBeenCalled();
    });

    it('should show @mention warning when a mention exists in the message', () => {
        const props = {
            ...baseProps,
            rootId: 'post_id_1',
            isInEditMode: true,
        };

        renderWithContext(
            <AdvancedTextEditor
                {...props}
            />,
            mergeObjects(initialState, {
                storage: {
                    storage: {
                        [StoragePrefixes.COMMENT_DRAFT + 'post_id_1']: {
                            value: TestHelper.getPostDraftMock({
                                message: 'mentioning @user',
                            }),
                        },
                    },
                },
            }),
        );

        expect(screen.getByText('Editing this message with an \'@mention\' will not notify the recipient.')).toBeVisible();
    });

    it('should have file upload overlay', () => {
        const props: Props = {
            ...baseProps,
        };

        const {container, rerender} = renderWithContext(
            <AdvancedTextEditor
                {...props}
            />,
        );
        expect(container.querySelector('#createPostFileDropOverlay')).toBeVisible();

        props.rootId = 'post_id_1';
        rerender(<AdvancedTextEditor {...props}/>);
        expect(container.querySelector('#createCommentFileDropOverlay')).toBeVisible();

        // in center channel editing a post
        props.isInEditMode = true;
        rerender(<AdvancedTextEditor {...props}/>);
        expect(container.querySelector('#editPostFileDropOverlay')).toBeVisible();

        // in RHS editing a post
        props.location = Locations.RHS_COMMENT;
        rerender(<AdvancedTextEditor {...props}/>);
        expect(container.querySelector('#editPostFileDropOverlay')).toBeVisible();

        // in threads
        props.isThreadView = true;
        rerender(<AdvancedTextEditor {...props}/>);
        expect(container.querySelector('#editPostFileDropOverlay')).toBeVisible();
    });

    describe('emoji picker', () => {
        const testState = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        EnableEmojiPicker: 'true',
                    },
                },
            },
        });

        it('should add emojis to the end of the text', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                testState,
            );

            const textbox = screen.getByPlaceholderText('Write to Test Channel') as HTMLTextAreaElement;

            expect(textbox).toHaveValue('');

            // The formatting-bar control opens the picker from that button.
            await userEvent.click(screen.getByRole('button', {name: 'select an emoji'}));
            await waitFor(() => {
                expect(screen.getByRole('button', {name: 'blush emoji'})).toBeInTheDocument();
            });
            expect(screen.queryByRole('menu', {name: 'Message options'})).not.toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'blush emoji'}));
            await waitFor(() => {
                expect(screen.queryByRole('button', {name: 'blush emoji'})).not.toBeInTheDocument();
            });

            expect(textbox).toHaveFocus();
            expect(textbox).toHaveValue('\uD83D\uDE0A ');
            expect(textbox.selectionStart).toEqual(3);
            expect(textbox.selectionEnd).toEqual(3);

            // Do it again
            await userEvent.click(screen.getByRole('button', {name: 'select an emoji'}));
            await waitFor(() => {
                expect(screen.getByRole('button', {name: 'relaxed emoji'})).toBeInTheDocument();
            });
            await userEvent.click(screen.getByRole('button', {name: 'relaxed emoji'}));

            expect(textbox).toHaveFocus();
            expect(textbox).toHaveValue('\uD83D\uDE0A \u263A\uFE0F ');
            expect(textbox.selectionStart).toEqual(6);
            expect(textbox.selectionEnd).toEqual(6);
        });

        it('should add a space after the existing text if needed', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                testState,
            );

            const textbox = screen.getByPlaceholderText('Write to Test Channel') as HTMLTextAreaElement;

            await userEvent.type(textbox, 'This is some text');

            expect(textbox).toHaveValue('This is some text');

            // Open the emoji picker and select an emoji
            await userEvent.click(screen.getByRole('button', {name: 'select an emoji'}));
            await waitFor(() => {
                expect(screen.getByRole('button', {name: 'blush emoji'})).toBeInTheDocument();
            });
            await userEvent.click(screen.getByRole('button', {name: 'blush emoji'}));

            expect(textbox).toHaveFocus();
            expect(textbox).toHaveValue('This is some text \uD83D\uDE0A ');
            expect(textbox.selectionStart).toEqual(21);
            expect(textbox.selectionEnd).toEqual(21);
        });

        it('should be able to add an emoji in the middle of the text', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                testState,
            );

            const textbox = screen.getByPlaceholderText('Write to Test Channel') as HTMLTextAreaElement;

            await userEvent.type(textbox, 'aaabbb');
            expect(textbox).toHaveValue('aaabbb');

            // Move into the middle of the text
            await userEvent.keyboard('{ArrowLeft}{ArrowLeft}{ArrowLeft}');

            expect(textbox).toHaveValue('aaabbb');

            // Open the emoji picker and select an emoji
            await userEvent.click(screen.getByRole('button', {name: 'select an emoji'}));
            await waitFor(() => {
                expect(screen.getByRole('button', {name: 'blush emoji'})).toBeInTheDocument();
            });
            await userEvent.click(screen.getByRole('button', {name: 'blush emoji'}));

            expect(textbox).toHaveFocus();
            expect(textbox).toHaveValue('aaa \uD83D\uDE0A bbb');
            expect(textbox.selectionStart).toEqual(7);
            expect(textbox.selectionEnd).toEqual(textbox.selectionEnd);
        });

        it('should be able to add an emoji in the middle of the text without adding an extra space', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                testState,
            );

            const textbox = screen.getByPlaceholderText('Write to Test Channel') as HTMLTextAreaElement;

            await userEvent.type(textbox, 'aaabbb');
            expect(textbox).toHaveValue('aaabbb');

            // Move into the middle of the text
            await userEvent.keyboard('{ArrowLeft}{ArrowLeft}{ArrowLeft} ');

            expect(textbox).toHaveValue('aaa bbb');

            // Open the emoji picker and select an emoji
            await userEvent.click(screen.getByRole('button', {name: 'select an emoji'}));
            await waitFor(() => {
                expect(screen.getByRole('button', {name: 'blush emoji'})).toBeInTheDocument();
            });
            await userEvent.click(screen.getByRole('button', {name: 'blush emoji'}));

            expect(textbox).toHaveFocus();
            expect(textbox).toHaveValue('aaa \uD83D\uDE0A bbb');
            expect(textbox.selectionStart).toEqual(7);
            expect(textbox.selectionEnd).toEqual(textbox.selectionEnd);
        });
    });

    describe('composer placeholder', () => {
        const suffixState = {
            plugins: {
                components: {
                    ComposerPlaceholder: [
                        {
                            id: 'suffix-1',
                            pluginId: 'test-plugin',
                            transform: (placeholder: string) => `${placeholder} (encrypted)`,
                        },
                    ],
                },
            },
        };

        it('appends registered suffix to the composer placeholder', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(initialState, suffixState),
            );

            expect(screen.getByPlaceholderText('Write to Test Channel (encrypted)')).toBeInTheDocument();
        });

        it('appends suffix to the thread-reply placeholder', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    rootId='root-post-id'
                />,
                mergeObjects(initialState, suffixState),
            );

            expect(screen.getByPlaceholderText('Reply to this thread... (encrypted)')).toBeInTheDocument();
        });

        it('appends suffix to the read-only channel placeholder', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(mergeObjects(initialState, suffixState), {
                    entities: {
                        roles: {
                            roles: {
                                user_roles: {permissions: []},
                            },
                        },
                    },
                }),
            );

            expect(screen.getByPlaceholderText(
                'This channel is read-only. Only members with permission can post here. (encrypted)',
            )).toBeInTheDocument();
        });
    });

    describe('composer plus menu', () => {
        const flagOn = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        FeatureFlagPostAttributes: 'true',
                    },
                },
            },
        });

        const openMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: 'Message options'}));
        };

        it('omits Add attributes when no attribute can be added, and offers formatting', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                flagOn,
            );

            await openMenu();

            expect(screen.queryByRole('menuitem', {name: 'Add attributes'})).not.toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Hide formatting'})).toBeInTheDocument();
        });

        describe('plugin upload methods', () => {
            const action = jest.fn();
            const withUploadMethod = mergeObjects(initialState, {
                entities: {
                    general: {
                        config: {
                            EnableFileAttachments: 'true',
                        },
                    },
                },
                plugins: {
                    components: {
                        FileUploadMethod: [{
                            id: 'demo-upload',
                            pluginId: 'demo-plugin',
                            text: 'Upload using Demo Plugin',
                            icon: <i className='fa fa-cloud'/>,
                            action,
                        }],
                    },
                },
            });

            beforeEach(() => {
                action.mockClear();
            });

            it('lists a plugin upload source under Attach files', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withUploadMethod,
                );

                await openMenu();

                expect(screen.getByRole('menuitem', {name: 'Attach files'})).toBeInTheDocument();
                expect(screen.getByRole('menuitem', {name: 'Upload using Demo Plugin'})).toBeInTheDocument();
            });

            it('hands the plugin the composer upload so its files get the usual checks', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withUploadMethod,
                );

                await openMenu();
                await userEvent.click(screen.getByRole('menuitem', {name: 'Upload using Demo Plugin'}));

                expect(action).toHaveBeenCalledTimes(1);
                expect(action).toHaveBeenCalledWith(expect.any(Function));
            });

            it('shows no plugin upload source when uploads are off', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    mergeObjects(withUploadMethod, {
                        entities: {
                            general: {
                                config: {
                                    EnableFileAttachments: 'false',
                                },
                            },
                        },
                    }),
                );

                await openMenu();

                expect(screen.queryByRole('menuitem', {name: 'Upload using Demo Plugin'})).not.toBeInTheDocument();
            });
        });

        it('shows the plus tour tip in the centre channel until it has been seen', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
        });

        it('tells the plus tour that emoji and priority are in the menu when the formatting bar is hidden', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(initialState, {
                    entities: {
                        preferences: {
                            myPreferences: {
                                [`${Preferences.ADVANCED_TEXT_EDITOR}--post`]: {
                                    category: Preferences.ADVANCED_TEXT_EDITOR,
                                    name: 'post',
                                    user_id: currentUserId,
                                    value: 'true',
                                },
                            },
                        },
                    },
                }),
            );

            const tourPoint = screen.getByTestId('composer-plus-tour');
            await userEvent.click(within(tourPoint).getByTestId('pulsating_dot'));

            // Tip card waits for the + menu anchor before mounting.
            expect(await screen.findByText('Attach files, add an emoji, set a priority, and open formatting from this button. Skills and AI rewrite show up here when they are available.')).toBeInTheDocument();
        });

        it('does not show the plus tour tip in a reply', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    location={Locations.RHS_COMMENT}
                    rootId='root-post-id'
                />,
                initialState,
            );

            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
        });

        it('does not show the plus tour tip after it has been seen', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(initialState, {
                    entities: {
                        preferences: {
                            myPreferences: {
                                [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                    category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                    name: currentUserId,
                                    user_id: currentUserId,
                                    value: '1',
                                },
                            },
                        },
                    },
                }),
            );

            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
        });

        it('expands the plus tour tip and keeps it mounted when the plus menu opens', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(((_userId: string, preferences: PreferenceType[]) => (dispatch: (action: {type: string; data: PreferenceType[]}) => void) => {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
                    data: preferences,
                });
                return {data: true};
            }) as unknown as typeof PreferenceActions.savePreferences);

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
            expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Message options'}));

            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();
            expect(screen.getByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Hide formatting'})).toBeInTheDocument();
            expect(savePreferences).not.toHaveBeenCalled();

            savePreferences.mockRestore();
        });

        it('opens the plus tour tip and the plus menu when the pulsing dot is clicked', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            const plusTour = screen.getByTestId('composer-plus-tour');
            await userEvent.click(within(plusTour).getByTestId('pulsating_dot'));

            // Tip card waits for the + menu anchor before mounting.
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();
            expect(await screen.findByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Hide formatting'})).toBeInTheDocument();
        });

        it('lets Escape close the plus menu while the tip stays open so + can reopen it', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            const plusButton = screen.getByRole('button', {name: 'Message options'});
            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();

            await userEvent.keyboard('{Escape}');

            await waitFor(() => expect(plusButton).toHaveAttribute('aria-expanded', 'false'));
            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();

            await userEvent.click(plusButton);
            expect(await screen.findByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            expect(screen.getByText('Message options moved here')).toBeInTheDocument();
        });

        it('does not reopen the plus menu after the composer remounts from a read-only channel', async () => {
            const {replaceStoreState} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            await waitFor(() => {
                expect(screen.getByTestId('composer-plus').querySelector('[aria-expanded="true"]')).toBeInTheDocument();
            });

            // Read-only unmounts the + menu without onClose.
            replaceStoreState(mergeObjects(initialState, {
                entities: {
                    roles: {
                        roles: {
                            user_roles: {permissions: []},
                        },
                    },
                },
            }));
            expect(screen.queryByTestId('composer-plus')).not.toBeInTheDocument();

            replaceStoreState(initialState);

            const plusRoot = screen.getByTestId('composer-plus');
            expect(plusRoot.querySelector('[aria-expanded="true"]')).not.toBeInTheDocument();
            expect(screen.queryByRole('menu', {name: 'Message options'})).not.toBeInTheDocument();
            expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
            expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();
        });

        it('closes the plus menu when Got it dismisses the tour tip', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(((_userId: string, preferences: PreferenceType[]) => (dispatch: (action: {type: string; data: PreferenceType[]}) => void) => {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
                    data: preferences,
                });
                return {data: true};
            }) as unknown as typeof PreferenceActions.savePreferences);

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            const plusButton = screen.getByRole('button', {name: 'Message options'});
            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByRole('menu', {name: 'Message options'})).toBeInTheDocument();
            expect(plusButton).toHaveAttribute('aria-expanded', 'true');
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();

            await userEvent.click(document.getElementById('tipNextButton')!);

            expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();
            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();

            // Compass keeps the menu node briefly for exit motion; aria-expanded reflects closed state.
            expect(plusButton).toHaveAttribute('aria-expanded', 'false');

            savePreferences.mockRestore();
        });
    });

    describe('channel_write_access policy', () => {
        const withWriteDecision = (allowed: boolean) => mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        FeatureFlagPermissionPolicies: 'true',
                    },
                },
                renderPermissions: {
                    byResource: {
                        channel: {
                            [channelId]: {
                                channel_write_access: {allowed, evaluated: true, generation: 1},
                            },
                        },
                    },
                },
            },
        });

        it('disables the editor and explains why when the policy denies', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withWriteDecision(false),
            );

            const textbox = screen.getByPlaceholderText('You do not have permission to post in this channel.');
            expect(textbox).toBeDisabled();
        });

        it('leaves the editor alone when the policy allows', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withWriteDecision(true),
            );

            expect(screen.getByPlaceholderText('Write to Test Channel')).toBeEnabled();
        });

        // The endpoint enforces regardless, and failing closed would grey the composer
        // out on the first visit to every channel.
        it('fails open while no decision has been fetched', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(initialState, {
                    entities: {
                        general: {config: {FeatureFlagPermissionPolicies: 'true'}},
                        renderPermissions: {byResource: {}},
                    },
                }),
            );

            expect(screen.getByPlaceholderText('Write to Test Channel')).toBeEnabled();
        });

        // The policy message wins over the generic read-only one: it names the actual
        // cause, and a session denied by policy usually has the RBAC permission.
        it('reports the policy denial even when RBAC denies too', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(withWriteDecision(false), {
                    entities: {
                        roles: {
                            roles: {
                                user_roles: {permissions: []},
                            },
                        },
                    },
                }),
            );

            expect(screen.getByPlaceholderText(
                'You do not have permission to post in this channel.',
            )).toBeInTheDocument();
        });

        it('disables the edit Save button when the policy denies write access', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                    rootId={'post_id_1'}
                />,
                withWriteDecision(false),
            );

            expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        });

        it('leaves the edit Save button enabled when the policy allows write access', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                    rootId={'post_id_1'}
                />,
                withWriteDecision(true),
            );

            expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
        });
    });

    describe('post attributes button', () => {
        const attributesGroupId = 'post_attributes_group';
        const attributeOptions = [{id: 'opt_secret', name: 'SECRET', color: 'red'}];

        function makeAttributeField(overrides: Partial<PropertyField>): PropertyField {
            return {
                id: 'field_id',
                group_id: attributesGroupId,
                name: 'field',
                type: 'select',
                object_type: 'post',
                target_type: 'system',
                target_id: '',
                attrs: {options: attributeOptions},
                permission_values: 'member',
                create_at: 1,
                update_at: 1,
                delete_at: 0,
                created_by: 'current_user_id',
                updated_by: 'current_user_id',
                ...overrides,
            };
        }

        // Neither field has a chip until the user picks it. `classification`
        // is declared `always`, which makes no difference in the composer: it
        // is offered by the picker like `priority`.
        const priorityField = makeAttributeField({id: 'f_priority', name: 'priority', attrs: {options: attributeOptions, display_name: 'Priority', visibility: 'when_set'}});
        const classificationField = makeAttributeField({id: 'f_classification', name: 'classification', attrs: {options: attributeOptions, display_name: 'Classification', visibility: 'always'}});

        const spareField = makeAttributeField({id: 'f_spare', name: 'spare', attrs: {options: attributeOptions, display_name: 'Spare', visibility: 'when_set'}});

        // A text field draws an input rather than a menu button, and builds its
        // DOM id separately, so it needs its own case where ids could collide.
        const referenceField = makeAttributeField({id: 'f_reference', name: 'reference', type: 'text', attrs: {display_name: 'Reference', visibility: 'always'}});

        function withFields(fields: PropertyField[], flag = 'true') {
            const byId = Object.fromEntries(fields.map((field) => [field.id, field]));

            return mergeObjects(initialState, {
                entities: {
                    general: {
                        config: {
                            FeatureFlagPostAttributes: flag,
                        },
                        license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                    },
                    properties: {
                        fields: {
                            byId,
                            byObjectType: {post: {[attributesGroupId]: byId}},
                        },
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {
                            byId: {[attributesGroupId]: {id: attributesGroupId, name: 'access_control'}},
                            byName: {access_control: {id: attributesGroupId, name: 'access_control'}},
                        },
                    },
                },
            });
        }

        // One field the user can still add, which is what puts the `+` on screen.
        const flagOn = withFields([priorityField]);

        // Picks a field from the + menu's Add attributes row. Both composers
        // can be mounted at once, hence the index. An option field's chip opens
        // its value menu; the first option is picked there, because closing it
        // empty would un-stage the field, and the next step starts from a clean
        // page.
        async function pickFromActionRow(fieldName: string, composerIndex = 0) {
            await openAttributesPicker(composerIndex);
            await userEvent.click(screen.getByTestId(`post-attribute-add-${fieldName}`));
            await waitFor(() => expect(screen.getAllByTestId(`post-attribute-chip-${fieldName}`)).toHaveLength(composerIndex + 1));

            const firstOption = screen.queryAllByRole('menuitemradio')[0];
            if (firstOption) {
                await userEvent.click(firstOption);
                await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
            }
        }

        it('is absent with the feature flag off', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                initialState,
            );

            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
        });

        // The editor never loads fields itself: `loadPostAttributeFields`, called by
        // the channel view and the thread sidebar, does, and its flag gate is tested
        // in `actions/post_attributes.test.ts`. This pins the editor's side: with
        // the flag off it draws nothing even when fields are already in the store,
        // and doesn't start a request of its own.
        it('renders nothing with the flag off even when fields are in the store, and makes no field request of its own', () => {
            const getPropertyFields = jest.spyOn(Client4, 'getPropertyFields');

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, classificationField], 'false'),
            );

            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attributes-composer')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attributes-add')).not.toBeInTheDocument();
            expect(getPropertyFields).not.toHaveBeenCalled();

            getPropertyFields.mockRestore();
        });

        it('is present in the centre channel composer with the flag on', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                flagOn,
            );

            expect(screen.getByTestId('post-attributes-composer-add')).toBeInTheDocument();
        });

        it('is present in the RHS reply composer with the flag on', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    location={Locations.RHS_COMMENT}
                    rootId='root-post-id'
                />,
                flagOn,
            );

            expect(screen.getByTestId('post-attributes-composer-add')).toBeInTheDocument();
        });

        it('is absent when editing an existing post', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                />,
                flagOn,
            );

            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
        });

        it('is a row in the plus menu, not a button beside send', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                flagOn,
            );

            // The picker's trigger is there only to open from the + button. It is invisible.
            expect(screen.getByTestId('post-attributes-composer-add')).toHaveClass('PostAttributesFieldPicker__trigger--hidden');

            await userEvent.click(screen.getByRole('button', {name: 'Message options'}));

            expect(await screen.findByRole('menuitem', {name: 'Add attributes'})).toBeInTheDocument();
        });

        it('opens the field picker, and picking a field stages its chip', async () => {
            // A second field, so there is still something to add afterwards
            // and the button is still on screen to be inspected.
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, spareField]),
            );

            expect(screen.queryByTestId('post-attribute-chip-priority')).not.toBeInTheDocument();

            await openAttributesPicker();

            expect(screen.getByRole('menu', {name: 'Add an attribute'})).toBeInTheDocument();
            await userEvent.click(screen.getByTestId('post-attribute-add-priority'));

            // The picked field's chip arrives with its own menu already open.
            await waitFor(() => expect(screen.getByTestId('post-attribute-chip-priority')).toBeInTheDocument());
            expect(await screen.findByRole('menuitemradio', {name: /^SECRET/})).toBeInTheDocument();
            expect(screen.getByTestId('post-attributes-composer-add')).not.toHaveAttribute('aria-disabled');
        });

        it('draws the chip row above the message box, outside its border', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, spareField]),
            );

            await pickFromActionRow('priority');

            const row = screen.getByTestId('post-attributes-composer');
            const box = document.querySelector('.AdvancedTextEditor__body') as HTMLElement;

            expect(box).not.toContainElement(row);
            expect(row.compareDocumentPosition(box) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
            expect(row.closest('.AdvancedTextEditor__attributes')).not.toBeNull();
        });

        it('offers the fields the inline add control offers', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, spareField, classificationField]),
            );

            // The inline control only exists once something is staged.
            expect(screen.queryByTestId('post-attributes-add')).not.toBeInTheDocument();
            await pickFromActionRow('priority');

            await openAttributesPicker();
            const fromButton = screen.getAllByRole('menuitem').map((item) => item.getAttribute('data-testid'));
            await userEvent.keyboard('{Escape}');
            await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());

            await userEvent.click(screen.getByTestId('post-attributes-add'));
            const fromInline = screen.getAllByRole('menuitem').map((item) => item.getAttribute('data-testid'));

            // `classification` is declared `always` and is offered like the rest.
            expect(fromButton).toEqual(['post-attribute-add-classification', 'post-attribute-add-spare']);
            expect(fromInline).toEqual(fromButton);
        });

        it('is not rendered when the channel declares no attribute the user can add', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([]),
            );

            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
        });

        it('draws no chip for an `always` field until the user picks it, and stages nothing for it', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([classificationField]),
            );

            expect(screen.queryByTestId('post-attributes-composer')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();

            await openAttributesPicker();
            await userEvent.click(screen.getByTestId('post-attribute-add-classification'));
            await waitFor(() => expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument());

            // Picked, but empty: the chip shows the field's name while its menu
            // is open, and nothing is staged for it.
            expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('Classification');
            expect(screen.getByTestId('post-attribute-trigger-classification')).not.toHaveTextContent('SECRET');

            // Closed without a value, it goes again, as any picked option field does.
            await userEvent.keyboard('{Escape}');
            await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
            expect(screen.getByTestId('post-attributes-composer-add')).toBeInTheDocument();
        });

        it('stops rendering both add controls once the last field is picked', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, classificationField]),
            );

            // Nothing is staged, so there is no chip row and no inline control.
            expect(screen.queryByTestId('post-attributes-add')).not.toBeInTheDocument();
            expect(screen.getByTestId('post-attributes-composer-add')).toBeInTheDocument();

            await pickFromActionRow('priority');
            expect(screen.getByTestId('post-attributes-add')).toBeInTheDocument();

            await pickFromActionRow('classification');

            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attributes-add')).not.toBeInTheDocument();
        });

        it('adds each picked chip at the end of the row, after the ones already there', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, classificationField]),
            );

            // Field order is priority, classification; pick them the other way round.
            await pickFromActionRow('classification');
            await pickFromActionRow('priority');

            const chipNames = screen.getAllByTestId(/^post-attribute-chip-/).map((chip) => chip.dataset.testid);
            expect(chipNames).toEqual(['post-attribute-chip-classification', 'post-attribute-chip-priority']);
        });

        it('gives the two add controls their own ids and test ids', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withFields([priorityField, classificationField]),
            );

            await pickFromActionRow('priority');

            const inline = screen.getByTestId('post-attributes-add');
            const button = screen.getByTestId('post-attributes-composer-add');

            expect(new Set([inline.id, button.id]).size).toBe(2);
            expect(inline.id).not.toBe('');
            expect(button.id).not.toBe('');
            expect(inline.getAttribute('aria-controls')).not.toBe(button.getAttribute('aria-controls'));
        });

        it('keeps DOM ids unique with the centre channel and the thread composers side by side', async () => {
            renderWithContext(
                <>
                    <AdvancedTextEditor
                        {...baseProps}
                    />
                    <AdvancedTextEditor
                        {...baseProps}
                        location={Locations.RHS_COMMENT}
                        rootId='root-post-id'
                    />
                </>,
                withFields([priorityField, classificationField]),
            );

            // Both composers have their add controls, and the same field is picked in each.
            expect(screen.getAllByTestId('post-attributes-composer-add')).toHaveLength(2);

            await pickFromActionRow('classification', 0);
            await pickFromActionRow('classification', 1);

            expect(screen.getAllByTestId('post-attribute-trigger-classification')).toHaveLength(2);

            const ids = Array.from(document.querySelectorAll('[id^="postAttribute"]')).map((element) => element.id);

            expect(ids.length).toBeGreaterThanOrEqual(6);
            expect(new Set(ids).size).toBe(ids.length);
        });

        it('keeps a text field\'s input ids unique with the centre channel and the thread composers side by side', async () => {
            renderWithContext(
                <>
                    <AdvancedTextEditor
                        {...baseProps}
                    />
                    <AdvancedTextEditor
                        {...baseProps}
                        location={Locations.RHS_COMMENT}
                        rootId='root-post-id'
                    />
                </>,
                withFields([priorityField, referenceField]),
            );

            // The same text field is picked in both composers. A text chip is
            // an input only while it is being edited, and picking in the
            // thread composer moves focus out of the centre one, so the two
            // inputs are read one after the other. The centre one is given a
            // value first: a text chip left empty is un-staged when it loses
            // focus.
            await pickFromActionRow('reference', 0);
            const centreInput = screen.getByTestId('post-attribute-input-reference');
            const centreId = centreInput.id;
            await userEvent.type(centreInput, 'centre value');

            await pickFromActionRow('reference', 1);
            const inputs = screen.getAllByTestId('post-attribute-input-reference');
            expect(inputs).toHaveLength(1);
            const threadId = inputs[0].id;

            expect(centreId).toMatch(/^postAttributeValueInput-f_reference/);
            expect(threadId).toMatch(/^postAttributeValueInput-f_reference/);
            expect(centreId).not.toBe(threadId);

            const ids = Array.from(document.querySelectorAll('[id^="postAttribute"]')).map((element) => element.id);
            expect(new Set(ids).size).toBe(ids.length);
        });
    });

    describe('quoting text from a post', () => {
        const stateWithDraft = mergeObjects(initialState, {
            entities: {
                roles: {
                    roles: {
                        user_roles: {permissions: [Permissions.CREATE_POST]},
                    },
                },
            },
            storage: {
                storage: {
                    [StoragePrefixes.DRAFT + channelId]: {
                        value: TestHelper.getPostDraftMock({
                            message: 'original draft',
                        }),
                    },
                },
            },
        });

        it('should append the quote to the draft of the matching channel', () => {
            const {store} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                stateWithDraft,
            );

            act(() => {
                store.dispatch(quoteTextInDraft(channelId, '', 'Diam sapien\npellentesque'));
            });

            expect(screen.getByTestId('post_textbox')).toHaveValue('original draft\n\n> Diam sapien\n> pellentesque\n\n');
            expect(store.getState().views.drafts.pendingQuote).toBeNull();
        });

        it('should ignore a quote meant for another channel or thread', () => {
            const {store} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                stateWithDraft,
            );

            act(() => {
                store.dispatch(quoteTextInDraft(channelId, 'some_root_id', 'Diam sapien'));
            });

            expect(screen.getByTestId('post_textbox')).toHaveValue('original draft');
            expect(store.getState().views.drafts.pendingQuote).not.toBeNull();

            act(() => {
                store.dispatch(quoteTextInDraft(otherChannelId, '', 'Diam sapien'));
            });

            expect(screen.getByTestId('post_textbox')).toHaveValue('original draft');
        });

        it('should not quote into a message being edited', () => {
            const {store} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                />,
                stateWithDraft,
            );
            const textbox = screen.getByTestId('edit_textbox');
            const valueBefore = (textbox as HTMLTextAreaElement).value;

            act(() => {
                store.dispatch(quoteTextInDraft(channelId, '', 'Diam sapien'));
            });

            expect(textbox).toHaveValue(valueBefore);
        });
    });

    describe('composer controls and plus menu', () => {
        const chromeState = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        EnableEmojiPicker: 'true',
                        EnableFileAttachments: 'true',
                        PostPriority: 'true',
                        ScheduledPosts: 'true',
                        EnableBurnOnRead: 'true',
                        FeatureFlagPostAttributes: 'true',
                    },
                    license: {
                        IsLicensed: 'true',
                        SkuShortName: 'advanced',
                    },
                },
            },
            plugins: {
                components: {
                    AIActionMenuItem: [{
                        id: 'ai-item',
                        pluginId: 'agents',
                        icon: null,
                        text: 'Use a skill',
                        sortOrder: 0,
                        action: () => {},
                    }],
                },
            },
        });

        const closedBarState = mergeObjects(chromeState, {
            entities: {
                preferences: {
                    myPreferences: {
                        [`${Preferences.ADVANCED_TEXT_EDITOR}--post`]: {
                            category: Preferences.ADVANCED_TEXT_EDITOR,
                            name: 'post',
                            user_id: currentUserId,
                            value: 'true',
                        },
                    },
                },
            },
        });

        const openMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: 'Message options'}));
        };

        const expectBurnBesidePriority = () => {
            const bar = screen.getByTestId('formattingBarContainer');
            const buttons = Array.from(bar.querySelectorAll('button'));
            const priorityIndex = buttons.findIndex((button) => button.getAttribute('aria-label') === 'Message priority');
            const burnIndex = buttons.findIndex((button) => (/burn-on-read/i).test(button.getAttribute('aria-label') || ''));
            expect(priorityIndex).toBeGreaterThanOrEqual(0);
            expect(burnIndex).toBe(priorityIndex + 1);
        };

        it('puts emoji, priority, burn-on-read, and AI actions in the formatting bar, and the rest in the left plus', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                chromeState,
            );

            expect(screen.getByTestId('formattingBarContainer')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Schedule message'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Message priority'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'select an emoji'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: /burn-on-read/i})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'AI Actions'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Message options'})).toBeInTheDocument();
            expect(screen.getByTestId('SendMessageButton')).toBeInTheDocument();
            expect(screen.queryByTestId('post-attributes-composer-add')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'attachment'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'formatting'})).not.toBeInTheDocument();

            const bar = screen.getByTestId('formattingBarContainer');
            expect(bar).toContainElement(screen.getByRole('button', {name: 'Message priority'}));
            expect(bar).toContainElement(screen.getByRole('button', {name: 'select an emoji'}));
            expect(bar).toContainElement(screen.getByRole('button', {name: /burn-on-read/i}));
            expect(bar).toContainElement(screen.getByRole('button', {name: 'AI Actions'}));
            expectBurnBesidePriority();

            await openMenu();
            expect(screen.queryByRole('menuitem', {name: 'Message priority'})).not.toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Emoji'})).not.toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Burn-on-read'})).not.toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Use a skill'})).not.toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Hide formatting'})).toBeInTheDocument();
        });

        it('opens message priority in place of the plus menu when formatting bar is closed', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                closedBarState,
            );

            await openMenu();
            fireEvent.mouseEnter(screen.getByRole('menuitem', {name: 'Message priority', hidden: true}));
            expect(screen.queryByRole('menuitemradio', {name: 'Standard'})).not.toBeInTheDocument();

            fireEvent.click(screen.getByRole('menuitem', {name: 'Message priority', hidden: true}));
            await waitFor(() => {
                expect(screen.queryByRole('menu', {name: 'Message options'})).not.toBeInTheDocument();
                expect(screen.getByRole('menuitemradio', {name: 'Standard'})).toBeInTheDocument();
            });
        });

        it('puts attach, emoji, priority, burn-on-read, skills, and show formatting in the + menu when formatting bar is closed', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                closedBarState,
            );

            await openMenu();

            expect(screen.getByRole('menuitem', {name: 'Attach files'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Emoji'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Message priority'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Burn-on-read'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Use a skill'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Show formatting'})).toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Add attributes'})).not.toBeInTheDocument();
        });

        it('opens the file picker from the + menu', async () => {
            const clickSpy = jest.spyOn(HTMLInputElement.prototype, 'click').mockImplementation(() => {});

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                closedBarState,
            );

            const input = document.querySelector('input.file-attachment-menu-item-input');
            expect(input).toBeInTheDocument();
            expect(input?.closest('[hidden]')).toBeNull();

            const clicksBefore = clickSpy.mock.calls.length;
            await openMenu();
            await userEvent.click(screen.getByRole('menuitem', {name: 'Attach files'}));

            expect(clickSpy.mock.calls.length).toBeGreaterThan(clicksBefore);
            clickSpy.mockRestore();
        });

        it('inserts an emoji chosen from the + menu', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                closedBarState,
            );

            await openMenu();
            await userEvent.click(screen.getByRole('menuitem', {name: 'Emoji'}));
            await waitFor(() => {
                expect(screen.queryByRole('menu', {name: 'Message options'})).not.toBeInTheDocument();
                expect(screen.getByRole('button', {name: 'blush emoji'})).toBeInTheDocument();
            });

            await userEvent.click(screen.getByRole('button', {name: 'blush emoji'}));
            expect(screen.getByTestId('post_textbox')).toHaveValue('\uD83D\uDE0A ');
        });

        it('shows the burn-on-read tour only after plus and rich-text tips, and not with the formatting bar closed', () => {
            const seenPlusAndWysiwyg = mergeObjects(chromeState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                            [`${WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                        },
                    },
                },
            });

            const openBar = renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                seenPlusAndWysiwyg,
            );
            const burnControl = document.querySelector('.BurnOnReadControl');
            expect(burnControl).toBeInTheDocument();
            expect(within(burnControl as HTMLElement).getByTestId('pulsating_dot')).toBeInTheDocument();
            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
            openBar.unmount();

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                mergeObjects(seenPlusAndWysiwyg, {
                    entities: {
                        preferences: {
                            myPreferences: {
                                [`${Preferences.ADVANCED_TEXT_EDITOR}--post`]: {
                                    category: Preferences.ADVANCED_TEXT_EDITOR,
                                    name: 'post',
                                    user_id: currentUserId,
                                    value: 'true',
                                },
                            },
                        },
                    },
                }),
            );
            expect(screen.queryByTestId('formattingBarContainer')).not.toBeInTheDocument();
            expect(document.querySelector('.BurnOnReadControl')).not.toBeInTheDocument();
            expect(screen.queryByTestId('pulsating_dot')).not.toBeInTheDocument();
        });

        it('holds the burn-on-read tour until the composer plus and rich-text tours have been seen', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                chromeState,
            );

            const plusTour = screen.getByTestId('composer-plus-tour');
            expect(plusTour).toBeInTheDocument();
            expect(screen.getByRole('button', {name: /burn-on-read/i})).toBeInTheDocument();
            expect(document.querySelector('.BurnOnReadTourTip')).not.toBeInTheDocument();
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
            await userEvent.click(within(plusTour).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Next');
            expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(3);
        });

        it('opens the next tip card when Next advances the series', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(((_userId: string, preferences: PreferenceType[]) => (dispatch: (action: {type: string; data: PreferenceType[]}) => void) => {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
                    data: preferences,
                });
                return {data: true};
            }) as unknown as typeof PreferenceActions.savePreferences);

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                chromeState,
            );

            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();

            await userEvent.click(document.getElementById('tipNextButton')!);

            expect(await screen.findByTestId('wysiwyg-editor-tour')).toBeInTheDocument();
            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
            expect(await screen.findByText('Try the rich text editor')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Next');

            savePreferences.mockRestore();
        });

        it('opens the previous tip card when Previous goes back in the series', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(((_userId: string, preferences: PreferenceType[]) => (dispatch: (action: {type: string; data: PreferenceType[]}) => void) => {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
                    data: preferences,
                });
                return {data: true};
            }) as unknown as typeof PreferenceActions.savePreferences);

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                chromeState,
            );

            // Start at plus so the multi-tip series is active, then Next to rich-text.
            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();
            await userEvent.click(document.getElementById('tipNextButton')!);

            expect(await screen.findByText('Try the rich text editor')).toBeInTheDocument();
            expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Previous');

            await userEvent.click(document.getElementById('tipPreviousButton')!);

            expect(await screen.findByTestId('composer-plus-tour')).toBeInTheDocument();
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();

            savePreferences.mockRestore();
        });

        it('holds the burn-on-read tour while the rich-text tip is still pending after plus', () => {
            const seenPlus = mergeObjects(chromeState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                        },
                    },
                },
            });

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                seenPlus,
            );

            expect(screen.getByTestId('wysiwyg-editor-tour')).toBeInTheDocument();
            const burnControl = document.querySelector('.BurnOnReadControl');
            expect(burnControl).toBeInTheDocument();
            expect(within(burnControl as HTMLElement).queryByTestId('pulsating_dot')).not.toBeInTheDocument();
        });

        it('shows the burn-on-read tour after plus when rich text is already enabled', async () => {
            const seenPlusWithWysiwyg = mergeObjects(chromeState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                            [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                name: Preferences.WYSIWYG_EDITOR,
                                user_id: currentUserId,
                                value: 'true',
                            },
                        },
                    },
                },
            });

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                seenPlusWithWysiwyg,
            );

            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
            const burnControl = document.querySelector('.BurnOnReadControl');
            expect(burnControl).toBeInTheDocument();
            expect(within(burnControl as HTMLElement).getByTestId('pulsating_dot')).toBeInTheDocument();

            // Only burn remains unseen — standalone CTAs, not series chrome.
            await userEvent.click(within(burnControl as HTMLElement).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Burn-on-read messages')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Try it out');
            expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(0);
            expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Dismiss');
        });

        it('keeps Try now / Dismiss when rich-text is the only remaining tip', async () => {
            const seenPlusNoBurn = mergeObjects(chromeState, {
                entities: {
                    general: {
                        config: {
                            EnableBurnOnRead: 'false',
                        },
                    },
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                        },
                    },
                },
            });

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                seenPlusNoBurn,
            );

            const wysiwygTour = screen.getByTestId('wysiwyg-editor-tour');
            await userEvent.click(within(wysiwygTour).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Try the rich text editor')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Try now');
            expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(0);
            expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Dismiss');
        });

        it('keeps Try now / Dismiss for rich-text even when burn still follows after plus was seen', async () => {
            const seenPlus = mergeObjects(chromeState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                        },
                    },
                },
            });

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                seenPlus,
            );

            const wysiwygTour = screen.getByTestId('wysiwyg-editor-tour');
            await userEvent.click(within(wysiwygTour).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Try the rich text editor')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Try now');
            expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(0);
            expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Dismiss');
        });

        it('holds the burn-on-read tour while the Send Message onboarding tip is active', () => {
            const sendTipActive = mergeObjects(chromeState, {
                entities: {
                    general: {
                        config: {
                            EnableTutorial: 'true',
                        },
                    },
                    preferences: {
                        myPreferences: {
                            [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '1',
                            },
                            [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                name: Preferences.WYSIWYG_EDITOR,
                                user_id: currentUserId,
                                value: 'true',
                            },
                            [`tutorial_step--${currentUserId}`]: {
                                category: 'tutorial_step',
                                name: currentUserId,
                                user_id: currentUserId,
                                value: '3',
                            },
                        },
                    },
                },
            });

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                sendTipActive,
            );

            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
            expect(screen.queryByTestId('wysiwyg-editor-tour')).not.toBeInTheDocument();
            const burnControl = document.querySelector('.BurnOnReadControl');
            expect(burnControl).toBeInTheDocument();
            expect(within(burnControl as HTMLElement).queryByTestId('pulsating_dot')).not.toBeInTheDocument();
        });

        it('keeps Previous on burn after Next advances through the series', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences').mockImplementation(((_userId: string, preferences: PreferenceType[]) => (dispatch: (action: {type: string; data: PreferenceType[]}) => void) => {
                dispatch({
                    type: PreferenceTypes.RECEIVED_PREFERENCES,
                    data: preferences,
                });
                return {data: true};
            }) as unknown as typeof PreferenceActions.savePreferences);

            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                chromeState,
            );

            await userEvent.click(within(screen.getByTestId('composer-plus-tour')).getByTestId('pulsating_dot'));
            expect(await screen.findByText('Message options moved here')).toBeInTheDocument();
            await userEvent.click(document.getElementById('tipNextButton')!);
            expect(await screen.findByText('Try the rich text editor')).toBeInTheDocument();
            await userEvent.click(document.getElementById('tipNextButton')!);

            expect(await screen.findByText('Burn-on-read messages')).toBeInTheDocument();
            expect(document.getElementById('tipNextButton')).toHaveTextContent('Done');
            expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(3);
            expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Previous');

            savePreferences.mockRestore();
        });

        it('omits burn-on-read while editing', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                />,
                chromeState,
            );

            expect(screen.getByTestId('formattingBarContainer')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: /burn-on-read/i})).not.toBeInTheDocument();
            expect(document.querySelector('.BurnOnReadControl')).not.toBeInTheDocument();
            await openMenu();
            expect(screen.queryByRole('menuitem', {name: 'Burn-on-read'})).not.toBeInTheDocument();
        });

        it('disables burn-on-read in the formatting bar while preview is open', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                mergeObjects(chromeState, {
                    storage: {
                        storage: {
                            [StoragePrefixes.DRAFT + channelId]: {
                                value: TestHelper.getPostDraftMock({
                                    message: 'hello',
                                }),
                            },
                        },
                    },
                }),
            );

            expect(screen.getByRole('button', {name: /burn-on-read/i})).toBeEnabled();
            await userEvent.click(screen.getByRole('button', {name: 'preview'}));
            expect(screen.getByRole('button', {name: /burn-on-read/i})).toBeDisabled();
        });

        it('omits Attach files in edit mode when the user lacks EDIT_FILE_ATTACHMENT', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                />,
                mergeObjects(chromeState, {
                    entities: {
                        roles: {
                            roles: {
                                channel_user: {
                                    permissions: [Permissions.CREATE_POST],
                                },
                            },
                        },
                    },
                }),
            );

            await openMenu();
            expect(screen.queryByRole('menuitem', {name: /Attach files/})).not.toBeInTheDocument();
        });

        it('shows the policy denial reason on Attach files when uploads are restricted by policy', async () => {
            renderWithContext(
                <AdvancedTextEditor {...baseProps}/>,
                mergeObjects(chromeState, {
                    entities: {
                        general: {
                            config: {
                                FeatureFlagPermissionPolicies: 'true',
                            },
                        },
                        renderPermissions: {
                            byResource: {
                                channel: {
                                    [channelId]: {
                                        upload_file_attachment: {allowed: false, evaluated: true, generation: 1},
                                    },
                                },
                            },
                        },
                    },
                }),
            );

            await openMenu();
            const attach = screen.getByRole('menuitem', {name: /Attach files/});
            expect(attach).toHaveAttribute('aria-disabled', 'true');
            expect(within(attach).getByText('File uploads are restricted in this channel')).toBeInTheDocument();
        });
    });

    describe('agent mode', () => {
        const agentChromeState = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        EnableEmojiPicker: 'true',
                        EnableFileAttachments: 'true',
                        PostPriority: 'true',
                        ScheduledPosts: 'true',
                        EnableBurnOnRead: 'true',
                        FeatureFlagPostAttributes: 'true',
                    },
                    license: {
                        IsLicensed: 'true',
                        SkuShortName: 'advanced',
                    },
                },
            },
        });

        const openMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: 'Message options'}));
        };

        it('starts with formatting bar closed, hides scheduled send, and toggles formatting locally without saving preference', async () => {
            const savePreferences = jest.spyOn(PreferenceActions, 'savePreferences');

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                />,
                agentChromeState,
            );

            expect(screen.queryByTestId('formattingBarContainer')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Schedule message'})).not.toBeInTheDocument();
            expect(screen.getByTestId('SendMessageButton')).toBeInTheDocument();

            await openMenu();
            await userEvent.click(screen.getByRole('menuitem', {name: 'Show formatting'}));

            await waitFor(() => {
                expect(screen.getByTestId('formattingBarContainer')).toBeInTheDocument();
            });
            expect(savePreferences).not.toHaveBeenCalledWith(currentUserId, expect.arrayContaining([
                expect.objectContaining({category: Preferences.ADVANCED_TEXT_EDITOR}),
            ]));
            savePreferences.mockRestore();
        });

        it('opens the link popover from the keyboard while the formatting bar stays closed and closes it on channel switch', () => {
            const rect = () => ({top: 0, right: 0, bottom: 0, left: 0, width: 0, height: 0, x: 0, y: 0, toJSON: () => {}}) as DOMRect;
            const originalRects = Range.prototype.getClientRects;
            const originalRect = Range.prototype.getBoundingClientRect;
            Range.prototype.getClientRects = () => [] as unknown as DOMRectList;
            Range.prototype.getBoundingClientRect = rect;

            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                />,
                mergeObjects(agentChromeState, {
                    entities: {
                        general: {config: {FeatureFlagWysiwygEditor: 'true'}},
                        preferences: {
                            myPreferences: {
                                [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.WYSIWYG_EDITOR}`]: {
                                    category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                                    name: Preferences.WYSIWYG_EDITOR,
                                    user_id: currentUserId,
                                    value: 'true',
                                },
                            },
                        },
                    },
                }),
            );

            const editor = document.querySelector('.ProseMirror');
            expect(editor).toBeInTheDocument();
            fireEvent.keyDown(editor!, {key: 'k', keyCode: 75, ctrlKey: true, altKey: true});

            expect(screen.getByPlaceholderText('Type or paste a link')).toBeInTheDocument();
            expect(screen.queryByTestId('formattingBarContainer')).not.toBeInTheDocument();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                    channelId={otherChannelId}
                />,
            );
            expect(screen.queryByPlaceholderText('Type or paste a link')).not.toBeInTheDocument();

            Range.prototype.getClientRects = originalRects;
            Range.prototype.getBoundingClientRect = originalRect;
        });

        it('omits channel-only controls (priority, burn-on-read, attributes, tour tips) in agent mode', async () => {
            const groupId = 'agent_attr_group';
            const alwaysField: PropertyField = {
                id: 'f_agent_always',
                group_id: groupId,
                name: 'classification',
                type: 'select',
                object_type: 'post',
                target_type: 'system',
                target_id: '',
                attrs: {
                    options: [{id: 'opt_1', name: 'SECRET', color: 'red'}],
                    display_name: 'Classification',
                    visibility: 'always',
                },
                permission_values: 'member',
                create_at: 1,
                update_at: 1,
                delete_at: 0,
                created_by: currentUserId,
                updated_by: currentUserId,
            };

            const stateWithControls = mergeObjects(agentChromeState, {
                entities: {
                    general: {
                        config: {
                            FeatureFlagPostAttributes: 'true',
                        },
                        license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                    },
                    properties: {
                        fields: {
                            byId: {[alwaysField.id]: alwaysField},
                            byObjectType: {post: {[groupId]: {[alwaysField.id]: alwaysField}}},
                        },
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {
                            byId: {[groupId]: {id: groupId, name: 'access_control'}},
                            byName: {access_control: {id: groupId, name: 'access_control'}},
                        },
                    },
                },
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'priority draft',
                                metadata: {priority: {priority: PostPriority.IMPORTANT}},
                            }),
                        },
                    },
                },
            });

            // Verify channel-only controls and staged attributes actually render when agentMode is off.
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={false}
                />,
                stateWithControls,
            );

            expect(screen.getByTestId('post-priority-label')).toBeInTheDocument();
            await openAttributesPicker();
            await userEvent.click(screen.getByTestId('post-attribute-add-classification'));
            await userEvent.click(await screen.findByRole('menuitemradio', {name: /^SECRET/}));
            expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                />,
            );

            expect(screen.queryByTestId('post-priority-label')).not.toBeInTheDocument();
            expect(screen.queryByTestId('burn-on-read-label')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
            expect(screen.queryByTestId('composer-plus-tour')).not.toBeInTheDocument();
            await openMenu();
            expect(screen.queryByRole('menuitem', {name: 'Message priority'})).not.toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Burn-on-read'})).not.toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Add attributes'})).not.toBeInTheDocument();
        });

        it('strips hidden priority metadata from restored drafts on submit while preserving visible burn-on-read drafts in agent mode', async () => {
            const stateWithHiddenMetadata = mergeObjects(agentChromeState, {
                storage: {
                    storage: {
                        [StoragePrefixes.DRAFT + channelId]: {
                            value: TestHelper.getPostDraftMock({
                                message: 'hello agent',
                                type: PostTypes.BURN_ON_READ as PostType,
                                metadata: {
                                    priority: {
                                        priority: PostPriority.URGENT,
                                        requested_ack: true,
                                        persistent_notifications: true,
                                    },
                                },
                            }),
                        },
                    },
                },
            });

            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={false}
                />,
                stateWithHiddenMetadata,
            );
            expect(screen.getByTestId('post-priority-label')).toBeInTheDocument();
            expect(screen.getByTestId('burn-on-read-label')).toBeInTheDocument();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                />,
            );
            expect(screen.queryByTestId('post-priority-label')).not.toBeInTheDocument();
            expect(screen.getByTestId('burn-on-read-label')).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(mockedOnSubmit).toHaveBeenCalledTimes(1);
            const submittedDraft = mockedOnSubmit.mock.calls[0][2];
            expect(submittedDraft.message).toBe('hello agent');
            expect(submittedDraft.type).toBe(PostTypes.BURN_ON_READ);
            expect(submittedDraft.metadata?.priority).toBeUndefined();
        });

        it('renders a host-owned Stop button when onStop is provided, suppresses Enter/Ctrl+Enter submit, and refocuses textbox on Stop', async () => {
            const onStop = jest.fn();
            const baseNow = Date.now();
            const nowSpy = jest.spyOn(Date, 'now').mockReturnValue(baseNow);

            try {
                const {rerender} = renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                        agentMode={true}
                        onStop={onStop}
                    />,
                    mergeObjects(agentChromeState, {
                        storage: {
                            storage: {
                                [StoragePrefixes.DRAFT + channelId]: {
                                    value: TestHelper.getPostDraftMock({message: 'hello'}),
                                },
                            },
                        },
                    }),
                );

                // Advance past useKeyHandler's 500ms channel-switch debounce so Enter would submit if unsuppressed.
                nowSpy.mockReturnValue(baseNow + 1000);

                const stopBtn = screen.getByTestId('StopGeneratingButton');
                expect(stopBtn).toBeInTheDocument();
                expect(screen.queryByTestId('SendMessageButton')).not.toBeInTheDocument();

                const textbox = screen.getByTestId('post_textbox');
                const enterNotPrevented = fireEvent.keyPress(textbox, {key: 'Enter', charCode: 13, which: 13, keyCode: 13});
                expect(enterNotPrevented).toBe(false);
                fireEvent.keyDown(textbox, {key: 'Enter', keyCode: 13, ctrlKey: true});
                expect(mockedOnSubmit).not.toHaveBeenCalled();
                expect(textbox).toHaveValue('hello');

                await userEvent.click(stopBtn);
                expect(onStop).toHaveBeenCalledTimes(1);
                expect(textbox).toHaveFocus();

                // Removing onStop restores normal Enter submission.
                rerender(
                    <AdvancedTextEditor
                        {...baseProps}
                        agentMode={true}
                    />,
                );
                expect(screen.getByTestId('SendMessageButton')).toBeInTheDocument();
                fireEvent.keyPress(textbox, {key: 'Enter', charCode: 13, which: 13, keyCode: 13});
                expect(mockedOnSubmit).toHaveBeenCalledTimes(1);

                // Ignored when agentMode is off.
                rerender(
                    <AdvancedTextEditor
                        {...baseProps}
                        onStop={onStop}
                    />,
                );
                expect(screen.getByTestId('SendMessageButton')).toBeInTheDocument();
                expect(screen.queryByTestId('StopGeneratingButton')).not.toBeInTheDocument();
            } finally {
                nowSpy.mockRestore();
            }
        });

        it('ignores the preview keyboard shortcut in agent mode and closes an open preview when agent mode turns on', () => {
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={false}
                />,
                mergeObjects(agentChromeState, {
                    storage: {
                        storage: {
                            [StoragePrefixes.DRAFT + channelId]: {
                                value: TestHelper.getPostDraftMock({message: '**bold**'}),
                            },
                        },
                    },
                }),
            );

            const textbox = screen.getByTestId('post_textbox');
            fireEvent.keyDown(textbox, {key: 'p', keyCode: 80, ctrlKey: true, altKey: true});
            expect(document.querySelector('.textarea-wrapper-preview')).toBeInTheDocument();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    agentMode={true}
                />,
            );
            expect(document.querySelector('.textarea-wrapper-preview')).not.toBeInTheDocument();

            fireEvent.keyDown(textbox, {key: 'p', keyCode: 80, ctrlKey: true, altKey: true});
            expect(document.querySelector('.textarea-wrapper-preview')).not.toBeInTheDocument();
        });

        it.each([
            ['marks an agent reply composer', {agentMode: true, location: Locations.RHS_COMMENT, rootId: 'root-post-id'}, true],
            ['does not mark an agent new-chat composer', {agentMode: true}, false],
            ['does not mark a non-agent composer', {location: Locations.RHS_COMMENT, rootId: 'root-post-id'}, false],
        ])('%s', (_name, props, isReply) => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    {...props}
                />,
                agentChromeState,
            );

            expect(document.querySelector('.AdvancedTextEditor')?.classList.contains('AdvancedTextEditor--reply')).toBe(isReply);
        });
    });

    describe('staged post attributes', () => {
        // jsdom doesn't lay out ranges, which the suggestion box measures to position the slash command list.
        beforeAll(() => {
            Range.prototype.getClientRects = () => [{left: 0, top: 0}] as unknown as DOMRectList;
        });

        afterAll(() => {
            delete (Range.prototype as Partial<Range>).getClientRects;
        });

        const groupId = 'post_attributes_group';
        const options = [
            {id: 'opt_secret', name: 'SECRET', color: 'red'},
            {id: 'opt_unclassified', name: 'UNCLASSIFIED', color: 'green'},
        ];

        // System-scoped, so both channels in the state offer the same fields
        // and a channel switch shows what was cleared rather than a field
        // that simply does not apply.
        function makeField(overrides: Partial<PropertyField>): PropertyField {
            return {
                id: 'field_id',
                group_id: groupId,
                name: 'field',
                type: 'select',
                object_type: 'post',
                target_type: 'system',
                target_id: '',
                attrs: {options},
                permission_values: 'member',
                create_at: 1,
                update_at: 1,
                delete_at: 0,
                created_by: currentUserId,
                updated_by: currentUserId,
                ...overrides,
            };
        }

        const alwaysField = makeField({id: 'f_always', name: 'classification', attrs: {options, display_name: 'Classification', visibility: 'always'}});
        const pickedField = makeField({id: 'f_picked', name: 'priority', attrs: {options, display_name: 'Priority', visibility: 'when_set'}});

        // These tests exercise the + menu without the plus tour tip. Leaving
        // that tip active co-opens it with the menu and steals Escape.
        const withAttributes = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        FeatureFlagPostAttributes: 'true',
                    },
                    license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                },
                preferences: {
                    myPreferences: {
                        [`${COMPOSER_PLUS_TOUR_TIP_PREFERENCE}--${currentUserId}`]: {
                            category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                            name: currentUserId,
                            user_id: currentUserId,
                            value: '1',
                        },
                    },
                },
                properties: {
                    fields: {
                        byId: {[alwaysField.id]: alwaysField, [pickedField.id]: pickedField},
                        byObjectType: {post: {[groupId]: {[alwaysField.id]: alwaysField, [pickedField.id]: pickedField}}},
                    },
                    values: {byTargetId: {}, byFieldId: {}},
                    groups: {
                        byId: {[groupId]: {id: groupId, name: 'access_control'}},
                        byName: {access_control: {id: groupId, name: 'access_control'}},
                    },
                },
            },
        });

        // Earlier tests in this file leave `onSubmit` returning a promise
        // they resolve by hand; these need it to settle on its own. By default
        // it behaves like a created post, which runs `afterOptimisticSubmit`
        // once the pending post is in the store.
        beforeEach(() => {
            mockedOnSubmit.mockImplementation(((_channelId: string, _rootId: string, _draft: unknown, submitOptions: OnSubmitOptions) => () => {
                submitOptions.afterOptimisticSubmit?.();
                return Promise.resolve({data: true});
            }) as unknown as typeof onSubmit);
        });

        // `classification` is declared `always`, and is still only staged by
        // picking it from the `+` in the action row, like any other field.
        async function stageClassification() {
            await openAttributesPicker();
            await userEvent.click(screen.getByTestId('post-attribute-add-classification'));
            await userEvent.click(await screen.findByRole('menuitemradio', {name: /^SECRET/}));
            await waitFor(() => expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('SECRET'));
        }

        // Stages a value on the `always` field, then picks the `when_set` field
        // from the chip row's own picker, giving it a value too.
        async function stageAttributes() {
            await stageClassification();

            await userEvent.click(screen.getByTestId('post-attributes-add'));
            await userEvent.click(screen.getByTestId('post-attribute-add-priority'));
            await userEvent.click(await screen.findByRole('menuitemradio', {name: /^UNCLASSIFIED/}));
            await waitFor(() => expect(screen.getByTestId('post-attribute-trigger-priority')).toHaveTextContent('UNCLASSIFIED'));
        }

        function expectNothingStaged() {
            expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attribute-chip-priority')).not.toBeInTheDocument();
        }

        it('sends the staged values and clears them with the message box', async () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            const textbox = screen.getByTestId('post_textbox');
            fireEvent.input(textbox, {target: {value: 'a message with attributes'}});

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(mockedOnSubmit).toHaveBeenCalledWith(
                channelId,
                '',
                expect.anything(),
                expect.objectContaining({
                    propertyValues: expect.arrayContaining([
                        {field_id: 'f_always', value: 'opt_secret'},
                        {field_id: 'f_picked', value: 'opt_unclassified'},
                    ]),
                }),
                undefined,
            );
            expect(textbox).toHaveValue('');
            expectNothingStaged();
        });

        // A field can stop applying while the post is being written: deleted, or
        // its permission changed so this user may no longer set it. Its chip goes,
        // and its value must go with it rather than ride on the post unseen for
        // the server to refuse it.
        it.each([
            ['its field is deleted', {type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: pickedField.id}}],
            ['the user may no longer set it', {type: PropertyTypes.RECEIVED_PROPERTY_FIELDS, data: {fields: [{...pickedField, permission_values: 'none'}]}}],
        ])('does not send a staged value once %s', async (_, action) => {
            const {store} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            act(() => {
                store.dispatch(action);
            });
            await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-priority')).not.toBeInTheDocument());

            fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with attributes'}});

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(mockedOnSubmit).toHaveBeenCalledWith(
                channelId,
                '',
                expect.anything(),
                expect.objectContaining({
                    propertyValues: [{field_id: alwaysField.id, value: 'opt_secret'}],
                }),
                undefined,
            );
        });

        describe('a value the channel stops allowing', () => {
            const ranked = [
                {id: 'opt_high', name: 'High', rank: 3},
                {id: 'opt_medium', name: 'Medium', rank: 2},
                {id: 'opt_low', name: 'Low', rank: 1},
            ];
            const templateId = 'template_urgency';

            // Limited to the channel's value of the field linked to the same template.
            const limitedField = makeField({id: 'f_limited', name: 'urgency', type: 'rank', linked_field_id: templateId, bounds: [{operator: 'at_or_below', reference: 'parent'}], attrs: {options: ranked, display_name: 'Urgency', visibility: 'when_set'}});
            const channelField = makeField({id: 'f_channel_urgency', name: 'urgency', type: 'rank', object_type: 'channel', linked_field_id: templateId, attrs: {options: ranked}});
            const channelValue = (value: string) => ({id: 'v_channel_urgency', field_id: channelField.id, target_id: channelId, target_type: 'channel', group_id: groupId, value});

            const limitedState = mergeObjects(withAttributes, {
                entities: {
                    general: {config: {FeatureFlagChannelAttributes: 'true'}},
                    properties: {
                        fields: {
                            byId: {[limitedField.id]: limitedField, [channelField.id]: channelField},
                            byObjectType: {
                                post: {[groupId]: {[limitedField.id]: limitedField}},
                                channel: {[groupId]: {[channelField.id]: channelField}},
                            },
                        },
                        values: {byTargetId: {[channelId]: {[channelField.id]: channelValue('opt_high')}}},
                        loadedValueTargets: {[channelId]: true},
                    },
                },
            });

            async function stageHighThenLowerChannel(store: {dispatch: (action: unknown) => unknown}) {
                await openAttributesPicker();
                await userEvent.click(screen.getByTestId('post-attribute-add-urgency'));
                await userEvent.click(await screen.findByRole('menuitemradio', {name: /^High/}));
                await waitFor(() => expect(screen.getByTestId('post-attribute-trigger-urgency')).toHaveTextContent('High'));

                // As the websocket's property_values_updated would.
                act(() => {
                    store.dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: [channelValue('opt_low')]}});
                });
            }

            it('refuses to send, keeps the message and the chip, and says why under the input', async () => {
                const {store} = renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    limitedState,
                );

                await stageHighThenLowerChannel(store);

                const textbox = screen.getByTestId('post_textbox');
                fireEvent.input(textbox, {target: {value: 'a message with a stale attribute'}});

                // Past useKeyHandler's 500ms channel-switch debounce, so Enter would submit if allowed.
                const nowSpy = jest.spyOn(Date, 'now').mockReturnValue(Date.now() + 1000);
                fireEvent.keyPress(textbox, {key: 'Enter', charCode: 13, which: 13, keyCode: 13});
                nowSpy.mockRestore();

                expect(mockedOnSubmit).not.toHaveBeenCalled();
                expect(textbox).toHaveValue('a message with a stale attribute');
                expect(screen.getByTestId('post-attribute-trigger-urgency')).toHaveTextContent('High');
                expect(screen.getByText("Urgency can't be High in this channel. Pick another value.")).toBeInTheDocument();
            });

            it('sends once an allowed value is picked, and drops the message', async () => {
                const {store} = renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    limitedState,
                );

                await stageHighThenLowerChannel(store);

                await userEvent.click(screen.getByTestId('post-attribute-trigger-urgency'));
                await userEvent.click(await screen.findByRole('menuitemradio', {name: /^Low/}));
                await waitFor(() => expect(screen.queryByText("Urgency can't be High in this channel. Pick another value.")).not.toBeInTheDocument());

                fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with an allowed attribute'}});
                await userEvent.click(screen.getByTestId('SendMessageButton'));

                expect(mockedOnSubmit).toHaveBeenCalledWith(
                    channelId,
                    '',
                    expect.anything(),
                    expect.objectContaining({propertyValues: [{field_id: limitedField.id, value: 'opt_low'}]}),
                    undefined,
                );
            });
        });

        it('keeps the staged values when the submit fails', async () => {
            mockedOnSubmit.mockImplementationOnce((() => () => Promise.resolve({error: {message: 'failed', server_error_id: 'api.error'}})) as unknown as typeof onSubmit);

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with attributes'}});

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('SECRET');
            expect(screen.getByTestId('post-attribute-trigger-priority')).toHaveTextContent('UNCLASSIFIED');
        });

        it('keeps the staged values when a slash command is submitted', async () => {
            // A command or a `+:emoji:` reaction resolves without creating a
            // post, so `afterOptimisticSubmit` never runs.
            mockedOnSubmit.mockImplementationOnce((() => () => Promise.resolve({data: true})) as unknown as typeof onSubmit);

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            const textbox = screen.getByTestId('post_textbox');
            fireEvent.input(textbox, {target: {value: '/echo hello'}});

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(mockedOnSubmit).toHaveBeenCalledWith(
                channelId,
                '',
                expect.objectContaining({message: '/echo hello'}),
                expect.anything(),
                undefined,
            );
            expect(textbox).toHaveValue('');
            expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('SECRET');
            expect(screen.getByTestId('post-attribute-trigger-priority')).toHaveTextContent('UNCLASSIFIED');
        });

        it('keeps the staged values when a reaction is submitted', async () => {
            // A `+:emoji:` message makes `onSubmit` add a reaction to the latest
            // post and return, without creating a post, so it resolves without
            // running `afterOptimisticSubmit` (the action's own test covers that).
            mockedOnSubmit.mockImplementationOnce((() => () => Promise.resolve({data: {id: 'reaction_1'}})) as unknown as typeof onSubmit);

            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            const textbox = screen.getByTestId('post_textbox');
            fireEvent.input(textbox, {target: {value: '+:smile:'}});

            await userEvent.click(screen.getByTestId('SendMessageButton'));

            expect(mockedOnSubmit).toHaveBeenCalledWith(
                channelId,
                '',
                expect.objectContaining({message: '+:smile:'}),
                expect.anything(),
                undefined,
            );
            expect(textbox).toHaveValue('');
            expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('SECRET');
            expect(screen.getByTestId('post-attribute-trigger-priority')).toHaveTextContent('UNCLASSIFIED');
        });

        it('does not count a staged value as draft content', async () => {
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            // The message is typed and then cleared, so the draft changed and
            // is flushed when leaving the channel. With only a staged value
            // left it is empty, so it is removed, not saved.
            const textbox = screen.getByTestId('post_textbox');
            fireEvent.input(textbox, {target: {value: 'x'}});
            fireEvent.input(textbox, {target: {value: ''}});

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={otherChannelId}
                />,
            );

            expect(mockedUpdateDraft).not.toHaveBeenCalled();
            expect(mockedRemoveDraft).toHaveBeenCalled();
        });

        it('never writes the staged values into the saved draft', async () => {
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with attributes'}});

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={otherChannelId}
                />,
            );

            expect(mockedUpdateDraft).toHaveBeenCalled();
            const savedDraft = mockedUpdateDraft.mock.calls[0][1];
            expect(savedDraft).toMatchObject({message: 'a message with attributes'});

            // Nothing that came from the attributes may be in the draft: neither
            // a property values key nor the staged field ids and option ids.
            const serialized = JSON.stringify(savedDraft);
            expect(serialized).not.toMatch(/propert/i);
            expect(serialized).not.toContain('f_always');
            expect(serialized).not.toContain('f_picked');
            expect(serialized).not.toContain('opt_secret');
            expect(serialized).not.toContain('opt_unclassified');
        });

        it('clears the staged values when the channel changes', async () => {
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withAttributes,
            );

            await stageAttributes();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    channelId={otherChannelId}
                />,
            );

            expectNothingStaged();
        });

        it('clears the staged values when the thread changes', async () => {
            const {rerender} = renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    rootId='thread_1'
                />,
                withAttributes,
            );

            await stageAttributes();

            rerender(
                <AdvancedTextEditor
                    {...baseProps}
                    rootId='thread_2'
                />,
            );

            expectNothingStaged();
        });

        describe('scheduling', () => {
            const withScheduling = mergeObjects(withAttributes, {
                entities: {
                    general: {
                        config: {
                            ScheduledPosts: 'true',
                        },
                        license: {
                            IsLicensed: 'true',
                        },
                    },
                },
            });

            it('disables only the schedule chevron while a value is staged, and re-enables it when the value is removed', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withScheduling,
                );

                fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with attributes'}});

                expect(screen.getByRole('button', {name: 'Schedule message'})).toBeEnabled();
                expect(screen.getByTestId('SendMessageButton')).toBeEnabled();

                await stageClassification();

                expect(screen.getByRole('button', {name: 'Schedule message'})).toBeDisabled();
                expect(screen.getByTestId('SendMessageButton')).toBeEnabled();

                await userEvent.click(screen.getByTestId('post-attribute-remove-classification'));

                await waitFor(() => expect(screen.getByRole('button', {name: 'Schedule message'})).toBeEnabled());
                expect(screen.getByTestId('SendMessageButton')).toBeEnabled();
            });
        });

        // The server refuses a burn-on-read post with attributes, so the
        // composer keeps the two apart, in both directions.
        describe('burn-on-read', () => {
            const withBurnOnRead = mergeObjects(withAttributes, {
                entities: {
                    general: {
                        config: {
                            EnableBurnOnRead: 'true',
                        },
                        license: {
                            IsLicensed: 'true',
                            SkuShortName: 'advanced',
                        },
                    },
                },
            });

            const burnOnReadButton = () => document.getElementById('burnOnReadButton') as HTMLElement;

            it('disables burn-on-read while a chip is staged, says why, and enables it again when the chip is removed', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withBurnOnRead,
                );

                fireEvent.input(screen.getByTestId('post_textbox'), {target: {value: 'a message with attributes'}});
                expect(burnOnReadButton()).toBeEnabled();

                await stageClassification();

                expect(burnOnReadButton()).toBeDisabled();
                await userEvent.hover(screen.getByTestId('burn-on-read-blocked'));

                // Another control's tooltip may still be open from the click before.
                expect((await screen.findByText('Messages with attributes can’t be burn-on-read')).closest('[role="tooltip"]')).not.toBeNull();
                expect(screen.getByTestId('SendMessageButton')).toBeEnabled();

                await userEvent.click(screen.getByTestId('post-attribute-remove-classification'));

                await waitFor(() => expect(burnOnReadButton()).toBeEnabled());
                expect(screen.queryByTestId('burn-on-read-blocked')).not.toBeInTheDocument();
            });

            it('disables burn-on-read for a staged chip that has no value yet', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withBurnOnRead,
                );

                // The value menu opens on the pick; nothing is chosen yet.
                await openAttributesPicker();
                await userEvent.click(screen.getByTestId('post-attribute-add-priority'));
                await screen.findByRole('menuitemradio', {name: /^SECRET/});

                expect(screen.getByTestId('post-attribute-chip-priority')).toBeInTheDocument();
                expect(burnOnReadButton()).toBeDisabled();
            });

            it('disables adding attributes while the message is burn-on-read, says why, and enables it again when turned off', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withBurnOnRead,
                );

                await userEvent.click(burnOnReadButton());

                await userEvent.click(screen.getByRole('button', {name: 'Message options'}));
                const blocked = await screen.findByRole('menuitem', {name: /Add attributes/});
                expect(blocked).toHaveAttribute('aria-disabled', 'true');
                expect(within(blocked).getByText('Burn-on-read messages can’t have attributes')).toBeInTheDocument();
                expect(screen.queryByRole('menu', {name: 'Add an attribute'})).not.toBeInTheDocument();
                expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();

                await userEvent.keyboard('{Escape}');
                await waitFor(() => expect(screen.queryByRole('menuitem', {name: /Add attributes/})).not.toBeInTheDocument());
                await userEvent.click(burnOnReadButton());

                await userEvent.click(screen.getByRole('button', {name: 'Message options'}));
                const enabled = await screen.findByRole('menuitem', {name: 'Add attributes'});
                expect(enabled).not.toHaveAttribute('aria-disabled', 'true');
            });

            it('leaves adding attributes alone when burn-on-read is not available', async () => {
                renderWithContext(
                    <AdvancedTextEditor
                        {...baseProps}
                    />,
                    withAttributes,
                );

                expect(document.getElementById('burnOnReadButton')).toBeNull();
                expect(screen.getByTestId('post-attributes-composer-add')).toBeEnabled();

                await stageClassification();
                expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
            });
        });
    });

    describe('dm_gm_write_access policy', () => {
        const dmGmWritePlaceholder = 'You do not have permission to send direct or group messages.';

        const withConversation = (type: 'D' | 'G', allowed: boolean) => mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        FeatureFlagPermissionPolicies: 'true',
                    },
                },
                channels: {
                    channels: {
                        [channelId]: {type, team_id: '', name: type === 'D' ? `${currentUserId}__teammate_id` : 'gm_name'},
                    },
                },
                renderPermissions: {
                    byResource: {
                        permission: {
                            '': {
                                dm_gm_write_access: {allowed, evaluated: true, generation: 1},
                            },
                        },
                    },
                },
            },
        });

        it.each(['D', 'G'] as const)('disables the %s editor and explains why when the policy denies', (type) => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withConversation(type, false),
            );

            expect(screen.getByPlaceholderText(dmGmWritePlaceholder)).toBeDisabled();
        });

        it('leaves a DM editor alone when the policy allows', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                withConversation('D', true),
            );

            expect(screen.queryByPlaceholderText(dmGmWritePlaceholder)).not.toBeInTheDocument();
            expect(screen.getByRole('textbox')).toBeEnabled();
        });

        it('disables the edit Save button in a DM when the policy denies', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                    isInEditMode={true}
                    rootId={'post_id_1'}
                />,
                withConversation('D', false),
            );

            expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        });

        it('leaves a channel editor alone when the policy denies', () => {
            renderWithContext(
                <AdvancedTextEditor
                    {...baseProps}
                />,
                mergeObjects(withConversation('D', false), {
                    entities: {channels: {channels: {[channelId]: {type: 'O', team_id: 'current_team_id', name: 'test-channel'}}}},
                }),
            );

            expect(screen.getByPlaceholderText('Write to Test Channel')).toBeEnabled();
        });
    });
});
