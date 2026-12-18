// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback, useEffect, useMemo, useState} from 'react';
import {FormattedMessage, defineMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {PropertyTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE} from 'mattermost-redux/constants/properties';
import {getLicense, isChannelAttributesRequiredEnabled} from 'mattermost-redux/selectors/entities/general';
import {allowedOptions, getPropertyFieldLabel, isPropertyFieldRequired, isPropertyValueSet, optionListWithheld} from 'mattermost-redux/utils/property_utils';

import {hasEditor} from 'components/channel_attributes/channel_attribute_editor_support';
import useCanSetChannelAttributes from 'components/common/hooks/useCanSetChannelAttributes';
import useChannelAttributes from 'components/common/hooks/useChannelAttributes';
import useChannelBoundsParents from 'components/common/hooks/useChannelBoundsParents';
import useResolvedChannelAttributes from 'components/common/hooks/useResolvedChannelAttributes';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import AttributeValueControl, {fieldOptions} from './attribute_value_control';
import type {AttributeControlValue} from './attribute_value_control';

import './channel_attributes_settings.scss';

export type PendingChannelAttributeValue = AttributeControlValue;

export type MissingRequiredChannelAttribute = {
    fieldId: string;
    label: string;

    // The channel had a value and this page's pending edits remove it, as
    // opposed to a channel that never had one (e.g. one being unarchived).
    cleared: boolean;
};

type Props = {
    channelId: string;
    isDisabled?: boolean;

    /** Locks the controls during a save without changing what is reported as missing. */
    isSaving?: boolean;
    onChange: (values: Record<string, PendingChannelAttributeValue>) => void;

    // Required attributes this page can edit that would be saved without a
    // value. The page decides whether they block Save.
    onMissingRequiredChange?: (missing: MissingRequiredChannelAttribute[]) => void;

    // True while the fields or this channel's values are still loading, so
    // onMissingRequiredChange's empty list can't yet be trusted.
    onCheckingRequiredChange?: (checking: boolean) => void;

    // True when this channel's values failed to load, so whether anything
    // required is missing is unknown rather than "nothing".
    onRequiredCheckFailedChange?: (failed: boolean) => void;

    // Marks each attribute in onMissingRequiredChange's list while the page
    // holds back Save because of them.
    showRequiredErrors?: boolean;

    // The page's values go out with a restore of this archived channel, which
    // may fill a missing required value no ordinary write could.
    restoring?: boolean;
};

function samePropertyValue(a: unknown, b: unknown): boolean {
    if (!isPropertyValueSet(a) || !isPropertyValueSet(b)) {
        return !isPropertyValueSet(a) && !isPropertyValueSet(b);
    }
    if (Array.isArray(a) && Array.isArray(b)) {
        return a.length === b.length && [...a].sort().join('\n') === [...b].sort().join('\n');
    }
    return a === b;
}

/**
 * The bulk-remediation surface for MM-70717: a sysadmin can set every channel
 * attribute's value for this one channel directly, instead of visiting each
 * channel from the notify-admins flow or the missing-values list.
 *
 * Edits are batched under the page's own Save (unlike the Channel Info RHS
 * editor, which saves per-field immediately) -- this page already commits
 * every other section's edits together, and these controls should behave the
 * same way. The controls themselves reuse the same building blocks Global
 * Attributes and Channel Info use: a bordered dropdown with wrapping value
 * chips for select/multiselect/rank, and the hierarchical picker for graph.
 */
const ChannelAttributesSettings = ({channelId, isDisabled, isSaving, onChange, onMissingRequiredChange, onCheckingRequiredChange, onRequiredCheckFailedChange, showRequiredErrors, restoring}: Props) => {
    const dispatch = useDispatch();

    const {enabled, loading: fieldsLoading, fields} = useChannelAttributes();
    const requiredEnforced = useSelector(isChannelAttributesRequiredEnabled);

    // Fields are warmed by useChannelAttributes; this channel's own values are
    // not fetched anywhere on this page, so they need their own warm-up here.
    const [valuesLoaded, setValuesLoaded] = useState(false);
    const [valuesFailed, setValuesFailed] = useState(false);
    useEffect(() => {
        if (!enabled) {
            return;
        }
        setValuesLoaded(false);
        setValuesFailed(false);
        Client4.getPropertyValues(ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE, channelId).then((values) => {
            if (values && values.length > 0) {
                dispatch({
                    type: PropertyTypes.RECEIVED_PROPERTY_VALUES,
                    data: {values},
                });
            }
            setValuesLoaded(true);
        }).catch(() => {
            // Fields still render with "Not set"; a fetch failure here should
            // not hide the whole section. It also must not read as "every value
            // empty", which would block Save on a channel that is fully set.
            setValuesFailed(true);
            setValuesLoaded(true);
        });
    }, [enabled, channelId, dispatch]);

    const attributes = useResolvedChannelAttributes(channelId);

    // Same check Channel Info uses: source-managed fields and permission
    // tiers above the viewer are shown read-only, since the server would
    // refuse the write.
    const canSet = useCanSetChannelAttributes(channelId);
    const enforced = isMinimumEnterpriseAdvancedLicense(useSelector(getLicense));
    const parents = useChannelBoundsParents(fields);
    const writeKind = restoring ? 'fill_missing' : 'standard';

    const [pending, setPending] = useState<Record<string, PendingChannelAttributeValue>>({});

    const savedValues = useMemo(() => new Map(attributes.map(({field, value}) => [field.id, value?.value])), [attributes]);

    // An edit that lands back on the saved value is dropped rather than
    // sent: the server refuses some same-value writes (e.g. under a
    // directional change policy), which would fail the whole save.
    const handleFieldChange = useCallback((fieldId: string, value: PendingChannelAttributeValue) => {
        setPending((prev) => {
            const next = {...prev};
            if (samePropertyValue(value, savedValues.get(fieldId))) {
                Reflect.deleteProperty(next, fieldId);
            } else {
                next[fieldId] = value;
            }
            onChange(next);
            return next;
        });
    }, [onChange, savedValues]);

    // Empty until the channel's values load, so a slow fetch never reads as
    // every required attribute being unset. A failed fetch counts the same:
    // it must not block Save on a channel that is fully set. Only attributes
    // this admin can fill here are listed.
    const missingRequired = useMemo<MissingRequiredChannelAttribute[]>(() => {
        if (!enabled || !requiredEnforced || !valuesLoaded || valuesFailed || isDisabled) {
            return [];
        }
        return attributes.flatMap(({field, value}) => {
            if (!isPropertyFieldRequired(field) || !hasEditor(field) || !canSet(field)) {
                return [];
            }

            // On an active channel nothing can give a locked field a value (a
            // set_on_create one, or one whose option list was withheld), so it
            // can't hold back Save. A restore is refused without it, so there it
            // must.
            if (!restoring && allowedOptions(field, fieldOptions(field), {enforced}).locked) {
                return [];
            }
            const savedSet = isPropertyValueSet(value?.value);
            const effective = field.id in pending ? pending[field.id] : value?.value;
            if (isPropertyValueSet(effective)) {
                return [];
            }
            return [{fieldId: field.id, label: getPropertyFieldLabel(field), cleared: savedSet}];
        });
    }, [enabled, requiredEnforced, valuesLoaded, valuesFailed, isDisabled, attributes, pending, canSet, enforced, restoring]);

    const missingRequiredKey = missingRequired.map((m) => `${m.fieldId}:${m.cleared}`).join(',');
    useEffect(() => {
        onMissingRequiredChange?.(missingRequired);

        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [missingRequiredKey, onMissingRequiredChange]);
    useEffect(() => {
        return () => onMissingRequiredChange?.([]);
    }, [onMissingRequiredChange]);

    const checkingRequired = Boolean(enabled && requiredEnforced && !isDisabled && (fieldsLoading || !valuesLoaded));
    useEffect(() => {
        onCheckingRequiredChange?.(checkingRequired);
    }, [checkingRequired, onCheckingRequiredChange]);
    useEffect(() => {
        return () => onCheckingRequiredChange?.(false);
    }, [onCheckingRequiredChange]);

    const requiredCheckFailed = Boolean(enabled && requiredEnforced && !isDisabled && valuesFailed);
    useEffect(() => {
        onRequiredCheckFailedChange?.(requiredCheckFailed);
    }, [requiredCheckFailed, onRequiredCheckFailedChange]);
    useEffect(() => {
        return () => onRequiredCheckFailedChange?.(false);
    }, [onRequiredCheckFailedChange]);

    if (!enabled || (!fieldsLoading && fields.length === 0)) {
        return null;
    }

    const missingRequiredIds = new Set(missingRequired.map((m) => m.fieldId));

    return (
        <AdminPanel
            id='channel_attributes_settings'
            title={defineMessage({id: 'admin.channel_settings.channel_detail.attributesTitle', defaultMessage: 'Channel attributes'})}
            subtitle={defineMessage({id: 'admin.channel_settings.channel_detail.attributesDescription', defaultMessage: 'Set this channel\'s value for each channel attribute.'})}
        >
            <div
                className='ChannelAttributesSettings AdminPanel__content'
                data-testid='channelAttributesSettings'
            >
                {attributes.map(({field, value}) => {
                    const savedRaw = value?.value;
                    const currentOptionId = typeof savedRaw === 'string' ? savedRaw : undefined;
                    const options = fieldOptions(field);

                    // Same rules as the Channel Info editor. The saved option stays
                    // listed so its chip can render even when a write couldn't pick it.
                    const allowed = allowedOptions(field, options, {stored: savedRaw, enforced, parents, writeKind});
                    const clearable = allowed.clearable;
                    const reachableOptions = options.filter((option) => option.id === currentOptionId || allowed.optionIds.has(option.id));
                    const locked = !canSet(field) || allowed.locked;

                    // Disabled and left out of missing-required: say why, or an empty
                    // required attribute just looks broken.
                    const withheld = optionListWithheld(field);
                    const createOnly = !withheld && valuesLoaded && !valuesFailed && field.mutability === 'set_on_create' && !isPropertyValueSet(savedRaw) && allowed.locked;

                    // Without the saved values an edit can't be merged with them, so a
                    // multiselect change would drop the options already stored.
                    const disabled = Boolean(isDisabled) || Boolean(isSaving) || locked || !valuesLoaded || valuesFailed;
                    const showRequiredError = Boolean(showRequiredErrors) && missingRequiredIds.has(field.id);

                    const rawValue = field.id in pending ? pending[field.id] : (savedRaw ?? null);
                    const label = getPropertyFieldLabel(field);
                    const inputId = `channelAttributesSettings-${field.name}`;
                    const errorId = `${inputId}-error`;
                    const describedBy = showRequiredError ? errorId : undefined;

                    const control = (
                        <AttributeValueControl
                            id={inputId}
                            field={field}
                            value={rawValue}
                            onChange={(next) => handleFieldChange(field.id, next)}
                            label={label}
                            disabled={disabled}
                            invalid={showRequiredError}
                            describedBy={describedBy}
                            options={reachableOptions}
                            clearable={clearable}
                        />
                    );

                    return (
                        <div
                            className={classNames('ChannelAttributesSettings__row', {'ChannelAttributesSettings__row--error': showRequiredError})}
                            key={field.id}
                            data-testid={`channelAttributesSettingsRow-${field.name}`}
                        >
                            <label htmlFor={field.type === 'date' || field.type === 'user' || field.type === 'multiuser' ? undefined : inputId}>
                                {label}
                            </label>
                            {control}
                            {createOnly && (
                                <span className='help-text'>
                                    <FormattedMessage
                                        id='channel_attributes.info.locked_set_on_create'
                                        defaultMessage='This attribute can only be set when a channel is created'
                                    />
                                </span>
                            )}
                            {withheld && (
                                <span className='help-text'>
                                    <FormattedMessage
                                        id='channel_attributes.info.locked_options_omitted'
                                        defaultMessage='This attribute has too many options to be edited here'
                                    />
                                </span>
                            )}
                            {showRequiredError && (
                                <span
                                    id={errorId}
                                    className='ChannelAttributesSettings__error'
                                    data-testid={`channelAttributeRequiredError-${field.name}`}
                                >
                                    <FormattedMessage
                                        id='admin.channel_settings.channel_detail.attributes.required_error'
                                        defaultMessage='This attribute is required. Set a value to save.'
                                    />
                                </span>
                            )}
                        </div>
                    );
                })}
            </div>
        </AdminPanel>
    );
};

export default ChannelAttributesSettings;
