// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedList, FormattedMessage, defineMessages, useIntl, type IntlShape} from 'react-intl';

import {ShieldAlertOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Tag, type TagType} from '@mattermost/compass-ui/components/tag';
import type {PluginV2Permission, PluginV2RiskTier} from '@mattermost/types/plugins';

import Collapsible from './collapsible';
import {PRIVILEGED_TIER, getNoAnswerMessage, getPermissionMessages, isV1Plugin} from './permission_messages';

const tierMessages = defineMessages({
    standard: {id: 'admin.plugin_approvals.tier.standard', defaultMessage: 'Standard'},
    elevated: {id: 'admin.plugin_approvals.tier.elevated', defaultMessage: 'Elevated'},
    privileged: {id: 'admin.plugin_approvals.tier.privileged', defaultMessage: 'Privileged'},
});

export function TierTag({tier}: {tier: PluginV2RiskTier}) {
    let type: TagType = 'default';
    let message = tierMessages.standard;
    if (tier === PRIVILEGED_TIER) {
        type = 'danger';
        message = tierMessages.privileged;
    } else if (tier === 'elevated') {
        type = 'warning';
        message = tierMessages.elevated;
    }
    return (
        <Tag
            size='small'
            type={type}
            leadingIcon={tier === PRIVILEGED_TIER ? <Icon glyph={<ShieldAlertOutlineIcon/>}/> : undefined}
            label={<FormattedMessage {...message}/>}
        />
    );
}

export function permissionName(permission: PluginV2Permission, intl: IntlShape) {
    const messages = getPermissionMessages(permission);
    return messages ? intl.formatMessage(messages.name) : permission.key;
}

function PermissionItem({permission, isV1, compact}: {permission: PluginV2Permission; isV1: boolean; compact?: boolean}) {
    const intl = useIntl();
    const messages = getPermissionMessages(permission);
    const noAnswer = getNoAnswerMessage(permission);
    const needsStatement = permission.tier !== 'standard' && permission.change !== 'removed';

    return (
        <li
            className='PluginApprovalsPermission'
            data-testid={`plugin-permission-${permission.key}`}
        >
            <div className='PluginApprovalsPermission__name'>
                <span>{permissionName(permission, intl)}</span>
                {permission.change === 'added' && (
                    <Tag
                        type='info'
                        label={
                            <FormattedMessage
                                id='admin.plugin_approvals.change.added'
                                defaultMessage='Added'
                            />
                        }
                    />
                )}
                {permission.change === 'changed' && (
                    <Tag
                        type='info'
                        label={
                            <FormattedMessage
                                id='admin.plugin_approvals.change.changed'
                                defaultMessage='Changed'
                            />
                        }
                    />
                )}
                {permission.change === 'removed' && (
                    <Tag
                        label={
                            <FormattedMessage
                                id='admin.plugin_approvals.change.removed'
                                defaultMessage='Removed'
                            />
                        }
                    />
                )}
            </div>
            {!compact && (
                <p>
                    {messages ? (
                        <FormattedMessage
                            {...messages.description}
                            values={{
                                values: permission.values?.length ? (
                                    <FormattedList value={permission.values}/>
                                ) : (
                                    <FormattedMessage
                                        id='admin.plugin_approvals.values.none'
                                        defaultMessage='none listed'
                                    />
                                ),
                            }}
                        />
                    ) : (
                        <FormattedMessage
                            id='admin.plugin_approvals.permission.unknown.description'
                            defaultMessage='This version of Mattermost doesn&apos;t have a description for this permission.'
                        />
                    )}
                    {noAnswer && (
                        <>
                            {' '}
                            <FormattedMessage {...noAnswer}/>
                        </>
                    )}
                </p>
            )}
            {!noAnswer && Boolean(permission.added_values?.length) && (
                <p>
                    <FormattedMessage
                        id='admin.plugin_approvals.values.added'
                        defaultMessage='Added: {values}'
                        values={{values: <strong><FormattedList value={permission.added_values!}/></strong>}}
                    />
                </p>
            )}
            {!noAnswer && Boolean(permission.removed_values?.length) && (
                <p>
                    <FormattedMessage
                        id='admin.plugin_approvals.values.removed'
                        defaultMessage='Removed: {values}'
                        values={{values: <FormattedList value={permission.removed_values!}/>}}
                    />
                </p>
            )}
            {permission.change !== 'removed' && permission.justification && (
                <p className='PluginApprovalsPermission__statement'>
                    <FormattedMessage
                        id='admin.plugin_approvals.statement'
                        defaultMessage='Plugin author&apos;s statement: “{statement}”'
                        values={{statement: <bdi>{permission.justification}</bdi>}}
                    />
                </p>
            )}
            {needsStatement && !permission.justification && (
                <p>
                    {isV1 ? (
                        <FormattedMessage
                            id='admin.plugin_approvals.statement.v1'
                            defaultMessage='This is a v1 plugin, so its author gives no statement.'
                        />
                    ) : (
                        <FormattedMessage
                            id='admin.plugin_approvals.statement.missing'
                            defaultMessage='The plugin author gave no statement.'
                        />
                    )}
                </p>
            )}
            {permission.change !== 'removed' && permission.approved_justification && (
                <p className='PluginApprovalsPermission__statement'>
                    <FormattedMessage
                        id='admin.plugin_approvals.statement.changed'
                        defaultMessage='Changed since approval. Approved statement: “{statement}”'
                        values={{statement: <bdi>{permission.approved_justification}</bdi>}}
                    />
                </p>
            )}
        </li>
    );
}

export default function PermissionList({permissions}: {permissions: PluginV2Permission[]}) {
    const intl = useIntl();
    const isV1 = isV1Plugin(permissions);
    const isNew = (p: PluginV2Permission) => p.change === 'added' || p.change === 'changed';
    const sorted = [...permissions].sort((a, b) => (
        (Number(isNew(b)) - Number(isNew(a))) ||
        permissionName(a, intl).localeCompare(permissionName(b, intl), intl.locale)
    ));

    const requested = sorted.filter((p) => p.change !== 'removed');
    const removed = sorted.filter((p) => p.change === 'removed');
    const standard = requested.filter((p) => p.tier === 'standard');
    const newStandard = standard.filter(isNew).length;

    if (permissions.length === 0) {
        return (
            <p>
                <FormattedMessage
                    id='admin.plugin_approvals.permissions.none'
                    defaultMessage='This version asks for no permissions.'
                />
            </p>
        );
    }

    const standardItems = (
        <ul className='PluginApprovalsPermissions__standard'>
            {standard.map((p) => (
                <PermissionItem
                    key={p.key}
                    permission={p}
                    isV1={isV1}
                />
            ))}
        </ul>
    );

    return (
        <div className='PluginApprovalsPermissions'>
            {([PRIVILEGED_TIER, 'elevated'] as const).map((tier) => {
                const items = requested.filter((p) => p.tier === tier);
                return items.length > 0 && (
                    <div
                        key={tier}
                        className='PluginApprovalsPermissions__group'
                    >
                        <TierTag tier={tier}/>
                        <ul>
                            {items.map((p) => (
                                <PermissionItem
                                    key={p.key}
                                    permission={p}
                                    isV1={isV1}
                                />
                            ))}
                        </ul>
                    </div>
                );
            })}
            {standard.length === permissions.length && standardItems}
            {standard.length > 0 && standard.length < permissions.length && (
                <Collapsible
                    title={
                        <FormattedMessage
                            id='admin.plugin_approvals.permissions.standard'
                            defaultMessage='{count, plural, one {# Standard permission} other {# Standard permissions}}'
                            values={{count: standard.length}}
                        />
                    }
                    detail={newStandard > 0 && (
                        <FormattedMessage
                            id='admin.plugin_approvals.permissions.standard_added'
                            defaultMessage='{count} added or changed'
                            values={{count: newStandard}}
                        />
                    )}
                >
                    {standardItems}
                </Collapsible>
            )}
            {removed.length > 0 && (
                <div className='PluginApprovalsPermissions__group'>
                    <span className='PluginApprovalsPermissions__label'>
                        <FormattedMessage
                            id='admin.plugin_approvals.permissions.removed'
                            defaultMessage='No longer requested'
                        />
                    </span>
                    <ul>
                        {removed.map((p) => (
                            <PermissionItem
                                key={p.key}
                                permission={p}
                                isV1={isV1}
                                compact={true}
                            />
                        ))}
                    </ul>
                </div>
            )}
        </div>
    );
}
