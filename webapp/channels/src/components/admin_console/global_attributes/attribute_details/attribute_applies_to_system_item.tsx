// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState, type JSX} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {ChevronDownIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import AttributeValueControl from 'components/admin_console/team_channel_settings/channel/details/attribute_value_control';

import {resourceTypeLabels, type AttributeAppliesToSystemItemProps} from './attribute_applies_to_constants';
import ResourceTypeIcon from './resource_type_icon';

import {ChannelsAboveLevelNotice} from '../applies_to/channels/channels_above_level';

import '../applies_to/channels/channels_resource_settings.scss';
import './attribute_applies_to_item.scss';

const BODY_ID = 'attribute-applies-to-system-panel';
const VALUE_ID = 'attributeSystemValue';
const VALUE_HELP_ID = 'attributeSystemValueHelp';

// The System row of the Applies-to list: the server's own value of the
// attribute. Same expand/collapse shape as the Posts row.
function AttributeAppliesToSystemItem({
    disabled = false,
    lockedTooltip,
    onRemove,
    field,
    value,
    onValueChange,
    licensed,
    valueDeferred = false,
    breaches,
}: AttributeAppliesToSystemItemProps): JSX.Element {
    const {formatMessage} = useIntl();
    const [isOpen, setIsOpen] = useState(false);

    // A refusal explained here must be seen, even in a row left collapsed.
    const [shownBreaches, setShownBreaches] = useState(breaches);
    if (breaches !== shownBreaches) {
        setShownBreaches(breaches);
        if (breaches) {
            setIsOpen(true);
        }
    }

    const label = formatMessage(resourceTypeLabels.system);
    const toggleLabel = formatMessage(isOpen ? messages.collapseLabel : messages.expandLabel, {label});

    const toggleButton = (
        <button
            type='button'
            className='AttributeAppliesToItem__toggle'
            onClick={() => setIsOpen((prev) => !prev)}
            disabled={disabled}
            aria-expanded={isOpen}
            aria-controls={BODY_ID}
            aria-label={toggleLabel}
            data-testid='attributeAppliesToRow-system-toggle'
        >
            <ChevronDownIcon
                size={16}
                className={classNames('AttributeAppliesToItem__chevron', {'AttributeAppliesToItem__chevron--open': isOpen})}
            />
            <span className='AttributeAppliesToItem__name'>
                <ResourceTypeIcon type='system'/>
                <span className='AttributeAppliesToItem__label'>{label}</span>
            </span>
        </button>
    );

    let body;
    if (valueDeferred) {
        body = (
            <p className='ChannelsResourceSettings__help'>
                <FormattedMessage {...messages.valueDeferred}/>
            </p>
        );
    } else {
        body = (
            <div className='ChannelsResourceSettings__field'>
                <label
                    className='ChannelsResourceSettings__label'
                    htmlFor={VALUE_ID}
                >
                    <FormattedMessage {...messages.valueLabel}/>
                </label>
                <div className='ChannelsResourceSettings__control'>
                    <AttributeValueControl
                        id={VALUE_ID}
                        field={field}
                        value={value}
                        onChange={onValueChange}
                        label={formatMessage(messages.valueLabel)}
                        disabled={disabled || !licensed}
                        describedBy={licensed ? undefined : VALUE_HELP_ID}
                    />
                    {!licensed && (
                        <p
                            id={VALUE_HELP_ID}
                            className='ChannelsResourceSettings__help'
                        >
                            <FormattedMessage {...messages.licenseHint}/>
                        </p>
                    )}
                    {breaches && value === breaches.request.value?.value && (
                        <ChannelsAboveLevelNotice
                            breaches={breaches}
                            kind='server_level'
                        />
                    )}
                </div>
            </div>
        );
    }

    return (
        <div
            className={classNames('AttributeAppliesToItem', {'AttributeAppliesToItem--open': isOpen})}
            data-testid='attributeAppliesToRow-system'
        >
            <div className='AttributeAppliesToItem__header'>
                {lockedTooltip ? (
                    <WithTooltip title={lockedTooltip}>
                        <span
                            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- WithTooltip's useFocus only fires on its cloned child; without this the disabled toggle is unreachable by keyboard, so the tooltip explaining the lock is mouse-only
                            tabIndex={0}
                            data-testid='attributeAppliesToRow-system-toggleLockWrap'
                        >
                            {toggleButton}
                        </span>
                    </WithTooltip>
                ) : toggleButton}
                {isOpen && (
                    <Button
                        type='button'
                        emphasis='tertiary'
                        destructive={true}
                        size='small'
                        className='AttributeAppliesToItem__remove'
                        onClick={onRemove}
                        disabled={disabled}
                        data-testid='attributeAppliesToRow-system-remove'
                    >
                        <FormattedMessage {...messages.removeLabel}/>
                    </Button>
                )}
            </div>
            {isOpen && (
                <div
                    id={BODY_ID}
                    role='region'
                    aria-label={label}
                    className='AttributeAppliesToItem__body'
                    data-testid='attributeAppliesToRow-system-body'
                >
                    <div className='ChannelsResourceSettings'>
                        {body}
                    </div>
                </div>
            )}
        </div>
    );
}

export default AttributeAppliesToSystemItem;

const messages = defineMessages({
    expandLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.expand', defaultMessage: 'Expand {label}'},
    collapseLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.collapse', defaultMessage: 'Collapse {label}'},
    removeLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.remove', defaultMessage: 'Remove resource'},
    valueLabel: {id: 'admin.global_attributes.attribute_details.applies_to.system.value_label', defaultMessage: 'Value'},
    valueDeferred: {id: 'admin.global_attributes.attribute_details.applies_to.system.value_deferred', defaultMessage: 'The value can be set once this attribute is saved.'},
    licenseHint: {id: 'admin.global_attributes.applies_to.value_rules.license_hint', defaultMessage: 'Changing this needs an Enterprise Advanced license.'},
});
