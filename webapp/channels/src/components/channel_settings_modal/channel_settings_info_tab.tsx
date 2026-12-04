// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState, useEffect, useMemo, useRef} from 'react';
import {defineMessage, defineMessages, useIntl} from 'react-intl';
import {shallowEqual, useDispatch, useSelector} from 'react-redux';

import {Select} from '@mattermost/compass-ui/components/select';
import {Switch} from '@mattermost/compass-ui/components/switch';
import type {Channel, ChannelPropertyValuePatchItems, ChannelType} from '@mattermost/types/channels';
import type {ServerError} from '@mattermost/types/errors';

import {patchChannel, updateChannelPrivacy} from 'mattermost-redux/actions/channels';
import {General} from 'mattermost-redux/constants';
import Permissions from 'mattermost-redux/constants/permissions';
import {areManagedCategoriesEnabled, getChannelManagedCategoryName, isChannelCategorySortingEnabled, makeGetSidebarCategoryNamesForTeam} from 'mattermost-redux/selectors/entities/channel_categories';
import {isChannelAttributesRequiredEnabled, isDiscoverableChannelsEnabled, isSpacesEnabled} from 'mattermost-redux/selectors/entities/general';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getSpacesForCurrentTeam} from 'mattermost-redux/selectors/entities/spaces';

import ConvertConfirmModal from 'components/admin_console/team_channel_settings/convert_confirm_modal';
import CategorySelector from 'components/category_selector/category_selector';
import ChannelInfoAttributes from 'components/channel_attributes/channel_info_attributes';
import type {ChannelInfoAttributesHandle} from 'components/channel_attributes/channel_info_attributes';
import ChannelNameFormField from 'components/channel_name_form_field/channel_name_form_field';
import type {TextboxElement} from 'components/textbox';
import AdvancedTextbox from 'components/widgets/advanced_textbox/advanced_textbox';
import SaveChangesPanel, {type SaveChangesPanelState} from 'components/widgets/modals/components/save_changes_panel';
import PublicPrivateSelector from 'components/widgets/public-private-selector/public-private-selector';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import {channelKindMessages} from 'utils/channel_kind_messages';
import {isMembershipPolicyEnforced} from 'utils/channel_utils';
import Constants from 'utils/constants';

import type {GlobalState} from 'types/store';

import ChannelSettingsReadOnlyNotice from './channel_settings_read_only_notice';

type ChannelSettingsInfoTabProps = {
    channel: Channel;
    onCancel?: () => void;
    setAreThereUnsavedChanges?: (unsaved: boolean) => void;
    showTabSwitchError?: boolean;

    // Only drives the explanatory banner. Every field below already reads the
    // channel-management-aware permission selectors, so a denial disables them on its own.
    isReadOnly?: boolean;
};

// The form seeds each field from the raw channel record and trims only when
// building the save payload, so change detection compares the raw values. That
// keeps an untouched channel clean on open (local value equals the stored one)
// while still letting a user save the removal of stored leading/trailing
// whitespace.
function hasTextChanged(value: string, savedValue?: string): boolean {
    return value !== (savedValue ?? '');
}

// The Select does not list an option whose value is empty, so "None" has a value of its own.
const NO_SPACE_VALUE = '__none__';

function ChannelSettingsInfoTab({
    channel,
    onCancel,
    setAreThereUnsavedChanges,
    showTabSwitchError,
    isReadOnly = false,
}: ChannelSettingsInfoTabProps) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const channelKind = useChannelKind(channel);

    const getSidebarCategoryNamesForTeam = useRef(makeGetSidebarCategoryNamesForTeam());

    const [shouldShowPreviewPurpose, setShouldShowPreviewPurpose] = useState(false);
    const [shouldShowPreviewHeader, setShouldShowPreviewHeader] = useState(false);

    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;
    const isDirect = channel.type === Constants.DM_CHANNEL;
    const isGroup = channel.type === Constants.GM_CHANNEL;
    const isDMorGroupChannel = isDirect || isGroup;

    // Permissions for transforming channel type
    const canConvertToPrivate = useSelector((state: GlobalState) => {
        if (isDMorGroupChannel) {
            // Group channels can be converted to private,
            // but that is handled in a different flow.
            return false;
        }
        return haveIChannelPermission(state, channel.team_id, channel.id, Permissions.CONVERT_PUBLIC_CHANNEL_TO_PRIVATE);
    });

    const canConvertToPublic = useSelector((state: GlobalState) => {
        if (isDMorGroupChannel) {
            return false;
        }
        return haveIChannelPermission(state, channel.team_id, channel.id, Permissions.CONVERT_PRIVATE_CHANNEL_TO_PUBLIC);
    });

    // Discoverable Private Channels — gated by FeatureFlagDiscoverableChannels
    // server flag AND the per-channel manage_private_channel_discoverability
    // permission. We surface the toggle as read-only when the FF is on but
    // the user lacks permission, and hide it entirely when the FF is off
    // (otherwise it would expose the existence of a feature the server
    // refuses to honor).
    const discoverableFeatureEnabled = useSelector(isDiscoverableChannelsEnabled);
    const requiredAttributesEnforced = useSelector(isChannelAttributesRequiredEnabled);
    const canManageDiscoverability = useSelector((state: GlobalState) => {
        if (isDMorGroupChannel) {
            return false;
        }
        return haveIChannelPermission(state, channel.team_id, channel.id, Permissions.MANAGE_PRIVATE_CHANNEL_DISCOVERABILITY);
    });

    // Permissions for managing channel (name, header, purpose)
    const channelPropertiesPermission = isPrivate ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES;
    const canManageChannelProperties = useSelector((state: GlobalState) => {
        if (isDMorGroupChannel) {
            return true;
        }
        return haveIChannelPermission(state, channel.team_id, channel.id, channelPropertiesPermission);
    });
    const canManageChannelRoles = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, Permissions.MANAGE_CHANNEL_ROLES));

    const spacesEnabled = useSelector(isSpacesEnabled);
    const teamSpaces = useSelector(getSpacesForCurrentTeam);
    const manageableSpaceIds = useSelector((state: GlobalState) => {
        return teamSpaces.
            filter((space) => haveIChannelPermission(state, space.team_id, space.id, space.type === Constants.PRIVATE_CHANNEL ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES)).
            map((space) => space.id);
    }, shallowEqual);

    const showDefaultCategorySelector = useSelector(isChannelCategorySortingEnabled);
    const showDefaultCategoryField = showDefaultCategorySelector && !isDMorGroupChannel;

    const enableManagedCategories = useSelector(areManagedCategoriesEnabled);
    const showManagedCategoryField = enableManagedCategories && !isDMorGroupChannel;

    const currentManagedCategoryName = useSelector((state: GlobalState) => getChannelManagedCategoryName(state, channel.id));

    // Must stay aligned with the server gates (`setChannelMembers`, guest
    // invite, `ChannelAccessControlled`). Read the membership action key
    // specifically — a permission-only policy (e.g. file upload restriction)
    // does not constrain the channel type, so the privacy toggle must stay
    // enabled in that case.
    const channelTypeLockedByMembershipPolicy = isMembershipPolicyEnforced(channel);
    const channelTypeLockTooltip = channelTypeLockedByMembershipPolicy ? formatMessage(messages.typeLocked[channelKind]) : undefined;

    const [defaultCategoryName, setDefaultCategoryName] = useState<string | undefined>(channel.default_category_name);
    const [serverDefaultCategoryName, setServerDefaultCategoryName] = useState<string | undefined>(channel.default_category_name);

    const [managedCategoryName, setManagedCategoryName] = useState(currentManagedCategoryName);
    const [serverManagedCategoryName, setServerManagedCategoryName] = useState(currentManagedCategoryName);

    useEffect(() => {
        setDefaultCategoryName(channel.default_category_name);
        setServerDefaultCategoryName(channel.default_category_name);
    }, [channel.id, channel.default_category_name]);

    useEffect(() => {
        setManagedCategoryName(currentManagedCategoryName);
        setServerManagedCategoryName(currentManagedCategoryName);
    }, [currentManagedCategoryName]);

    // Constants
    const HEADER_MAX_LENGTH = 1024;

    // Internal state variables
    const [internalUrlError, setUrlError] = useState('');
    const [channelNameError, setChannelNameError] = useState('');
    const [characterLimitExceeded, setCharacterLimitExceeded] = useState(false);
    const [showConvertConfirmModal, setShowConvertConfirmModal] = useState(false);
    const [convertPendingValues, setConvertPendingValues] = useState<Record<string, string | string[] | null>>();

    // Removed switchingTabsWithUnsaved state as we now use the showTabSwitchError prop directly

    // The fields we allow editing
    const [displayName, setDisplayName] = useState(channel?.display_name ?? '');
    const [channelUrl, setChannelURL] = useState(channel?.name ?? '');
    const [channelPurpose, setChannelPurpose] = useState(channel.purpose ?? '');
    const [channelHeader, setChannelHeader] = useState(channel?.header ?? '');
    const [channelType, setChannelType] = useState<ChannelType>(channel?.type as ChannelType ?? Constants.OPEN_CHANNEL as ChannelType);
    const [discoverable, setDiscoverable] = useState<boolean>(channel?.discoverable ?? false);
    const [spaceId, setSpaceId] = useState(channel.space_id ?? '');

    // The space the channel was in when it was loaded or last saved. Edits and the patch are measured against
    // this, so saving something else never rewrites a space assignment someone else made in the meantime.
    const [baselineSpaceId, setBaselineSpaceId] = useState(channel.space_id ?? '');
    const liveSpaceId = channel.space_id ?? '';
    const [seenLiveSpaceId, setSeenLiveSpaceId] = useState(liveSpaceId);
    if (seenLiveSpaceId !== liveSpaceId) {
        setSeenLiveSpaceId(liveSpaceId);

        // Follow the channel unless the person has already picked another space.
        if (spaceId === baselineSpaceId) {
            setSpaceId(liveSpaceId);
            setBaselineSpaceId(liveSpaceId);
        }
    }

    // Spaces the person can add this to, plus the one it is in now, so that the current value always has a label.
    const spaceOptions = useMemo(() => {
        const manageable = new Set(manageableSpaceIds);
        return teamSpaces.filter((space) => manageable.has(space.id) || space.id === channel.space_id).
            map((space) => ({value: space.id, label: space.display_name}));
    }, [teamSpaces, manageableSpaceIds, channel.space_id]);

    const showSpaceField = spacesEnabled &&
        channelKind !== 'space' &&
        !isDMorGroupChannel &&
        (spaceOptions.length > 0 || Boolean(channel.space_id));

    // Render condition: feature flag on, the in-progress type selection is
    // private (gating on channelType rather than channel.type so the toggle
    // appears immediately during a Public->Private conversion, matching the
    // New Channel modal), and the channel is not archived or shared (the
    // server rejects discoverable patches on those anyway).
    const showDiscoverableToggle = discoverableFeatureEnabled &&
        !isDMorGroupChannel &&
        channelType === Constants.PRIVATE_CHANNEL &&
        channel.delete_at === 0 &&
        !channel.shared;

    // UI Feedback: errors, states
    const [formError, setFormError] = useState('');

    // SaveChangesPanel state
    const [saveChangesPanelState, setSaveChangesPanelState] = useState<SaveChangesPanelState>();

    // Channel attributes stage their own edits and flush/discard through this
    // ref, on the tab's Save/Reset, rather than saving on every change.
    const attributesRef = useRef<ChannelInfoAttributesHandle>(null);
    const [hasAttributeChanges, setHasAttributeChanges] = useState(false);

    // Handler for channel name validation errors
    const handleChannelNameError = useCallback((isError: boolean, errorMessage?: string) => {
        setChannelNameError(errorMessage || '');

        // If there's an error, update the error to show in the SaveChangesPanel
        if (isError && errorMessage) {
            setFormError(errorMessage);
        } else if (formError === channelNameError) {
            // Only clear error if it's the same as the channel name error
            setFormError('');
        }
    }, [channelNameError, formError, setFormError]);

    const hasUnsavedChanges = useMemo(() => {
        if (hasTextChanged(channelHeader, channel.header)) {
            return true;
        }

        if (isDMorGroupChannel) {
            return false;
        }

        return hasAttributeChanges ||
            hasTextChanged(displayName, channel.display_name) ||
            hasTextChanged(channelUrl, channel.name) ||
            hasTextChanged(channelPurpose, channel.purpose) ||
            channelType !== channel.type ||
            (showSpaceField && spaceId !== baselineSpaceId) ||
            (defaultCategoryName ?? '') !== (serverDefaultCategoryName ?? '') ||
            managedCategoryName !== serverManagedCategoryName ||
            (showDiscoverableToggle && discoverable !== Boolean(channel.discoverable));
    }, [channel, isDMorGroupChannel, hasAttributeChanges, displayName, channelUrl, channelPurpose, channelHeader, channelType, showSpaceField, spaceId, baselineSpaceId, defaultCategoryName, serverDefaultCategoryName, managedCategoryName, serverManagedCategoryName, discoverable, showDiscoverableToggle]);

    useEffect(() => {
        setAreThereUnsavedChanges?.(hasUnsavedChanges);
    }, [hasUnsavedChanges, setAreThereUnsavedChanges]);

    const handleURLChange = useCallback((newURL: string) => {
        if (internalUrlError) {
            setFormError('');
            setSaveChangesPanelState(undefined);
            setUrlError('');
        }
        setChannelURL(newURL.trim());
    }, [internalUrlError]);

    const togglePurposePreview = useCallback(() => {
        setShouldShowPreviewPurpose((prev) => !prev);
    }, []);

    const toggleHeaderPreview = useCallback(() => {
        setShouldShowPreviewHeader((prev) => !prev);
    }, []);

    const discoverableTitle = formatMessage({
        id: 'channel_settings.discoverable.title',
        defaultMessage: 'Discoverable (Users can request to join)',
    });
    const discoverableDescription = formatMessage(messages.discoverableDescription[channelKind]);

    const handleDiscoverableToggle = useCallback(() => {
        if (!canManageDiscoverability) {
            return;
        }
        setDiscoverable((prev) => !prev);
    }, [canManageDiscoverability]);

    const handleChannelTypeChange = (selected: string) => {
        // This consumer doesn't pass pluginOptions, so the selector only fires built-in channel
        // type values (OPEN_CHANNEL / PRIVATE_CHANNEL).
        const type = selected as ChannelType;
        if (channelTypeLockedByMembershipPolicy) {
            return;
        }

        // Never allow conversion from private to public, regardless of permissions
        if (channel.type === Constants.PRIVATE_CHANNEL && type === Constants.OPEN_CHANNEL) {
            return;
        }

        // Check if user has permission to convert from public to private
        if (channel.type === Constants.OPEN_CHANNEL && type === Constants.PRIVATE_CHANNEL && !canConvertToPrivate) {
            return;
        }

        setChannelType(type);
        setFormError('');
    };

    const handleSpaceChange = useCallback((value: string) => {
        setSpaceId(value === NO_SPACE_VALUE ? '' : value);
        setFormError('');
    }, []);

    const handleHeaderChange = useCallback((e: React.ChangeEvent<TextboxElement>) => {
        const newValue = e.target.value;

        // Update the header value
        setChannelHeader(newValue);

        // Check for character limit
        if (newValue.trim().length > HEADER_MAX_LENGTH) {
            setFormError(formatMessage(channelKindMessages.headerLengthError[channelKind], {maxLength: HEADER_MAX_LENGTH}));
        } else if (formError && !channelNameError) {
            // Only clear form error if there's no channel name error
            // This prevents clearing channel name errors when editing the header
            setFormError('');
        }
    }, [HEADER_MAX_LENGTH, formError, channelNameError, setFormError, formatMessage, channelKind]);

    const handlePurposeChange = useCallback((e: React.ChangeEvent<TextboxElement>) => {
        const newValue = e.target.value;

        // Update the purpose value
        setChannelPurpose(newValue);

        // Check for character limit
        if (newValue.trim().length > Constants.MAX_CHANNELPURPOSE_LENGTH) {
            setFormError(formatMessage(messages.purposeLengthError[channelKind], {maxLength: Constants.MAX_CHANNELPURPOSE_LENGTH}));
        } else if (formError && !channelNameError) {
            // Only clear server error if there's no channel name error
            // This prevents clearing channel name errors when editing the purpose
            setFormError('');
        }
    }, [formError, channelNameError, setFormError, formatMessage, channelKind]);

    const handleServerError = useCallback((err: ServerError) => {
        const errorMsg = err.message || formatMessage({id: 'channel_settings.unknown_error', defaultMessage: 'Something went wrong.'});
        setFormError(errorMsg);
        setSaveChangesPanelState('error');

        // Check if the error is related to a URL conflict
        if (err.message && (
            err.message.toLowerCase().includes('url') ||
            err.message.toLowerCase().includes('name') ||
            err.message.toLowerCase().includes('already exists')
        )) {
            setUrlError(errorMsg); // Set the URL error to show in the URL input
        }
    }, [formatMessage]);

    // Validate & Save - using useCallback to ensure it has the latest state values
    const handleSave = useCallback(async (privacyValues?: ChannelPropertyValuePatchItems): Promise<boolean> => {
        if (!channel) {
            return false;
        }

        if (!isDMorGroupChannel && !displayName.trim()) {
            setFormError(formatMessage(messages.displayNameRequired[channelKind]));
            return false;
        }

        // Flushed before the channel patch, so an attribute-only change still
        // reaches the server on this Save.
        const flushAttributes = async (): Promise<boolean> => {
            const saved = await attributesRef.current?.flush() ?? true;
            if (!saved) {
                handleServerError({
                    message: formatMessage(messages.attributesSaveFailed[channelKind]),
                } as ServerError);
            }
            return saved;
        };

        // A conversion under required attributes must see the staged values
        // already in place, so they go first; otherwise the privacy change does.
        if (requiredAttributesEnforced && !await flushAttributes()) {
            return false;
        }

        // write the code to validate if the channel is changing from public to private
        if (channel.type === Constants.OPEN_CHANNEL && channelType === Constants.PRIVATE_CHANNEL) {
            const {error} = await dispatch(privacyValues ? updateChannelPrivacy(channel.id, General.PRIVATE_CHANNEL, privacyValues) : updateChannelPrivacy(channel.id, General.PRIVATE_CHANNEL));
            if (error) {
                handleServerError(error as ServerError);
                return false;
            }
        }

        if (!requiredAttributesEnforced && !await flushAttributes()) {
            return false;
        }

        const updated: Partial<Channel> = {};
        if (!isDMorGroupChannel && hasTextChanged(displayName, channel.display_name)) {
            updated.display_name = displayName.trim();
        }
        if (!isDMorGroupChannel && hasTextChanged(channelUrl, channel.name)) {
            updated.name = channelUrl.trim();
        }
        if (!isDMorGroupChannel && hasTextChanged(channelPurpose, channel.purpose)) {
            updated.purpose = channelPurpose.trim();
        }
        if (hasTextChanged(channelHeader, channel.header)) {
            updated.header = channelHeader.trim();
        }
        if ((defaultCategoryName ?? '') !== (serverDefaultCategoryName ?? '')) {
            updated.default_category_name = defaultCategoryName ?? '';
        }
        if (managedCategoryName !== serverManagedCategoryName) {
            updated.managed_category_name = managedCategoryName ?? '';
        }
        if (showSpaceField && spaceId !== baselineSpaceId) {
            updated.space_id = spaceId;
        }

        // Only include `discoverable` in the patch when (a) the toggle is
        // actually rendered for this channel (private, FF on, not archived/
        // shared) AND (b) the value has changed. We never send `discoverable`
        // for a public channel — the server would 400 with
        // model.channel.is_valid.discoverable.app_error.
        if (showDiscoverableToggle && discoverable !== Boolean(channel.discoverable)) {
            updated.discoverable = discoverable;
        }

        if (Object.keys(updated).length === 0) {
            // Return true if no changes were made
            return true;
        }

        const {data, error} = await dispatch(patchChannel(channel.id, updated));
        if (error) {
            handleServerError(error as ServerError);
            return false;
        }

        // After every successful save, update local state to match the saved values
        // with this, we make sure that the unsavedChanges check will return false after saving
        if (!isDMorGroupChannel) {
            setDisplayName(data?.display_name ?? updated.display_name ?? channel.display_name);
            setChannelURL(data?.name ?? updated.name ?? channel.name);
            setChannelPurpose(data?.purpose ?? updated.purpose ?? channel.purpose);
        }
        setChannelHeader(data?.header ?? updated.header ?? channel.header);
        setServerDefaultCategoryName(defaultCategoryName);
        setServerManagedCategoryName(managedCategoryName);
        if (updated.space_id !== undefined) {
            const savedSpaceId = data?.space_id ?? updated.space_id;
            setSpaceId(savedSpaceId);
            setBaselineSpaceId(savedSpaceId);
        }
        if (data && 'discoverable' in data) {
            setDiscoverable(Boolean(data.discoverable));
        }

        return true;
    }, [channel, displayName, channelType, isDMorGroupChannel, channelUrl, channelPurpose, channelHeader, showSpaceField, spaceId, baselineSpaceId, dispatch, formatMessage, handleServerError, defaultCategoryName, serverDefaultCategoryName, managedCategoryName, serverManagedCategoryName, discoverable, showDiscoverableToggle, channelKind, requiredAttributesEnforced]);

    // Handle save changes panel actions
    const handleSaveChanges = useCallback(async () => {
        // Check if privacy is changing from public to private
        const isPrivacyChanging = channel.type === Constants.OPEN_CHANNEL &&
                                 channelType === Constants.PRIVATE_CHANNEL;

        // If privacy is changing, show confirmation modal; staged attribute edits
        // count as filled, so the dialog doesn't ask for them again
        if (isPrivacyChanging) {
            setConvertPendingValues(attributesRef.current?.getPendingValues());
            setShowConvertConfirmModal(true);
            return;
        }

        // Otherwise proceed with normal save
        const success = await handleSave();
        if (!success) {
            setSaveChangesPanelState('error');
            return;
        }
        setSaveChangesPanelState('saved');
    }, [channel, channelType, handleSave]);

    const handleClose = useCallback(() => {
        setSaveChangesPanelState(undefined);
    }, []);

    const hideConvertConfirmModal = useCallback(() => {
        setShowConvertConfirmModal(false);
    }, []);

    const handleCancel = useCallback(() => {
        // First, hide the panel immediately to prevent further interactions
        setSaveChangesPanelState(undefined);

        // Then reset all form fields to their original values
        setDisplayName(channel?.display_name ?? '');
        setChannelURL(channel?.name ?? '');
        setChannelPurpose(channel?.purpose ?? '');
        setChannelHeader(channel?.header ?? '');
        setChannelType(channel?.type as ChannelType ?? Constants.OPEN_CHANNEL as ChannelType);
        setDefaultCategoryName(serverDefaultCategoryName);
        setManagedCategoryName(serverManagedCategoryName);
        setDiscoverable(Boolean(channel?.discoverable));
        setSpaceId(liveSpaceId);
        setBaselineSpaceId(liveSpaceId);
        attributesRef.current?.discard();
        setHasAttributeChanges(false);

        // Clear errors
        setUrlError('');
        setFormError('');
        setCharacterLimitExceeded(false);
        setChannelNameError('');

        // If parent provided an onCancel callback, call it
        if (onCancel) {
            onCancel();
        }
    }, [channel, onCancel, serverDefaultCategoryName, serverManagedCategoryName, liveSpaceId, setFormError]);

    // Calculate if there are errors
    const hasErrors = Boolean(formError) ||
                     characterLimitExceeded ||
                     Boolean(channelNameError) ||
                     Boolean(showTabSwitchError) ||
                     Boolean(internalUrlError);

    const shouldShowPanel = hasUnsavedChanges || saveChangesPanelState === 'saved';

    return (
        <div
            className='ChannelSettingsModal__infoTab'
            data-testid='channel-settings-info-tab'
        >
            {/* ConvertConfirmModal for channel privacy changes */}
            <ConvertConfirmModal
                show={showConvertConfirmModal}
                onCancel={hideConvertConfirmModal}
                channelId={channel?.id}
                pendingValues={convertPendingValues}
                onConfirm={async (privacyValues) => {
                    hideConvertConfirmModal();
                    const success = await handleSave(privacyValues);
                    if (!success) {
                        setSaveChangesPanelState('error');
                        return;
                    }
                    setSaveChangesPanelState('saved');
                }}
                displayName={channel?.display_name || ''}
                toPublic={false} // Always false since we're only converting from public to private
            />

            {isReadOnly && <ChannelSettingsReadOnlyNotice/>}

            {/* Channel Name Section*/}
            <div
                className='ChannelSettingsModal__infoTabTitle'
            >
                {formatMessage(messages.tabTitle[channelKind])}
            </div>
            {!isDMorGroupChannel && (
                <ChannelNameFormField
                    value={displayName}
                    name='channel-settings-name'
                    label={formatMessage(channelKindMessages.nameLabel[channelKind])}
                    placeholder={formatMessage(messages.namePlaceholder[channelKind])}
                    onDisplayNameChange={(name) => {
                        setDisplayName(name);
                    }}
                    onURLChange={handleURLChange}
                    onErrorStateChange={handleChannelNameError}
                    urlError={internalUrlError}
                    currentUrl={channelUrl}
                    readOnly={!canManageChannelProperties}
                    isEditingExistingChannel={true}
                    isDefaultChannel={channel.name === Constants.DEFAULT_CHANNEL}
                />
            )}
            {/* Channel Type Section*/}
            {!isDMorGroupChannel && (
                <PublicPrivateSelector
                    className='ChannelSettingsModal__typeSelector'
                    selected={channelType}
                    publicButtonProps={{
                        title: formatMessage(messages.publicTitle[channelKind]),
                        description: formatMessage({id: 'channel_modal.type.public.description', defaultMessage: 'Anyone can join'}),

                        // Always disable public button if current channel is private, regardless of permissions
                        disabled: channel.type === Constants.PRIVATE_CHANNEL || !canConvertToPublic || channelTypeLockedByMembershipPolicy,
                        tooltip: channelTypeLockTooltip,
                    }}
                    privateButtonProps={{
                        title: formatMessage(messages.privateTitle[channelKind]),
                        description: formatMessage({id: 'channel_modal.type.private.description', defaultMessage: 'Only invited members'}),
                        disabled: !canConvertToPrivate || channelTypeLockedByMembershipPolicy,
                        tooltip: channelTypeLockTooltip,
                    }}
                    onChange={handleChannelTypeChange}
                />
            )}

            {/* Discoverable Section — only renders for private, non-archived,
                non-shared channels when the feature flag is on. Read-only
                presentation when the user lacks permission so the setting is
                still visible (transparency) but not editable. */}
            {showDiscoverableToggle && (
                <div className='ChannelSettingsModal__discoverableSection'>
                    <Switch
                        id='channel-settings-discoverable-toggle'
                        size='medium'
                        checked={discoverable}
                        disabled={!canManageDiscoverability}
                        onChange={handleDiscoverableToggle}
                        data-testid='channel-settings-discoverable-toggle'
                        tabIndex={0}
                        semiBold={true}
                        secondaryLabel={discoverableDescription}
                    >
                        {discoverableTitle}
                    </Switch>
                    {!canManageDiscoverability && (
                        <p className='ChannelSettingsModal__discoverableReadOnly'>
                            {formatMessage({
                                id: 'channel_settings.discoverable.read_only',
                                defaultMessage: 'Only channel admins can change this.',
                            })}
                        </p>
                    )}
                </div>
            )}
            {showSpaceField && (
                <div className='ChannelSettingsModal__spaceSection'>
                    <Select
                        id='channel-settings-space-select'
                        label={formatMessage(spaceMessages.spaceLabel)}
                        options={[{value: NO_SPACE_VALUE, label: formatMessage(spaceMessages.spaceNone)}, ...spaceOptions]}
                        value={spaceId || NO_SPACE_VALUE}
                        onChange={handleSpaceChange}
                        disabled={!canManageChannelProperties}
                        message={canManageChannelProperties ? undefined : formatMessage(spaceMessages.spaceReadOnly)}
                        messageTone='info'
                        portalContainer={document.getElementById('channelSettingsModal')}
                    />
                </div>
            )}
            {/* Default Sidebar Category Selector */}
            {showDefaultCategoryField && (
                <CategorySelector
                    value={defaultCategoryName}
                    onChange={setDefaultCategoryName}
                    getOptions={getSidebarCategoryNamesForTeam.current}
                    menuPortalTargetId='channelSettingsModal'
                    disabled={!canManageChannelProperties}
                    helpText={formatMessage(messages.defaultCategoryHelp[channelKind])}
                />
            )}
            {/* Managed Sidebar Category Selector */}
            {showManagedCategoryField && (
                <CategorySelector
                    value={managedCategoryName}
                    onChange={setManagedCategoryName}
                    getOptions={getSidebarCategoryNamesForTeam.current}
                    label={formatMessage({id: 'managed_category.label', defaultMessage: 'Managed category (optional)'})}
                    placeholder={formatMessage({id: 'managed_category.placeholder', defaultMessage: 'Choose a managed category (optional)'})}
                    menuPortalTargetId='channelSettingsModal'
                    disabled={!canManageChannelRoles}
                />
            )}

            {/* Purpose Section*/}
            {!isDMorGroupChannel && (
                <AdvancedTextbox
                    id='channel_settings_purpose_textbox'
                    value={channelPurpose}
                    channelId={channel.id}
                    onChange={handlePurposeChange}
                    createMessage={formatMessage(messages.purposePlaceholder[channelKind])}
                    maxLength={Constants.MAX_CHANNELPURPOSE_LENGTH}
                    preview={shouldShowPreviewPurpose}
                    togglePreview={togglePurposePreview}
                    useChannelMentions={false}
                    onKeyPress={() => {}}
                    descriptionMessage={formatMessage(messages.purposeDescription[channelKind])}
                    hasError={channelPurpose.length > Constants.MAX_CHANNELPURPOSE_LENGTH}
                    errorMessage={channelPurpose.length > Constants.MAX_CHANNELPURPOSE_LENGTH ? formatMessage(messages.purposeLengthError[channelKind], {maxLength: Constants.MAX_CHANNELPURPOSE_LENGTH}) : undefined}
                    showCharacterCount={channelPurpose.length > Constants.MAX_CHANNELPURPOSE_LENGTH}
                    readOnly={!canManageChannelProperties}
                    name={formatMessage(messages.purposeLabel[channelKind])}
                />
            )}

            {/* Channel Header Section*/}
            <AdvancedTextbox
                id='channel_settings_header_textbox'
                value={channelHeader}
                channelId={channel.id}
                onChange={handleHeaderChange}
                createMessage={formatMessage(messages.headerPlaceholder[channelKind])}
                maxLength={HEADER_MAX_LENGTH}
                preview={shouldShowPreviewHeader}
                togglePreview={toggleHeaderPreview}
                useChannelMentions={false}
                onKeyPress={() => {}}
                descriptionMessage={formatMessage(messages.headerDescription[channelKind])}
                hasError={channelHeader.length > HEADER_MAX_LENGTH}
                errorMessage={channelHeader.length > HEADER_MAX_LENGTH ? formatMessage(channelKindMessages.headerLengthError[channelKind], {maxLength: HEADER_MAX_LENGTH}) : undefined}
                showCharacterCount={channelHeader.length > HEADER_MAX_LENGTH}
                readOnly={!canManageChannelProperties}
                name={formatMessage(messages.headerLabel[channelKind])}
            />

            {/* Same attribute editor as Channel Info RHS, but staged here: edits
                flush together with the rest of this tab on Save, through the
                SaveChangesPanel below, instead of saving on every change. */}
            {!isDMorGroupChannel && (
                <div className='ChannelSettingsModal__attributesSection'>
                    <ChannelInfoAttributes
                        ref={attributesRef}
                        channelId={channel.id}
                        deferred={true}
                        onPendingChange={setHasAttributeChanges}
                    />
                </div>
            )}

            {/* SaveChangesPanel for unsaved changes */}
            {((canManageChannelProperties || canManageChannelRoles) && shouldShowPanel) && (
                <SaveChangesPanel
                    handleSubmit={handleSaveChanges}
                    handleCancel={handleCancel}
                    handleClose={handleClose}
                    tabChangeError={hasErrors}
                    state={hasErrors ? 'error' : saveChangesPanelState}
                    {...(!showTabSwitchError && { // for swowTabShiwthError use the default message
                        customErrorMessage: formatMessage({
                            id: 'channel_settings.save_changes_panel.standard_error',
                            defaultMessage: 'There are errors in the form above',
                        }),
                    })}
                    cancelButtonText={formatMessage({
                        id: 'channel_settings.save_changes_panel.reset',
                        defaultMessage: 'Reset',
                    })}
                />
            )}
        </div>
    );
}

const spaceMessages = defineMessages({
    spaceLabel: {
        id: 'channel_settings.space.label',
        defaultMessage: 'Space',
    },
    spaceNone: {
        id: 'channel_settings.space.none',
        defaultMessage: 'None',
    },
    spaceReadOnly: {
        id: 'channel_settings.space.read_only',
        defaultMessage: "You can't manage this, so you can't change its space.",
    },
});

/* eslint-disable formatjs/enforce-placeholders -- values are passed where each message is rendered */
const messages = {
    typeLocked: {
        channel: defineMessage({
            id: 'channel_settings.policy_enforced.cannot_change_channel_type',
            defaultMessage: 'This channel has a membership policy applied. Remove the policy before changing between public and private.',
        }),
        board: defineMessage({
            id: 'channel_settings.policy_enforced.cannot_change_channel_type.board',
            defaultMessage: 'This board has a membership policy applied. Remove the policy before changing between public and private.',
        }),
        space: defineMessage({
            id: 'channel_settings.policy_enforced.cannot_change_channel_type.space',
            defaultMessage: 'This space has a membership policy applied. Remove the policy before changing between public and private.',
        }),
    },
    discoverableDescription: {
        channel: defineMessage({
            id: 'channel_settings.discoverable.description',
            defaultMessage: 'Non-members can see this channel in Browse Channels, the channel switcher, and shared permalinks. Message contents stay hidden until they join.',
        }),
        board: defineMessage({
            id: 'channel_settings.discoverable.description.board',
            defaultMessage: 'Non-members can see this board in Browse Channels, the channel switcher, and shared permalinks. Message contents stay hidden until they join.',
        }),
        space: defineMessage({
            id: 'channel_settings.discoverable.description.space',
            defaultMessage: 'Non-members can see this space in the switcher and shared permalinks. Contents stay hidden until they join.',
        }),
    },
    purposeLengthError: {
        channel: defineMessage({
            id: 'channel_settings.error_purpose_length',
            defaultMessage: 'The text entered exceeds the character limit. The channel purpose is limited to {maxLength} characters.',
        }),
        board: defineMessage({
            id: 'channel_settings.error_purpose_length.board',
            defaultMessage: 'The text entered exceeds the character limit. The board purpose is limited to {maxLength} characters.',
        }),
        space: defineMessage({
            id: 'channel_settings.error_purpose_length.space',
            defaultMessage: 'The text entered exceeds the character limit. The space purpose is limited to {maxLength} characters.',
        }),
    },
    displayNameRequired: {
        channel: defineMessage({
            id: 'channel_settings.error_display_name_required',
            defaultMessage: 'Channel name is required',
        }),
        board: defineMessage({
            id: 'channel_settings.error_display_name_required.board',
            defaultMessage: 'Board name is required',
        }),
        space: defineMessage({
            id: 'channel_settings.error_display_name_required.space',
            defaultMessage: 'Space name is required',
        }),
    },
    attributesSaveFailed: {
        channel: defineMessage({
            id: 'channel_settings.error_attributes_save_failed',
            defaultMessage: "Couldn't save one or more channel attributes. Try again.",
        }),
        board: defineMessage({
            id: 'channel_settings.error_attributes_save_failed.board',
            defaultMessage: "Couldn't save one or more board attributes. Try again.",
        }),
        space: defineMessage({
            id: 'channel_settings.error_attributes_save_failed.space',
            defaultMessage: "Couldn't save one or more space attributes. Try again.",
        }),
    },
    tabTitle: {
        channel: defineMessage({
            id: 'channel_settings.channel_info_tab.name',
            defaultMessage: 'Channel Info',
        }),
        board: defineMessage({
            id: 'channel_settings.channel_info_tab.name.board',
            defaultMessage: 'Board Info',
        }),
        space: defineMessage({
            id: 'channel_settings.channel_info_tab.name.space',
            defaultMessage: 'Space info',
        }),
    },
    namePlaceholder: {
        channel: defineMessage({
            id: 'channel_settings_modal.name.placeholder',
            defaultMessage: 'Enter a name for your channel',
        }),
        board: defineMessage({
            id: 'channel_settings_modal.name.placeholder.board',
            defaultMessage: 'Enter a name for your board',
        }),
        space: defineMessage({
            id: 'channel_settings_modal.name.placeholder.space',
            defaultMessage: 'Enter a name for your space',
        }),
    },
    publicTitle: {
        channel: defineMessage({
            id: 'channel_modal.type.public.title',
            defaultMessage: 'Public Channel',
        }),
        board: defineMessage({
            id: 'channel_modal.type.public.title.board',
            defaultMessage: 'Public Board',
        }),
        space: defineMessage({
            id: 'channel_modal.type.public.title.space',
            defaultMessage: 'Public space',
        }),
    },
    privateTitle: {
        channel: defineMessage({
            id: 'channel_modal.type.private.title',
            defaultMessage: 'Private Channel',
        }),
        board: defineMessage({
            id: 'channel_modal.type.private.title.board',
            defaultMessage: 'Private Board',
        }),
        space: defineMessage({
            id: 'channel_modal.type.private.title.space',
            defaultMessage: 'Private space',
        }),
    },
    defaultCategoryHelp: {
        channel: defineMessage({
            id: 'default_category.help_text',
            defaultMessage: 'Sets the default sidebar category for users when they join the channel.',
        }),
        board: defineMessage({
            id: 'default_category.help_text.board',
            defaultMessage: 'Sets the default sidebar category for users when they join the board.',
        }),
        space: defineMessage({
            id: 'default_category.help_text.space',
            defaultMessage: 'Sets the default sidebar category for users when they join the space.',
        }),
    },
    purposePlaceholder: {
        channel: defineMessage({
            id: 'channel_settings_modal.purpose.placeholder',
            defaultMessage: 'Enter a purpose for this channel (optional)',
        }),
        board: defineMessage({
            id: 'channel_settings_modal.purpose.placeholder.board',
            defaultMessage: 'Enter a purpose for this board (optional)',
        }),
        space: defineMessage({
            id: 'channel_settings_modal.purpose.placeholder.space',
            defaultMessage: 'Enter a purpose for this space (optional)',
        }),
    },
    purposeDescription: {
        channel: defineMessage({
            id: 'channel_settings.purpose.description',
            defaultMessage: 'Describe how this channel should be used.',
        }),
        board: defineMessage({
            id: 'channel_settings.purpose.description.board',
            defaultMessage: 'Describe how this board should be used.',
        }),
        space: defineMessage({
            id: 'channel_settings.purpose.description.space',
            defaultMessage: 'Describe how this space should be used.',
        }),
    },
    purposeLabel: {
        channel: defineMessage({
            id: 'channel_settings.purpose.label',
            defaultMessage: 'Channel Purpose',
        }),
        board: defineMessage({
            id: 'channel_settings.purpose.label.board',
            defaultMessage: 'Board Purpose',
        }),
        space: defineMessage({
            id: 'channel_settings.purpose.label.space',
            defaultMessage: 'Space purpose',
        }),
    },
    headerPlaceholder: {
        channel: defineMessage({
            id: 'channel_settings_modal.header.placeholder',
            defaultMessage: 'Enter a header for this channel',
        }),
        board: defineMessage({
            id: 'channel_settings_modal.header.placeholder.board',
            defaultMessage: 'Enter a header for this board',
        }),
        space: defineMessage({
            id: 'channel_settings_modal.header.placeholder.space',
            defaultMessage: 'Enter a header for this space',
        }),
    },
    headerDescription: {
        channel: defineMessage({
            id: 'channel_settings.purpose.header',
            defaultMessage: 'This is the text that will appear in the header of the channel beside the channel name. You can use markdown to include links by typing [Link Title](http://example.com).',
        }),
        board: defineMessage({
            id: 'channel_settings.purpose.header.board',
            defaultMessage: 'This is the text that will appear in the header of the board beside the board name. You can use markdown to include links by typing [Link Title](http://example.com).',
        }),
        space: defineMessage({
            id: 'channel_settings.purpose.header.space',
            defaultMessage: 'This is the text that will appear in the header of the space beside the space name. You can use markdown to include links by typing [Link Title](http://example.com).',
        }),
    },
    headerLabel: {
        channel: defineMessage({
            id: 'channel_settings.header.label',
            defaultMessage: 'Channel Header',
        }),
        board: defineMessage({
            id: 'channel_settings.header.label.board',
            defaultMessage: 'Board Header',
        }),
        space: defineMessage({
            id: 'channel_settings.header.label.space',
            defaultMessage: 'Space header',
        }),
    },
} satisfies Record<string, KindMessages>;
/* eslint-enable formatjs/enforce-placeholders */

export default ChannelSettingsInfoTab;
