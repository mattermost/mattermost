// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import type {ClientError} from '@mattermost/client';
import {InformationOutlineIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {PropertyField, PropertyFieldOption} from '@mattermost/types/properties';

import PropertyTypes from 'mattermost-redux/action_types/properties';
import {DISPLAY_BANNER_TOP} from 'mattermost-redux/constants/properties';
import {getAccessControlSettings} from 'mattermost-redux/selectors/entities/access_control';
import {getLicense, isChannelAttributesRequiredEnabled, isPostAttributesEnabled, isPropertyValueRulesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {setNavigationBlocked} from 'actions/admin_actions';

import BooleanSetting from 'components/admin_console/boolean_setting';
import {SERVER_VALUE_REFUSED_ERROR_ID, ChannelsAboveLevelNotice, loadChannelsAboveLevel, loweringLock, serverValueRequest} from 'components/admin_console/global_attributes/applies_to/channels/channels_above_level';
import type {ChannelsAboveLevel} from 'components/admin_console/global_attributes/applies_to/channels/channels_above_level';
import {parseValueRules} from 'components/admin_console/global_attributes/applies_to/value_rules';
import type {OptionUsageCheck} from 'components/admin_console/global_attributes/attribute_details/use_option_removal_guard';
import {useOptionRemovalGuard} from 'components/admin_console/global_attributes/attribute_details/use_option_removal_guard';
import {CLASSIFICATION_ATTRIBUTE_ROUTE} from 'components/admin_console/global_attributes/constants';
import {findNameConflicts} from 'components/admin_console/global_attributes/utils';
import Setting from 'components/admin_console/setting';
import ConfirmModal from 'components/confirm_modal';
import DropdownInput from 'components/dropdown_input';
import type {ValueType} from 'components/dropdown_input';
import LoadingScreen from 'components/loading_screen';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {getHistory} from 'utils/browser_history';
import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import {
    AddLevelButton,
    ClassificationLevelsBody,
    InformationNoticeWrapper,
    PresetDropdownWrapper,
} from './classification_markings_styled';
import ClassificationLevelsTable from './components/classification_levels_table';
import GlobalClassificationIndicators from './components/global_classification_indicators';
import type {GlobalBannerConfig} from './utils';
import {
    CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
    CLEARANCE_FIELD_DISPLAY_NAME,
    CLEARANCE_FIELD_NAME,
    DEFAULT_GLOBAL_BANNER,
    PROPERTY_FIELD_NAME_CONFLICT_ERROR_ID,
    PROPERTY_FIELD_OPTION_IN_USE_ERROR_ID,
    actionsToGlobalBanner,
    fetchChannelClassificationField,
    fetchClassificationField,
    fetchLinkedClassificationField,
    fetchSystemClassificationValue,
    fetchPostLinkedFields,
    fetchUserLinkedFields,
    listLiveFields,
    processClassificationField,
    saveCreateChannelLinkedField,
    saveCreateField,
    saveCreateLinkedField,
    saveCreateUserLinkedField,
    saveDeleteChannelLinkedField,
    saveDeleteField,
    saveDeleteLinkedField,
    saveDeletePostLinkedField,
    saveDeleteUserLinkedField,
    savePatchField,
    savePatchLinkedField,
    saveUpsertSystemValue,
} from './utils';
import {classificationPresetDropdownStyles} from './utils/preset_dropdown_styles';
import type {ClassificationLevel} from './utils/presets';
import {PENDING_LEVEL_PREFIX, PRESET_CUSTOM, PRESET_EMPTY, presets} from './utils/presets';

import SaveChangesPanel from '../save_changes_panel';
import {AdminWrapper, DangerText} from '../system_properties/controls';

const MEMBERSHIP_POLICIES_URL = '/admin_console/system_attributes/membership_policies';

const msg = defineMessages({
    pageTitle: {id: 'admin.sidebar.classificationMarkings', defaultMessage: 'Classification Markings'},
    enableTitle: {id: 'admin.classification_markings.enable.title', defaultMessage: 'Enable classification markings'},
    enableDescription: {id: 'admin.classification_markings.enable.description', defaultMessage: 'Use this to enable classification markings as banners at the system and channel level. You can pre-select text and colors for your banner, as well as set a default option for consistency.'},
    presetTitle: {id: 'admin.classification_markings.preset.title', defaultMessage: 'Classification preset'},
    presetDescription: {id: 'admin.classification_markings.preset.description', defaultMessage: 'Select a classification preset from the dropdown menu based on your country affiliation. This will help tailor the options to your specific needs. You can also create custom classification levels.'},
    clearanceTitle: {id: 'admin.classification_markings.enforcement.clearance.title', defaultMessage: 'Clearance attribute'},
    clearanceCheckbox: {id: 'admin.classification_markings.enforcement.clearance.checkbox', defaultMessage: 'Enable clearance attribute'},
    clearanceHelp: {id: 'admin.classification_markings.enforcement.clearance.help', defaultMessage: 'Creates a ranked "Classification clearance" user attribute linked to these classification levels. Channel membership can then be managed with a corresponding <link>membership policy</link>.'},
    postsHint: {
        id: 'admin.classification_markings.posts_hint',
        defaultMessage: 'To let users classify individual posts, apply the Classification attribute to Posts in <link>Attribute Management</link>.',
        description: 'Help text under the Enable Classification Markings setting in System Console > Classification Markings, shown only when post attributes are available. <link>…</link> wraps the words that link to the Classification attribute page in System Console > Attribute Management. "Classification" is the attribute\'s name and "Posts" is the resource it can be applied to.',
    },
    postsHintNotSaved: {
        id: 'admin.classification_markings.posts_hint_not_saved',
        defaultMessage: 'Once Classification Markings is saved on, you can apply the Classification attribute to Posts in Attribute Management to let users classify individual posts.',
        description: 'Help text under the Enable Classification Markings setting in System Console > Classification Markings, shown when post attributes are available but Classification Markings has not been saved on yet, so there is no Classification attribute to apply. "Classification" is the attribute\'s name and "Posts" is the resource it can be applied to.',
    },
    levelsTitle: {id: 'admin.classification_markings.levels.title', defaultMessage: 'Classification levels'},
    levelsDescription: {id: 'admin.classification_markings.levels.description', defaultMessage: 'Text and colors for different classification levels that will be used in the system'},
    levelsAdd: {id: 'admin.classification_markings.levels.add', defaultMessage: 'Add level'},
    informationalNoticeTitle: {id: 'admin.classification_markings.notice.title', defaultMessage: 'Classification markings are informational only'},
    informationalNoticeBody: {id: 'admin.classification_markings.notice.body', defaultMessage: 'Markings are not tied to access control decisions at this time and are for display purposes only.'},
    globalBannerSectionTitle: {id: 'admin.classification_markings.global_banner.section_title', defaultMessage: 'Global Classification Indicators'},
    globalBannerSectionDescription: {id: 'admin.classification_markings.global_banner.section_description', defaultMessage: 'Set the server classification level and configure the global classification banner.'},
    globalBannerEnableTitle: {id: 'admin.classification_markings.global_banner.enable.title', defaultMessage: 'Global Classification Banner'},
    globalBannerEnableDescription: {id: 'admin.classification_markings.global_banner.enable.description', defaultMessage: 'Displays the server classification level in a banner on every page.'},
    globalBannerPlacementTitle: {id: 'admin.classification_markings.global_banner.placement.title', defaultMessage: 'Banner visibility'},
    globalBannerPlacementTop: {id: 'admin.classification_markings.global_banner.placement.top', defaultMessage: 'Top only'},
    globalBannerPlacementTopAndBottom: {id: 'admin.classification_markings.global_banner.placement.top_and_bottom', defaultMessage: 'Top and bottom'},
    globalBannerLevelTitle: {id: 'admin.classification_markings.global_banner.level.title', defaultMessage: 'Server classification level'},
    globalBannerLevelDescription: {id: 'admin.classification_markings.global_banner.level.description', defaultMessage: 'The classification of this server. When Channels has a limit set, channels can\'t be marked above this level. The global banner, when on, shows this level\'s name and color.'},
    errorGlobalBannerNoLevel: {id: 'admin.classification_markings.error.global_banner_no_level', defaultMessage: 'A server classification level must be selected when the global banner is enabled.'},
    errorGlobalBannerLevelMissing: {id: 'admin.classification_markings.error.global_banner_level_missing', defaultMessage: 'The server classification level no longer exists. Select a level that exists in the current classification levels.'},
    errorLevelInUse: {id: 'admin.classification_markings.error.level_in_use', defaultMessage: "A level you removed is applied to channels and can't be deleted. The levels were reloaded; remove only levels no channel uses."},
    errorServerLevelRefused: {id: 'admin.classification_markings.error.server_level_refused', defaultMessage: 'The server level couldn\'t be saved. Lower the channels or posts above it first.'},
    errorDeleteHasDependents: {id: 'admin.classification_markings.error.delete_has_dependents', defaultMessage: 'Cannot disable classification markings while channel classifications exist. Remove all channel classification markings first.'},
    errorCreateNameConflict: {id: 'admin.classification_markings.error.create_name_conflict', defaultMessage: 'Could not save because an attribute with a conflicting name already exists: {error} Rename or remove it in Attribute Management, then reload this page.'},
    conflictTitle: {id: 'admin.classification_markings.conflict.title', defaultMessage: 'Classification markings cannot be configured'},
    conflictTemplate: {id: 'admin.classification_markings.conflict.template', defaultMessage: 'An attribute named "{name}" already exists with a different type, so it is not a set of classification levels. Rename or remove it in Attribute Management, then reload this page.'},
    conflictSystemField: {id: 'admin.classification_markings.conflict.system_field', defaultMessage: 'A system attribute named "{name}" already exists but is not linked to these classification levels. Rename or remove it in Attribute Management, then reload this page.'},
    conflictChannelField: {id: 'admin.classification_markings.conflict.channel_field', defaultMessage: 'A channel attribute named "{name}" already exists but is not linked to these classification levels. Rename or remove it in Attribute Management, then reload this page.'},
    conflictClearanceTitle: {id: 'admin.classification_markings.conflict.clearance_title', defaultMessage: 'Clearance attribute cannot be created'},
    clearLevelTitle: {id: 'admin.classification_markings.clear_level.title', defaultMessage: 'Clear the server classification level?'},
    clearLevelMessage: {
        id: 'admin.classification_markings.clear_level.message',
        defaultMessage: 'The Channels limit stops applying, so channels can be marked at any level until a server level is set again.',
    },
    clearLevelConfirm: {id: 'admin.classification_markings.clear_level.confirm', defaultMessage: 'Clear level'},
    conflictClearance: {id: 'admin.classification_markings.conflict.clearance', defaultMessage: 'A user attribute named "{name}" already exists but is not linked to these classification levels. Rename or remove it in Attribute Management to enable the clearance attribute.'},
    clearanceTemplateWarningTitle: {id: 'admin.classification_markings.conflict.clearance_template_title', defaultMessage: 'Another attribute already uses this name'},
    clearanceTemplateWarning: {id: 'admin.classification_markings.conflict.clearance_template', defaultMessage: 'Rename "{name}" in Attribute Management so it isn\'t mistaken for this clearance attribute.'},
});

type FieldConflict = {
    kind: 'template' | 'system' | 'channel';
    field: PropertyField;
};

const conflictMessageByKind = {
    template: msg.conflictTemplate,
    system: msg.conflictSystemField,
    channel: msg.conflictChannelField,
};

export const searchableStrings = Object.values(msg);

// Refusals from the attribute's Limit and Changing-the-value rules: lowering the
// server level below its channels, reordering or deleting levels that stored
// values or a rule depend on. Each server message says what to change, so it
// is shown as is (as Attribute Management does) rather than as a generic 409.
const VALUE_RULES_REFUSAL_PREFIXES = [
    'app.property_value.bounds_',
    'app.property_field.bounds_',
    'app.property_field.mutability_',
    'app.property_field.option_',
];

function isValueRulesRefusal(serverErrorId: string | undefined): boolean {
    if (!serverErrorId) {
        return false;
    }
    return serverErrorId === 'app.property_field.delete.parent_rule_dependents.app_error' ||
        VALUE_RULES_REFUSAL_PREFIXES.some((prefix) => serverErrorId.startsWith(prefix));
}

type Props = {
    disabled?: boolean;
};

export default function ClassificationMarkings({disabled}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const currentUserId = useSelector(getCurrentUserId);
    const postAttributesEnabled = useSelector(isPostAttributesEnabled);
    const abacEnabled = Boolean(useSelector(getAccessControlSettings)?.EnableAttributeBasedAccessControl);
    const requiredEnforcementEnabled = useSelector(isChannelAttributesRequiredEnabled);

    // Whether the channel field this page creates can carry the server limit:
    // the server adds a rule only with both flags on and Enterprise Advanced.
    const rulesEnabled = useSelector(isPropertyValueRulesEnabled);
    const license = useSelector(getLicense);
    const channelLimitAvailable = rulesEnabled && isMinimumEnterpriseAdvancedLicense(license);

    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState<string>();
    const [saving, setSaving] = useState(false);
    const [saveError, setSaveError] = useState<string>();
    const [existingField, setExistingField] = useState<PropertyField | null>(null);
    const [existingLinkedField, setExistingLinkedField] = useState<PropertyField | null>(null);
    const [channelField, setChannelField] = useState<PropertyField | null>(null);
    const hasChannelField = Boolean(channelField);

    // The server level being written, so its refusal can be read back as the
    // channels above it. levelBreaches holds those, shown while that level is still picked.
    // beforeLevelsPatch: written before the levels PATCH, while every stored level is still on the server.
    const levelWriteRef = useRef<{fieldId: string; levelId: string; draftLevelId: string; beforeLevelsPatch: boolean} | null>(null);
    const [levelBreaches, setLevelBreaches] = useState<{draftLevelId: string; breaches: ChannelsAboveLevel} | null>(null);
    const [confirmClearLevel, setConfirmClearLevel] = useState(false);

    // A same-named field this feature does not own. Blocking, because every
    // remaining action would either adopt it, collide with it, or delete it.
    const [fieldConflict, setFieldConflict] = useState<FieldConflict | null>(null);

    // Scoped to the clearance section: the rest of the page still works.
    const [clearanceConflict, setClearanceConflict] = useState<PropertyField | null>(null);

    // An unrelated attribute in Attribute Management already called `clearance`.
    // Not blocking: the user field this page creates is a different object type,
    // so the server accepts it. It is only indistinguishable to an admin.
    const [clearanceTemplateConflict, setClearanceTemplateConflict] = useState<PropertyField | null>(null);

    const [enabled, setEnabled] = useState(false);
    const [clearanceEnabled, setClearanceEnabled] = useState(false);
    const [initialClearanceEnabled, setInitialClearanceEnabled] = useState(false);
    const [presetId, setPresetId] = useState<string>(PRESET_EMPTY);
    const [levels, setLevels] = useState<ClassificationLevel[]>([]);
    const [globalBanner, setGlobalBanner] = useState<GlobalBannerConfig>({...DEFAULT_GLOBAL_BANNER});
    const [cachedCustomLevels, setCachedCustomLevels] = useState<ClassificationLevel[]>([]);

    const [initialEnabled, setInitialEnabled] = useState(false);
    const [initialLevels, setInitialLevels] = useState<ClassificationLevel[]>([]);
    const [initialGlobalBanner, setInitialGlobalBanner] = useState<GlobalBannerConfig>({...DEFAULT_GLOBAL_BANNER});

    // Whether channels are capped at the server level. Undefined, for the
    // neutral help text, while value rules are off (the channel field carries
    // no rules to read), while no level is picked, and for a custom limit,
    // which neither capped text describes. Before the first save there is no
    // channel field yet: that save creates it with the limit exactly when
    // channelLimitAvailable.
    let channelsCapped: boolean | undefined;
    if (rulesEnabled && globalBanner.level_id) {
        if (!channelField && !initialEnabled) {
            channelsCapped = channelLimitAvailable;
        } else {
            const limit = channelField ? parseValueRules(channelField).limit : 'none';
            if (limit !== 'custom') {
                channelsCapped = limit === 'at_or_below_parent';
            }
        }
    }

    const [confirmPresetSwitch, setConfirmPresetSwitch] = useState<string | null>(null);
    const [confirmDisable, setConfirmDisable] = useState(false);
    const [disableDeletesClearance, setDisableDeletesClearance] = useState(false);

    const hasChanges = useMemo(() => {
        if (enabled !== initialEnabled) {
            return true;
        }
        if (!enabled) {
            return false;
        }
        if (clearanceEnabled !== initialClearanceEnabled) {
            return true;
        }
        if (
            globalBanner.enabled !== initialGlobalBanner.enabled ||
            globalBanner.placement !== initialGlobalBanner.placement ||
            globalBanner.level_id !== initialGlobalBanner.level_id
        ) {
            return true;
        }
        if (levels.length !== initialLevels.length) {
            return true;
        }
        return levels.some((level, i) => {
            const initial = initialLevels[i];
            return level.name !== initial.name || level.color !== initial.color || level.id !== initial.id || level.rank !== initial.rank;
        });
    }, [enabled, initialEnabled, clearanceEnabled, initialClearanceEnabled, levels, initialLevels, globalBanner, initialGlobalBanner]);

    useEffect(() => {
        dispatch(setNavigationBlocked(hasChanges));
    }, [hasChanges, dispatch]);

    useEffect(() => {
        if (!currentUserId) {
            return undefined;
        }

        let cancelled = false;

        (async () => {
            try {
                const templateLookup = await fetchClassificationField();
                if (cancelled) {
                    return;
                }
                if (templateLookup.conflict) {
                    // Nothing of this feature exists to show alongside the error.
                    setFieldConflict({kind: 'template', field: templateLookup.conflict});
                    return;
                }

                const field = templateLookup.field;

                // Empty while classification is not set up, which no instance
                // field can legitimately be linked to. Checked either way: a
                // stray same-named field is what the create path would hit.
                const templateId = field?.id ?? '';

                const linkedLookup = await fetchLinkedClassificationField(templateId);
                if (cancelled) {
                    return;
                }
                let conflict: FieldConflict | null = linkedLookup.conflict ? {kind: 'system', field: linkedLookup.conflict} : null;

                let loadedChannelField: PropertyField | null = null;
                if (!conflict) {
                    const channelLookup = await fetchChannelClassificationField(templateId);
                    if (cancelled) {
                        return;
                    }
                    loadedChannelField = channelLookup.field ?? null;
                    if (channelLookup.conflict) {
                        conflict = {kind: 'channel', field: channelLookup.conflict};
                    }
                }
                setFieldConflict(conflict);

                // Clearance is an ABAC-only concept; only probe for it when
                // ABAC is on (keeps the load path untouched otherwise).
                let hasClearance = false;
                if (abacEnabled) {
                    const clearance = await fetchUserLinkedFields(templateId);
                    if (cancelled) {
                        return;
                    }
                    hasClearance = clearance.fields.length > 0;
                    setClearanceConflict(clearance.conflict ?? null);
                }

                if (field) {
                    const result = processClassificationField(field);

                    const linkedField = linkedLookup.field;
                    let banner: GlobalBannerConfig = {...DEFAULT_GLOBAL_BANNER};
                    if (linkedField) {
                        const actions = (linkedField.attrs?.actions as string[]) ?? [];

                        // Read with the banner off too: the level still caps
                        // channels under a Channels limit.
                        const levelId = await fetchSystemClassificationValue(linkedField.id);
                        if (cancelled) {
                            return;
                        }
                        banner = actionsToGlobalBanner(actions, levelId || '');
                    }

                    setExistingField(field);
                    setExistingLinkedField(linkedField ?? null);
                    setChannelField(loadedChannelField);
                    setClearanceEnabled(hasClearance);
                    setInitialClearanceEnabled(hasClearance);
                    setEnabled(true);
                    setInitialEnabled(true);
                    setLevels(result.levels);
                    setInitialLevels(result.levels);
                    setPresetId(result.presetId);
                    setGlobalBanner(banner);
                    setInitialGlobalBanner(banner);
                }
            } catch (err: unknown) {
                if (cancelled) {
                    return;
                }
                const isNotFound = (err as ClientError).status_code === 404;
                if (!isNotFound) {
                    const message = err instanceof Error ? err.message : 'Failed to load classification markings';
                    setLoadError(message);
                }
            } finally {
                if (!cancelled) {
                    setLoading(false);
                }
            }
        })();

        return () => {
            cancelled = true;
        };
    }, [currentUserId, abacEnabled]);

    // Kept out of the load above, which the whole page waits on and whose catch
    // turns any failure into the load-error screen. This lookup only decides a
    // warning, so it pages the templates on its own and a failure costs nothing
    // but the warning. Nothing needs excluding from the match: these are
    // template fields, none of which can carry a linked_field_id, and
    // classification's own template is named `classification`, not `clearance`.
    useEffect(() => {
        if (!currentUserId || !abacEnabled) {
            return undefined;
        }

        let cancelled = false;

        (async () => {
            try {
                const templates = await listLiveFields(CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE);
                if (!cancelled) {
                    setClearanceTemplateConflict(findNameConflicts(CLEARANCE_FIELD_NAME, templates)[0] ?? null);
                }
            } catch (err: unknown) {
                console.error('ClassificationMarkings-load-clearance-name-conflict: ', err); // eslint-disable-line no-console
            }
        })();

        return () => {
            cancelled = true;
        };
    }, [currentUserId, abacEnabled]);

    const handleClassificationEnabledChange = useCallback((_id: string, value: boolean) => {
        setEnabled(value);
    }, []);

    const handleClearanceChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setClearanceEnabled(e.target.checked);
    }, []);

    const membershipPolicyLink = useCallback((chunks: React.ReactNode) => (
        <a
            href={MEMBERSHIP_POLICIES_URL}
            onClick={(e) => {
                e.preventDefault();
                getHistory().push(MEMBERSHIP_POLICIES_URL);
            }}
        >
            {chunks}
        </a>
    ), []);

    const attributeManagementLink = useCallback((chunks: React.ReactNode) => (
        <a
            href={CLASSIFICATION_ATTRIBUTE_ROUTE}
            onClick={(e) => {
                e.preventDefault();
                getHistory().push(CLASSIFICATION_ATTRIBUTE_ROUTE);
            }}
        >
            {chunks}
        </a>
    ), []);

    const applyPreset = useCallback((newPresetId: string) => {
        if (newPresetId === PRESET_CUSTOM) {
            setPresetId(PRESET_CUSTOM);
            setLevels(cachedCustomLevels.map((l) => ({...l})));
            return;
        }
        const preset = presets.find((p) => p.id === newPresetId);
        if (preset) {
            if (presetId === PRESET_CUSTOM) {
                setCachedCustomLevels(levels);
            }
            setPresetId(newPresetId);
            setLevels(preset.levels.map((l) => ({...l})));
        }
    }, [cachedCustomLevels, presetId, levels]);

    const showCustomOption = presetId === PRESET_CUSTOM || cachedCustomLevels.length > 0;

    const presetDropdownOptions = useMemo((): ValueType[] => {
        const options: ValueType[] = [];
        if (presetId === PRESET_EMPTY) {
            options.push({
                value: PRESET_EMPTY,
                label: formatMessage({
                    id: 'admin.classification_markings.preset.empty',
                    defaultMessage: 'Select a preset…',
                }),
            });
        }
        options.push(...presets.map((p) => ({value: p.id, label: p.label})));
        if (showCustomOption) {
            options.push({
                value: PRESET_CUSTOM,
                label: formatMessage({
                    id: 'admin.classification_markings.preset.custom',
                    defaultMessage: 'Custom classification levels',
                }),
            });
        }
        return options;
    }, [formatMessage, presetId, showCustomOption]);

    const presetDropdownValue = useMemo(() => {
        return presetDropdownOptions.find((o) => o.value === presetId) ?? presetDropdownOptions[0]!;
    }, [presetDropdownOptions, presetId]);

    const handlePresetDropdownChange = useCallback((selected: ValueType | null) => {
        if (!selected) {
            return;
        }
        const newPresetId = selected.value;
        if (newPresetId === PRESET_EMPTY) {
            return;
        }
        if (newPresetId === PRESET_CUSTOM) {
            applyPreset(newPresetId);
            return;
        }
        if (levels.length > 0 && presetId !== PRESET_EMPTY) {
            setConfirmPresetSwitch(newPresetId);
            return;
        }
        applyPreset(newPresetId);
    }, [levels.length, presetId, applyPreset]);

    const handleConfirmPresetSwitch = useCallback(() => {
        if (confirmPresetSwitch) {
            applyPreset(confirmPresetSwitch);
        }
        setConfirmPresetSwitch(null);
    }, [confirmPresetSwitch, applyPreset]);

    const handleCancelPresetSwitch = useCallback(() => {
        setConfirmPresetSwitch(null);
    }, []);

    const switchToCustom = useCallback(() => {
        if (presetId !== PRESET_CUSTOM) {
            setPresetId(PRESET_CUSTOM);
        }
    }, [presetId]);

    const updateLevel = useCallback((id: string, updates: Partial<ClassificationLevel>) => {
        setLevels((prev) => prev.map((level) => (level.id === id ? {...level, ...updates} : level)));
        switchToCustom();
    }, [switchToCustom]);

    const deleteLevel = useCallback((id: string) => {
        setLevels((prev) => prev.filter((level) => level.id !== id).map((level, i) => ({...level, rank: i + 1})));
        switchToCustom();
    }, [switchToCustom]);

    // Only a saved level of a set that channels use can be held by a channel.
    const levelUsageCheck: OptionUsageCheck | undefined = requiredEnforcementEnabled && hasChannelField && existingField ? {objectType: 'template', fieldId: existingField.id} : undefined;
    const removalGuard = useOptionRemovalGuard(levelUsageCheck);
    const {requestRemoval} = removalGuard;
    const requestDeleteLevel = useCallback((id: string) => {
        requestRemoval(id, () => deleteLevel(id));
    }, [requestRemoval, deleteLevel]);

    // The server refused to drop a level channels use, so show the levels it has.
    const reloadLevels = useCallback(async () => {
        try {
            const field = (await fetchClassificationField()).field;
            if (field) {
                const result = processClassificationField(field);
                setLevels(result.levels);
                setInitialLevels(result.levels);
                setPresetId(result.presetId);
                setExistingField(field);
            }
        } catch {
            // The save error is already shown; the list stays as the admin left it.
        }
    }, []);

    const addLevel = useCallback(() => {
        setLevels((prev) => {
            const maxRank = prev.reduce((max, l) => Math.max(max, l.rank), 0);
            return [...prev, {id: `${PENDING_LEVEL_PREFIX}${Date.now()}`, name: '', color: '#000000', rank: maxRank + 1}];
        });
        switchToCustom();
    }, [switchToCustom]);

    const handleReorder = useCallback((prevIndex: number, nextIndex: number) => {
        setLevels((prev) => {
            const next = [...prev];
            const [moved] = next.splice(prevIndex, 1);
            next.splice(nextIndex, 0, moved);
            return next.map((level, i) => ({...level, rank: i + 1}));
        });
        switchToCustom();
    }, [switchToCustom]);

    const handleGlobalBannerChange = useCallback((updates: Partial<GlobalBannerConfig>) => {
        // Clearing a stored level lifts the Channels limit's ceiling, so it asks first.
        if (updates.level_id === '' && channelsCapped && initialGlobalBanner.level_id) {
            setConfirmClearLevel(true);
            return;
        }
        setGlobalBanner((prev) => ({...prev, ...updates}));
    }, [channelsCapped, initialGlobalBanner.level_id]);

    const handleConfirmClearLevel = useCallback(() => {
        setGlobalBanner((prev) => ({...prev, level_id: ''}));
        setConfirmClearLevel(false);
    }, []);

    const handleCancelClearLevel = useCallback(() => {
        setConfirmClearLevel(false);
    }, []);

    const validate = useCallback((): string | null => {
        if (enabled) {
            if (levels.length === 0) {
                return formatMessage({id: 'admin.classification_markings.error.no_levels', defaultMessage: 'At least one classification level is required when classification markings are enabled.'});
            }
            const emptyName = levels.find((l) => l.name.trim() === '');
            if (emptyName) {
                return formatMessage({id: 'admin.classification_markings.error.empty_name', defaultMessage: 'All classification levels must have a name.'});
            }
            const names = levels.map((l) => l.name.trim().toLowerCase());
            const duplicateName = names.find((name, i) => names.indexOf(name) !== i);
            if (duplicateName) {
                return formatMessage({id: 'admin.classification_markings.error.duplicate_name', defaultMessage: 'Classification level names must be unique. Duplicate: {name}'}, {name: duplicateName.toUpperCase()});
            }
            if (globalBanner.enabled && !globalBanner.level_id) {
                return formatMessage(msg.errorGlobalBannerNoLevel);
            }
            if (globalBanner.level_id && !levels.some((l) => l.id === globalBanner.level_id)) {
                return formatMessage(msg.errorGlobalBannerLevelMissing);
            }
        }
        return null;
    }, [enabled, levels, globalBanner, formatMessage]);

    const persistLevels = useCallback(async (): Promise<void> => {
        levelWriteRef.current = null;
        const effectiveBanner: GlobalBannerConfig = enabled ? globalBanner : {...DEFAULT_GLOBAL_BANNER};

        // Re-fetch fields at save time to avoid creating duplicates if the
        // initial load missed them (e.g. timing race on mount).
        let templateField = existingField;
        let linkedField = existingLinkedField;
        if (!templateField) {
            templateField = (await fetchClassificationField()).field ?? null;
            if (templateField) {
                setExistingField(templateField);
            }
        }
        if (!linkedField) {
            linkedField = (await fetchLinkedClassificationField(templateField?.id ?? '')).field ?? null;
            if (linkedField) {
                setExistingLinkedField(linkedField);
            }
        }

        if (enabled) {
            // The server refuses deleting the level stored as the server level while
            // a Channels limit reads it, so when that level is being deleted, the
            // replacement is written before the levels PATCH. A replacement the
            // server doesn't have yet (a level added or a preset applied in this
            // save) can't be written until that PATCH adds it, so it keeps the
            // usual order.
            const storedLevelId = initialGlobalBanner.level_id;
            const draftLevelId = effectiveBanner.level_id;
            const serverOptions = (templateField?.attrs?.options as PropertyFieldOption[] | undefined) ?? [];
            const draftOnServer = !draftLevelId || serverOptions.some((o) => o.id === draftLevelId);
            const levelBeforePatchField = templateField && storedLevelId && draftLevelId !== storedLevelId &&
                !levels.some((l) => l.id === storedLevelId) && draftOnServer ? linkedField : null;
            if (levelBeforePatchField) {
                levelWriteRef.current = {fieldId: levelBeforePatchField.id, levelId: draftLevelId, draftLevelId, beforeLevelsPatch: true};
                const savedValues = await saveUpsertSystemValue(levelBeforePatchField.id, draftLevelId || null);

                // Moved now, not at the end of the save: if a later step fails,
                // the baseline must match what's stored, or re-picking the old
                // level reads as no change and its write is skipped.
                setInitialGlobalBanner((b) => ({...b, level_id: draftLevelId}));
                dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: savedValues}});
            }

            let savedTemplate: PropertyField;
            if (templateField) {
                savedTemplate = await savePatchField(templateField.id, levels);
            } else {
                savedTemplate = await saveCreateField(levels);
            }
            const result = processClassificationField(savedTemplate);

            // Remap banner level_id: pending_ IDs are stripped on save and the
            // server generates new ones. Match by rank to resolve the real ID.
            const resolvedBanner = {...effectiveBanner};
            if (resolvedBanner.level_id) {
                const oldLevel = levels.find((l) => l.id === resolvedBanner.level_id);
                if (oldLevel) {
                    const newLevel = result.levels.find((l) => l.rank === oldLevel.rank);
                    if (newLevel) {
                        resolvedBanner.level_id = newLevel.id;
                    }
                }
            }

            // Create/patch linked field with empty actions first, upsert the
            // selected value, then activate the banner — ensures the banner
            // never points at a stale option if the value write fails.
            const disabledBanner: GlobalBannerConfig = {...DEFAULT_GLOBAL_BANNER};
            let savedLinked: PropertyField;
            if (linkedField) {
                savedLinked = await savePatchLinkedField(linkedField.id, disabledBanner);
            } else {
                savedLinked = await saveCreateLinkedField(savedTemplate.id, disabledBanner);
            }

            // The banner is off on the server until the re-enable below, so a
            // failure past here must leave turning it on as a pending change.
            setInitialGlobalBanner((b) => ({...b, enabled: false}));

            // Written whatever the banner state, since the level also caps
            // channels. validate() lets it be cleared only while the banner is off.
            if (!levelBeforePatchField && resolvedBanner.level_id !== initialGlobalBanner.level_id) {
                let savedValues;
                levelWriteRef.current = {fieldId: savedLinked.id, levelId: resolvedBanner.level_id, draftLevelId: effectiveBanner.level_id, beforeLevelsPatch: false};
                try {
                    savedValues = await saveUpsertSystemValue(savedLinked.id, resolvedBanner.level_id || null);
                } catch (err) {
                    // A refused write (e.g. a level below channels it limits)
                    // leaves the stored value as it was, so put back the banner
                    // that showed it, unless the template save above removed
                    // that level: a banner must never point at a stale option.
                    const previousActions = (linkedField?.attrs?.actions as string[] | undefined) ?? [];
                    if (linkedField && previousActions.includes(DISPLAY_BANNER_TOP)) {
                        try {
                            const storedLevelId = await fetchSystemClassificationValue(linkedField.id);
                            if (storedLevelId && result.levels.some((l) => l.id === storedLevelId)) {
                                const restored = actionsToGlobalBanner(previousActions, storedLevelId);
                                await savePatchLinkedField(linkedField.id, restored);
                                setInitialGlobalBanner(restored);
                            }
                        } catch (restoreErr: unknown) {
                            console.error('ClassificationMarkings-restore-banner: ', restoreErr); // eslint-disable-line no-console
                        }
                    }
                    throw err;
                }
                setInitialGlobalBanner((b) => ({...b, level_id: resolvedBanner.level_id}));
                dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: savedValues}});
            }
            if (resolvedBanner.enabled) {
                savedLinked = await savePatchLinkedField(savedLinked.id, resolvedBanner);
                setInitialGlobalBanner(resolvedBanner);
            }

            // Created on the transition into enabled, not on every save: an admin who
            // removed the Channels resource from the attribute page must not have it
            // reinstated by an unrelated save here.
            //
            // Push saved fields into Redux eagerly so the banner updates atomically
            // rather than waiting for out-of-order WS events.
            const existingChannelField = (await fetchChannelClassificationField(savedTemplate.id)).field;
            let channelField = existingChannelField;
            if (!channelField && !initialEnabled) {
                channelField = await saveCreateChannelLinkedField(savedTemplate.id, channelLimitAvailable);
            }
            dispatch({
                type: PropertyTypes.RECEIVED_PROPERTY_FIELDS,
                data: {fields: channelField ? [savedTemplate, savedLinked, channelField] : [savedTemplate, savedLinked]},
            });

            // Clearance user field: create or delete to match the checkbox. The
            // template exists now (savedTemplate), which the linked field
            // requires — this is why creation is deferred to save. Re-fetch to
            // avoid duplicating if the initial load missed it. ABAC-gated to
            // match the section's visibility.
            if (abacEnabled) {
                // Delete every match, not just the first: this UI creates one, but a
                // second linked field made another way would otherwise survive and
                // reappear on reload while enforcement records itself as disabled.
                const currentClearance = (await fetchUserLinkedFields(savedTemplate.id)).fields;
                if (clearanceEnabled && currentClearance.length === 0) {
                    const savedClearance = await saveCreateUserLinkedField(savedTemplate.id, CLEARANCE_FIELD_NAME, CLEARANCE_FIELD_DISPLAY_NAME);
                    dispatch({type: PropertyTypes.RECEIVED_PROPERTY_FIELDS, data: {fields: [savedClearance]}});
                } else if (!clearanceEnabled) {
                    for (const cf of currentClearance) {
                        await saveDeleteUserLinkedField(cf.id); // eslint-disable-line no-await-in-loop
                        dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: cf.id}});
                    }
                }
            }

            setExistingField(savedTemplate);
            setExistingLinkedField(savedLinked);
            setChannelField(channelField ?? null);
            setInitialClearanceEnabled(clearanceEnabled);
            setLevels(result.levels);
            setInitialLevels(result.levels);
            setPresetId(result.presetId);
            setGlobalBanner(resolvedBanner);
            setInitialGlobalBanner(resolvedBanner);
            setInitialEnabled(true);
        } else if (templateField) {
            // Linked fields must be deleted before the template (deletion protection).
            // Order: post fields -> channel field -> clearance user field -> system field -> template.
            // Not gated on post attributes: a post field applied while they were on
            // outlives the flag or licence, and would block the template delete below.
            const postFields = await fetchPostLinkedFields(templateField.id);
            for (const pf of postFields) {
                await saveDeletePostLinkedField(pf.id); // eslint-disable-line no-await-in-loop
                dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: pf.id}});
            }

            const channelField = (await fetchChannelClassificationField(templateField.id)).field;
            if (channelField) {
                await saveDeleteChannelLinkedField(channelField.id);
                dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: channelField.id}});
            }

            // Not ABAC-gated, unlike the create path: a clearance field created
            // while ABAC was on outlives the setting, and leaving it behind makes
            // the template delete below fail on its dependents.
            const clearanceFields = (await fetchUserLinkedFields(templateField.id)).fields;
            for (const cf of clearanceFields) {
                await saveDeleteUserLinkedField(cf.id); // eslint-disable-line no-await-in-loop
                dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: cf.id}});
            }
            if (linkedField) {
                await saveDeleteLinkedField(linkedField.id);
                dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: linkedField.id}});
            }
            await saveDeleteField(templateField.id);
            dispatch({type: PropertyTypes.PROPERTY_FIELD_DELETED, data: {fieldId: templateField.id}});

            setExistingField(null);
            setExistingLinkedField(null);
            setChannelField(null);
            setClearanceEnabled(false);
            setInitialClearanceEnabled(false);
            setInitialEnabled(false);
            setInitialLevels([]);
            setLevels([]);
            setPresetId(PRESET_EMPTY);
            setCachedCustomLevels([]);
            setGlobalBanner({...DEFAULT_GLOBAL_BANNER});
            setInitialGlobalBanner({...DEFAULT_GLOBAL_BANNER});
        }
    }, [enabled, initialEnabled, abacEnabled, channelLimitAvailable, clearanceEnabled, existingField, existingLinkedField, levels, globalBanner, initialGlobalBanner, dispatch]);

    const save = useCallback(async () => {
        setSaving(true);
        try {
            await persistLevels();
            dispatch(setNavigationBlocked(false));
        } catch (err: unknown) {
            const clientErr = err as ClientError;
            if (clientErr.server_error_id === PROPERTY_FIELD_NAME_CONFLICT_ERROR_ID) {
                setSaveError(formatMessage(msg.errorCreateNameConflict, {error: clientErr.message}));
            } else if (clientErr.server_error_id === PROPERTY_FIELD_OPTION_IN_USE_ERROR_ID) {
                setSaveError(formatMessage(msg.errorLevelInUse));
                reloadLevels();
            } else if (isValueRulesRefusal(clientErr.server_error_id)) {
                // The notice says what the server's message does (a count and channel
                // IDs), so with a notice only a short line shows by Save.
                let explained = false;
                const levelWrite = levelWriteRef.current;
                if (rulesEnabled && levelWrite && clientErr.server_error_id === SERVER_VALUE_REFUSED_ERROR_ID) {
                    // Refused before the levels PATCH, the server still holds every stored
                    // level under its stored name, including ones deleted or renamed only in
                    // the draft, so channels are named from the stored levels.
                    const namedLevels = levelWrite.beforeLevelsPatch ? initialLevels : levels;
                    const breaches = await loadChannelsAboveLevel({
                        request: serverValueRequest(levelWrite.fieldId, levelWrite.levelId),
                        level: levels.find((l) => l.id === levelWrite.draftLevelId)?.name.trim() ?? '',
                        optionNames: Object.fromEntries(namedLevels.map((l) => [l.id, l.name.trim()])),
                        lockedBy: loweringLock(channelField),
                    });
                    if (breaches) {
                        setLevelBreaches({draftLevelId: levelWrite.draftLevelId, breaches});
                        explained = true;
                    }
                }
                setSaveError(explained ? formatMessage(msg.errorServerLevelRefused) : clientErr.message);
            } else if (clientErr.status_code === 409) {
                setSaveError(formatMessage(msg.errorDeleteHasDependents));
            } else {
                const message = err instanceof Error ? err.message : 'An error occurred while saving';
                setSaveError(message);
            }
        } finally {
            setSaving(false);
        }
    }, [persistLevels, dispatch, formatMessage, reloadLevels, rulesEnabled, levels, initialLevels, channelField]);

    const handleSave = useCallback(async () => {
        setSaveError(undefined);
        setLevelBreaches(null);

        const validationError = validate();
        if (validationError) {
            setSaveError(validationError);
            return;
        }

        // Turning classification off deletes the Classification attribute with every
        // value set on channels and posts, and every user's clearance, so ask first,
        // as removing Channels or Posts on the attribute page does.
        if (initialEnabled && !enabled && existingField) {
            // The save deletes clearance fields whatever ABAC says, but the page
            // only looks them up while ABAC is on, so look again to word the prompt.
            let deletesClearance = initialClearanceEnabled;
            try {
                deletesClearance = (await fetchUserLinkedFields(existingField.id)).fields.length > 0;
            } catch {
                // Keep what the page loaded with.
            }
            setDisableDeletesClearance(deletesClearance);
            setConfirmDisable(true);
            return;
        }

        await save();
    }, [validate, initialEnabled, enabled, existingField, initialClearanceEnabled, save]);

    const handleConfirmDisable = useCallback(() => {
        setConfirmDisable(false);
        save();
    }, [save]);

    const handleCancelDisable = useCallback(() => {
        setConfirmDisable(false);
    }, []);

    if (loading) {
        return (
            <div className='wrapper--fixed'>
                <AdminHeader>
                    <FormattedMessage {...msg.pageTitle}/>
                </AdminHeader>
                <AdminWrapper>
                    <LoadingScreen/>
                </AdminWrapper>
            </div>
        );
    }

    if (loadError) {
        return (
            <div className='wrapper--fixed'>
                <AdminHeader>
                    <FormattedMessage {...msg.pageTitle}/>
                </AdminHeader>
                <AdminWrapper>
                    <SectionNotice
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.classification_markings.load_error'
                                defaultMessage='Failed to load classification markings: {error}'
                                values={{error: loadError}}
                            />
                        }
                    />
                </AdminWrapper>
            </div>
        );
    }

    // A conflicting field can be neither adopted nor replaced, and the teardown on
    // disable would delete whatever owns it, so the whole page stops editing.
    const readOnly = disabled || fieldConflict !== null;

    return (
        <div className='wrapper--fixed'>
            <AdminHeader>
                <FormattedMessage {...msg.pageTitle}/>
            </AdminHeader>
            <AdminWrapper>
                {fieldConflict && (
                    <InformationNoticeWrapper>
                        <SectionNotice
                            type='danger'
                            title={<FormattedMessage {...msg.conflictTitle}/>}
                            description={formatMessage(conflictMessageByKind[fieldConflict.kind], {name: fieldConflict.field.name})}
                        />
                    </InformationNoticeWrapper>
                )}
                {/* Only true while nothing enforces the levels. The clearance attribute
                    feeds a membership policy, so once it is on the markings do decide
                    access and this notice would contradict the section below. */}
                {!clearanceEnabled && (
                    <InformationNoticeWrapper>
                        <SectionNotice
                            type='warning'
                            icon={<Icon glyph={<InformationOutlineIcon/>}/>}
                            title={<FormattedMessage {...msg.informationalNoticeTitle}/>}
                            description={formatMessage(msg.informationalNoticeBody)}
                        />
                    </InformationNoticeWrapper>
                )}
                <form
                    className='form-horizontal'
                    onSubmit={(e) => e.preventDefault()}
                >
                    <BooleanSetting
                        id='classificationEnabled'
                        label={<FormattedMessage {...msg.enableTitle}/>}
                        value={enabled}
                        onChange={handleClassificationEnabledChange}
                        disabled={readOnly}
                        setByEnv={false}
                        helpText={(
                            <>
                                <FormattedMessage {...msg.enableDescription}/>
                                {postAttributesEnabled && (
                                    <div data-testid='classificationPostsHint'>
                                        {initialEnabled ? (
                                            <FormattedMessage
                                                {...msg.postsHint}
                                                values={{link: attributeManagementLink}}
                                            />
                                        ) : (
                                            <FormattedMessage {...msg.postsHintNotSaved}/>
                                        )}
                                    </div>
                                )}
                            </>
                        )}
                        trueText={(
                            <FormattedMessage
                                id='admin.classification_markings.enable.true'
                                defaultMessage='True'
                            />
                        )}
                        falseText={(
                            <FormattedMessage
                                id='admin.classification_markings.enable.false'
                                defaultMessage='False'
                            />
                        )}
                    />
                    {enabled && (
                        <Setting
                            inputId='DropdownInput_classificationPreset'
                            label={<FormattedMessage {...msg.presetTitle}/>}
                            helpText={<FormattedMessage {...msg.presetDescription}/>}
                            setByEnv={false}
                        >
                            <PresetDropdownWrapper>
                                <DropdownInput
                                    className='classificationPresetDropdownFieldset'
                                    name='classificationPreset'
                                    testId='classificationPreset'
                                    options={presetDropdownOptions}
                                    value={presetDropdownValue}
                                    onChange={handlePresetDropdownChange}
                                    isDisabled={readOnly}
                                    isClearable={false}
                                    menuPortalTarget={document.body}
                                    styles={classificationPresetDropdownStyles}
                                />
                            </PresetDropdownWrapper>
                        </Setting>
                    )}
                    {enabled && abacEnabled && (
                        <Setting
                            inputId='clearanceAttribute'
                            label={<FormattedMessage {...msg.clearanceTitle}/>}
                            helpText={
                                <FormattedMessage
                                    {...msg.clearanceHelp}
                                    values={{link: membershipPolicyLink}}
                                />
                            }
                            setByEnv={false}
                        >
                            <Checkbox
                                data-testid='clearanceAttributeCheckbox'
                                checked={clearanceEnabled}
                                onChange={handleClearanceChange}
                                disabled={readOnly || clearanceConflict !== null}
                            >
                                <FormattedMessage {...msg.clearanceCheckbox}/>
                            </Checkbox>
                            {clearanceConflict && (
                                <InformationNoticeWrapper>
                                    <SectionNotice
                                        type='danger'
                                        title={<FormattedMessage {...msg.conflictClearanceTitle}/>}
                                        description={formatMessage(msg.conflictClearance, {name: clearanceConflict.name})}
                                    />
                                </InformationNoticeWrapper>
                            )}
                            {/* Suppressed while the blocking conflict above is showing: the
                                checkbox is disabled then, so nothing would be created and
                                this notice would describe an outcome that cannot happen. */}
                            {!clearanceConflict && clearanceTemplateConflict && (
                                <InformationNoticeWrapper>
                                    <SectionNotice
                                        type='warning'
                                        title={<FormattedMessage {...msg.clearanceTemplateWarningTitle}/>}
                                        description={formatMessage(msg.clearanceTemplateWarning, {name: clearanceTemplateConflict.name})}
                                    />
                                </InformationNoticeWrapper>
                            )}
                        </Setting>
                    )}
                </form>

                {enabled && (
                    <AdminPanel
                        id='classification_levels'
                        title={msg.levelsTitle}
                        subtitle={msg.levelsDescription}
                    >
                        <ClassificationLevelsBody>
                            <ClassificationLevelsTable
                                levels={levels}
                                updateLevel={updateLevel}
                                deleteLevel={requestDeleteLevel}
                                removalGuard={removalGuard}
                                onReorder={handleReorder}
                                disabled={readOnly}
                            />
                            {!readOnly && (
                                <AddLevelButton onClick={addLevel}>
                                    <PlusIcon size={14}/>
                                    <FormattedMessage {...msg.levelsAdd}/>
                                </AddLevelButton>
                            )}
                        </ClassificationLevelsBody>
                    </AdminPanel>
                )}

                {enabled && (
                    <GlobalClassificationIndicators
                        levels={levels}
                        globalBanner={globalBanner}
                        disabled={readOnly}
                        onChange={handleGlobalBannerChange}
                        channelsCapped={channelsCapped}
                        levelNotice={levelBreaches && levelBreaches.draftLevelId === globalBanner.level_id ? (
                            <ChannelsAboveLevelNotice
                                breaches={levelBreaches.breaches}
                                kind='server_level'
                            />
                        ) : undefined}
                    />
                )}
            </AdminWrapper>

            <SaveChangesPanel
                saving={saving}
                saveNeeded={hasChanges}
                onClick={handleSave}
                serverError={saveError ? <DangerText>{saveError}</DangerText> : undefined}
                isDisabled={saving || readOnly}
                savingMessage={formatMessage({id: 'admin.classification_markings.saving', defaultMessage: 'Saving...'})}
            />

            <ConfirmModal
                show={confirmPresetSwitch !== null}
                title={formatMessage({id: 'admin.classification_markings.preset_switch.title', defaultMessage: 'Change classification preset?'})}
                message={formatMessage({id: 'admin.classification_markings.preset_switch.message', defaultMessage: 'Changing the classification preset will affect all existing classifications across the system. Any channels, files, or other resources marked with the current classification levels may lose their markings.'})}
                confirmButtonText={formatMessage({id: 'admin.classification_markings.preset_switch.confirm', defaultMessage: 'Change preset'})}
                destructive={true}
                onConfirm={handleConfirmPresetSwitch}
                onCancel={handleCancelPresetSwitch}
                onExited={handleCancelPresetSwitch}
            />
            <ConfirmModal
                show={confirmDisable}
                title={formatMessage({id: 'admin.classification_markings.disable_confirm.title', defaultMessage: 'Turn off Classification Markings?', description: 'Title of the confirmation modal shown in System Console > Classification Markings when saving with Classification Markings turned off; phrased as a question.'})}
                message={disableDeletesClearance ? formatMessage({id: 'admin.classification_markings.disable_confirm.message_with_clearance', defaultMessage: 'This deletes the Classification attribute, every classification set on channels and posts, and every user\'s clearance. It cannot be undone from Mattermost.', description: 'Body of the confirmation modal shown before turning Classification Markings off, when the linked Classification clearance user attribute exists. Saving deletes the Classification attribute, every classification value set on channels and posts, and every user\'s clearance value.'}) : formatMessage({id: 'admin.classification_markings.disable_confirm.message', defaultMessage: 'This deletes the Classification attribute and every classification set on channels and posts. It cannot be undone from Mattermost.', description: 'Body of the confirmation modal shown before turning Classification Markings off. Saving deletes the Classification attribute and every classification value set on channels and posts.'})}
                confirmButtonText={formatMessage({id: 'admin.classification_markings.disable_confirm.confirm', defaultMessage: 'Turn off and delete values', description: 'Destructive confirm button of the modal shown before turning Classification Markings off; it turns the feature off and deletes the classification values on posts and channels.'})}
                destructive={true}
                onConfirm={handleConfirmDisable}
                onCancel={handleCancelDisable}
                onExited={handleCancelDisable}
            />

            <ConfirmModal
                show={confirmClearLevel}
                title={formatMessage(msg.clearLevelTitle)}
                message={formatMessage(msg.clearLevelMessage)}
                confirmButtonText={formatMessage(msg.clearLevelConfirm)}
                destructive={true}
                onConfirm={handleConfirmClearLevel}
                onCancel={handleCancelClearLevel}
                onExited={handleCancelClearLevel}
            />
        </div>
    );
}
