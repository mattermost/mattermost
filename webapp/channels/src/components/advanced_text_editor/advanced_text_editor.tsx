// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {Fragment, useCallback, useEffect, useId, useMemo, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {SquareIcon} from '@mattermost/compass-icons/components';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import {ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS} from '@mattermost/types/access_control';
import type {ServerError} from '@mattermost/types/errors';
import type {SchedulingInfo} from '@mattermost/types/schedule_post';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {Permissions} from 'mattermost-redux/constants';
import {getChannel, makeGetChannel, getDirectChannel} from 'mattermost-redux/selectors/entities/channels';
import {getConfig, getFeatureFlagValue, isPostAttributesEnabled} from 'mattermost-redux/selectors/entities/general';
import {get, getBool, getInt, getWysiwygEditorPreference} from 'mattermost-redux/selectors/entities/preferences';
import {isDmGmWriteDenied} from 'mattermost-redux/selectors/entities/render_permissions';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentUserId, isCurrentUserGuestUser, getStatusForUserId, getUser, makeGetDisplayName} from 'mattermost-redux/selectors/entities/users';
import {getPropertyFieldLabel} from 'mattermost-redux/utils/property_utils';

import * as GlobalActions from 'actions/global_actions';
import type {CreatePostOptions} from 'actions/post_actions';
import type {SubmitPostReturnType} from 'actions/views/create_comment';
import {removeDraft, updateDraft} from 'actions/views/drafts';
import {openModal} from 'actions/views/modals';
import {BURN_ON_READ_TOUR_TIP_PREFERENCE, hasSeenBurnOnReadTourTip, isBurnOnReadAllowedInChannel, isBurnOnReadEnabled} from 'selectors/burn_on_read';
import {makeGetDraft} from 'selectors/drafts';
import {getSelectedPostFocussedAt} from 'selectors/rhs';
import {connectionErrorCount} from 'selectors/views/system';
import LocalStorageStore from 'stores/local_storage_store';

import PostAttributesButton from 'components/advanced_text_editor/post_attributes_button';
import PostBoxIndicator from 'components/advanced_text_editor/post_box_indicator/post_box_indicator';
import {applyWysiwygFormatting} from 'components/advanced_text_editor/wysiwyg_editor/apply_wysiwyg_formatting';
import WysiwygEditor from 'components/advanced_text_editor/wysiwyg_editor/wysiwyg_editor';
import type {WysiwygEditorHandle} from 'components/advanced_text_editor/wysiwyg_editor/wysiwyg_editor';
import WysiwygEditorTourTip, {hasSeenWysiwygEditorTourTip, WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE} from 'components/advanced_text_editor/wysiwyg_editor/wysiwyg_editor_tour_tip';
import {optionName} from 'components/channel_attributes/value_change';
import AutoHeightSwitcher from 'components/common/auto_height_switcher';
import {useChannelManagementAccess} from 'components/common/hooks/useChannelManagementAccess';
import {useChannelWriteAccess} from 'components/common/hooks/useChannelWriteAccess';
import {useCreateBurnOnReadAccess} from 'components/common/hooks/useCreateBurnOnReadAccess';
import useDidUpdate from 'components/common/hooks/useDidUpdate';
import {useDmGmDecisionWith} from 'components/common/hooks/useDmGmDecisionWith';
import useGetAgentsBridgeEnabled from 'components/common/hooks/useGetAgentsBridgeEnabled';
import DeletePostModal from 'components/delete_post_modal';
import {
    DropOverlayIdCreateComment,
    DropOverlayIdCreatePost,
    DropOverlayIdEditPost, FileUploadOverlay,
} from 'components/file_upload_overlay/file_upload_overlay';
import {openMenu} from 'components/menu';
import PostAttributesComposer from 'components/post_attributes/post_attributes_composer';
import {useComposerAttributes} from 'components/post_attributes/use_composer_attributes';
import {useStagedPostAttributes} from 'components/post_attributes/use_staged_post_attributes';
import RhsSuggestionList from 'components/suggestion/rhs_suggestion_list';
import SuggestionList from 'components/suggestion/suggestion_list';
import Textbox from 'components/textbox';
import type {TextboxElement} from 'components/textbox';
import type TextboxClass from 'components/textbox/textbox';
import {OnboardingTourSteps, OnboardingTourStepsForGuestUsers, TutorialTourName} from 'components/tours/constant';
import {SendMessageTour} from 'components/tours/onboarding_tour';

import {useLatest} from 'hooks/useLatest';
import Constants, {
    Locations,
    StoragePrefixes,
    Preferences,
    AdvancedTextEditor as AdvancedTextEditorConst,
    UserStatuses,
    ModalIdentifiers,
    AdvancedTextEditorTextboxIds,
} from 'utils/constants';
import {replaceTextboxValue} from 'utils/exec_commands';
import {canUploadFiles as canUploadFilesAccordingToConfig} from 'utils/file_utils';
import type {MarkdownMode} from 'utils/markdown/apply_markdown';
import {applyMarkdown as applyMarkdownUtil} from 'utils/markdown/apply_markdown';
import {isErrorInvalidSlashCommand} from 'utils/post_utils';
import {getDraftRepeatDisabledReason} from 'utils/scheduled_post_repeat';
import {allAtMentions} from 'utils/text_formatting';
import * as Utils from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {PostDraft} from 'types/store/draft';
import {isPostDraftEmpty} from 'types/store/draft';

import AgentComposerMenu from './agent_composer_menu';
import AIActionsMenu from './ai_actions_menu';
import ComposerPlusTourTip, {COMPOSER_PLUS_TOUR_TIP_PREFERENCE, hasSeenComposerPlusTourTip} from './composer_plus_tour_tip';
import {ComposerTourTipId, resolveComposerTourSequence} from './composer_tour_sequence';
import type {ComposerTourSeriesProps} from './composer_tour_series_props';
import DoNotDisturbWarning from './do_not_disturb_warning';
import EditPostFooter from './edit_post_footer';
import Footer from './footer';
import FormattingBar from './formatting_bar';
import {FormattingBarSpacer} from './formatting_bar/formatting_bar';
import type {FormattingBarHandle} from './formatting_bar/formatting_bar';
import LinkPopover from './formatting_bar/link_popover';
import MessageWithMentionsFooter from './message_with_mentions_footer';
import OutOfOfficeWarning from './out_of_office_warning';
import SendButton from './send_button';
import ShowFormat from './show_formatting';
import TexteditorActions from './texteditor_actions';
import UnifiedLabelsWrapper from './unified_labels_wrapper';
import useBurnOnRead from './use_burn_on_read';
import {useComposerPlaceholder} from './use_composer_placeholder';
import useEditorEmojiPicker from './use_editor_emoji_picker';
import useKeyHandler from './use_key_handler';
import usePendingQuote from './use_pending_quote';
import usePluginItems from './use_plugin_items';
import usePriority from './use_priority';
import useRewrite from './use_rewrite';
import useSubmit from './use_submit';
import useTextboxFocus from './use_textbox_focus';
import useUploadFiles from './use_upload_files';

import './advanced_text_editor.scss';

export type Props = {

    /**
     * location of the advanced text editor in the UI (center channel / RHS)
     */
    location: string;
    channelId: string;
    rootId: string;
    postId?: string;
    isThreadView?: boolean;
    placeholder?: string;
    isInEditMode?: boolean;

    /**
     * Key to store the draft in the storage
     * If not provided, draft key will be computed based on the post
     */
    storageKey?: string;

    /**
     * Used by plugins to act after the post is made
     */
    afterSubmit?: (response: SubmitPostReturnType) => void;

    /**
     * Agent chat only. Starts with the formatting bar closed, keeps formatting toggle
     * local to this composer, hides channel-only controls (scheduled send, priority,
     * burn-on-read, attributes, preview, tour tips), and uses the compact 32px send/stop slot.
     */
    agentMode?: boolean;

    /**
     * In agent mode, replaces Send with a host-owned Stop button and suppresses Enter/Ctrl+Enter
     * submission while an agent response is generating. Ignored when agent mode is off.
     */
    onStop?: () => void;
};

// The + and send share the first line. Once the text is wider than the room
// beside them, or the user breaks a line, the text uses the full width and
// those buttons sit on the row under it.
const PLUS_ROW_CLEARANCE = 46;

function measureWysiwygUsesFullWidth(body: HTMLElement, roomBesideButtons: number): boolean {
    if (roomBesideButtons <= 0) {
        return false;
    }
    const editor = body.querySelector<HTMLElement>('.ProseMirror');
    if (!editor) {
        return false;
    }
    if (editor.children.length > 1) {
        return true;
    }
    const firstBlock = editor.firstElementChild ?? editor;
    const range = document.createRange();
    range.selectNodeContents(firstBlock);
    if (range.getClientRects().length > 1) {
        return true;
    }
    const rect = range.getBoundingClientRect();
    const style = window.getComputedStyle(editor);

    // Use invariant base horizontal padding (paddingRight is not toggled by
    // AdvancedTextEditor--plus-overlay, unlike paddingLeft) so toggling the
    // overlay cannot oscillate isMessageLong via ResizeObserver.
    const baseHorizontalPadding = (parseFloat(style.paddingRight) || 16) * 2;
    return (rect.width + baseHorizontalPadding) >= roomBesideButtons;
}

const AdvancedTextEditor = ({
    location,
    channelId,
    rootId: rootIdProp,
    postId,
    isThreadView = false,
    placeholder,
    isInEditMode = false,
    afterSubmit,
    storageKey,
    agentMode = false,
    onStop,
}: Props) => {
    const stopActive = Boolean(agentMode && onStop);
    const stopActiveRef = useRef(stopActive);
    stopActiveRef.current = stopActive;
    const isStopActive = useCallback(() => stopActiveRef.current, []);

    // rootId is typed as required, but plugins reach this component through the untyped
    // window.Components bridge and may omit it. Every draft carries '' rather than undefined
    // for a non-thread composer, so an undefined prop desyncs the id comparisons below.
    const rootId = rootIdProp ?? '';

    const {formatMessage} = useIntl();

    const dispatch = useDispatch();

    const getChannelSelector = useMemo(() => makeGetChannel(), []);
    const getDraftSelector = useMemo(() => makeGetDraft(), []);
    const getDisplayName = useMemo(() => makeGetDisplayName(), []);

    let textboxId: string;
    if (isInEditMode) {
        textboxId = AdvancedTextEditorTextboxIds.InEditMode;
    } else if (location === Locations.CENTER) {
        textboxId = AdvancedTextEditorTextboxIds.InCenter;
    } else if (location === Locations.RHS_COMMENT) {
        textboxId = AdvancedTextEditorTextboxIds.InRHSComment;
    } else if (location === Locations.MODAL) {
        textboxId = AdvancedTextEditorTextboxIds.InModal;
    } else {
        textboxId = AdvancedTextEditorTextboxIds.Default;
    }

    const isRHS = isThreadView ? false : Boolean(rootId) || location === Locations.RHS_COMMENT;

    const getFormattingBarPreferenceName = () => {
        let name: string;
        if (isRHS) {
            name = isInEditMode ? AdvancedTextEditorConst.EDIT : AdvancedTextEditorConst.COMMENT;
        } else {
            name = AdvancedTextEditorConst.POST;
        }

        return name;
    };

    const currentUserId = useSelector(getCurrentUserId);
    const channel = useSelector((state: GlobalState) => getChannelSelector(state, channelId));
    const channelDisplayName = channel?.display_name || '';
    const channelType = channel?.type || '';
    const isChannelShared = channel?.shared;
    const draftFromStore = useSelector((state: GlobalState) => getDraftSelector(state, channelId, rootId, storageKey));
    const badConnection = useSelector((state: GlobalState) => connectionErrorCount(state) > 1);
    const maxPostSize = useSelector((state: GlobalState) => parseInt(getConfig(state).MaxPostSize || '', 10) || Constants.DEFAULT_CHARACTER_LIMIT);
    const canUploadFiles = useSelector((state: GlobalState) => canUploadFilesAccordingToConfig(getConfig(state)));
    const pluginUploadMethods = useSelector((state: GlobalState) => state.plugins.components.FileUploadMethod);
    const fullWidthTextBox = useSelector((state: GlobalState) => get(state, Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.CHANNEL_DISPLAY_MODE, Preferences.CHANNEL_DISPLAY_MODE_DEFAULT) === Preferences.CHANNEL_DISPLAY_MODE_FULL_SCREEN);
    const isFormattingBarHidden = useSelector((state: GlobalState) => {
        const preferenceName = getFormattingBarPreferenceName();
        return getBool(state, Preferences.ADVANCED_TEXT_EDITOR, preferenceName);
    });
    const teammateId = useSelector((state: GlobalState) => getDirectChannel(state, channelId)?.teammate_id || '');
    const teammateDisplayName = useSelector((state: GlobalState) => (teammateId ? getDisplayName(state, teammateId) : ''));
    const showDndWarning = useSelector((state: GlobalState) => (teammateId ? getStatusForUserId(state, teammateId) === UserStatuses.DND : false));
    const showOooWarning = useSelector((state: GlobalState) => {
        if (!teammateId) {
            return false;
        }
        if (getConfig(state).ExperimentalEnableAutomaticReplies !== 'true') {
            return false;
        }
        if (teammateId === getCurrentUserId(state)) {
            return false;
        }
        const teammate = getUser(state, teammateId);
        if (teammate?.is_bot) {
            return false;
        }
        return getStatusForUserId(state, teammateId) === UserStatuses.OUT_OF_OFFICE;
    });
    const selectedPostFocussedAt = useSelector((state: GlobalState) => getSelectedPostFocussedAt(state));
    const aiActionMenuItems = useSelector((state: GlobalState) => state.plugins.components.AIActionMenuItem);
    const {available: aiRewriteEnabled} = useGetAgentsBridgeEnabled();

    const canPost = useSelector((state: GlobalState) => {
        const channel = getChannel(state, channelId);
        return channel ? haveIChannelPermission(state, channel.team_id, channel.id, Permissions.CREATE_POST) : false;
    });

    const writeAllowedByPolicy = useChannelWriteAccess(channelId);

    // Already folded into canPost; read here only to name the cause in the placeholder.
    const isConversation = channelType === Constants.DM_CHANNEL || channelType === Constants.GM_CHANNEL;

    // A Write rule about the other members decides each conversation on its own.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS, isConversation ? channelId : undefined);
    const dmGmWriteDenied = useSelector((state: GlobalState) => isConversation && isDmGmWriteDenied(state, channelId));

    // Fetched here, alongside the write decision, only so it is cached: the management
    // controls around the channel (members, bookmarks, header menu, Channel Settings)
    // read it through haveIChannelPermission rather than fetching their own.
    useChannelManagementAccess(channelId);
    const useChannelMentions = useSelector((state: GlobalState) => {
        const channel = getChannel(state, channelId);
        return channel ? haveIChannelPermission(state, channel.team_id, channel.id, Permissions.USE_CHANNEL_MENTIONS) : false;
    });
    const showSendTutorialTip = useSelector((state: GlobalState) => {
        // We don't show the tutorial tip neither on RHS nor Thread view
        if (rootId) {
            return false;
        }
        const config = getConfig(state);
        const enableTutorial = config.EnableTutorial === 'true';

        const tutorialStep = getInt(state, TutorialTourName.ONBOARDING_TUTORIAL_STEP, currentUserId, 0);

        // guest validation to see which point the messaging tour tip starts
        const isGuestUser = isCurrentUserGuestUser(state);
        const tourStep = isGuestUser ? OnboardingTourStepsForGuestUsers.SEND_MESSAGE : OnboardingTourSteps.SEND_MESSAGE;

        return enableTutorial && (tutorialStep === tourStep);
    });
    const hasSeenComposerPlusTour = useSelector(hasSeenComposerPlusTourTip);
    const hasSeenWysiwygTour = useSelector(hasSeenWysiwygEditorTourTip);
    const hasSeenBurnOnReadTour = useSelector(hasSeenBurnOnReadTourTip);
    const burnOnReadFeatureEnabled = useSelector(isBurnOnReadEnabled);
    const burnOnReadAllowedByPolicy = useCreateBurnOnReadAccess(channelId);
    const burnOnReadAllowedInChannel = useSelector((state: GlobalState) => isBurnOnReadAllowedInChannel(state, channelId));
    const dismissComposerPlusTour = useCallback(() => {
        dispatch(savePreferences(currentUserId, [{
            user_id: currentUserId,
            category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
            name: currentUserId,
            value: '1',
        }]));
    }, [currentUserId, dispatch]);

    // Controls the + menu while the plus tour tip card is up.
    // true = force open with the tip; false = force close on Got it / X; undefined = uncontrolled.
    const [plusMenuForcedOpen, setPlusMenuForcedOpen] = useState<boolean | undefined>(undefined);
    const openPlusMenuFromTour = useCallback(() => {
        setPlusMenuForcedOpen(true);
    }, []);
    const handlePlusMenuOpenedDuringTour = useCallback(() => {
        setPlusMenuForcedOpen(true);
    }, []);
    const handlePlusMenuClosedDuringTour = useCallback(() => {
        // Escape (and other non-dismiss closes) release control so + / tip can reopen.
        setPlusMenuForcedOpen(undefined);
    }, []);
    const handleComposerPlusTourDismiss = useCallback(() => {
        setPlusMenuForcedOpen(false);
        dismissComposerPlusTour();
    }, [dismissComposerPlusTour]);

    const [plusButtonWrapper, setPlusButtonWrapper] = useState<HTMLDivElement | null>(null);
    const instanceId = useId();
    const plusButtonId = `agentComposerMenuButton-${instanceId}`;
    const plusMenuId = `agent-composer-menu-${instanceId}`;
    const attributesPickerId = `postAttributesButton-${instanceId}`;
    const editorActionsRef = useRef<HTMLDivElement>(null);
    const editorBodyRef = useRef<HTMLDivElement>(null);
    const textboxRef = useRef<TextboxClass>(null);
    const wysiwygRef = useRef<WysiwygEditorHandle>(null);
    const formattingBarRef = useRef<FormattingBarHandle>(null);
    const loggedInAriaLabelTimeout = useRef<NodeJS.Timeout>(undefined);
    const pendingDraftSave = useRef<{key: string; save: () => void; timeout: NodeJS.Timeout}>(undefined);
    const draftRef = useRef(draftFromStore);
    const locationRef = useLatest({channelId, rootId});
    const storedDrafts = useRef<Record<string, PostDraft | undefined>>({});
    const lastBlurAt = useRef(0);
    const messageStatusRef = useRef<HTMLDivElement | null>(null);

    const [draft, setDraft] = useState(draftFromStore);
    const [serverError, setServerError] = useState<(ServerError & {submittedMessage?: string}) | null>(null);
    const [postError, setPostError] = useState<React.ReactNode>(null);
    const [showPreviewState, setShowPreview] = useState(false);
    if (agentMode && showPreviewState) {
        setShowPreview(false);
    }
    const showPreview = !agentMode && showPreviewState;
    const [isMessageLong, setIsMessageLong] = useState(false);
    const [renderScrollbar, setRenderScrollbar] = useState(false);
    const [keepEditorInFocus, setKeepEditorInFocus] = useState(false);
    const [agentFormattingBarOpen, setAgentFormattingBarOpen] = useState(false);
    const [linkPopoverOpen, setLinkPopoverOpen] = useState(false);
    const stagedAttributes = useStagedPostAttributes();
    const clearStagedAttributes = stagedAttributes.clear;

    // Worked out once: the chips, the `+` in the action row and the add control
    // after the chips all read the same fields and the same permission answer.
    const composerAttributes = useComposerAttributes(channelId, stagedAttributes.values, stagedAttributes.added);

    // Derived rather than set through setPostError, which the textbox resets on
    // every length check. Held as a post error, it blocks the send and keeps the
    // draft and chips until the user picks an allowed value or drops the chip.
    const {disallowed} = composerAttributes;
    const attributeError = !agentMode && !isInEditMode && disallowed ? formatMessage({
        id: 'post_attributes.composer.value_not_allowed',
        defaultMessage: "{attribute} can't be {value} in this channel. Pick another value.",
        description: 'Error under the message box when a value staged on an attribute of the message being written is no longer allowed in the channel, for example because the channel\'s own value was lowered meanwhile. Sending is blocked until it changes. {attribute} is the attribute\'s name, e.g. "Priority"; {value} is the staged value, e.g. "High".',
    }, {attribute: getPropertyFieldLabel(disallowed.field), value: optionName(disallowed.field, disallowed.value)}) : null;

    const readOnlyChannel = !canPost || !writeAllowedByPolicy;
    const hasDraftMessage = Boolean(draft.message);
    const showFormattingBar = (agentMode ? agentFormattingBarOpen : !isFormattingBarHidden) && !readOnlyChannel;
    const enableSharedChannelsDMs = useSelector((state: GlobalState) => getFeatureFlagValue(state, 'EnableSharedChannelsDMs') === 'true');
    const postAttributesEnabled = useSelector(isPostAttributesEnabled);
    const wysiwygEnabled = useSelector(getWysiwygEditorPreference);
    const ctrlSend = useSelector((state: GlobalState) => getBool(state, Preferences.CATEGORY_ADVANCED_SETTINGS, 'send_on_ctrl_enter'));
    const codeBlockOnCtrlEnter = useSelector((state: GlobalState) => getBool(state, Preferences.CATEGORY_ADVANCED_SETTINGS, 'code_block_ctrl_enter', true));
    const isDMOrGMRemote = isChannelShared && (channelType === Constants.DM_CHANNEL || channelType === Constants.GM_CHANNEL);

    if (draft.channelId !== channelId || draft.rootId !== rootId) {
        setDraft(draftFromStore);
    }

    const handleShowPreview = useCallback(() => {
        if (agentMode) {
            return;
        }
        setShowPreview((prev) => !prev);
    }, [agentMode]);

    const emitTypingEvent = useCallback(() => {
        GlobalActions.emitLocalUserTypingEvent(channelId, rootId);
    }, [channelId, rootId]);

    const handleDraftChange = useCallback((draftToChange: PostDraft, options: {instant?: boolean; show?: boolean} = {instant: false, show: false}) => {
        let prefix = StoragePrefixes.DRAFT;
        let suffix = draftToChange.channelId;
        if (draftToChange.rootId) {
            prefix = StoragePrefixes.COMMENT_DRAFT;
            suffix = draftToChange.rootId;
        }
        const key = storageKey || `${prefix}${suffix}`;

        const pendingSave = pendingDraftSave.current;
        if (pendingSave) {
            clearTimeout(pendingSave.timeout);
            pendingDraftSave.current = undefined;

            // A save still pending for another channel or thread is the only copy of that draft.
            if (pendingSave.key !== key) {
                pendingSave.save();
            }
        }

        // A draft for a channel or thread the user has left is saved right away, as leaving it does.
        const location = locationRef.current;
        const leftLocation = draftToChange.channelId !== location.channelId || draftToChange.rootId !== location.rootId;
        const instant = options.instant || leftLocation;
        const show = options.show || leftLocation;

        // A late async callback (slow submit, finished file upload) may call handleDraftChange
        // with the channelId/rootId captured when it started. If the user has since moved to
        // another channel or thread, do not overwrite the text they have typed here.
        setDraft((currentDraft) => {
            if (currentDraft.channelId !== draftToChange.channelId || currentDraft.rootId !== draftToChange.rootId) {
                // The current channel/thread has changed, so don't update the draft displayed to the user
                return currentDraft;
            }

            return draftToChange;
        });

        const saveDraft = () => {
            if (isPostDraftEmpty(draftToChange)) {
                dispatch(removeDraft(key, draftToChange.channelId, draftToChange.rootId));
                return;
            }

            // Editing an existing post must never create a synced/visible draft. Edit
            // content is only persisted locally under the edit_draft_* key, so skip the
            // show + server-upsert paths that would surface it in the drafts UI.
            if (isInEditMode) {
                dispatch(updateDraft(key, draftToChange, draftToChange.rootId));
                return;
            }

            if (show) {
                dispatch(updateDraft(key, {...draftToChange, show: true}, draftToChange.rootId, true));
                return;
            }

            dispatch(updateDraft(key, draftToChange, draftToChange.rootId));
        };

        if (instant) {
            saveDraft();
        } else {
            const timeout = setTimeout(() => {
                pendingDraftSave.current = undefined;
                saveDraft();
            }, Constants.SAVE_DRAFT_TIMEOUT);
            pendingDraftSave.current = {key, save: saveDraft, timeout};
        }

        storedDrafts.current[draftToChange.rootId || draftToChange.channelId] = draftToChange;
    }, [dispatch, isInEditMode, locationRef, storageKey]);

    const applyFormatting = useCallback((mode: MarkdownMode) => {
        if (showPreview) {
            return;
        }

        if (wysiwygEnabled) {
            const editor = wysiwygRef.current?.getEditor();
            if (!editor || editor.isDestroyed) {
                return;
            }
            if (mode === 'link') {
                if (formattingBarRef.current) {
                    formattingBarRef.current.openLinkPopover();
                } else {
                    setLinkPopoverOpen(true);
                }
                return;
            }
            applyWysiwygFormatting(editor, mode);
            return;
        }

        const input = textboxRef.current?.getInputBox();
        if (!input) {
            return;
        }
        const res = applyMarkdownUtil({
            markdownMode: mode,
            selectionStart: input.selectionStart ?? 0,
            selectionEnd: input.selectionEnd ?? 0,
            message: input.value ?? '',
        });

        if (!replaceTextboxValue(input, res.message)) {
            handleDraftChange({
                ...draftRef.current,
                message: res.message,
            });
        }

        setTimeout(() => {
            const textbox = textboxRef.current?.getInputBox();
            if (textbox) {
                Utils.setSelectionRange(textbox, res.selectionStart, res.selectionEnd);
            }
        });
    }, [showPreview, wysiwygEnabled, handleDraftChange]);

    const toggleAdvanceTextEditor = useCallback(() => {
        if (agentMode) {
            setAgentFormattingBarOpen((open) => !open);
            return;
        }

        dispatch(savePreferences(currentUserId, [{
            category: Preferences.ADVANCED_TEXT_EDITOR,
            user_id: currentUserId,

            // name: isRHS ? AdvancedTextEditorConst.COMMENT : AdvancedTextEditorConst.POST,
            name: getFormattingBarPreferenceName(),
            value: String(!isFormattingBarHidden),
        }]));
    }, [agentMode, dispatch, currentUserId, getFormattingBarPreferenceName, isFormattingBarHidden]);

    const pluginItems = usePluginItems(draft, textboxRef, handleDraftChange);
    const focusTextbox = useTextboxFocus(textboxRef, channelId, isRHS, canPost, wysiwygRef);
    const {
        openRewriteMenu,
        rewritePopover,
        isProcessing: rewriteIsProcessing,
    } = useRewrite(draft, handleDraftChange, textboxRef, focusTextbox, setServerError, plusButtonWrapper);
    const hasAIActionsMenu = (aiActionMenuItems?.length ?? 0) > 0 || aiRewriteEnabled;
    const composerLocked = Boolean(readOnlyChannel || (!enableSharedChannelsDMs && isDMOrGMRemote));
    const isDisabled = composerLocked || rewriteIsProcessing;

    // Keep the + anchor mounted while a rewrite runs so the rewrite popover stays anchored;
    // the trigger itself is disabled while processing.
    const showPlusButton = !composerLocked;
    const showPlus = !isDisabled;

    useEffect(() => {
        // Read-only (and similar) unmounts AgentComposerMenu without onClose; drop forced
        // open so remounting on a writable channel does not reopen the menu/tip alone.
        if (!showPlusButton) {
            setPlusMenuForcedOpen(undefined);
        }
    }, [showPlusButton]);

    usePendingQuote(draft, handleDraftChange, channelId, rootId, isInEditMode, isDisabled, rewriteIsProcessing, textboxRef, wysiwygRef);

    let dropOverlayId = DropOverlayIdCreatePost;
    if (isInEditMode) {
        dropOverlayId = DropOverlayIdEditPost;
    } else if (isRHS) {
        dropOverlayId = DropOverlayIdCreateComment;
    }

    const {
        attachmentPreview,
        fileUploadJSX,
        openFileDialog,
        uploadDisabledByPolicy,
        editAttachmentsDisabled,
        runPluginUploadMethod,
    } = useUploadFiles(
        draft,
        rootId,
        channelId,
        isThreadView,
        storedDrafts,
        composerLocked,
        editorBodyRef,
        handleDraftChange,
        focusTextbox,
        setServerError,
        isInEditMode,
    );

    const insertWysiwygText = useCallback((text: string) => {
        wysiwygRef.current?.insertText(text);
    }, []);

    const {
        emojiButton,
        emojiPicker,
        enableEmojiPicker,
        toggleEmojiPicker,
        openEmojiPickerFromMenu,
    } = useEditorEmojiPicker(
        textboxId,
        isDisabled,
        showPreview,
        wysiwygEnabled ? insertWysiwygText : undefined,
        plusButtonWrapper,
        showFormattingBar,
    );
    const {
        labels: priorityLabels,
        additionalControl: priorityAdditionalControl,
        menuPopover: priorityMenuPopover,
        canSetPriority,
        openFromMenu: openPriorityFromMenu,
        isValidPersistentNotifications,
        onSubmitCheck: prioritySubmitCheck,
    } = usePriority(
        draft,
        handleDraftChange,
        focusTextbox,
        showPreview,
        false,
        plusButtonWrapper,
    );

    // The server refuses a burn-on-read post with attributes, every time, so
    // the composer doesn't let the two meet: a staged chip disables
    // burn-on-read, and burn-on-read disables adding attributes. Any chip, not
    // only one with a value, since an empty text chip can still be filled in.
    const burnOnReadBlockedReason = !agentMode && postAttributesEnabled && composerAttributes.chips.length > 0 ? formatMessage({
        id: 'post_attributes.composer.cannot_burn_on_read',
        defaultMessage: 'Messages with attributes can’t be burn-on-read',
        description: 'Tooltip on the disabled burn-on-read button in the message composer while attributes are attached to the message being written.',
    }) : undefined;

    // Composer tips run one at a time: plus → rich-text (when applicable) → burn-on-read.
    // Path membership is eligibility (settings/location); seen prefs pick the current tip.
    // Preview only hides the rich-text tip; it stays in the path so burn does not sneak in.
    // Use showPlusButton (not showPlus) so a rewrite does not drop plus/wysiwyg
    // from the path and let burn jump the queue while processing.
    const plusTourEligible = !agentMode && showPlusButton && location === Locations.CENTER && !isInEditMode && !showSendTutorialTip;
    const wysiwygTourEligible = !agentMode && showPlusButton && !wysiwygEnabled && !rootId && !isInEditMode && !showSendTutorialTip;

    // Burn tip mounts only on the formatting-bar control; keep it out of the
    // path while the bar is closed or the channel forbids BoR so Next cannot
    // land on an invisible step (shared channels, self-DM, bot DM).
    const burnTourEligible = !agentMode && !rootId && !isInEditMode && !showSendTutorialTip && showFormattingBar && burnOnReadFeatureEnabled && burnOnReadAllowedByPolicy && burnOnReadAllowedInChannel;
    const composerTourSequence = useMemo(() => resolveComposerTourSequence({
        plusEligible: plusTourEligible,
        wysiwygEligible: wysiwygTourEligible,
        burnEligible: burnTourEligible,
        hasSeenPlus: hasSeenComposerPlusTour,
        hasSeenWysiwyg: hasSeenWysiwygTour,
        hasSeenBurn: hasSeenBurnOnReadTour,
    }), [
        plusTourEligible,
        wysiwygTourEligible,
        burnTourEligible,
        hasSeenComposerPlusTour,
        hasSeenWysiwygTour,
        hasSeenBurnOnReadTour,
    ]);

    const preferenceCategoryForTourTip = useCallback((tipId: typeof ComposerTourTipId[keyof typeof ComposerTourTipId]) => {
        if (tipId === ComposerTourTipId.PLUS) {
            return COMPOSER_PLUS_TOUR_TIP_PREFERENCE;
        }
        if (tipId === ComposerTourTipId.WYSIWYG) {
            return WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE;
        }
        return BURN_ON_READ_TOUR_TIP_PREFERENCE;
    }, []);

    const setComposerTourSeenPrefs = useCallback((updates: Array<{tipId: typeof ComposerTourTipId[keyof typeof ComposerTourTipId]; seen: boolean}>) => {
        if (updates.length === 0) {
            return;
        }
        dispatch(savePreferences(currentUserId, updates.map(({tipId, seen}) => ({
            user_id: currentUserId,
            category: preferenceCategoryForTourTip(tipId),
            name: currentUserId,
            value: seen ? '1' : '0',
        }))));
    }, [currentUserId, dispatch, preferenceCategoryForTourTip]);

    const setComposerTourSeen = useCallback((tipId: typeof ComposerTourTipId[keyof typeof ComposerTourTipId], seen: boolean) => {
        setComposerTourSeenPrefs([{tipId, seen}]);
    }, [setComposerTourSeenPrefs]);

    // One-shot: open the tip card when series Next/Previous/Jump remounts a tip.
    const [composerTourStartOpen, setComposerTourStartOpen] = useState(false);

    // Series chrome only after the tour starts at the first tip (or via Next/Previous/Jump).
    // Cold-starting mid-path (e.g. only wysiwyg or only burn left) stays standalone.
    const [composerTourSeriesActive, setComposerTourSeriesActive] = useState(false);
    useEffect(() => {
        if (!composerTourSequence.currentId) {
            setComposerTourSeriesActive(false);
            return;
        }
        const remaining = composerTourSequence.path.length - composerTourSequence.step;
        if (composerTourSequence.step === 0 && remaining > 1) {
            setComposerTourSeriesActive(true);
        }
    }, [composerTourSequence.currentId, composerTourSequence.path.length, composerTourSequence.step]);

    const requestComposerTourStartOpen = useCallback((targetId?: ComposerTourTipId) => {
        setComposerTourStartOpen(true);
        if (targetId === ComposerTourTipId.PLUS) {
            setPlusMenuForcedOpen(true);
            return;
        }

        // Force-close: releasing with undefined keeps the menu's last open state
        // (menu.tsx), so Jump/Previous off the plus tip would leave + open over
        // the destination card. Next already closes via dismiss; match that here.
        setPlusMenuForcedOpen(false);
    }, []);

    useEffect(() => {
        // Consume after the active tip changes so the new mount sees startOpen.
        setComposerTourStartOpen((open) => (open ? false : open));
    }, [composerTourSequence.currentId]);

    const handleComposerTourAdvance = useCallback(() => {
        setComposerTourSeriesActive(true);
        requestComposerTourStartOpen();
    }, [requestComposerTourStartOpen]);

    const handleComposerTourPrevious = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        const {path, step} = composerTourSequence;
        if (step <= 0) {
            return;
        }
        const previousId = path[step - 1];
        setComposerTourSeriesActive(true);
        requestComposerTourStartOpen(previousId);
        setComposerTourSeen(previousId, false);
    }, [composerTourSequence, requestComposerTourStartOpen, setComposerTourSeen]);

    const handleComposerTourJump = useCallback((e: React.MouseEvent, jumpStep: number) => {
        e.preventDefault();
        e.stopPropagation();
        const {path, step} = composerTourSequence;
        if (jumpStep < 0 || jumpStep >= path.length || jumpStep === step) {
            return;
        }
        setComposerTourSeriesActive(true);
        requestComposerTourStartOpen(path[jumpStep]);
        setComposerTourSeenPrefs(path.map((tipId, index) => ({
            tipId,
            seen: index < jumpStep,
        })));
    }, [composerTourSequence, requestComposerTourStartOpen, setComposerTourSeenPrefs]);

    // X mid-series ends the whole tour (same as onboarding tours), one PUT.
    const handleComposerTourDismissSeries = useCallback(() => {
        setPlusMenuForcedOpen(false);
        setComposerTourSeriesActive(false);
        setComposerTourSeenPrefs(composerTourSequence.path.map((tipId) => ({
            tipId,
            seen: true,
        })));
    }, [composerTourSequence.path, setComposerTourSeenPrefs]);

    const composerTourSeries = useMemo((): ComposerTourSeriesProps | undefined => {
        if (!composerTourSequence.currentId) {
            return undefined;
        }

        // Standalone whenever a multi-tip series was never started this session.
        const singleTip = !composerTourSeriesActive || composerTourSequence.path.length <= 1;
        return {
            tourSteps: singleTip ? undefined : composerTourSequence.tourSteps,
            step: composerTourSequence.step,
            singleTip,
            isLastStep: composerTourSequence.isLastStep,
            startOpen: composerTourStartOpen,
            onAdvance: handleComposerTourAdvance,
            onPrevious: handleComposerTourPrevious,
            onJump: handleComposerTourJump,
            onDismissSeries: handleComposerTourDismissSeries,
        };
    }, [
        composerTourSequence,
        composerTourSeriesActive,
        composerTourStartOpen,
        handleComposerTourAdvance,
        handleComposerTourDismissSeries,
        handleComposerTourJump,
        handleComposerTourPrevious,
    ]);

    const showComposerPlusTour = composerTourSequence.currentId === ComposerTourTipId.PLUS;
    const wysiwygTourPending = composerTourSequence.currentId === ComposerTourTipId.WYSIWYG;
    const showBurnOnReadTour = composerTourSequence.currentId === ComposerTourTipId.BURN;

    const {
        labels: burnOnReadLabels,
        additionalControl: burnOnReadAdditionalControl,
        canSetBurnOnRead,
        hasBurnOnReadSet,
        handleBurnOnReadApply,
        isBurnOnReadSendable: burnOnReadSendable,
    } = useBurnOnRead(draft, handleDraftChange, focusTextbox, showPreview, false, burnOnReadBlockedReason, showBurnOnReadTour, composerTourSeries);
    const visiblePriorityLabels = agentMode ? undefined : priorityLabels;
    const visibleBurnOnReadLabels = burnOnReadLabels;
    const addAttributesBlockedReason = !agentMode && hasBurnOnReadSet ? formatMessage({
        id: 'post_attributes.composer.cannot_add_burn_on_read',
        defaultMessage: 'Burn-on-read messages can’t have attributes',
        description: 'Tooltip on the disabled button for adding attributes in the message composer while the message being written is set to burn-on-read.',
    }) : undefined;
    const sanitizeDraftForSubmit = useCallback((d: PostDraft): PostDraft => {
        if (!agentMode || !d.metadata?.priority) {
            return d;
        }
        const nextMetadata = {...d.metadata};
        delete nextMetadata.priority;
        return {
            ...d,
            metadata: nextMetadata,
        };
    }, [agentMode]);

    const submitDraft = useMemo(() => sanitizeDraftForSubmit(draft), [draft, sanitizeDraftForSubmit]);

    const [handleSubmit, errorClass] = useSubmit(
        submitDraft,
        postError ?? attributeError,
        channelId,
        rootId,
        serverError,
        lastBlurAt,
        focusTextbox,
        setServerError,
        setShowPreview,
        handleDraftChange,
        agentMode ? () => false : prioritySubmitCheck,
        clearStagedAttributes,
        afterSubmit,
        undefined,
        isInEditMode,
        postId,
        agentMode ? undefined : composerAttributes.values,
        isStopActive,
    );

    const handleSubmitWithErrorHandling = useCallback((submittingDraft?: PostDraft, schedulingInfo?: SchedulingInfo, options?: CreatePostOptions) => {
        const announceMessageSent = () => {
            const messageStatusElement = messageStatusRef.current;
            if (!messageStatusElement) {
                return;
            }
            // The second wording differs only by a non-breaking space, so a repeated success is
            // announced again without a literal entity reaching the screen reader.
            if (messageStatusElement.textContent === 'Message Sent') {
                messageStatusElement.textContent = 'Message Sent\u00A0';
            } else {
                messageStatusElement.textContent = 'Message Sent';
            }
        };

        const sanitizedSubmittingDraft = submittingDraft ? sanitizeDraftForSubmit(submittingDraft) : undefined;
        const result = handleSubmit(sanitizedSubmittingDraft, schedulingInfo, options);
        if (errorClass) {
            return result;
        }

        // Only a submit that went through is announced; a failed one is not a sent message.
        return result.then((response) => {
            if (!response?.error && !response?.skipped) {
                announceMessageSent();
            }
            return response;
        });
    }, [errorClass, handleSubmit, sanitizeDraftForSubmit]);

    const handleCancel = useCallback(() => {
        handleDraftChange({
            message: '',
            fileInfos: [],
            uploadsInProgress: [],
            createAt: 0,
            updateAt: 0,
            channelId,
            rootId,
            metadata: {},
        });
    }, [handleDraftChange, channelId, rootId]);

    // Unified handler to remove all labels (priority + burn on read)
    const handleRemoveAllLabels = useCallback(() => {
        // Remove priority from metadata and burn-on-read type
        // eslint-disable-next-line @typescript-eslint/naming-convention, @typescript-eslint/no-unused-vars
        const {priority: _priority, ...restMetadata} = draft.metadata || {};

        const updatedDraft = {
            ...draft,
            type: undefined, // Remove burn-on-read type
            metadata: restMetadata, // Remove priority from metadata
        };

        handleDraftChange(updatedDraft, {instant: true});
        focusTextbox();
    }, [draft, handleDraftChange, focusTextbox]);

    const isDraftSendable = agentMode ? (!stopActive && burnOnReadSendable) : (isValidPersistentNotifications && burnOnReadSendable);

    const handleSubmitWrapper = useCallback(() => {
        if (readOnlyChannel) {
            return;
        }

        const isEmptyPost = isPostDraftEmpty(draft);

        if (isInEditMode && isEmptyPost) {
            const deletePostModalData = {
                modalId: ModalIdentifiers.DELETE_POST,
                dialogType: DeletePostModal,
                dialogProps: {
                    post: draft,
                    isRHS,
                },
            };

            dispatch(openModal(deletePostModalData));
            return;
        }

        // useKeyHandler prevents submits already when draft isn't sendable,
        // but wysiwyg editor does not useKeyHandler, so check here too.
        // Don't gate in edit mode because that could break the ability to remove mentions
        // on an existing post with persistent notifications
        if (!isInEditMode && !isDraftSendable) {
            return;
        }

        handleSubmitWithErrorHandling();
    }, [dispatch, draft, handleSubmitWithErrorHandling, isInEditMode, isRHS, readOnlyChannel, isDraftSendable]);

    const [handleKeyDown, postMsgKeyPress] = useKeyHandler(
        draft,
        channelId,
        rootId,
        isDraftSendable,
        location,
        textboxRef,
        showFormattingBar,
        focusTextbox,
        applyFormatting,
        handleDraftChange,
        handleSubmitWrapper,
        emitTypingEvent,
        handleShowPreview,
        toggleAdvanceTextEditor,
        toggleEmojiPicker,
        isInEditMode,
        handleCancel,
    );

    const handleSubmitWithEvent = useCallback((e: React.FormEvent) => {
        e.preventDefault();
        if (readOnlyChannel || stopActive) {
            return;
        }
        handleSubmitWithErrorHandling();
    }, [handleSubmitWithErrorHandling, readOnlyChannel, stopActive]);

    const handlePostError = useCallback((err: React.ReactNode) => {
        setPostError(err);
    }, []);

    const handleHeightChange = useCallback((height: number, maxHeight: number) => {
        setRenderScrollbar(height > maxHeight);
    }, []);

    const handleBlur = useCallback(() => {
        lastBlurAt.current = Date.now();
        setKeepEditorInFocus(false);
    }, []);

    const handleFocus = useCallback(() => {
        setKeepEditorInFocus(true);
    }, []);

    const handleChange = useCallback((e: React.ChangeEvent<TextboxElement>) => {
        const message = e.target.value;

        if (!isErrorInvalidSlashCommand(serverError)) {
            setServerError(null);
        }

        handleDraftChange({
            ...draft,
            message,
        });
    }, [draft, handleDraftChange, serverError]);

    const handleWysiwygChange = useCallback((markdown: string) => {
        emitTypingEvent();
        if (!isErrorInvalidSlashCommand(serverError)) {
            setServerError(null);
        }
        handleDraftChange({
            ...draft,
            message: markdown,
        });
    }, [draft, handleDraftChange, serverError, emitTypingEvent]);

    const getSelectedText = useCallback(() => {
        const input = textboxRef.current?.getInputBox();
        return {
            start: input?.selectionStart ?? 0,
            end: input?.selectionEnd ?? 0,
        };
    }, [textboxRef]);

    const updateText = useCallback((message: string) => {
        handleDraftChange({
            ...draftRef.current,
            message,
        });
    }, [handleDraftChange]);

    const message = draft?.message ?? '';
    const lastMeasuredWidthRef = useRef<number | undefined>(undefined);

    const handleWidthChange = useCallback((width?: number) => {
        if (typeof width === 'number') {
            lastMeasuredWidthRef.current = width;
        }
        const body = editorBodyRef.current;
        const actions = editorActionsRef.current;
        if (!body || !actions) {
            return;
        }

        if (!hasDraftMessage) {
            setIsMessageLong(false);
            return;
        }

        if (message.includes('\n')) {
            setIsMessageLong(true);
            return;
        }

        const roomBesideButtons = body.offsetWidth - actions.offsetWidth - (showPlus ? PLUS_ROW_CLEARANCE : 0);
        if (wysiwygEnabled) {
            setIsMessageLong(measureWysiwygUsesFullWidth(body, roomBesideButtons));
            return;
        }
        const measured = typeof width === 'number' ? width : lastMeasuredWidthRef.current;
        if (typeof measured === 'number') {
            setIsMessageLong(measured >= roomBesideButtons);
        }
    }, [hasDraftMessage, message, showPlus, wysiwygEnabled]);

    useEffect(() => {
        if (!hasDraftMessage) {
            lastMeasuredWidthRef.current = undefined;
            setIsMessageLong(false);
            return;
        }
        if (wysiwygEnabled || message.includes('\n')) {
            handleWidthChange();
        }
    }, [hasDraftMessage, message, wysiwygEnabled, handleWidthChange]);

    useEffect(() => {
        const body = editorBodyRef.current;
        if (!body || typeof ResizeObserver === 'undefined') {
            return undefined;
        }
        const observer = new ResizeObserver(() => {
            handleWidthChange();
        });
        observer.observe(body);
        return () => observer.disconnect();
    }, [handleWidthChange]);

    const prefillMessage = useCallback((message: string) => {
        handleDraftChange({
            ...draft,
            message,
        });

        const inputBox = textboxRef.current?.getInputBox();
        inputBox?.click();
        focusTextbox(true);
    }, [handleDraftChange, focusTextbox, draft, textboxRef]);

    // Clear timeout on unmount
    useEffect(() => {
        return () => loggedInAriaLabelTimeout.current && clearTimeout(loggedInAriaLabelTimeout.current);
    }, []);

    // Focus textbox when we stop showing the preview
    useDidUpdate(() => {
        if (!showPreview) {
            focusTextbox();
        }
    }, [showPreview]);

    // Focus textbox when selectedPostFocussedAt changes
    useEffect(() => {
        if (selectedPostFocussedAt) {
            focusTextbox();
        }
    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedPostFocussedAt]);

    // Remove show preview and shortcut-opened link popover when we switch channels or posts
    useEffect(() => {
        setShowPreview(false);
        setServerError(null);
        setLinkPopoverOpen(false);
    }, [channelId, rootId]);

    // The editor preference is shared, so a switch from another composer must not leave this one stuck in preview
    useDidUpdate(() => {
        setShowPreview(false);
    }, [wysiwygEnabled]);

    // Attribute values are composer state, not part of the draft, so
    // switching channel or thread has to discard them explicitly.
    useEffect(() => {
        clearStagedAttributes();
    }, [channelId, rootId, clearStagedAttributes]);

    // Register listener to store the draft when the page unloads
    useEffect(() => {
        const callback = () => handleDraftChange(draft, {instant: true, show: true});
        window.addEventListener('beforeunload', callback);
        return () => {
            window.removeEventListener('beforeunload', callback);
        };
    }, [handleDraftChange, draft]);

    // Keep track of the draft as a ref so that we can save it when changing channels
    useEffect(() => {
        draftRef.current = draft;
    }, [draft]);

    const handleSubmitPostAndScheduledMessage = useCallback((schedulingInfo?: SchedulingInfo) => {
        return handleSubmitWithErrorHandling(undefined, schedulingInfo);
    }, [handleSubmitWithErrorHandling]);

    // Store the previous draft when changing post or channels
    useEffect(() => {
        // Store the draft that existed when we opened the channel to know if it should be saved
        const draftOnOpen = draftFromStore;

        return () => {
            if (draftOnOpen !== draftRef.current) {
                handleDraftChange(draftRef.current, {instant: true, show: true});
            }
        };
    }, [channelId, rootId]);

    const disableSendButton = Boolean(isDisabled || (!draft.message.trim().length && !draft.fileInfos.length)) || !isDraftSendable;
    const schedulingBlockedReason = composerAttributes.values.length > 0 ? formatMessage({
        id: 'post_attributes.composer.cannot_schedule',
        defaultMessage: 'Messages with attributes can’t be scheduled',
        description: 'Tooltip on the disabled schedule button in the message composer while attributes are attached to the message being written.',
    }) : undefined;
    const stopLabel = formatMessage({
        id: 'textbox.stop_generating',
        defaultMessage: 'Stop generating',
        description: 'Tooltip and accessible label for the button in the agent composer that stops an in-progress AI response.',
    });
    const handleStopClick = useCallback(() => {
        onStop?.();
        focusTextbox(true);
    }, [onStop, focusTextbox]);
    const sendButton = readOnlyChannel || isInEditMode ? null : (
        <SendButton
            disabled={disableSendButton}
            handleSubmit={handleSubmitPostAndScheduledMessage}
            channelId={channelId}
            repeatDisabledReason={getDraftRepeatDisabledReason(draft)}
            agentMode={agentMode}
            schedulingBlockedReason={schedulingBlockedReason}
        />
    );
    const sendControl = stopActive && !readOnlyChannel && !isInEditMode ? (
        <WithTooltip title={stopLabel}>
            <button
                type='button'
                className='AdvancedTextEditor__stop-button'
                aria-label={stopLabel}
                data-testid='StopGeneratingButton'
                onClick={handleStopClick}
            >
                <SquareIcon
                    size={18}
                    color='currentColor'
                />
            </button>
        </WithTooltip>
    ) : sendButton;

    const showFormatJSX = (disableSendButton || wysiwygEnabled) ? null : (
        <ShowFormat
            onClick={handleShowPreview}
            active={showPreview}
        />
    );

    let createMessage;
    if (placeholder) {
        createMessage = placeholder;
    } else if (!rootId && !isDisabled) {
        createMessage = formatMessage(
            {
                id: 'create_post.write',
                defaultMessage: 'Write to {channelDisplayName}',
            },
            {channelDisplayName},
        );
    } else if (dmGmWriteDenied) {
        createMessage = formatMessage(
            {
                id: 'create_post.dm_gm_write_access_denied',
                defaultMessage: 'You do not have permission to send direct or group messages.',
            },
        );
    } else if (!writeAllowedByPolicy) {
        createMessage = formatMessage(
            {
                id: 'create_post.write_access_denied',
                defaultMessage: 'You do not have permission to post in this channel.',
            },
        );
    } else if (readOnlyChannel) {
        createMessage = formatMessage(
            {
                id: 'create_post.read_only',
                defaultMessage: 'This channel is read-only. Only members with permission can post here.',
            },
        );
    } else if (!enableSharedChannelsDMs && isDMOrGMRemote) {
        createMessage = formatMessage(
            {
                id: 'create_post.dm_or_gm_remote',
                defaultMessage: 'Direct Messages and Group Messages with remote users are not supported.',
            },
        );
    } else {
        createMessage = formatMessage({id: 'create_comment.addComment', defaultMessage: 'Reply to this thread...'});
    }

    // Let plugins append to or replace the composer placeholder for this channel (e.g. an encryption
    // marker). Called here, after every branch has set the base placeholder.
    createMessage = useComposerPlaceholder(channelId, createMessage);

    const messageValue = isDisabled && !rewriteIsProcessing ? '' : draft.message_source || draft.message;

    const wasNotifiedOfLogIn = LocalStorageStore.getWasNotifiedOfLogIn();

    let loginSuccessfulLabel;
    if (!wasNotifiedOfLogIn) {
        loginSuccessfulLabel = formatMessage({
            id: 'channelView.login.successful',
            defaultMessage: 'Login Successful',
        });

        // set timeout to make sure aria-label is read by a screen reader,
        // and then set the flag to "true" to make sure it's not read again until a user logs back in
        if (!loggedInAriaLabelTimeout.current) {
            loggedInAriaLabelTimeout.current = setTimeout(() => {
                LocalStorageStore.setWasNotifiedOfLogIn(true);
            }, 3000);
        }
    }

    const ariaLabelMessageInput = formatMessage({
        id: 'accessibility.sections.centerFooter',
        defaultMessage: 'message input complementary region',
    });

    const ariaLabel = loginSuccessfulLabel ? `${loginSuccessfulLabel} ${ariaLabelMessageInput}` : ariaLabelMessageInput;
    const linkPopoverEditor = linkPopoverOpen ? wysiwygRef.current?.getEditor() ?? null : null;

    // Emoji, message priority, burn-on-read, and AI actions sit in the
    // formatting bar while it is open, and fall back to the + menu while it is
    // hidden. Burn-on-read stays beside message priority.
    const controlsInToolbar = showFormattingBar;
    const additionalControls = useMemo(() => {
        const controls = (pluginItems || []).filter(Boolean);
        if (!controlsInToolbar) {
            return controls;
        }

        return [
            ...controls,
            emojiButton ? <Fragment key='composer-emoji'>{emojiButton}</Fragment> : null,
            isInEditMode || agentMode ? null : priorityAdditionalControl,
            isInEditMode || agentMode ? null : burnOnReadAdditionalControl,
        ].filter(Boolean);
    }, [agentMode, burnOnReadAdditionalControl, controlsInToolbar, emojiButton, isInEditMode, pluginItems, priorityAdditionalControl]);

    const aiActionsProps = useMemo(() => {
        if (!hasAIActionsMenu) {
            return null;
        }

        return {
            draft,
            getSelectedText,
            updateText,
            channelId,
            isRHS: location === Locations.RHS_COMMENT,
            onOpenRewrite: openRewriteMenu,
            aiRewriteEnabled,
        };
    }, [aiRewriteEnabled, channelId, draft, getSelectedText, hasAIActionsMenu, location, openRewriteMenu, updateText]);

    const aiActionsMenu = useMemo(() => {
        if (!controlsInToolbar || !aiActionsProps) {
            return null;
        }

        return <AIActionsMenu {...aiActionsProps}/>;
    }, [aiActionsProps, controlsInToolbar]);

    const formattingBar = (
        <AutoHeightSwitcher
            showSlot={showFormattingBar ? 1 : 2}
            slot1={(
                <FormattingBar
                    ref={formattingBarRef}
                    applyFormatting={applyFormatting}
                    disableControls={showPreview}
                    additionalControls={additionalControls}
                    location={location}
                    aiActionsMenu={aiActionsMenu}
                    getEditor={wysiwygEnabled ? () => wysiwygRef.current?.getEditor() ?? null : undefined}
                />
            )}
            slot2={null}
            shouldScrollIntoView={keepEditorInFocus}
        />
    );

    const fileUploadOverlay = useMemo(() => {
        const overlayType = isRHS ? 'right' : 'center';
        const direction = 'horizontal';

        return (
            <FileUploadOverlay
                overlayType={overlayType}
                isInEditMode={isInEditMode}
                id={dropOverlayId}
                direction={direction}
            />
        );
    }, [dropOverlayId, isInEditMode, isRHS]);

    // A hidden formatting bar starts as one line: the + and send overlay the
    // text. Wrapped text, a preview, or attachments take the row under it.
    const oneLine = !showFormattingBar && !isMessageLong && !showPreview && !attachmentPreview;
    const showFormattingSpacer = isMessageLong || showPreview || attachmentPreview;

    const messageEditor = wysiwygEnabled ? (
        <WysiwygEditor
            ref={wysiwygRef}
            value={messageValue}
            onChange={handleWysiwygChange}
            onSubmit={handleSubmitWrapper}
            onFocus={handleFocus}
            onBlur={handleBlur}
            placeholder={createMessage}
            channelId={channelId}
            rootId={rootId}
            id={textboxId}
            disabled={isDisabled && !rewriteIsProcessing}
            useCtrlSend={ctrlSend}
            sendCodeBlockOnCtrlEnter={codeBlockOnCtrlEnter}
            onKeyDown={handleKeyDown as unknown as (e: React.KeyboardEvent<HTMLDivElement>) => void}
        />
    ) : (
        <Textbox
            hasLabels={isInEditMode ? false : Boolean(visiblePriorityLabels || visibleBurnOnReadLabels)}
            suggestionList={location === Locations.RHS_COMMENT ? RhsSuggestionList : SuggestionList}
            onChange={handleChange}
            onKeyPress={postMsgKeyPress}
            onKeyDown={handleKeyDown}
            onCompositionUpdate={emitTypingEvent}
            onHeightChange={handleHeightChange}
            handlePostError={handlePostError}
            value={messageValue}
            onBlur={handleBlur}
            onFocus={handleFocus}
            emojiEnabled={enableEmojiPicker}
            createMessage={createMessage}
            channelId={channelId}
            id={textboxId}
            ref={textboxRef!}
            disabled={isDisabled && !rewriteIsProcessing}
            characterLimit={maxPostSize}
            preview={showPreview}
            badConnection={badConnection}
            useChannelMentions={useChannelMentions}
            rootId={rootId}
            onWidthChange={handleWidthChange}
        />
    );

    const fileInput = showPlusButton && (
        <div className='AdvancedTextEditor__agent-file-input'>
            {fileUploadJSX}
        </div>
    );

    // The field picker is opened from the + menu's Add attributes row. Its trigger
    // sits over the + button, invisible, so the picker's menu opens from there.
    const showAttributes = !agentMode && postAttributesEnabled && !isInEditMode && composerAttributes.addable.length > 0;
    const showWysiwygTourTip = wysiwygTourPending && !showPreview;

    // AgentComposerMenu is memoised. Keep object props stable across keystrokes.
    const handleBurnOnReadApplyRef = useRef(handleBurnOnReadApply);
    handleBurnOnReadApplyRef.current = handleBurnOnReadApply;
    const plusPriority = useMemo(() => (
        !agentMode && !showFormattingBar && !isInEditMode && canSetPriority ? {
            disabled: showPreview,
            onOpen: openPriorityFromMenu,
        } : null
    ), [agentMode, showFormattingBar, isInEditMode, canSetPriority, showPreview, openPriorityFromMenu]);
    const plusBurnOnRead = useMemo(() => (
        !agentMode && !showFormattingBar && !isInEditMode && canSetBurnOnRead ? {
            on: hasBurnOnReadSet,
            disabled: showPreview,
            blockedReason: burnOnReadBlockedReason,
            onToggle: () => handleBurnOnReadApplyRef.current(!hasBurnOnReadSet),
        } : null
    ), [agentMode, showFormattingBar, isInEditMode, canSetBurnOnRead, hasBurnOnReadSet, showPreview, burnOnReadBlockedReason]);
    const plusAttributes = useMemo(() => (showAttributes ? {
        blockedReason: addAttributesBlockedReason,
        onOpen: () => openMenu(attributesPickerId),
    } : null), [showAttributes, addAttributesBlockedReason, attributesPickerId]);

    const attachBlockedReason = uploadDisabledByPolicy ? formatMessage({
        id: 'file_upload.disabled_by_policy',
        defaultMessage: 'File uploads are restricted in this channel',
    }) : undefined;

    const plusButton = showPlusButton && (
        <div
            ref={setPlusButtonWrapper}
            className='AdvancedTextEditor__plus'
            data-testid='composer-plus'
        >
            {showComposerPlusTour && (
                <ComposerPlusTourTip
                    anchorId={plusButtonId}
                    menuId={plusMenuId}
                    formattingBarOpen={showFormattingBar}
                    onDismiss={handleComposerPlusTourDismiss}
                    expandTip={plusMenuForcedOpen === true}
                    onOpenMenu={openPlusMenuFromTour}
                    series={composerTourSeries}
                />
            )}
            <AgentComposerMenu
                buttonId={plusButtonId}
                menuId={plusMenuId}
                disabled={rewriteIsProcessing}
                canAttach={canUploadFiles && !editAttachmentsDisabled}
                attachDisabled={uploadDisabledByPolicy}
                attachBlockedReason={attachBlockedReason}
                onAttach={openFileDialog}
                pluginUploadMethods={pluginUploadMethods}
                onPluginUploadMethod={runPluginUploadMethod}
                enableEmojiPicker={enableEmojiPicker && !showFormattingBar}
                emojiDisabled={showPreview}
                onEmoji={openEmojiPickerFromMenu}
                formattingOpen={showFormattingBar}
                formattingDisabled={showPreview}
                onToggleFormatting={toggleAdvanceTextEditor}
                priority={plusPriority}
                burnOnRead={plusBurnOnRead}
                attributes={plusAttributes}
                aiActions={controlsInToolbar ? null : aiActionsProps}
                onOpen={showComposerPlusTour ? handlePlusMenuOpenedDuringTour : undefined}
                onClose={showComposerPlusTour ? handlePlusMenuClosedDuringTour : undefined}
                isMenuOpen={plusMenuForcedOpen}
                hideBackdrop={showComposerPlusTour && plusMenuForcedOpen === true}
            />
            {showAttributes && (
                <PostAttributesButton
                    id={attributesPickerId}
                    hidden={true}
                    fields={composerAttributes.addable}
                    onSelect={stagedAttributes.add}
                    disabledReason={addAttributesBlockedReason}
                />
            )}
            {priorityMenuPopover}
            {rewritePopover}
        </div>
    );
    const sendActions = (showPlus || stopActive) && (
        <TexteditorActions
            ref={editorActionsRef}
            $placement='bottom'
        >
            {sendControl}
        </TexteditorActions>
    );

    const containsAtMentionsInMessage = allAtMentions(draft?.message)?.length > 0;

    return (
        <form
            id={rootId ? undefined : 'create_post'}
            data-testid={rootId ? undefined : 'create-post'}
            className={(!rootId && !fullWidthTextBox) ? 'center' : undefined}
            onSubmit={handleSubmitWithEvent}
        >
            {showDndWarning && <DoNotDisturbWarning displayName={teammateDisplayName}/>}
            {showOooWarning && <OutOfOfficeWarning displayName={teammateDisplayName}/>}
            {!isInEditMode && (
                <PostBoxIndicator
                    channelId={channelId}
                    teammateDisplayName={teammateDisplayName}
                    location={location}
                    postId={rootId}
                    hideRemoteUserHour={showOooWarning}
                    hideScheduledPosts={agentMode}
                />
            )}
            {!agentMode && postAttributesEnabled && !isInEditMode && composerAttributes.chips.length > 0 && (
                <div className='AdvancedTextEditor__attributes'>
                    <PostAttributesComposer
                        chips={composerAttributes.chips}
                        addable={composerAttributes.addable}
                        allowedOptionIds={composerAttributes.allowedOptionIds}
                        justAdded={stagedAttributes.justAdded}
                        onAdd={stagedAttributes.add}
                        onChange={stagedAttributes.change}
                        onRemove={stagedAttributes.remove}
                    />
                </div>
            )}
            <div
                className={classNames('AdvancedTextEditor', {
                    'AdvancedTextEditor__attachment-disabled': !canUploadFiles,
                    'AdvancedTextEditor--agent': agentMode,
                    'AdvancedTextEditor--reply': agentMode && Boolean(rootId),
                    'AdvancedTextEditor--plus': showPlusButton,
                    'AdvancedTextEditor--plus-overlay': showPlusButton && oneLine,
                    scroll: renderScrollbar,
                    'formatting-bar': showFormattingBar,
                })}
            >
                {!wasNotifiedOfLogIn && (
                    <div
                        aria-live='assertive'
                        className='sr-only'
                    >
                        <FormattedMessage
                            id='channelView.login.successful'
                            defaultMessage='Login Successful'
                        />
                    </div>
                )}
                <div
                    className={'AdvancedTextEditor__body'}
                    disabled={isDisabled}
                >
                    {fileUploadOverlay}
                    <div
                        ref={editorBodyRef}
                        role='application'
                        id='advancedTextEditorCell'
                        data-a11y-sort-order='2'
                        aria-label={ariaLabel}
                        tabIndex={-1}
                        className='AdvancedTextEditor__cell a11y__region'
                    >
                        {!isInEditMode && (visiblePriorityLabels || visibleBurnOnReadLabels) && (
                            <div className='AdvancedTextEditor__labels'>
                                <UnifiedLabelsWrapper
                                    priorityLabels={visiblePriorityLabels}
                                    burnOnReadLabels={visibleBurnOnReadLabels}
                                    onRemoveAll={handleRemoveAllLabels}
                                    canRemove={!showPreview}
                                />
                            </div>
                        )}
                        <div className='AdvancedTextEditor__message'>
                            {messageEditor}
                            {showWysiwygTourTip && (
                                <WysiwygEditorTourTip
                                    anchorId={textboxId}
                                    series={composerTourSeries}
                                />
                            )}
                            {rewriteIsProcessing && (
                                <div className='rewrite-overlay'/>
                            )}
                        </div>
                        {attachmentPreview}
                        {!agentMode && !isDisabled && (showFormattingBar || showPreview) && (
                            <TexteditorActions
                                $placement='top'
                                $isScrollbarRendered={renderScrollbar}
                            >
                                {showFormatJSX}
                            </TexteditorActions>
                        )}
                        {showFormattingSpacer ? (
                            <FormattingBarSpacer $compact={!showFormattingBar}>
                                {formattingBar}
                            </FormattingBarSpacer>
                        ) : formattingBar}
                        {fileInput}
                        {plusButton}
                        {emojiPicker}
                        {sendActions}
                    </div>
                    {!agentMode && showSendTutorialTip && (
                        <SendMessageTour
                            prefillMessage={prefillMessage}
                            channelId={channelId}
                            currentUserId={currentUserId}
                        />
                    )}
                </div>
            </div>
            {isInEditMode && containsAtMentionsInMessage && (
                <MessageWithMentionsFooter/>
            )}
            <Footer
                postError={postError ?? attributeError}
                errorClass={errorClass}
                serverError={serverError}
                channelId={channelId}
                rootId={rootId}
                noArgumentHandleSubmit={handleSubmitWrapper}
                isInEditMode={isInEditMode}
            />
            {isInEditMode && (
                <EditPostFooter
                    onSave={handleSubmitWrapper}
                    onCancel={handleCancel}
                    disabled={readOnlyChannel}
                />
            )}
            <div
                ref={messageStatusRef}
                aria-live='assertive'
                className='sr-only'
                data-testid='message-status'
            />
            {linkPopoverEditor && !linkPopoverEditor.isDestroyed && (
                <LinkPopover
                    editor={linkPopoverEditor}
                    onClose={() => setLinkPopoverOpen(false)}
                />
            )}
        </form>
    );
};

export default AdvancedTextEditor;
