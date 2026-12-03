// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {buttonClassNames} from '@mattermost/shared/components/button';

import * as Menu from 'components/menu';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import ChannelsResourceRow, {DEFAULT_CHANNEL_RESOURCE_CONFIG} from './channels';
import type {ChannelResourceConfig} from './channels';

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

    // Removal is only a form action while the resource is unsaved. A host editing an
    // attribute that already exists has a field to delete, and values that go with
    // it, so it takes the removal over.
    onChannelResourceRemove?: () => void;

    // Whether the attribute's values are ranked; gates the raise/lower policies.
    ordered?: boolean;

    disabled?: boolean;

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
    // that passes nothing keeps the single Channels button.
    addableTypes?: AddableType[];

    // Whether the attribute applies to posts. Posts has no settings, so this is
    // a flag rather than a config object. Adding calls onPostResourceChange(true);
    // removal follows the same rule as onChannelResourceRemove: a host with a saved
    // field to delete passes onPostResourceRemove, otherwise the row clears the flag.
    postResource?: boolean;
    onPostResourceChange?: (applied: boolean) => void;
    onPostResourceRemove?: () => void;
};

type AddableType = Extract<ResourceObjectType, 'channel' | 'post'>;

const DEFAULT_ADDABLE_TYPES: AddableType[] = ['channel'];

/**
 * Temporary host for the Channels resource row.
 *
 * Global Attributes owns the real "Applies to" card, which does not exist yet.
 * Delete this file when it lands; ChannelsResourceRow is the part that survives.
 */
const AppliesToCard = ({channelResource, onChannelResourceChange, onChannelResourceRemove, readOnlyResources = [], ordered, disabled, channelFieldId, attributeDisplayName, channelFieldUpdateAt, addableTypes = DEFAULT_ADDABLE_TYPES, postResource = false, onPostResourceChange, onPostResourceRemove}: Props) => {
    const {formatMessage} = useIntl();

    const freeTypes = addableTypes.filter((type) => (type === 'channel' ? !channelResource : !postResource));

    const addResourceOfType = (type: AddableType) => {
        if (type === 'channel') {
            onChannelResourceChange({...DEFAULT_CHANNEL_RESOURCE_CONFIG});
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
            {readOnlyResources.length > 0 && (
                <ul
                    className='AppliesToCard__readOnlyResources'
                    data-testid='appliesToReadOnlyResources'
                >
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
                        />
                    )}
                    {postResource && (
                        <AttributeAppliesToPostItem
                            disabled={disabled}
                            onRemove={onPostResourceRemove ?? (() => onPostResourceChange?.(false))}
                        />
                    )}
                </div>
            )}
            {!channelResource && !postResource && readOnlyResources.length === 0 && (
                <p
                    className='AppliesToCard__empty'
                    data-testid='appliesToEmpty'
                >
                    <FormattedMessage {...messages.empty}/>
                </p>
            )}
            {freeTypes.length > 0 && (
                <div className='AppliesToCard__footer'>
                    {freeTypes.length === 1 ? (
                        <Button
                            type='button'
                            emphasis='tertiary'
                            className='AppliesToCard__addResource'
                            onClick={() => addResourceOfType(freeTypes[0])}
                            disabled={disabled}
                            data-testid='appliesToAddResource'
                            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                        >
                            <FormattedMessage {...messages.addResource}/>
                        </Button>
                    ) : (
                        <Menu.Container
                            menuButton={{
                                id: ADD_RESOURCE_TRIGGER_ID,
                                class: classNames(buttonClassNames({emphasis: 'tertiary'}), 'AppliesToCard__addResource', 'AppliesToCard__addResourceMenu'),
                                disabled,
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
                    )}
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
});

export default AppliesToCard;
