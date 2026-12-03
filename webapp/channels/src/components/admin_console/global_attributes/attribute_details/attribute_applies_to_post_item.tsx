// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState, type JSX} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {ChevronDownIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {isPropertyValueRulesEnabled} from 'mattermost-redux/selectors/entities/general';

import {resourceTypeLabels, type AttributeAppliesToPostItemProps} from './attribute_applies_to_constants';
import ResourceTypeIcon from './resource_type_icon';

import ValueRulesFields from '../applies_to/value_rules_fields';

import './attribute_applies_to_item.scss';

const BODY_ID = 'attribute-applies-to-post-panel';

// The Posts row of the Applies-to list -- owns its own expand/collapse state
// (deliberately not the shared Accordion component, see the plan's Decisions
// table: AccordionCard renders the row itself from plain data with no slot
// for a child component to own it, and its open-row tracking is by array
// index, which misattributes state when a row is removed from the middle of
// the list). Remove is only reachable once expanded -- there is no
// collapsed-row remove affordance.
function AttributeAppliesToPostItem({
    disabled = false,
    lockedTooltip,
    onRemove,
    rules,
    onRulesChange,
    ordered = false,
    appliesToChannels,
    channelsLimited,
    attributeDisplayName,
}: AttributeAppliesToPostItemProps): JSX.Element {
    const {formatMessage} = useIntl();
    const [isOpen, setIsOpen] = useState(false);

    // Posts have no settings of their own until bounds and mutability can be set.
    const rulesEnabled = useSelector(isPropertyValueRulesEnabled);

    const label = formatMessage(resourceTypeLabels.post);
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
            data-testid='attributeAppliesToRow-post-toggle'
        >
            <ChevronDownIcon
                size={16}
                className={classNames('AttributeAppliesToItem__chevron', {'AttributeAppliesToItem__chevron--open': isOpen})}
            />
            <span className='AttributeAppliesToItem__name'>
                <ResourceTypeIcon type='post'/>
                <span className='AttributeAppliesToItem__label'>{label}</span>
            </span>
        </button>
    );

    return (
        <div
            className={classNames('AttributeAppliesToItem', {'AttributeAppliesToItem--open': isOpen})}
            data-testid='attributeAppliesToRow-post'
        >
            <div className='AttributeAppliesToItem__header'>
                {lockedTooltip ? (
                    <WithTooltip title={lockedTooltip}>
                        <span
                            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- WithTooltip's useFocus only fires on its cloned child; without this the disabled toggle is unreachable by keyboard, so the tooltip explaining the lock is mouse-only
                            tabIndex={0}
                            data-testid='attributeAppliesToRow-post-toggleLockWrap'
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
                        data-testid='attributeAppliesToRow-post-remove'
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
                    data-testid='attributeAppliesToRow-post-body'
                >
                    {rulesEnabled ? (
                        <div className='ChannelsResourceSettings'>
                            <ValueRulesFields
                                resource='post'
                                value={rules}
                                onChange={onRulesChange}
                                ordered={ordered}
                                disabled={disabled}
                                appliesToChannels={appliesToChannels}
                                channelsLimited={channelsLimited}
                                attributeDisplayName={attributeDisplayName}
                            />
                        </div>
                    ) : (
                        <div className='AttributeAppliesToItem__row'>
                            <span>
                                <FormattedMessage {...messages.bodyPlaceholder}/>
                            </span>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
}

export default AttributeAppliesToPostItem;

const messages = defineMessages({
    expandLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.expand', defaultMessage: 'Expand {label}'},
    collapseLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.collapse', defaultMessage: 'Collapse {label}'},
    removeLabel: {id: 'admin.global_attributes.attribute_details.applies_to.item.remove', defaultMessage: 'Remove resource'},
    bodyPlaceholder: {
        id: 'admin.global_attributes.attribute_details.applies_to.item.body_placeholder',
        defaultMessage: 'No additional settings for this resource yet.',
    },
});
