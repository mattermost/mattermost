// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {InformationOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Switch} from '@mattermost/compass-ui/components/switch';
import type {Channel, ChannelBanner} from '@mattermost/types/channels';
import type {ServerError} from '@mattermost/types/errors';

import {PropertyTypes} from 'mattermost-redux/action_types';
import {patchChannel} from 'mattermost-redux/actions/channels';
import {resetReloadPostsInChannel} from 'mattermost-redux/actions/posts';
import {fetchChannelRemotes} from 'mattermost-redux/actions/shared_channels';
import {Client4} from 'mattermost-redux/client';
import {Permissions} from 'mattermost-redux/constants';
import {ACCESS_CONTROL_PROPERTY_GROUP} from 'mattermost-redux/constants/properties';
import {isChannelAutotranslated as isChannelAutotranslatedSelector} from 'mattermost-redux/selectors/entities/channels';
import {getChannelBannerFields} from 'mattermost-redux/selectors/entities/properties';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getRemotesForChannel} from 'mattermost-redux/selectors/entities/shared_channels';

import {ColorSwatch, LevelOptionLabel} from 'components/admin_console/classification_markings/classification_markings_styled';
import {CLASSIFICATIONS_CHANNEL_FIELD_NAME, CLASSIFICATIONS_CHANNEL_OBJECT_TYPE} from 'components/admin_console/classification_markings/utils';
import {classificationPresetDropdownStyles} from 'components/admin_console/classification_markings/utils/preset_dropdown_styles';
import BannerPreview from 'components/channel_attributes/banner_preview';
import {hasAttributeToken, isBlankTemplate, renderBannerTemplate, withRequiredTokens} from 'components/channel_attributes/banner_template';
import BannerTextEditor from 'components/channel_attributes/banner_text_editor';
import ColorInput from 'components/color_input';
import useChannelAttributes from 'components/common/hooks/useChannelAttributes';
import useChannelClassificationBanner from 'components/common/hooks/useChannelClassificationBanner';
import useClassificationClearance from 'components/common/hooks/useClassificationClearance';
import useClassificationMarkings from 'components/common/hooks/useClassificationMarkings';
import useDidUpdate from 'components/common/hooks/useDidUpdate';
import useResolvedChannelAttributes from 'components/common/hooks/useResolvedChannelAttributes';
import ConfirmModal from 'components/confirm_modal';
import DropdownInput from 'components/dropdown_input';
import type {ValueType} from 'components/dropdown_input';
import AdvancedTextbox from 'components/widgets/advanced_textbox/advanced_textbox';
import type {SaveChangesPanelState} from 'components/widgets/modals/components/save_changes_panel';
import SaveChangesPanel from 'components/widgets/modals/components/save_changes_panel';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import {channelKindMessages} from 'utils/channel_kind_messages';

import type {GlobalState} from 'types/store';

import ChannelSettingsReadOnlyNotice from './channel_settings_read_only_notice';
import ShareChannelWithWorkspaces from './share_channel_with_workspaces';
import type {WorkspaceWithStatus} from './share_channel_with_workspaces/types';

import './channel_settings_configuration_tab.scss';

export const CHANNEL_BANNER_MAX_CHARACTER_LIMIT = 1024;
export const CHANNEL_BANNER_MIN_CHARACTER_LIMIT = 0;

const DEFAULT_CHANNEL_BANNER: ChannelBanner = {
    enabled: false,
    background_color: '#DDDDDD',
    text: '',
};

type Props = {
    channel: Channel;
    setAreThereUnsavedChanges?: (unsaved: boolean) => void;
    showTabSwitchError?: boolean;
    canManageChannelTranslation?: boolean;
    canManageBanner?: boolean;
    canManageSharedChannels?: boolean;
    canManageJoinLeaveMessages?: boolean;
    canManageDefaultReadOnly?: boolean;

    // The sections here stay visible under a channel_management_access denial (their
    // permissions come from the RBAC-only check) and every control is disabled instead.
    isReadOnly?: boolean;
};

function bannerHasChanges(originalBannerInfo: Channel['banner_info'], updatedBannerInfo: Channel['banner_info']): boolean {
    return (originalBannerInfo?.text?.trim() || '') !== (updatedBannerInfo?.text?.trim() || '') ||
        (originalBannerInfo?.background_color?.trim() || '') !== (updatedBannerInfo?.background_color?.trim() || '') ||
        originalBannerInfo?.enabled !== updatedBannerInfo?.enabled ||
        Boolean(originalBannerInfo?.attribute_banner_disabled) !== Boolean(updatedBannerInfo?.attribute_banner_disabled);
}

type SharingSnapshot = {
    enabled: boolean;
    remotes: WorkspaceWithStatus[];
};

function remoteIdsKey(remotes: Array<{remote_id?: string; name?: string}>) {
    return remotes.map((r) => r.remote_id || r.name).sort().join(',');
}

function copyRemotes(remotes: WorkspaceWithStatus[]) {
    return remotes.map((r) => ({...r}));
}

function remotesWithoutPendingSave(remotes: WorkspaceWithStatus[]) {
    return remotes.map((remote) => {
        const saved = {...remote};
        delete saved.pendingSave;
        return saved;
    });
}

function ChannelSettingsConfigurationTab({
    channel,
    setAreThereUnsavedChanges,
    showTabSwitchError,
    canManageChannelTranslation,
    canManageBanner,
    canManageSharedChannels = false,
    canManageJoinLeaveMessages = false,
    canManageDefaultReadOnly = false,
    isReadOnly = false,
}: Props) {
    const {formatMessage, formatList} = useIntl();
    const dispatch = useDispatch();
    const channelKind = useChannelKind(channel);

    const [formError, setFormError] = useState('');
    const [requireConfirm, setRequireConfirm] = useState(false);
    const [saveChangesPanelState, setSaveChangesPanelState] = useState<SaveChangesPanelState>();
    const [isSaving, setIsSaving] = useState(false);
    const showSaveChangesPanel = !isReadOnly && (requireConfirm || saveChangesPanelState === 'saved');

    const resetFormErrors = useCallback(() => {
        setFormError('');
        setSaveChangesPanelState(undefined);
    }, []);

    // Channel banner section
    const bannerHeading = formatMessage(messages.bannerHeading[channelKind]);
    const bannerSubHeading = formatMessage(messages.bannerSubHeading[channelKind]);
    const bannerTextSettingTitle = formatMessage({id: 'channel_banner.banner_text.label', defaultMessage: 'Banner text'});
    const bannerColorSettingTitle = formatMessage({id: 'channel_banner.banner_color.label', defaultMessage: 'Banner color'});
    const bannerTextPlaceholder = formatMessage(channelKindMessages.bannerTextPlaceholder[channelKind]);
    const bannerPreviewSettingTitle = formatMessage({id: 'channel_banner.banner_preview.label', defaultMessage: 'Preview'});

    const {enabled: channelAttributesEnabled} = useChannelAttributes();

    // Every attribute the admin designated for the banner. Used as a default seed
    // on an empty banner text, not as a lock — the channel may remove any of them.
    const bannerFields = useSelector(getChannelBannerFields);
    const defaultBannerTokens = useMemo(() => bannerFields.map((field) => field.name), [bannerFields]);

    const rawBannerInfo = channel.banner_info || DEFAULT_CHANNEL_BANNER;

    // Seed designated tokens only when the channel has never written banner text.
    // A saved empty string is a deliberate removal and must not be refilled.
    const bannerTextNeverAuthored = typeof channel.banner_info?.text !== 'string';
    const initialBannerInfo = useMemo(() => {
        if (!channelAttributesEnabled || defaultBannerTokens.length === 0 || !bannerTextNeverAuthored) {
            return rawBannerInfo;
        }
        return {...rawBannerInfo, text: withRequiredTokens('', defaultBannerTokens)};
    }, [channelAttributesEnabled, defaultBannerTokens, rawBannerInfo, bannerTextNeverAuthored]);

    const [showBannerTextPreview, setShowBannerTextPreview] = useState(false);
    const [updatedChannelBanner, setUpdatedChannelBanner] = useState(initialBannerInfo);
    const [characterLimitExceeded, setCharacterLimitExceeded] = useState(false);

    // The fields load after mount, so the initial state above may have been built
    // before there were any tokens to seed. Once only, and never after the author
    // has edited the text: from then on it is theirs, even while empty.
    const seededTokensRef = useRef(false);
    useEffect(() => {
        if (seededTokensRef.current || !channelAttributesEnabled || defaultBannerTokens.length === 0 || !bannerTextNeverAuthored) {
            return;
        }
        seededTokensRef.current = true;
        setUpdatedChannelBanner((prev) => {
            if ((prev.text ?? '').trim()) {
                return prev;
            }
            return {...prev, text: withRequiredTokens('', defaultBannerTokens)};
        });
    }, [channelAttributesEnabled, defaultBannerTokens, bannerTextNeverAuthored]);

    const classificationBanner = useChannelClassificationBanner(channel.id);

    const classification = useClassificationMarkings();
    const canManageChannelRoles = useSelector((state: GlobalState) =>
        haveIChannelPermission(state, channel.team_id, channel.id, Permissions.MANAGE_CHANNEL_ROLES),
    );
    const [classificationEnabled, setClassificationEnabled] = useState(classificationBanner.hasClassification);
    const [selectedClassificationId, setSelectedClassificationId] = useState(classificationBanner.classificationId || '');

    // Assignment moves to Channel Info once the flag is on; two controls for one
    // value would disagree the moment either changed.
    const canManageClassification = classification.available && canManageChannelRoles && !channelAttributesEnabled;
    const {clearanceEnabled, isResolving: clearanceResolving} = useClassificationClearance(canManageClassification ? classification.channelField?.linked_field_id : undefined);
    const resolvedAttributes = useResolvedChannelAttributes(channel.id);

    // With channel attributes on the banner is authored per channel, so locking it
    // would put the token composer out of reach on exactly the channels that want
    // it. Flag off keeps the shipped lock.
    const bannerLockedByClassification = !channelAttributesEnabled && classificationEnabled && Boolean(selectedClassificationId);

    // Classification's level colour is authoritative only while classification is
    // on the banner: designated, valued on this channel, and its token still in the
    // text being edited. Removing the token hands the colour back to the channel.
    const classificationIsBannerDesignated = classificationBanner.classificationIsBannerDesignated;
    const classificationBannerColor = useMemo(() => {
        if (!classificationIsBannerDesignated) {
            return undefined;
        }
        const resolved = resolvedAttributes.find((attr) => attr.field.name === CLASSIFICATIONS_CHANNEL_FIELD_NAME);
        return resolved?.displayValue ? resolved.option?.color : undefined;
    }, [classificationIsBannerDesignated, resolvedAttributes]);
    const bannerColorLockedByClassification = Boolean(classificationBannerColor) &&
        hasAttributeToken(updatedChannelBanner.text ?? '', CLASSIFICATIONS_CHANNEL_FIELD_NAME);

    // Nothing to colour: the text resolves to nothing, so no banner would show.
    const bannerWillNotDisplay = channelAttributesEnabled &&
        !renderBannerTemplate(updatedChannelBanner.text ?? '', resolvedAttributes).trim();

    // An attribute-designated banner renders off the property value, so banner_info
    // stays disabled by design. The section still has to read as on, or the toggle
    // contradicts the banner the channel is visibly showing. Gated on bannerFields
    // so the legacy classification fallback -- which has no display actions of its
    // own -- isn't mistaken for an attribute-driven banner.
    const bannerDrivenByAttribute = channelAttributesEnabled && bannerFields.length > 0 && classificationBanner.hasClassification;

    // Required banner attributes mandate the banner: the channel has no say.
    const bannerRequiredByAttribute = channelAttributesEnabled &&
        bannerFields.some((f) => Boolean(f.attrs?.required));

    // bannerDrivenByAttribute is computed from the saved banner, so it stays true
    // through an edit that has not been saved yet. Without this the toggle springs
    // back the instant it is clicked -- it would be reporting the stored world
    // while the author is looking at the edited one.
    const [bannerToggleTouched, setBannerToggleTouched] = useState(false);

    // The single reading of "the banner section is on", used for the toggle's
    // position, for what a click on it means, and for whether the body renders.
    // Three expressions of that would eventually disagree.
    const bannerSectionOn = bannerLockedByClassification ||
        bannerRequiredByAttribute ||
        updatedChannelBanner.enabled ||
        (bannerDrivenByAttribute && !bannerToggleTouched);

    // With channel attributes on, what gets compared and saved is the toggle as
    // shown: an attribute-driven banner reads as on while banner_info.enabled is
    // still false, so switching it off moves nothing in form state, and an edit
    // saved without touching the toggle would store the banner as off.
    const initialBannerSectionOn = bannerLockedByClassification ||
        bannerRequiredByAttribute ||
        Boolean(initialBannerInfo.enabled) ||
        bannerDrivenByAttribute;
    const hasBannerChanges = channelAttributesEnabled ? (
        bannerHasChanges({...initialBannerInfo, enabled: initialBannerSectionOn}, {...updatedChannelBanner, enabled: bannerSectionOn})
    ) : bannerHasChanges(initialBannerInfo, updatedChannelBanner);

    // Shown rather than stored: seeding it into form state would open the tab dirty.
    const attributeBannerColor = bannerDrivenByAttribute ? classificationBanner.classificationBanner?.background_color : undefined;

    const selectedClassificationColor = useMemo((): string => {
        const level = classification.levels.find((l) => l.id === selectedClassificationId);
        return level?.color || '';
    }, [classification.levels, selectedClassificationId]);

    // Mirrors the colour picker value exactly so the preview is always honest.
    let previewBackgroundColor: string | undefined;
    if (bannerLockedByClassification) {
        previewBackgroundColor = selectedClassificationColor || undefined;
    } else if (bannerColorLockedByClassification) {
        previewBackgroundColor = classificationBannerColor;
    } else {
        previewBackgroundColor = updatedChannelBanner.background_color || attributeBannerColor || undefined;
    }

    const classificationOptions = useMemo(() => {
        return classification.levels.
            filter((l) => l.name.trim() !== '').
            map((l) => ({value: l.id, label: l.name.trim(), color: l.color}));
    }, [classification.levels]);

    const selectedClassificationOption = useMemo(() => {
        return classificationOptions.find((o) => o.value === selectedClassificationId);
    }, [classificationOptions, selectedClassificationId]);

    const formatClassificationOptionLabel = useCallback((option: ValueType) => {
        const levelOption = option as ValueType & {color: string};
        return (
            <LevelOptionLabel>
                <ColorSwatch style={{backgroundColor: levelOption.color}}/>
                <span>{levelOption.label}</span>
            </LevelOptionLabel>
        );
    }, []);

    const initialClassificationState = useMemo(() => ({
        enabled: classificationBanner.hasClassification,
        classificationId: classificationBanner.classificationId || '',
    }), [classificationBanner.hasClassification, classificationBanner.classificationId]);

    // Only an edit while the classification section is shown. With channel
    // attributes on it is hidden, and hasClassification then tracks the attribute
    // banner, which flips as values load and saves land: counting that would hold
    // the tab dirty, and the save panel only reopens on a clean-to-dirty change.
    const hasClassificationChanges = canManageClassification && (
        classificationEnabled !== initialClassificationState.enabled ||
        (classificationEnabled && selectedClassificationId !== initialClassificationState.classificationId)
    );

    const handleClassificationToggle = useCallback(() => {
        setClassificationEnabled((prev) => {
            if (!prev) {
                const lowestRank = classification.levels[0];
                if (lowestRank) {
                    setSelectedClassificationId(lowestRank.id);
                    setUpdatedChannelBanner((banner) => ({
                        ...banner,
                        text: `**${lowestRank.name}**`,
                        background_color: lowestRank.color,
                    }));
                }
            }
            return !prev;
        });
    }, [classification.levels]);

    const handleClassificationLevelChange = useCallback((selected: ValueType) => {
        setSelectedClassificationId(selected.value);
        const level = classification.levels.find((l) => l.id === selected.value);
        if (level) {
            setUpdatedChannelBanner((prev) => ({
                ...prev,
                text: `**${level.name}**`,
                background_color: level.color,
            }));
        }
    }, [classification.levels]);

    const handleBannerToggle = useCallback(() => {
        // Flipped against what the toggle is showing, not against stored state:
        // those differ while an attribute-driven banner is on screen, and a click
        // has to move the control the author can see.
        const newValue = !bannerSectionOn;
        const toUpdate = {
            ...updatedChannelBanner,
            enabled: newValue,
            attribute_banner_disabled: channelAttributesEnabled && bannerFields.length > 0 ? !newValue : updatedChannelBanner.attribute_banner_disabled,
        };

        // Turning the banner off is how an author resolves "enabled but empty",
        // so their deletions have to survive it. The legacy composer keeps the
        // restore: there, off has always meant discard.
        if (!newValue && !channelAttributesEnabled) {
            toUpdate.text = initialBannerInfo.text;
            toUpdate.background_color = initialBannerInfo.background_color;
        }

        setBannerToggleTouched(true);
        setUpdatedChannelBanner(toUpdate);

        // The banner text can no longer be wrong once there is no banner.
        if (!newValue) {
            resetFormErrors();
            setCharacterLimitExceeded(false);
        }
    }, [bannerSectionOn, bannerFields.length, channelAttributesEnabled, initialBannerInfo, resetFormErrors, updatedChannelBanner]);

    const handleBannerTextChange = useCallback((newValue: string) => {
        seededTokensRef.current = true;
        setUpdatedChannelBanner((prev) => ({
            ...prev,
            text: newValue,
        }));

        if (newValue.trim().length > CHANNEL_BANNER_MAX_CHARACTER_LIMIT) {
            setFormError(formatMessage({
                id: 'channel_settings.save_changes_panel.standard_error',
                defaultMessage: 'There are errors in the form above',
            }));
            setCharacterLimitExceeded(true);
        } else if (!channelAttributesEnabled && newValue.trim().length <= CHANNEL_BANNER_MIN_CHARACTER_LIMIT) {
            // Stored, because the legacy composer has no other reading of empty.
            // With attributes on, emptiness is derived below instead: an author
            // clearing the text is on their way to turning the banner off, and a
            // stored error would outlive the condition that raised it.
            setFormError(formatMessage(messages.bannerTextRequired[channelKind]));
            setCharacterLimitExceeded(true);
        } else {
            resetFormErrors();
            setCharacterLimitExceeded(false);
        }
    }, [channelAttributesEnabled, formatMessage, channelKind, resetFormErrors]);

    const handleBannerColorChange = useCallback((color: string) => {
        setUpdatedChannelBanner((prev) => ({
            ...prev,
            background_color: color,
        }));

        if (color.trim()) {
            resetFormErrors();
        }
    }, [resetFormErrors]);

    const toggleBannerTextPreview = useCallback(() => setShowBannerTextPreview((show) => !show), []);

    // Auto-translation section
    const autoTranslationHeading = formatMessage({id: 'channel_translation.label.name', defaultMessage: 'Auto-translation'});
    const autoTranslationSubHeading = formatMessage(messages.autoTranslationSubHeading[channelKind]);

    const initialIsChannelAutotranslated = useSelector((state: GlobalState) => isChannelAutotranslatedSelector(state, channel.id));
    const [isChannelAutotranslated, setIsChannelAutotranslated] = useState(initialIsChannelAutotranslated);
    const hasAutoTranslationChanges = isChannelAutotranslated !== initialIsChannelAutotranslated;

    const handleAutoTranslationToggle = useCallback(async () => {
        setIsChannelAutotranslated((prev) => !prev);
    }, []);

    // Join/leave messages section
    const joinLeaveMessagesHeading = formatMessage({id: 'channel_settings.join_leave_messages.label.name', defaultMessage: 'Join/Leave System Messages'});
    const joinLeaveMessagesSubHeading = formatMessage(messages.joinLeaveMessagesSubHeading[channelKind]);

    const initialDisableJoinLeaveMessages = Boolean(channel.disable_join_leave_messages);
    const [disableJoinLeaveMessages, setDisableJoinLeaveMessages] = useState(initialDisableJoinLeaveMessages);
    const hasJoinLeaveMessagesChanges = disableJoinLeaveMessages !== initialDisableJoinLeaveMessages;

    const handleJoinLeaveMessagesToggle = useCallback(() => {
        setDisableJoinLeaveMessages((prev) => !prev);
    }, []);

    // Default read-only section
    const defaultUserReadOnlyHeading = formatMessage({id: 'channel_settings.default_read_only.users.label.name', defaultMessage: 'New members are read-only', description: 'Title of a toggle setting in Channel Settings > Configuration. When on, regular users who join the channel are read-only until a channel admin removes it.'});
    const defaultUserReadOnlySubHeading = formatMessage({id: 'channel_settings.default_read_only.users.label.subtext', defaultMessage: 'When enabled, people who join this channel can read it but not post, react or upload until a channel admin removes read-only. Existing members are not affected.', description: 'Help text for the new members are read-only toggle in Channel Settings > Configuration.'});
    const defaultGuestReadOnlyHeading = formatMessage({id: 'channel_settings.default_read_only.guests.label.name', defaultMessage: 'New guests are read-only', description: 'Title of a toggle setting in Channel Settings > Configuration. When on, guests who join the channel are read-only until a channel admin removes it.'});
    const defaultGuestReadOnlySubHeading = formatMessage({id: 'channel_settings.default_read_only.guests.label.subtext', defaultMessage: 'When enabled, guests who join this channel can read it but not post, react or upload until a channel admin removes read-only. Existing guests are not affected.', description: 'Help text for the new guests are read-only toggle in Channel Settings > Configuration.'});

    const initialDefaultUserReadOnly = Boolean(channel.default_user_read_only);
    const [defaultUserReadOnly, setDefaultUserReadOnly] = useState(initialDefaultUserReadOnly);
    const hasDefaultUserReadOnlyChanges = defaultUserReadOnly !== initialDefaultUserReadOnly;

    const initialDefaultGuestReadOnly = Boolean(channel.default_guest_read_only);
    const [defaultGuestReadOnly, setDefaultGuestReadOnly] = useState(initialDefaultGuestReadOnly);
    const hasDefaultGuestReadOnlyChanges = defaultGuestReadOnly !== initialDefaultGuestReadOnly;

    const hasDefaultReadOnlyChanges = canManageDefaultReadOnly && (hasDefaultUserReadOnlyChanges || hasDefaultGuestReadOnlyChanges);

    const handleDefaultUserReadOnlyToggle = useCallback(() => {
        setDefaultUserReadOnly((prev) => !prev);
    }, []);

    const handleDefaultGuestReadOnlyToggle = useCallback(() => {
        setDefaultGuestReadOnly((prev) => !prev);
    }, []);

    // Shared channels section
    const initialRemotes = useSelector((state: GlobalState) => getRemotesForChannel(state, channel.id));
    const userEditedSharingRef = useRef(false);

    const [savedSharing, setSavedSharing] = useState<SharingSnapshot>(() => ({
        enabled: (initialRemotes || []).length > 0,
        remotes: copyRemotes(initialRemotes || []),
    }));
    const [sharingEnabled, setSharingEnabled] = useState(savedSharing.enabled);
    const [workspaceRemotes, setWorkspaceRemotes] = useState<WorkspaceWithStatus[]>(() => copyRemotes(savedSharing.remotes));
    const [showRemoveSharingConfirmModal, setShowRemoveSharingConfirmModal] = useState(false);

    const hasWorkspaceChanges = sharingEnabled !== savedSharing.enabled ||
        remoteIdsKey(workspaceRemotes) !== remoteIdsKey(savedSharing.remotes);

    const applySharingSnapshot = useCallback((remotes: WorkspaceWithStatus[]) => {
        const copies = remotesWithoutPendingSave(copyRemotes(remotes));
        const enabled = copies.length > 0;
        setSavedSharing({enabled, remotes: copies});
        setSharingEnabled(enabled);
        setWorkspaceRemotes(copies);
    }, []);

    const commitSharingAfterSave = useCallback((remotes: WorkspaceWithStatus[]) => {
        applySharingSnapshot(remotes);
        userEditedSharingRef.current = false;
    }, [applySharingSnapshot]);

    const handleSharingToggle = useCallback((enabled: boolean) => {
        userEditedSharingRef.current = true;
        setSharingEnabled(enabled);
    }, []);

    const handleWorkspaceRemotesChange = useCallback((update: React.SetStateAction<WorkspaceWithStatus[]>) => {
        userEditedSharingRef.current = true;
        setWorkspaceRemotes(update);
    }, []);

    const confirmModalMessages = useMemo(() => {
        const workspaceRemoteIdSet = new Set(workspaceRemotes.map((r) => r.remote_id || r.name));
        const remotesToRemove = savedSharing.remotes.filter((r) => !workspaceRemoteIdSet.has(r.remote_id || r.name));
        const channelDisplayName = channel.display_name || channel.name;
        const removeCount = remotesToRemove.length;
        const workspaceNames = remotesToRemove.map((r) => r.display_name || r.name || r.remote_id || '');
        const workspaceNamesFormatted = formatList(workspaceNames, {type: 'conjunction'});

        const removeSharingModalTitle = formatMessage(
            {
                id: 'channel_settings.remove_sharing_confirm.title',
                defaultMessage: 'Remove sharing from {count, plural, one {this connection} other {these connections}}?',
            },
            {count: removeCount},
        );

        const removeSharingModalValues = {
            count: removeCount,
            channelName: channelDisplayName,
            workspaceNames: workspaceNamesFormatted,
            b: (chunks: React.ReactNode) => <b>{chunks}</b>,
        };
        const removeSharingModalMessage = formatMessage(messages.removeSharing[channelKind], removeSharingModalValues);

        return {
            removeSharingModalTitle,
            removeSharingModalMessage,
        };
    }, [
        channel.display_name,
        channel.name,
        formatList,
        formatMessage,
        channelKind,
        savedSharing.remotes,
        workspaceRemotes,
    ]);

    useEffect(() => {
        if (canManageSharedChannels) {
            dispatch(fetchChannelRemotes(channel.id, true));
        }
    }, [canManageSharedChannels, channel.id, dispatch]);

    useDidUpdate(() => {
        if (!canManageSharedChannels || userEditedSharingRef.current) {
            return;
        }

        const fromServer = (initialRemotes || []).map((r) => ({...r}));
        applySharingSnapshot(fromServer);
    }, [applySharingSnapshot, canManageSharedChannels, initialRemotes]);

    const handleCancelRemoveSharing = useCallback(() => {
        setShowRemoveSharingConfirmModal(false);
    }, []);

    // Common
    const hasUnsavedChanges = hasBannerChanges ||
        hasAutoTranslationChanges ||
        hasClassificationChanges ||
        (canManageJoinLeaveMessages && hasJoinLeaveMessagesChanges) ||
        hasDefaultReadOnlyChanges ||
        (canManageSharedChannels && hasWorkspaceChanges);

    useEffect(() => {
        if (hasUnsavedChanges) {
            return;
        }

        setClassificationEnabled(classificationBanner.hasClassification);
        setSelectedClassificationId(classificationBanner.classificationId || '');

        // Mirror the classification text/color into the local banner_info form
        // state so the user can edit text while a classification is active —
        // but never flip banner_info.enabled. The classification banner renders
        // off the property value (see channel_banner.tsx); leaving banner_info
        // disabled means deleting the property value makes the banner disappear
        // without dragging stale text/color into the manual banner slot.
        //
        // Skipped once channel attributes own the banner: there the mirrored text is
        // rendered output, not a template, so seeding it would open the form dirty
        // and turn the next inserted token into a duplicate of the value.
        if (!channelAttributesEnabled && classificationBanner.hasClassification && classificationBanner.classificationBanner) {
            setUpdatedChannelBanner((prev) => ({
                ...prev,
                text: classificationBanner.classificationBanner?.text ?? prev.text,
                background_color: classificationBanner.classificationBanner?.background_color || prev.background_color || DEFAULT_CHANNEL_BANNER.background_color,
            }));
        }
    }, [
        channelAttributesEnabled,
        classificationBanner.hasClassification,
        classificationBanner.classificationId,
        classificationBanner.classificationBanner,
        hasUnsavedChanges,
    ]);

    useEffect(() => {
        setRequireConfirm(hasUnsavedChanges);
        setAreThereUnsavedChanges?.(hasUnsavedChanges);
        if (hasUnsavedChanges) {
            setSaveChangesPanelState((current) => (current === 'saved' ? undefined : current));
        }
    }, [hasUnsavedChanges, setAreThereUnsavedChanges]);

    const handleServerError = useCallback((err: ServerError) => {
        const errorMsg = err.message || formatMessage({id: 'channel_settings.unknown_error', defaultMessage: 'Something went wrong.'});
        setFormError(errorMsg);
    }, [formatMessage]);

    const handleSave = useCallback(async (): Promise<boolean> => {
        if (!channel) {
            return false;
        }

        // Raised here rather than the moment the text goes empty: switching the
        // banner on is the start of authoring it, and an error that lands before
        // the author has had a chance to type is just noise. Channel.IsValid
        // would reject this payload with a 400, so this is also the last gate.
        // A template of unset tokens is not empty -- it is the banner waiting
        // for a value.
        // Validated against what will be stored: with attributes on, the banner can
        // read as on through an attribute while banner_info.enabled is still false.
        const bannerEnabledOnSave = channelAttributesEnabled ? bannerSectionOn : updatedChannelBanner.enabled;
        const bannerText = updatedChannelBanner.text ?? '';
        const bannerTextInvalid = channelAttributesEnabled ? isBlankTemplate(bannerText) : !bannerText.trim();
        if (bannerEnabledOnSave && bannerTextInvalid) {
            // Naming the toggle as the way out is only honest while it can be reached.
            const canTurnBannerOff = channelAttributesEnabled && !bannerLockedByClassification && !bannerRequiredByAttribute;
            setFormError(canTurnBannerOff ? formatMessage(messages.bannerTextEmpty[channelKind]) : formatMessage({
                id: 'channel_settings.error_banner_text_required',
                defaultMessage: 'Banner text is required',
            }));
            return false;
        }

        if (bannerEnabledOnSave && !updatedChannelBanner.background_color?.trim()) {
            setFormError(formatMessage({
                id: 'channel_settings.error_banner_color_required',
                defaultMessage: 'Banner color is required',
            }));
            return false;
        }

        const updated: Partial<Channel> = {};

        if (hasBannerChanges) {
            updated.banner_info = {
                ...(updatedChannelBanner.attribute_banner_disabled !== undefined && {attribute_banner_disabled: updatedChannelBanner.attribute_banner_disabled}),
                text: updatedChannelBanner.text?.trim() || '',
                background_color: updatedChannelBanner.background_color?.trim() || '',
                enabled: bannerEnabledOnSave,
            };
        }

        if (isChannelAutotranslated !== initialIsChannelAutotranslated) {
            updated.autotranslation = isChannelAutotranslated;
        }

        if (canManageClassification && hasClassificationChanges && classificationEnabled && selectedClassificationId) {
            updated.banner_info = {
                text: updatedChannelBanner.text?.trim() || '',
                background_color: updatedChannelBanner.background_color?.trim() || '',
                enabled: updatedChannelBanner.enabled,
                ...(updatedChannelBanner.attribute_banner_disabled !== undefined && {attribute_banner_disabled: updatedChannelBanner.attribute_banner_disabled}),
            };
        }

        if (canManageJoinLeaveMessages && hasJoinLeaveMessagesChanges) {
            updated.disable_join_leave_messages = disableJoinLeaveMessages;
        }

        if (canManageDefaultReadOnly && hasDefaultUserReadOnlyChanges) {
            updated.default_user_read_only = defaultUserReadOnly;
        }

        if (canManageDefaultReadOnly && hasDefaultGuestReadOnlyChanges) {
            updated.default_guest_read_only = defaultGuestReadOnly;
        }

        if (hasAutoTranslationChanges || hasBannerChanges || (canManageClassification && hasClassificationChanges && classificationEnabled && selectedClassificationId) || (canManageJoinLeaveMessages && hasJoinLeaveMessagesChanges) || hasDefaultReadOnlyChanges) {
            const {error} = await dispatch(patchChannel(channel.id, updated));
            if (error) {
                handleServerError(error as ServerError);
                return false;
            }

            if (canManageJoinLeaveMessages && hasJoinLeaveMessagesChanges) {
                await dispatch(resetReloadPostsInChannel(channel.id));
            }
        }

        // Gated on the section rendering: classificationEnabled is seeded before the
        // values load, so a modal saved quickly reads as the user turning it off.
        // Without this, saving an unrelated setting clears the classification.
        if (canManageClassification && hasClassificationChanges && classification.channelField) {
            if (classificationEnabled && selectedClassificationId) {
                try {
                    const values = await Client4.patchPropertyValues(
                        ACCESS_CONTROL_PROPERTY_GROUP,
                        CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
                        channel.id,
                        [{field_id: classification.channelField.id, value: selectedClassificationId}],
                    );
                    dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values}});
                } catch (err) {
                    handleServerError(err as ServerError);
                    return false;
                }
            } else if (!classificationEnabled && initialClassificationState.enabled) {
                try {
                    await Client4.patchPropertyValues(
                        ACCESS_CONTROL_PROPERTY_GROUP,
                        CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
                        channel.id,
                        [{field_id: classification.channelField.id, value: null}],
                    );
                    dispatch({type: PropertyTypes.PROPERTY_VALUE_DELETED, data: {targetId: channel.id, fieldId: classification.channelField.id}});
                } catch (err) {
                    handleServerError(err as ServerError);
                    return false;
                }
            }
        }

        if (canManageSharedChannels && hasWorkspaceChanges) {
            const savedIds = new Set(savedSharing.remotes.map((r) => r.remote_id || r.name));
            const currentIds = new Set(workspaceRemotes.map((r) => r.remote_id || r.name));

            const toAdd = workspaceRemotes.filter((w) => w.pendingSave).map((w) => w.remote_id || w.name);
            const toRemove = Array.from(savedIds).filter((id) => !currentIds.has(id));

            let errorCount = 0;
            let lastError: ServerError | undefined;

            for (const remoteId of toAdd) {
                try {
                    // eslint-disable-next-line no-await-in-loop
                    await Client4.sharedChannelRemoteInvite(remoteId, channel.id);
                } catch (err) {
                    lastError = err;
                    errorCount++;
                }
            }
            for (const remoteId of toRemove) {
                try {
                    // eslint-disable-next-line no-await-in-loop
                    await Client4.sharedChannelRemoteUninvite(remoteId, channel.id);
                } catch (err) {
                    lastError = err;
                    errorCount++;
                }
            }
            const fetchResult = await dispatch(fetchChannelRemotes(channel.id, true));

            if (errorCount === 1) {
                handleServerError(lastError as ServerError);
            }
            if (errorCount > 1) {
                setFormError(formatMessage(messages.sharingErrors[channelKind]));
            }

            if (errorCount === 0) {
                const refreshedRemotes = (fetchResult as {data?: WorkspaceWithStatus[]})?.data ?? workspaceRemotes;
                commitSharingAfterSave(refreshedRemotes);
            }

            return errorCount === 0;
        }

        return true;
    }, [
        canManageClassification,
        canManageSharedChannels,
        canManageJoinLeaveMessages,
        canManageDefaultReadOnly,
        bannerLockedByClassification,
        bannerRequiredByAttribute,
        bannerSectionOn,
        channel,
        channelAttributesEnabled,
        classification.channelField,
        classificationEnabled,
        dispatch,
        formatMessage,
        channelKind,
        handleServerError,
        hasAutoTranslationChanges,
        hasBannerChanges,
        hasClassificationChanges,
        hasJoinLeaveMessagesChanges,
        hasDefaultUserReadOnlyChanges,
        hasDefaultGuestReadOnlyChanges,
        hasDefaultReadOnlyChanges,
        hasWorkspaceChanges,
        initialBannerInfo,
        initialClassificationState.enabled,
        initialIsChannelAutotranslated,
        isChannelAutotranslated,
        disableJoinLeaveMessages,
        defaultUserReadOnly,
        defaultGuestReadOnly,
        selectedClassificationId,
        savedSharing,
        updatedChannelBanner,
        workspaceRemotes,
        commitSharingAfterSave,
    ]);

    // A ref, not the isSaving state, gates re-entry: two clicks in the same tick
    // both read state before either re-render lands, so the state alone would not
    // block the second click.
    const isSavingRef = useRef(false);

    const performSave = useCallback(async () => {
        if (isSavingRef.current) {
            return;
        }
        isSavingRef.current = true;
        setIsSaving(true);
        try {
            const savedBannerEnabled = hasBannerChanges && channelAttributesEnabled ? bannerSectionOn : undefined;
            const success = await handleSave();
            if (!success) {
                setSaveChangesPanelState('error');
                return;
            }

            // Update local state with trimmed values after successful save. With
            // attributes on, enabled is synced to what was stored: the section can
            // read as on through the attribute alone, and once the stored banner
            // stops being attribute-driven it would fall back to a stale false.
            setUpdatedChannelBanner((prev) => ({
                ...prev,
                text: prev.text?.trim() || '',
                background_color: prev.background_color?.trim() || '',
                enabled: savedBannerEnabled ?? prev.enabled,
            }));

            resetFormErrors();
            setSaveChangesPanelState('saved');
        } finally {
            isSavingRef.current = false;
            setIsSaving(false);
        }
    }, [bannerSectionOn, channelAttributesEnabled, handleSave, hasBannerChanges, resetFormErrors]);

    const handleSaveChanges = useCallback(async () => {
        if (canManageSharedChannels && hasWorkspaceChanges) {
            const currentIds = new Set(workspaceRemotes.map((r) => r.remote_id || r.name));
            const remotesToRemove = savedSharing.remotes.filter(
                (r) => !currentIds.has(r.remote_id || r.name),
            );

            if (remotesToRemove.length > 0) {
                setShowRemoveSharingConfirmModal(true);
                return;
            }
        }

        await performSave();
    }, [canManageSharedChannels, hasWorkspaceChanges, performSave, savedSharing.remotes, workspaceRemotes]);

    const handleConfirmRemoveSharing = useCallback(async () => {
        setShowRemoveSharingConfirmModal(false);
        await performSave();
    }, [performSave]);

    const handleCancel = useCallback(() => {
        setRequireConfirm(false);
        setSaveChangesPanelState(undefined);
        setShowBannerTextPreview(false);

        setUpdatedChannelBanner(initialBannerInfo);
        setBannerToggleTouched(false);
        setIsChannelAutotranslated(initialIsChannelAutotranslated);
        setDisableJoinLeaveMessages(initialDisableJoinLeaveMessages);
        setDefaultUserReadOnly(initialDefaultUserReadOnly);
        setDefaultGuestReadOnly(initialDefaultGuestReadOnly);
        setFormError('');
        setSaveChangesPanelState(undefined);
        setCharacterLimitExceeded(false);

        setClassificationEnabled(initialClassificationState.enabled);
        setSelectedClassificationId(initialClassificationState.classificationId);

        if (canManageSharedChannels) {
            setSharingEnabled(savedSharing.enabled);
            setWorkspaceRemotes(copyRemotes(savedSharing.remotes));
            userEditedSharingRef.current = false;
        }
    }, [canManageSharedChannels, initialBannerInfo, initialClassificationState, initialDefaultGuestReadOnly, initialDefaultUserReadOnly, initialDisableJoinLeaveMessages, initialIsChannelAutotranslated, savedSharing]);

    const handleClose = useCallback(() => {
        setSaveChangesPanelState(undefined);
        setRequireConfirm(false);
    }, []);

    const classificationFormInvalid = canManageClassification && classificationEnabled && !selectedClassificationId;
    const hasErrors = Boolean(formError) ||
        characterLimitExceeded ||
        classificationFormInvalid ||
        showTabSwitchError;

    return (
        <div
            className={`ChannelSettingsModal__configurationTab${showSaveChangesPanel ? ' ChannelSettingsModal__configurationTab--with-save-panel' : ''}`}
            data-testid='channel-settings-configuration-tab'
        >
            {isReadOnly && <ChannelSettingsReadOnlyNotice/>}
            {canManageSharedChannels && (
                <>
                    <ConfirmModal
                        id='removeSharingConfirmModal'
                        show={showRemoveSharingConfirmModal}
                        title={confirmModalMessages.removeSharingModalTitle}
                        message={confirmModalMessages.removeSharingModalMessage}
                        confirmButtonText={formatMessage({
                            id: 'channel_settings.remove_sharing_confirm.confirm',
                            defaultMessage: 'Yes, unshare',
                        })}
                        cancelButtonText={formatMessage({
                            id: 'channel_settings.remove_sharing_confirm.cancel',
                            defaultMessage: 'Cancel',
                        })}
                        onConfirm={handleConfirmRemoveSharing}
                        onCancel={handleCancelRemoveSharing}
                        isStacked={true}
                    />
                    <ShareChannelWithWorkspaces
                        remotes={workspaceRemotes}
                        initialRemotes={savedSharing.remotes}
                        onRemotesChange={handleWorkspaceRemotesChange}
                        enabled={sharingEnabled}
                        onToggle={handleSharingToggle}
                        disabled={isReadOnly}
                        channelKind={channelKind}
                    />
                </>
            )}

            {canManageSharedChannels && (canManageClassification || canManageBanner) && (
                <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
            )}

            {canManageClassification && (
                <>
                    <Switch
                        id='channelClassificationToggle'
                        size='medium'
                        checked={classificationEnabled}
                        disabled={isReadOnly}
                        onChange={handleClassificationToggle}
                        data-testid='channelClassificationToggle-button'
                        tabIndex={0}
                        semiBold={true}
                        secondaryLabel={formatMessage(messages.classificationDescription[channelKind])}
                    >
                        <FormattedMessage
                            id='channel_settings.classification.title'
                            defaultMessage='Classification'
                        />
                    </Switch>

                    {classificationEnabled && (
                        <div className='channel_banner_section_body'>
                            {!clearanceEnabled && !clearanceResolving && (
                                <SectionNotice
                                    type='warning'
                                    icon={<Icon glyph={<InformationOutlineIcon/>}/>}
                                    title={
                                        <FormattedMessage
                                            id='admin.classification_markings.notice.title'
                                            defaultMessage='Classification markings are informational only'
                                        />
                                    }
                                    description={formatMessage({id: 'admin.classification_markings.notice.body', defaultMessage: 'Markings are not tied to access control decisions at this time and are for display purposes only.'})}
                                />
                            )}

                            <div className='setting_section'>
                                <span className='setting_title'>
                                    <FormattedMessage
                                        id='channel_settings.classification.level_label'
                                        defaultMessage='Classification level'
                                    />
                                </span>
                                <div className='setting_body'>
                                    <DropdownInput
                                        name='channelClassificationLevel'
                                        testId='channelClassificationLevel'
                                        options={classificationOptions}
                                        value={selectedClassificationOption}
                                        onChange={handleClassificationLevelChange}
                                        isClearable={false}
                                        required={true}
                                        styles={classificationPresetDropdownStyles}
                                        formatOptionLabel={formatClassificationOptionLabel}
                                        menuPortalTarget={document.body}
                                    />
                                </div>
                            </div>
                        </div>
                    )}
                </>
            )}

            {canManageClassification && canManageBanner && (
                <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
            )}

            {canManageBanner && (
                <>
                    <Switch
                        id='channelBannerToggle'
                        size='medium'
                        checked={bannerSectionOn}
                        disabled={isReadOnly || bannerLockedByClassification || bannerRequiredByAttribute}
                        onChange={handleBannerToggle}
                        data-testid='channelBannerToggle-button'
                        tabIndex={0}
                        semiBold={true}
                        secondaryLabel={bannerSubHeading}
                    >
                        {bannerHeading}
                    </Switch>

                    {
                        bannerSectionOn &&
                        <div className='channel_banner_section_body'>
                            {/*Banner text section*/}
                            <div className='setting_section'>
                                <span
                                    className='setting_title'
                                    aria-label={bannerTextSettingTitle}
                                >
                                    {bannerTextSettingTitle}
                                </span>

                                <div className='setting_body'>
                                    {channelAttributesEnabled ? (
                                        <>
                                            <BannerTextEditor
                                                value={updatedChannelBanner.text ?? ''}
                                                attributes={resolvedAttributes}
                                                onChange={handleBannerTextChange}
                                                disabled={isReadOnly || bannerLockedByClassification}
                                                hasError={characterLimitExceeded}
                                                maxLength={CHANNEL_BANNER_MAX_CHARACTER_LIMIT}
                                                channelKind={channelKind}
                                            />
                                            <p className='setting_help'>
                                                <FormattedMessage {...messages.bannerTextHelp[channelKind]}/>
                                            </p>
                                        </>
                                    ) : (
                                        <AdvancedTextbox
                                            id='channel_banner_banner_text_textbox'
                                            value={updatedChannelBanner.text!}
                                            channelId={channel.id}
                                            onKeyPress={() => {}}
                                            showCharacterCount={true}
                                            useChannelMentions={false}
                                            onChange={(e) => handleBannerTextChange(e.target.value)}
                                            preview={showBannerTextPreview}
                                            togglePreview={toggleBannerTextPreview}
                                            hasError={characterLimitExceeded}
                                            createMessage={bannerTextPlaceholder}
                                            maxLength={CHANNEL_BANNER_MAX_CHARACTER_LIMIT}
                                            minLength={CHANNEL_BANNER_MIN_CHARACTER_LIMIT}
                                            readOnly={isReadOnly}
                                        />
                                    )}
                                </div>
                            </div>

                            {/*Banner background color section*/}
                            <div className='setting_section'>
                                <span
                                    className='setting_title'
                                    aria-label={bannerColorSettingTitle}
                                >
                                    {bannerColorSettingTitle}
                                </span>

                                <div className='setting_body'>
                                    <ColorInput
                                        id='channel_banner_banner_background_color_picker'
                                        onChange={handleBannerColorChange}
                                        value={previewBackgroundColor ?? ''}
                                        isDisabled={isReadOnly || bannerLockedByClassification || bannerColorLockedByClassification || bannerWillNotDisplay}
                                    />
                                </div>
                            </div>

                            {channelAttributesEnabled && (
                                <div className='setting_section'>
                                    <span
                                        className='setting_title'
                                        aria-label={bannerPreviewSettingTitle}
                                    >
                                        {bannerPreviewSettingTitle}
                                    </span>

                                    <div className='setting_body'>
                                        {/* ?? not ||: an emptied editor is a deliberate '', and falling back
                                            to the saved banner there would preview something the author has
                                            just deleted. */}
                                        <BannerPreview
                                            template={updatedChannelBanner.text ?? classificationBanner.bannerText ?? ''}
                                            attributes={resolvedAttributes}
                                            backgroundColor={previewBackgroundColor}
                                        />
                                    </div>
                                </div>
                            )}
                        </div>
                    }
                </>
            )}

            {(canManageSharedChannels || canManageClassification || canManageBanner) && canManageJoinLeaveMessages && (
                <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
            )}

            {canManageJoinLeaveMessages && (
                <Switch
                    id='channelJoinLeaveMessagesToggle'
                    size='medium'
                    checked={!disableJoinLeaveMessages}
                    disabled={isReadOnly}
                    onChange={handleJoinLeaveMessagesToggle}
                    data-testid='channelJoinLeaveMessagesToggle-button'
                    tabIndex={0}
                    semiBold={true}
                    secondaryLabel={joinLeaveMessagesSubHeading}
                >
                    {joinLeaveMessagesHeading}
                </Switch>
            )}

            {(canManageSharedChannels || canManageClassification || canManageBanner || canManageJoinLeaveMessages) && canManageDefaultReadOnly && (
                <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
            )}

            {canManageDefaultReadOnly && (
                <>
                    <Switch
                        id='channelDefaultUserReadOnlyToggle'
                        size='medium'
                        checked={defaultUserReadOnly}
                        disabled={isReadOnly}
                        onChange={handleDefaultUserReadOnlyToggle}
                        data-testid='channelDefaultUserReadOnlyToggle-button'
                        tabIndex={0}
                        semiBold={true}
                        secondaryLabel={defaultUserReadOnlySubHeading}
                    >
                        {defaultUserReadOnlyHeading}
                    </Switch>
                    <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
                    <Switch
                        id='channelDefaultGuestReadOnlyToggle'
                        size='medium'
                        checked={defaultGuestReadOnly}
                        disabled={isReadOnly}
                        onChange={handleDefaultGuestReadOnlyToggle}
                        data-testid='channelDefaultGuestReadOnlyToggle-button'
                        tabIndex={0}
                        semiBold={true}
                        secondaryLabel={defaultGuestReadOnlySubHeading}
                    >
                        {defaultGuestReadOnlyHeading}
                    </Switch>
                </>
            )}

            {(canManageSharedChannels || canManageClassification || canManageBanner || canManageJoinLeaveMessages || canManageDefaultReadOnly) && canManageChannelTranslation && (
                <div className='ChannelSettingsModal__configurationTab__configurationDivider'/>
            )}

            {canManageChannelTranslation && (
                <Switch
                    id='channelTranslationToggle'
                    size='medium'
                    checked={isChannelAutotranslated}
                    disabled={isReadOnly}
                    onChange={handleAutoTranslationToggle}
                    data-testid='channelTranslationToggle-button'
                    tabIndex={0}
                    semiBold={true}
                    secondaryLabel={autoTranslationSubHeading}
                >
                    {autoTranslationHeading}
                </Switch>
            )}

            {showSaveChangesPanel && (
                <SaveChangesPanel
                    handleSubmit={handleSaveChanges}
                    handleCancel={handleCancel}
                    handleClose={handleClose}
                    tabChangeError={hasErrors}
                    state={hasErrors ? 'error' : saveChangesPanelState}
                    saving={isSaving}
                    customErrorMessage={formError}
                    cancelButtonText={formatMessage({
                        id: 'channel_settings.save_changes_panel.reset',
                        defaultMessage: 'Reset',
                    })}
                />
            )}
        </div>
    );
}

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const messages = {
    bannerHeading: {
        channel: defineMessage({
            id: 'channel_banner.label.name',
            defaultMessage: 'Channel Banner',
        }),
        board: defineMessage({
            id: 'channel_banner.label.name.board',
            defaultMessage: 'Board Banner',
        }),
    },
    bannerSubHeading: {
        channel: defineMessage({
            id: 'channel_banner.label.subtext',
            defaultMessage: 'When enabled, a customized banner will display at the top of the channel.',
        }),
        board: defineMessage({
            id: 'channel_banner.label.subtext.board',
            defaultMessage: 'When enabled, a customized banner will display at the top of the board.',
        }),
    },
    bannerTextHelp: {
        channel: defineMessage({
            id: 'channel_banner.banner_text.help',
            defaultMessage: 'Any single- or double-character symbols between attributes (such as · . / ?) will be removed if those attribute values are not set. Empty attributes will not appear in the banner or elsewhere in the channel. The banner is hidden if there is no text available.',
        }),
        board: defineMessage({
            id: 'channel_banner.banner_text.help.board',
            defaultMessage: 'Any single- or double-character symbols between attributes (such as · . / ?) will be removed if those attribute values are not set. Empty attributes will not appear in the banner or elsewhere in the board. The banner is hidden if there is no text available.',
        }),
    },
    bannerTextRequired: {
        channel: defineMessage({
            id: 'channel_settings.save_changes_panel.banner_text.required_error',
            defaultMessage: 'Channel banner text cannot be empty when enabled',
        }),
        board: defineMessage({
            id: 'channel_settings.save_changes_panel.banner_text.required_error.board',
            defaultMessage: 'Board banner text cannot be empty when enabled',
        }),
    },
    bannerTextEmpty: {
        channel: defineMessage({
            id: 'channel_settings.save_changes_panel.banner_text.empty_error',
            defaultMessage: 'Add banner text, or turn off the channel banner.',
        }),
        board: defineMessage({
            id: 'channel_settings.save_changes_panel.banner_text.empty_error.board',
            defaultMessage: 'Add banner text, or turn off the board banner.',
        }),
    },
    autoTranslationSubHeading: {
        channel: defineMessage({
            id: 'channel_translation.label.subtext',
            defaultMessage: "When enabled, messages in this channel will be translated to members' own languages. Members can opt-out of this from the channel menu to view the original message instead.",
        }),
        board: defineMessage({
            id: 'channel_translation.label.subtext.board',
            defaultMessage: "When enabled, messages in this board will be translated to members' own languages. Members can opt-out of this from the board menu to view the original message instead.",
        }),
    },
    joinLeaveMessagesSubHeading: {
        channel: defineMessage({
            id: 'channel_settings.join_leave_messages.label.subtext',
            defaultMessage: 'When enabled, join and leave system messages are shown in this channel for all users. When disabled, they are hidden regardless of account-wide Advanced settings. Stored messages reappear if you turn this back on.',
        }),
        board: defineMessage({
            id: 'channel_settings.join_leave_messages.label.subtext.board',
            defaultMessage: 'When enabled, join and leave system messages are shown in this board for all users. When disabled, they are hidden regardless of account-wide Advanced settings. Stored messages reappear if you turn this back on.',
        }),
    },
    removeSharing: {
        channel: defineMessage({
            id: 'channel_settings.remove_sharing_confirm.message',
            defaultMessage: 'This will unshare the channel <b>{channelName}</b> with the <b>{workspaceNames}</b> connected {count, plural, one {workspace} other {workspaces}}. Are you sure you want to unshare?',
        }),
        board: defineMessage({
            id: 'channel_settings.remove_sharing_confirm.message.board',
            defaultMessage: 'This will unshare the board <b>{channelName}</b> with the <b>{workspaceNames}</b> connected {count, plural, one {workspace} other {workspaces}}. Are you sure you want to unshare?',
        }),
    },
    sharingErrors: {
        channel: defineMessage({
            id: 'channel_settings.sharing_errors',
            defaultMessage: 'There have been errors while sharing the channel with some workspaces. Please try again.',
        }),
        board: defineMessage({
            id: 'channel_settings.sharing_errors.board',
            defaultMessage: 'There have been errors while sharing the board with some workspaces. Please try again.',
        }),
    },
    classificationDescription: {
        channel: defineMessage({
            id: 'channel_settings.classification.description',
            defaultMessage: 'When enabled, a classification level can be set for the channel with configurable indicators.',
        }),
        board: defineMessage({
            id: 'channel_settings.classification.description.board',
            defaultMessage: 'When enabled, a classification level can be set for the board with configurable indicators.',
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

export default ChannelSettingsConfigurationTab;
