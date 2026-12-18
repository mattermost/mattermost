// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {buttonClassNames} from '@mattermost/shared/components/button';

import {CLASSIFICATIONS_MARKINGS_ADMIN_URL} from 'components/admin_console/classification_markings/utils';
import * as Menu from 'components/menu';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import ChannelsResourceRow, {DEFAULT_CHANNEL_RESOURCE_CONFIG} from './channels';
import type {ChannelResourceConfig} from './channels';
import type {ChannelsAboveLevel} from './channels/channels_above_level';
import {DEFAULT_VALUE_RULES} from './value_rules';
import type {ValueRules} from './value_rules';

import {resourceTypeLabels} from '../attribute_details/attribute_applies_to_constants';
import type {ResourceObjectType} from '../attribute_details/attribute_applies_to_constants';
import AttributeAppliesToPostItem from '../attribute_details/attribute_applies_to_post_item';
import ResourceTypeIcon from '../attribute_details/resource_type_icon';

import './applies_to_card.scss';

type Props = {

    // null means the attribute does not apply to channels.
    channelResource: ChannelResourceConfig | null;
    onChannelResourceChange: (next: ChannelResourceConfig | null) => void;

    // Resources the attribute already applies to that this card does not edit,
    // each with the unique name its own field carries. That name can differ from
    // the template's -- Classification Markings applies `classification` to Users
    // as `clearance` -- and it is what a CEL rule spells, so without this the
    // attribute a policy author picks has no visible home here.
    readOnlyResources?: Array<{type: ResourceObjectType; name: string}>;

    // Set when a system field is linked to the attribute: the server's level,
    // shown read-only because Classification Markings owns it.
    systemResource?: {levelName?: string};

    // Removal is only a form action while the resource is unsaved. A host editing an
    // attribute that already exists has a field to delete, and values that go with
    // it, so it takes the removal over.
    onChannelResourceRemove?: () => void;

    // Whether the attribute's values are ranked; gates the raise/lower policies.
    ordered?: boolean;

    disabled?: boolean;

    // Disables only "Add resource", e.g. while what it starts the row with is
    // still being looked up.
    addDisabled?: boolean;

    // The persisted linked channel field's ID (undefined in create mode) and
    // the attribute's display name, forwarded to the Required toggle's
    // missing-values banner (MM-70717).
    channelFieldId?: string;
    attributeDisplayName?: string;

    // The persisted channel field's update_at. A host that stays on the page
    // after Save changes it, which refetches the saved Required state and
    // the missing-values count.
    channelFieldUpdateAt?: number;

    // Types the host lets this card add. Defaults to Channels only, so a host
    // that passes nothing is offered Channels alone.
    addableTypes?: AddableType[];

    // Whether the attribute applies to posts. Posts has no settings, so this is
    // a flag rather than a config object. Adding calls onPostResourceChange(true);
    // removal follows the same rule as onChannelResourceRemove: a host with a saved
    // field to delete passes onPostResourceRemove, otherwise the row clears the flag.
    postResource?: boolean;
    onPostResourceChange?: (applied: boolean) => void;
    onPostResourceRemove?: () => void;

    // The Posts row's value rules, edited while value rules are on. A host that
    // offers Posts passes both, and saves them on the post field.
    postRules?: ValueRules;
    onPostRulesChange?: (next: ValueRules) => void;

    // What "Add resource" starts the Channels row with.
    newChannelResource?: ChannelResourceConfig;

    // See ChannelsResourceSettings.
    serverField?: boolean;
    serverLevelName?: string;
    classification?: boolean;
    warnWithoutLimit?: boolean;
    limitBreaches?: ChannelsAboveLevel | null;
};

type AddableType = Extract<ResourceObjectType, 'channel' | 'post'>;

const DEFAULT_ADDABLE_TYPES: AddableType[] = ['channel'];

/**
 * Temporary host for the Channels resource row.
 *
 * Global Attributes owns the real "Applies to" card, which does not exist yet.
 * Delete this file when it lands; ChannelsResourceRow is the part that survives.
 */
const AppliesToCard = ({
    channelResource,
    onChannelResourceChange,
    onChannelResourceRemove,
    readOnlyResources = [],
    systemResource,
    ordered,
    disabled,
    addDisabled,
    channelFieldId,
    attributeDisplayName,
    channelFieldUpdateAt,
    addableTypes = DEFAULT_ADDABLE_TYPES,
    postResource = false,
    onPostResourceChange,
    onPostResourceRemove,
    postRules = DEFAULT_VALUE_RULES,
    onPostRulesChange,
    newChannelResource = DEFAULT_CHANNEL_RESOURCE_CONFIG,
    serverField,
    serverLevelName,
    classification,
    warnWithoutLimit,
    limitBreaches,
}: Props) => {
    const {formatMessage} = useIntl();

    const freeTypes = addableTypes.filter((type) => (type === 'channel' ? !channelResource : !postResource));

    const addResourceOfType = (type: AddableType) => {
        if (type === 'channel') {
            onChannelResourceChange({...newChannelResource});
        } else {
            onPostResourceChange?.(true);
        }
    };

    return (
        <AdminPanel
            id='applies_to'
            className='AppliesToCard'
            title={messages.title}
            subtitle={messages.subtitle}
        >
            {(readOnlyResources.length > 0 || systemResource) && (
                <ul
                    className='AppliesToCard__readOnlyResources'
                    data-testid='appliesToReadOnlyResources'
                >
                    {systemResource && (
                        <li data-testid='appliesToSystemResource'>
                            <ResourceTypeIcon type='system'/>
                            <FormattedMessage
                                {...(systemResource.levelName ? messages.systemResource : messages.systemResourceNoLevel)}
                                values={{
                                    resource: <FormattedMessage {...resourceTypeLabels.system}/>,
                                    level: systemResource.levelName,
                                    link: (
                                        <Link to={CLASSIFICATIONS_MARKINGS_ADMIN_URL}>
                                            <FormattedMessage {...messages.markingsPageName}/>
                                        </Link>
                                    ),
                                }}
                            />
                        </li>
                    )}
                    {readOnlyResources.map((resource) => (
                        <li key={resource.type}>
                            <ResourceTypeIcon type={resource.type}/>
                            <FormattedMessage
                                {...messages.readOnlyResource}
                                values={{
                                    resource: <FormattedMessage {...resourceTypeLabels[resource.type]}/>,
                                    name: <code>{resource.name}</code>,
                                }}
                            />
                        </li>
                    ))}
                </ul>
            )}
            {(channelResource || postResource) && (
                <div className='AppliesToCard__rows'>
                    {channelResource && (
                        <ChannelsResourceRow
                            value={channelResource}
                            onChange={onChannelResourceChange}
                            onRemove={onChannelResourceRemove ?? (() => onChannelResourceChange(null))}
                            ordered={ordered}
                            disabled={disabled}
                            channelFieldId={channelFieldId}
                            attributeDisplayName={attributeDisplayName}
                            channelFieldUpdateAt={channelFieldUpdateAt}
                            serverField={serverField}
                            serverLevelName={serverLevelName}
                            classification={classification}
                            warnWithoutLimit={warnWithoutLimit}
                            limitBreaches={limitBreaches}
                        />
                    )}
                    {postResource && (
                        <AttributeAppliesToPostItem
                            disabled={disabled}
                            onRemove={onPostResourceRemove ?? (() => onPostResourceChange?.(false))}
                            rules={postRules}
                            onRulesChange={(next) => onPostRulesChange?.(next)}
                            ordered={ordered}
                            appliesToChannels={Boolean(channelResource)}
                            channelsLimited={channelResource?.rules.limit === 'at_or_below_parent'}
                            attributeDisplayName={attributeDisplayName}
                        />
                    )}
                </div>
            )}
            {!channelResource && !postResource && readOnlyResources.length === 0 && !systemResource && (
                <p
                    className='AppliesToCard__empty'
                    data-testid='appliesToEmpty'
                >
                    <FormattedMessage {...messages.empty}/>
                </p>
            )}
            {freeTypes.length > 0 && (
                <div className='AppliesToCard__footer'>
                    <Menu.Container
                        menuButton={{
                            id: ADD_RESOURCE_TRIGGER_ID,
                            class: classNames(buttonClassNames({emphasis: 'tertiary'}), 'AppliesToCard__addResource'),
                            disabled: disabled || addDisabled,
                            'aria-label': formatMessage(messages.addResource),
                            children: (
                                <>
                                    <PlusIcon size={16}/>
                                    <FormattedMessage {...messages.addResource}/>
                                </>
                            ),
                            dataTestId: 'appliesToAddResource',
                        }}
                        menu={{
                            id: `${ADD_RESOURCE_TRIGGER_ID}-menu`,
                            'aria-label': formatMessage(messages.addResource),
                        }}
                    >
                        {freeTypes.map((type) => (
                            <Menu.Item
                                id={`${ADD_RESOURCE_TRIGGER_ID}-${type}`}
                                key={type}
                                data-testid={`appliesToAddResource-${type}`}
                                leadingElement={<ResourceTypeIcon type={type}/>}
                                onClick={() => addResourceOfType(type)}
                                labels={<span><FormattedMessage {...resourceTypeLabels[type]}/></span>}
                            />
                        ))}
                    </Menu.Container>
                </div>
            )}
        </AdminPanel>
    );
};

const ADD_RESOURCE_TRIGGER_ID = 'applies-to-add-resource';

const messages = defineMessages({
    title: {id: 'admin.global_attributes.applies_to.title', defaultMessage: 'Applies to'},
    subtitle: {id: 'admin.global_attributes.applies_to.subtitle', defaultMessage: 'Resources this attribute applies to, and how it behaves on each.'},
    addResource: {id: 'admin.global_attributes.applies_to.add_resource', defaultMessage: 'Add resource'},
    empty: {id: 'admin.global_attributes.applies_to.empty', defaultMessage: 'This attribute does not apply to any resource yet.'},
    readOnlyResource: {
        id: 'admin.global_attributes.applies_to.read_only_resource',
        defaultMessage: 'Applied to {resource} as {name}',
    },
    systemResource: {
        id: 'admin.global_attributes.applies_to.system_resource',
        defaultMessage: 'Applied to {resource}, set to {level} on {link}',
    },
    systemResourceNoLevel: {
        id: 'admin.global_attributes.applies_to.system_resource_no_level',
        defaultMessage: 'Applied to {resource}, with no level set on {link}',
    },
    markingsPageName: {id: 'admin.global_attributes.classification.markings_page_name', defaultMessage: 'Classification Markings'},
});

export default AppliesToCard;
