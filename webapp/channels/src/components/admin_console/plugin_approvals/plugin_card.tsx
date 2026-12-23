// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import semver from 'semver';

import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Tag, type TagType} from '@mattermost/compass-ui/components/tag';
import type {PluginV2ApprovalStatus} from '@mattermost/types/plugins';

import ApprovalHistory from './approval_history';
import Collapsible from './collapsible';
import DateAndTime from './date_and_time';
import PermissionList, {TierTag} from './permission_list';
import {PRIVILEGED_TIER, isV1Plugin} from './permission_messages';

const ALLOW_PRIVILEGED_SETTING = 'PluginSettings.AllowPrivilegedPlugins';

export type ApprovalAction = 'approve' | 'revoke';

const approvedMessages = defineMessages({
    admin: {id: 'admin.plugin_approvals.approved.admin', defaultMessage: 'Approved by @{user} on {date}.'},
    automatic: {id: 'admin.plugin_approvals.approved.automatic', defaultMessage: 'Standard permissions don\'t need approval.'},
    covered: {id: 'admin.plugin_approvals.approved.covered', defaultMessage: 'Covered by an earlier approval, because it asks for no new permissions.'},
    local: {id: 'admin.plugin_approvals.approved.local', defaultMessage: 'Approved from the server\'s command line on {date}.'},
    registry: {id: 'admin.plugin_approvals.approved.registry', defaultMessage: 'Approved in the plugin registry file.'},
});

const stateMessages = defineMessages({
    approved: {id: 'admin.plugin_approvals.state.approved', defaultMessage: 'Approved'},
    automatic: {id: 'admin.plugin_approvals.state.automatic', defaultMessage: 'Approved automatically'},
    pending: {id: 'admin.plugin_approvals.state.pending', defaultMessage: 'Pending'},
    revoked: {id: 'admin.plugin_approvals.state.revoked', defaultMessage: 'Revoked'},
    expired: {id: 'admin.plugin_approvals.state.expired', defaultMessage: 'Expired'},
});

const stateTagTypes: Record<PluginV2ApprovalStatus['state'], TagType> = {
    approved: 'success',
    pending: 'info',
    revoked: 'default',
    expired: 'warning',
};

function isNewerVersion(version: string, than?: string) {
    return Boolean(than && semver.valid(version) && semver.valid(than) && semver.gt(version, than));
}

function Revocation({plugin}: {plugin: PluginV2ApprovalStatus}) {
    const date = <DateAndTime value={plugin.revoked_at ?? 0}/>;
    if (plugin.revoked_source === 'admin') {
        return (
            <FormattedMessage
                id='admin.plugin_approvals.revoked.admin'
                defaultMessage='Approval revoked by @{user} on {date}.'
                values={{user: plugin.revoked_by_username || plugin.revoked_by, date}}
            />
        );
    }
    return (
        <FormattedMessage
            id='admin.plugin_approvals.revoked.other'
            defaultMessage='Approval revoked from the server&apos;s command line on {date}.'
            values={{date}}
        />
    );
}

const installedPendingMessages = defineMessages({
    v2: {id: 'admin.plugin_approvals.pending.installed', defaultMessage: 'Installed, but can\'t run until you approve it.'},
    v1: {id: 'admin.plugin_approvals.pending.installed_v1', defaultMessage: 'Installed, but can\'t run in its own pod until you approve it.'},
    v1Running: {id: 'admin.plugin_approvals.pending.running_v1', defaultMessage: 'Runs on the Mattermost servers. It moves to its own pod after you approve it.'},
});

// A v1 plugin needs no approval to run on the Mattermost servers.
function getInstalledPendingMessage(plugin: PluginV2ApprovalStatus) {
    if (!isV1Plugin(plugin.permissions)) {
        return installedPendingMessages.v2;
    }
    return plugin.active ? installedPendingMessages.v1Running : installedPendingMessages.v1;
}

function StatusLine({plugin, installed}: {plugin: PluginV2ApprovalStatus; installed?: PluginV2ApprovalStatus}) {
    if (plugin.state === 'pending') {
        return (
            <>
                {plugin.installed && (
                    <FormattedMessage {...getInstalledPendingMessage(plugin)}/>
                )}
                {!plugin.installed && installed && (
                    <FormattedMessage
                        id='admin.plugin_approvals.pending.upgrade'
                        defaultMessage='Waiting for your approval. Version {version} stays installed.'
                        values={{version: installed.version}}
                    />
                )}
                {plugin.revoked_at && (
                    <>
                        {' '}
                        <Revocation plugin={plugin}/>
                    </>
                )}
            </>
        );
    }

    if (plugin.state === 'revoked') {
        return (
            <>
                <Revocation plugin={plugin}/>
                {plugin.installed && (
                    <>
                        {' '}
                        <FormattedMessage
                            id='admin.plugin_approvals.cannot_run'
                            defaultMessage='The plugin can&apos;t run.'
                        />
                    </>
                )}
            </>
        );
    }

    if (plugin.state === 'expired') {
        return (
            <FormattedMessage
                id='admin.plugin_approvals.expired'
                defaultMessage='Approval expired on {date}. The plugin can&apos;t run.'
                values={{date: <DateAndTime value={plugin.expires_at ?? 0}/>}}
            />
        );
    }

    return (
        <>
            <FormattedMessage
                {...approvedMessages[plugin.state_source ?? 'admin']}
                values={{
                    user: plugin.approved_by_username || plugin.approved_by,
                    date: <DateAndTime value={plugin.approved_at ?? 0}/>,
                }}
            />
            {plugin.approved_version && (
                <>
                    {' '}
                    <FormattedMessage
                        id='admin.plugin_approvals.approved_version'
                        defaultMessage='The approval was given for version {version}, which asked for the same permissions.'
                        values={{version: plugin.approved_version}}
                    />
                </>
            )}
            {Boolean(plugin.expires_at) && (
                <>
                    {' '}
                    <FormattedMessage
                        id='admin.plugin_approvals.expires'
                        defaultMessage='The approval expires on {date}.'
                        values={{date: <DateAndTime value={plugin.expires_at!}/>}}
                    />
                </>
            )}
            {!plugin.installed && (
                <>
                    {' '}
                    {isNewerVersion(plugin.version, installed?.version) ? (
                        <FormattedMessage
                            id='admin.plugin_approvals.approved_not_installed.upgrade'
                            defaultMessage='Install version {version} again to upgrade. It needs no new approval.'
                            values={{version: plugin.version}}
                        />
                    ) : (
                        <FormattedMessage
                            id='admin.plugin_approvals.approved_not_installed.earlier'
                            defaultMessage='Not installed now, but you can go back to it without a new approval.'
                        />
                    )}
                </>
            )}
        </>
    );
}

function ChangeSummary({plugin}: {plugin: PluginV2ApprovalStatus}) {
    if (!plugin.compared_to_version) {
        return null;
    }
    const added = plugin.permissions.filter((p) => p.change === 'added').length;
    const changed = plugin.permissions.filter((p) => p.change === 'changed').length;
    const removed = plugin.permissions.filter((p) => p.change === 'removed').length;
    return (
        <p className='PluginApprovals__changes'>
            <FormattedMessage
                id='admin.plugin_approvals.changes'
                defaultMessage='Since version {version}: {added} added, {changed} changed, {removed} removed'
                values={{version: plugin.compared_to_version, added, changed, removed}}
            />
        </p>
    );
}

type VersionProps = {
    plugin: PluginV2ApprovalStatus;
    installed?: PluginV2ApprovalStatus;
    canEdit: boolean;
    onAction: (action: ApprovalAction, plugin: PluginV2ApprovalStatus) => void;
};

function PluginVersion({plugin, installed, canEdit, onAction}: VersionProps) {
    const intl = useIntl();
    const needsDecision = plugin.state !== 'approved';
    const isBlocked = plugin.blocked_reason === 'privileged_disabled';

    // An approval that the server gives by rule has no stored date until the plugin is enabled.
    const canRevoke = plugin.state === 'approved' && Boolean(plugin.approved_at);
    const canApprove = needsDecision && (plugin.installed || plugin.state === 'pending');
    const automatic = plugin.state === 'approved' && plugin.state_source === 'automatic';

    return (
        <div
            className='PluginApprovals__version'
            data-testid={`plugin-approval-${plugin.plugin_id}-${plugin.version}`}
        >
            <div className='PluginApprovals__versionHeader'>
                <div className='PluginApprovals__versionTitle'>
                    <h4>
                        <FormattedMessage
                            id='admin.plugin_approvals.version'
                            defaultMessage='Version {version}'
                            values={{version: plugin.version || '–'}}
                        />
                    </h4>
                    <TierTag tier={plugin.risk_tier}/>
                    <Tag
                        size='small'
                        type={automatic ? 'default' : stateTagTypes[plugin.state]}
                        label={<FormattedMessage {...(automatic ? stateMessages.automatic : stateMessages[plugin.state])}/>}
                    />
                </div>
                {canEdit && canApprove && (
                    <Button
                        type='button'
                        size='small'
                        emphasis='tertiary'
                        disabled={isBlocked}
                        aria-label={intl.formatMessage({
                            id: 'admin.plugin_approvals.action.approve_label',
                            defaultMessage: 'Approve {name} {version}',
                        }, {name: plugin.name, version: plugin.version})}
                        onClick={() => onAction('approve', plugin)}
                    >
                        <FormattedMessage
                            id='admin.plugin_approvals.action.approve'
                            defaultMessage='Approve'
                        />
                    </Button>
                )}
                {canEdit && canRevoke && (
                    <Button
                        type='button'
                        size='small'
                        emphasis='tertiary'
                        destructive={true}
                        aria-label={intl.formatMessage({
                            id: 'admin.plugin_approvals.action.revoke_label',
                            defaultMessage: 'Revoke approval for {name} {version}',
                        }, {name: plugin.name, version: plugin.version})}
                        onClick={() => onAction('revoke', plugin)}
                    >
                        <FormattedMessage
                            id='admin.plugin_approvals.action.revoke'
                            defaultMessage='Revoke'
                        />
                    </Button>
                )}
            </div>
            <p>
                <StatusLine
                    plugin={plugin}
                    installed={installed}
                />
            </p>
            {isBlocked && canApprove && (
                <SectionNotice
                    type='info'
                    title={
                        <FormattedMessage
                            id='admin.plugin_approvals.privileged_disabled.title'
                            defaultMessage='Privileged plugins are turned off'
                        />
                    }
                    description={
                        <FormattedMessage
                            id='admin.plugin_approvals.privileged_disabled.description'
                            defaultMessage='To approve this plugin, set {setting} to true.'
                            values={{setting: <code>{ALLOW_PRIVILEGED_SETTING}</code>}}
                        />
                    }
                />
            )}
            {isBlocked && plugin.state === 'approved' && (
                <p>
                    <FormattedMessage
                        id='admin.plugin_approvals.privileged_disabled.approved'
                        defaultMessage='Privileged plugins are turned off on this server, so this plugin can&apos;t run. It stays approved.'
                    />
                </p>
            )}
            {needsDecision ? (
                <>
                    <ChangeSummary plugin={plugin}/>
                    <PermissionList permissions={plugin.permissions}/>
                </>
            ) : (
                <Collapsible
                    title={
                        <FormattedMessage
                            id='admin.plugin_approvals.permissions.title'
                            defaultMessage='Permissions'
                        />
                    }
                    detail={intl.formatNumber(plugin.permissions.length)}
                >
                    <PermissionList permissions={plugin.permissions}/>
                </Collapsible>
            )}
            <Collapsible
                title={
                    <FormattedMessage
                        id='admin.plugin_approvals.details.title'
                        defaultMessage='Technical details'
                    />
                }
            >
                <dl className='PluginApprovals__details'>
                    <dt>
                        <FormattedMessage
                            id='admin.plugin_approvals.details.sha'
                            defaultMessage='Permissions SHA-256'
                        />
                    </dt>
                    <dd><code>{plugin.permissions_sha256}</code></dd>
                    <dt>
                        <FormattedMessage
                            id='admin.plugin_approvals.details.keys'
                            defaultMessage='Permission keys'
                        />
                    </dt>
                    <dd>
                        {plugin.permissions.filter((p) => p.change !== 'removed').map((p) => (
                            <code key={p.key}>{p.key}</code>
                        ))}
                    </dd>
                    {Boolean(plugin.qps_limit) && (
                        <>
                            <dt>
                                <FormattedMessage
                                    id='admin.plugin_approvals.details.qps_limit'
                                    defaultMessage='Call limit'
                                />
                            </dt>
                            <dd>
                                <FormattedMessage
                                    id='admin.plugin_approvals.details.qps_limit_value'
                                    defaultMessage='{count, number} calls per second'
                                    values={{count: plugin.qps_limit}}
                                />
                            </dd>
                        </>
                    )}
                </dl>
            </Collapsible>
        </div>
    );
}

export type PluginGroup = {
    id: string;
    name: string;
    versions: PluginV2ApprovalStatus[];
    installed?: PluginV2ApprovalStatus;
};

function decisionRank(group: PluginGroup) {
    const waiting = group.versions.filter((v) => v.state === 'pending');
    if (waiting.length === 0) {
        return 0;
    }
    return waiting.some((v) => v.risk_tier === PRIVILEGED_TIER) ? 2 : 1;
}

export function groupByPlugin(approvals: PluginV2ApprovalStatus[]): PluginGroup[] {
    const groups = new Map<string, PluginGroup>();
    for (const plugin of approvals) {
        const group: PluginGroup = groups.get(plugin.plugin_id) ?? {id: plugin.plugin_id, name: plugin.name, versions: []};
        group.versions.push(plugin);
        if (plugin.installed) {
            group.installed = plugin;
            group.name = plugin.name;
        }
        groups.set(plugin.plugin_id, group);
    }

    const versionRank = (v: PluginV2ApprovalStatus) => {
        if (v.state === 'pending' && !v.installed) {
            return 0;
        }
        return v.installed ? 1 : 2;
    };
    for (const group of groups.values()) {
        group.versions.sort((a, b) => versionRank(a) - versionRank(b));
    }
    return [...groups.values()].sort((a, b) => (decisionRank(b) - decisionRank(a)) || a.name.localeCompare(b.name));
}

type Props = {
    group: PluginGroup;
    canEdit: boolean;
    cardRef: (element: HTMLElement | null) => void;
    onAction: VersionProps['onAction'];
};

export default function PluginCard({group, canEdit, cardRef, onAction}: Props) {
    const historyCount = group.versions[0].history_count;
    const removed = !group.installed && !group.versions.some((v) => v.state === 'pending' || v.state === 'approved');

    return (
        <section
            ref={cardRef}
            className='PluginApprovals__card'
            aria-label={group.name}
            tabIndex={-1}
            data-testid={`plugin-approval-card-${group.id}`}
        >
            <div className='PluginApprovals__cardHeader'>
                <h3>{group.name}</h3>
                <span className='PluginApprovals__pluginId'>{group.id}</span>
                {!group.installed && (
                    <Tag
                        size='small'
                        label={
                            <FormattedMessage
                                id='admin.plugin_approvals.not_installed'
                                defaultMessage='Not installed'
                            />
                        }
                    />
                )}
            </div>
            {!removed && group.versions.map((plugin) => (
                <PluginVersion
                    key={plugin.permissions_sha256}
                    plugin={plugin}
                    installed={group.installed}
                    canEdit={canEdit}
                    onAction={onAction}
                />
            ))}
            {historyCount > 0 && (
                <ApprovalHistory
                    key={historyCount}
                    pluginId={group.id}
                    count={historyCount}
                />
            )}
        </section>
    );
}
