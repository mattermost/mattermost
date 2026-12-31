// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useMemo, useState} from 'react';
import type {MessageDescriptor} from 'react-intl';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import type {AdminPanelExpandedState} from '@mattermost/compass-ui/components/admin-panel';
import {Combobox} from '@mattermost/compass-ui/components/combobox';
import type {ComboboxOption} from '@mattermost/compass-ui/components/combobox';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import AdminPanel from 'components/widgets/admin_console/admin_panel';

import SetByEnv from '../set_by_env';

import './event_bus_settings.scss';

export const eventBusMessages = defineMessages({
    title: {id: 'admin.plugins.eventBus.title', defaultMessage: 'Plugin Event Configuration'},
    subtitle: {id: 'admin.plugins.eventBus.subtitle', defaultMessage: 'Control how plugins exchange events and call each other\'s actions.'},
    actOnBehalf: {id: 'admin.plugins.eventBus.actOnBehalf', defaultMessage: 'Act on behalf of users'},
    actOnBehalfDesc: {id: 'admin.plugins.eventBus.actOnBehalfDesc', defaultMessage: 'Plugins that may call actions and emit events on behalf of a user.'},
    actOnBehalfPlaceholder: {id: 'admin.plugins.eventBus.actOnBehalfPlaceholder', defaultMessage: 'Select plugins or type a plugin ID'},
    actOnBehalfEmpty: {id: 'admin.plugins.eventBus.actOnBehalfEmpty', defaultMessage: 'No installed plugins match. Type a plugin ID to add it.'},
    actOnBehalfAll: {id: 'admin.plugins.eventBus.actOnBehalfAll', defaultMessage: 'All plugins'},
    actOnBehalfAllWarningTitle: {id: 'admin.plugins.eventBus.actOnBehalfAllWarningTitle', defaultMessage: 'Every plugin can act on behalf of users'},
    actOnBehalfAllWarningDesc: {id: 'admin.plugins.eventBus.actOnBehalfAllWarningDesc', defaultMessage: 'This includes plugins installed in the future, which will get this access automatically without review. Select specific plugins instead unless you trust every plugin that may be installed on this server.'},
    maxQueueSize: {id: 'admin.plugins.eventBus.maxQueueSize', defaultMessage: 'Max queue size'},
    maxQueueSizeDesc: {id: 'admin.plugins.eventBus.maxQueueSizeDesc', defaultMessage: 'The maximum number of events a plugin subscription can have waiting to be delivered.'},
    maxWorkers: {id: 'admin.plugins.eventBus.maxWorkers', defaultMessage: 'Max workers'},
    maxWorkersDesc: {id: 'admin.plugins.eventBus.maxWorkersDesc', defaultMessage: 'The maximum number of events a plugin subscription can handle at the same time.'},
    rootRate: {id: 'admin.plugins.eventBus.rootRate', defaultMessage: 'Root rate'},
    rootRateDesc: {id: 'admin.plugins.eventBus.rootRateDesc', defaultMessage: 'How many new chains of events each plugin can start per second.'},
    rootBurst: {id: 'admin.plugins.eventBus.rootBurst', defaultMessage: 'Root burst'},
    rootBurstDesc: {id: 'admin.plugins.eventBus.rootBurstDesc', defaultMessage: 'How many new chains a plugin can start at once before the root rate applies.'},
    rangeError: {id: 'admin.plugins.eventBus.rangeError', defaultMessage: 'Enter a whole number from {min} to {max}.'},
    minError: {id: 'admin.plugins.eventBus.minError', defaultMessage: 'Enter a whole number of at least {min}.'},
});

export type EventBusNumberSetting = 'eventBusMaxQueueSize' | 'eventBusMaxWorkers' | 'eventBusRootRate' | 'eventBusRootBurst';

type NumberField = {
    id: EventBusNumberSetting;
    configKey: string;
    label: MessageDescriptor;
    help: MessageDescriptor;
    min: number;
    max?: number;
};

// Ranges match the server's PluginSettings validation.
const numberFields: NumberField[] = [
    {id: 'eventBusMaxQueueSize', configKey: 'EventBusMaxQueueSize', label: eventBusMessages.maxQueueSize, help: eventBusMessages.maxQueueSizeDesc, min: 1, max: 10000},
    {id: 'eventBusMaxWorkers', configKey: 'EventBusMaxWorkers', label: eventBusMessages.maxWorkers, help: eventBusMessages.maxWorkersDesc, min: 1, max: 24},
    {id: 'eventBusRootRate', configKey: 'EventBusRootRate', label: eventBusMessages.rootRate, help: eventBusMessages.rootRateDesc, min: 1},
    {id: 'eventBusRootBurst', configKey: 'EventBusRootBurst', label: eventBusMessages.rootBurst, help: eventBusMessages.rootBurstDesc, min: 1},
];

function isValidNumber(field: NumberField, value: string): boolean {
    if (!(/^\d+$/).test(value.trim())) {
        return false;
    }
    const parsed = Number(value);
    return parsed >= field.min && (field.max === undefined || parsed <= field.max);
}

export function areEventBusNumbersValid(values: Record<EventBusNumberSetting, string>): boolean {
    return numberFields.every((field) => isValidNumber(field, values[field.id]));
}

// Matches model.EventBusActOnBehalfAllPlugins on the server.
export const ALL_PLUGINS = '*';

export type EventBusPlugin = {
    id: string;
    name?: string;
};

type Props = {
    actOnBehalfPluginIds: string[];
    numbers: Record<EventBusNumberSetting, string>;
    plugins: EventBusPlugin[];
    disabled: boolean;

    // isSetByEnv receives the PluginSettings key, e.g. "EventBusMaxWorkers".
    isSetByEnv: (configKey: string) => boolean;
    onChange: (id: string, value: unknown) => void;
};

const EventBusSettings = ({actOnBehalfPluginIds, numbers, plugins, disabled, isSetByEnv, onChange}: Props) => {
    const intl = useIntl();

    const options = useMemo<ComboboxOption[]>(() => [
        {
            value: ALL_PLUGINS,
            label: intl.formatMessage(eventBusMessages.actOnBehalfAll),
            secondaryLabel: ALL_PLUGINS,
        },
        ...plugins.
            map((plugin) => ({
                value: plugin.id,
                label: plugin.name || plugin.id,
                secondaryLabel: plugin.name && plugin.name !== plugin.id ? plugin.id : undefined,
            })).
            sort((a, b) => a.label.localeCompare(b.label)),
    ], [plugins, intl]);

    const selectedOptions = useMemo<ComboboxOption[]>(() => actOnBehalfPluginIds.
        filter((id) => !options.some((option) => option.value === id)).
        map((id) => ({value: id, label: id})), [actOnBehalfPluginIds, options]);

    const actOnBehalfSetByEnv = isSetByEnv('EventBusActOnBehalfPluginIds');
    const actOnBehalfLabel = intl.formatMessage(eventBusMessages.actOnBehalf);
    const allPluginsAllowed = actOnBehalfPluginIds.includes(ALL_PLUGINS);
    const hasError = !areEventBusNumbersValid(numbers);
    const [expandedState, setExpandedState] = useState<AdminPanelExpandedState>('expanded');

    return (
        <AdminPanel
            id='EventBusSettings'
            className='EventBusSettings'
            title={eventBusMessages.title}
            subtitle={eventBusMessages.subtitle}
            expandable={true}
            expandedState={hasError ? 'expanded' : expandedState}
            onExpandedStateChange={setExpandedState}
            expandLabel={intl.formatMessage({
                id: 'admin.panel.expand',
                defaultMessage: 'Expand section',
            })}
            collapseLabel={intl.formatMessage({
                id: 'admin.panel.collapse',
                defaultMessage: 'Collapse section',
            })}
        >
            <div className='EventBusSettings__rows'>
                <div className='form-group EventBusSettings__row'>
                    <label
                        className='control-label col-sm-4 EventBusSettings__label'
                        htmlFor='eventBusActOnBehalfPluginIds'
                    >
                        {actOnBehalfLabel}
                    </label>
                    <div className='col-sm-8 EventBusSettings__field'>
                        <Combobox
                            id='eventBusActOnBehalfPluginIds'
                            multiple={true}
                            creatable={true}
                            size='medium'
                            options={options}
                            selectedOptions={selectedOptions}
                            value={actOnBehalfPluginIds}
                            onChange={(value) => onChange('eventBusActOnBehalfPluginIds', Array.isArray(value) ? value : [])}
                            disabled={disabled || actOnBehalfSetByEnv}
                            placeholder={intl.formatMessage(eventBusMessages.actOnBehalfPlaceholder)}
                            listboxLabel={actOnBehalfLabel}
                            selectionsLabel={actOnBehalfLabel}
                            emptyMessage={<FormattedMessage {...eventBusMessages.actOnBehalfEmpty}/>}
                            submitOnEnter={false}
                            aria-describedby={allPluginsAllowed ? 'eventBusActOnBehalfPluginIds-help eventBusActOnBehalfPluginIds-warning' : 'eventBusActOnBehalfPluginIds-help'}
                        />
                        <p
                            id='eventBusActOnBehalfPluginIds-help'
                            className='EventBusSettings__help'
                        >
                            <FormattedMessage {...eventBusMessages.actOnBehalfDesc}/>
                        </p>
                        {allPluginsAllowed && (
                            <SectionNotice
                                id='eventBusActOnBehalfPluginIds-warning'
                                type='warning'
                                title={<FormattedMessage {...eventBusMessages.actOnBehalfAllWarningTitle}/>}
                                description={<FormattedMessage {...eventBusMessages.actOnBehalfAllWarningDesc}/>}
                            />
                        )}
                        {actOnBehalfSetByEnv && <SetByEnv/>}
                    </div>
                </div>
                {numberFields.map((field) => {
                    const value = numbers[field.id];
                    const setByEnv = isSetByEnv(field.configKey);
                    const invalid = !isValidNumber(field, value);
                    let error;
                    if (invalid) {
                        error = field.max === undefined ? (
                            <FormattedMessage
                                {...eventBusMessages.minError}
                                values={{min: field.min}}
                            />
                        ) : (
                            <FormattedMessage
                                {...eventBusMessages.rangeError}
                                values={{min: field.min, max: field.max}}
                            />
                        );
                    }

                    return (
                        <div
                            key={field.id}
                            className='form-group EventBusSettings__row'
                        >
                            <label
                                className='control-label col-sm-4 EventBusSettings__label'
                                htmlFor={field.id}
                            >
                                <FormattedMessage {...field.label}/>
                            </label>
                            <div className='col-sm-8 EventBusSettings__field'>
                                <TextInput
                                    id={field.id}
                                    type='number'
                                    inputMode='numeric'
                                    size='medium'
                                    min={field.min}
                                    max={field.max}
                                    step={1}
                                    value={value}
                                    onChange={(e) => onChange(field.id, e.target.value)}
                                    disabled={disabled || setByEnv}
                                    invalid={invalid}
                                    message={error}
                                    aria-describedby={`${field.id}-help`}
                                />
                                <p
                                    id={`${field.id}-help`}
                                    className='EventBusSettings__help'
                                >
                                    <FormattedMessage {...field.help}/>
                                </p>
                                {setByEnv && <SetByEnv/>}
                            </div>
                        </div>
                    );
                })}
            </div>
        </AdminPanel>
    );
};

export default EventBusSettings;
