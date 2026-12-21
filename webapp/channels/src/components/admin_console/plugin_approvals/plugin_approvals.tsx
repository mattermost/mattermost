// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {
    AlertOutlineIcon,
    ChevronDownIcon,
    ChevronRightIcon,
    RefreshIcon,
    ShieldAlertOutlineIcon,
} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Tag, type TagType} from '@mattermost/compass-ui/components/tag';
import {GenericModal} from '@mattermost/components';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {PluginV2ApprovalState, PluginV2ApprovalStatus, PluginV2RiskTier} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

import LoadingScreen from 'components/loading_screen';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import type {SearchableStrings} from '../types';

import './plugin_approvals.scss';

type Props = {
    isDisabled?: boolean;
};

type ModalAction = {
    kind: 'approve' | 'revoke';
    plugin: PluginV2ApprovalStatus;
};

const messages = defineMessages({
    pageTitle: {
        id: 'admin.plugin_approvals.page_title',
        defaultMessage: 'Plugin Approvals',
    },
    panelTitle: {
        id: 'admin.plugin_approvals.panel_title',
        defaultMessage: 'Plugin v2 permission consent',
    },
    panelSubtitle: {
        id: 'admin.plugin_approvals.panel_subtitle',
        defaultMessage: 'Review risk tiers, permission hashes, and database access before approving or revoking Plugin v2 consent.',
    },
    refresh: {
        id: 'admin.plugin_approvals.refresh',
        defaultMessage: 'Refresh',
    },
    loadErrorTitle: {
        id: 'admin.plugin_approvals.load_error.title',
        defaultMessage: 'Unable to load plugin approvals',
    },
    loadErrorDescription: {
        id: 'admin.plugin_approvals.load_error.description',
        defaultMessage: 'Check your connection and try refreshing the list.',
    },
    actionErrorTitle: {
        id: 'admin.plugin_approvals.action_error.title',
        defaultMessage: 'Unable to update plugin approval',
    },
    actionErrorDescription: {
        id: 'admin.plugin_approvals.action_error.description',
        defaultMessage: 'The server could not save your change. Refresh and try again.',
    },
    pluginsDisabledTitle: {
        id: 'admin.plugin_approvals.plugins_disabled.title',
        defaultMessage: 'Plugins are disabled',
    },
    pluginsDisabledDescription: {
        id: 'admin.plugin_approvals.plugins_disabled.description',
        defaultMessage: 'Enable plugins in Plugin Management to review and manage Plugin v2 approvals.',
    },
    criticalSummaryTitle: {
        id: 'admin.plugin_approvals.critical_summary.title',
        defaultMessage: 'Critical or privileged plugins awaiting approval',
    },
    criticalSummaryDescription: {
        id: 'admin.plugin_approvals.critical_summary.description',
        defaultMessage: '{count, plural, one {# plugin requests} other {# plugins request}} Critical or privileged database permissions. Review each plugin carefully before approving.',
    },
    emptyTitle: {
        id: 'admin.plugin_approvals.empty.title',
        defaultMessage: 'No Plugin v2 approvals',
    },
    emptyDescription: {
        id: 'admin.plugin_approvals.empty.description',
        defaultMessage: 'Installed Plugin v2 bundles and persisted permission approvals will appear here.',
    },
    tierStandard: {
        id: 'admin.plugin_approvals.tier.standard',
        defaultMessage: 'Standard',
    },
    tierElevated: {
        id: 'admin.plugin_approvals.tier.elevated',
        defaultMessage: 'Elevated',
    },
    tierCritical: {
        id: 'admin.plugin_approvals.tier.critical',
        defaultMessage: 'Critical',
    },
    stateApproved: {
        id: 'admin.plugin_approvals.state.approved',
        defaultMessage: 'Approved',
    },
    stateAutoAllowed: {
        id: 'admin.plugin_approvals.state.auto_allowed',
        defaultMessage: 'Auto-allowed',
    },
    statePending: {
        id: 'admin.plugin_approvals.state.pending',
        defaultMessage: 'Pending approval',
    },
    stateRevoked: {
        id: 'admin.plugin_approvals.state.revoked',
        defaultMessage: 'Revoked',
    },
    stateExpired: {
        id: 'admin.plugin_approvals.state.expired',
        defaultMessage: 'Expired',
    },
    privilegedWarningTitle: {
        id: 'admin.plugin_approvals.privileged_warning.title',
        defaultMessage: 'Privileged database access',
    },
    privilegedWarningFallback: {
        id: 'admin.plugin_approvals.privileged_warning.fallback',
        defaultMessage: 'This plugin can read and write Core database tables. Explicit administrator acknowledgement is required before approval.',
    },
    criticalWarningTitle: {
        id: 'admin.plugin_approvals.critical_warning.title',
        defaultMessage: 'Critical risk tier',
    },
    criticalWarningDescription: {
        id: 'admin.plugin_approvals.critical_warning.description',
        defaultMessage: 'This plugin requests high-privilege scopes or shared database access. Verify its permissions hash before approving.',
    },
    approveAction: {
        id: 'admin.plugin_approvals.action.approve',
        defaultMessage: 'Approve',
    },
    revokeAction: {
        id: 'admin.plugin_approvals.action.revoke',
        defaultMessage: 'Revoke',
    },
    detailsAction: {
        id: 'admin.plugin_approvals.action.details',
        defaultMessage: 'Permissions details',
    },
    approveModalTitle: {
        id: 'admin.plugin_approvals.modal.approve_title',
        defaultMessage: 'Approve plugin permissions',
    },
    approveModalConfirm: {
        id: 'admin.plugin_approvals.modal.approve_confirm',
        defaultMessage: 'Approve permissions',
    },
    revokeModalTitle: {
        id: 'admin.plugin_approvals.modal.revoke_title',
        defaultMessage: 'Revoke plugin approval',
    },
    revokeModalConfirm: {
        id: 'admin.plugin_approvals.modal.revoke_confirm',
        defaultMessage: 'Revoke approval',
    },
    cancelAction: {
        id: 'admin.plugin_approvals.modal.cancel',
        defaultMessage: 'Cancel',
    },
    acknowledgePrivileged: {
        id: 'admin.plugin_approvals.modal.acknowledge_privileged',
        defaultMessage: 'I understand this plugin can read and write Core database tables and I approve this permissions hash',
    },
    acknowledgeCritical: {
        id: 'admin.plugin_approvals.modal.acknowledge_critical',
        defaultMessage: 'I have reviewed the Critical risk tier permissions and approve this plugin',
    },
});

export const searchableStrings: SearchableStrings = [
    messages.pageTitle,
    messages.panelTitle,
    messages.panelSubtitle,
];

function getTierTagType(tier: PluginV2RiskTier): TagType {
    switch (tier) {
    case 'critical':
        return 'danger';
    case 'elevated':
        return 'warning';
    default:
        return 'info';
    }
}

function getTierIcon(tier: PluginV2RiskTier) {
    if (tier === 'critical') {
        return <Icon glyph={<ShieldAlertOutlineIcon/>}/>;
    }
    if (tier === 'elevated') {
        return <Icon glyph={<AlertOutlineIcon/>}/>;
    }
    return undefined;
}

function getTierLabel(tier: PluginV2RiskTier) {
    switch (tier) {
    case 'critical':
        return <FormattedMessage {...messages.tierCritical}/>;
    case 'elevated':
        return <FormattedMessage {...messages.tierElevated}/>;
    default:
        return <FormattedMessage {...messages.tierStandard}/>;
    }
}

function getStateTagType(state: PluginV2ApprovalState): TagType {
    switch (state) {
    case 'approved':
    case 'auto_allowed':
        return 'success';
    case 'pending':
        return 'warning';
    default:
        return 'danger';
    }
}

function getStateLabel(state: PluginV2ApprovalState) {
    switch (state) {
    case 'approved':
        return <FormattedMessage {...messages.stateApproved}/>;
    case 'auto_allowed':
        return <FormattedMessage {...messages.stateAutoAllowed}/>;
    case 'pending':
        return <FormattedMessage {...messages.statePending}/>;
    case 'revoked':
        return <FormattedMessage {...messages.stateRevoked}/>;
    case 'expired':
        return <FormattedMessage {...messages.stateExpired}/>;
    default:
        return state;
    }
}

function truncateSha(sha: string): string {
    if (!sha || sha.length <= 12) {
        return sha;
    }
    return `${sha.slice(0, 12)}…`;
}

export default function PluginApprovals({isDisabled = false}: Props) {
    const intl = useIntl();
    const [approvals, setApprovals] = useState<PluginV2ApprovalStatus[]>([]);
    const [loading, setLoading] = useState(true);
    const [loadFailed, setLoadFailed] = useState(false);
    const [pluginsDisabled, setPluginsDisabled] = useState(false);
    const [actionFailed, setActionFailed] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [expandedKeys, setExpandedKeys] = useState<Record<string, boolean>>({});
    const [modalAction, setModalAction] = useState<ModalAction | null>(null);
    const [acknowledged, setAcknowledged] = useState(false);
    const requestSeqRef = useRef(0);

    const fetchApprovals = useCallback(async () => {
        const seq = ++requestSeqRef.current;
        setLoading(true);
        setLoadFailed(false);
        setPluginsDisabled(false);

        try {
            const data = await Client4.getPluginV2Approvals();
            if (seq !== requestSeqRef.current) {
                return;
            }
            setApprovals(Array.isArray(data) ? data : []);
        } catch (err: unknown) {
            if (seq !== requestSeqRef.current) {
                return;
            }
            const serverErrorId = (err as {server_error_id?: string})?.server_error_id;
            if (serverErrorId === 'app.plugin.disabled.app_error') {
                setPluginsDisabled(true);
            } else {
                setLoadFailed(true);
            }
        } finally {
            if (seq === requestSeqRef.current) {
                setLoading(false);
            }
        }
    }, []);

    useEffect(() => {
        fetchApprovals();
    }, [fetchApprovals]);

    const pendingHighRiskCount = useMemo(() => {
        return approvals.filter((item) => (
            (item.risk_tier === 'critical' || item.privileged) &&
            item.approval_state !== 'approved' &&
            item.approval_state !== 'auto_allowed'
        )).length;
    }, [approvals]);

    const toggleExpanded = useCallback((key: string) => {
        setExpandedKeys((prev) => ({...prev, [key]: !prev[key]}));
    }, []);

    const openApproveModal = useCallback((plugin: PluginV2ApprovalStatus) => {
        setActionFailed(false);
        setAcknowledged(false);
        setModalAction({kind: 'approve', plugin});
    }, []);

    const openRevokeModal = useCallback((plugin: PluginV2ApprovalStatus) => {
        setActionFailed(false);
        setAcknowledged(false);
        setModalAction({kind: 'revoke', plugin});
    }, []);

    const closeModal = useCallback(() => {
        if (submitting) {
            return;
        }
        setModalAction(null);
        setAcknowledged(false);
    }, [submitting]);

    const handleConfirmModal = useCallback(async () => {
        if (!modalAction) {
            return;
        }
        setSubmitting(true);
        setActionFailed(false);

        try {
            if (modalAction.kind === 'approve') {
                const {plugin} = modalAction;
                await Client4.approvePluginV2Permissions(plugin.plugin_id, {
                    permissions_sha256: plugin.permissions_sha256,
                    tier: plugin.risk_tier,
                    isolation_level: plugin.isolation_level,
                    privileged_acknowledged: plugin.privileged ? acknowledged : false,
                });
            } else {
                const {plugin} = modalAction;
                await Client4.revokePluginV2Permissions(plugin.plugin_id, plugin.permissions_sha256);
            }
            setModalAction(null);
            setAcknowledged(false);
            await fetchApprovals();
        } catch {
            setActionFailed(true);
        } finally {
            setSubmitting(false);
        }
    }, [acknowledged, fetchApprovals, modalAction]);

    const renderBody = () => {
        if (loading) {
            return <LoadingScreen/>;
        }

        if (pluginsDisabled) {
            return (
                <div className='PluginApprovals__notice'>
                    <SectionNotice
                        type='info'
                        title={<FormattedMessage {...messages.pluginsDisabledTitle}/>}
                        description={<FormattedMessage {...messages.pluginsDisabledDescription}/>}
                    />
                </div>
            );
        }

        if (loadFailed) {
            return (
                <div
                    className='PluginApprovals__notice'
                    role='alert'
                >
                    <SectionNotice
                        type='danger'
                        title={<FormattedMessage {...messages.loadErrorTitle}/>}
                        description={<FormattedMessage {...messages.loadErrorDescription}/>}
                    />
                </div>
            );
        }

        if (approvals.length === 0) {
            return (
                <div className='PluginApprovals__empty'>
                    <EmptyState
                        title={<FormattedMessage {...messages.emptyTitle}/>}
                        description={<FormattedMessage {...messages.emptyDescription}/>}
                    />
                </div>
            );
        }

        return (
            <div className='PluginApprovals__list'>
                {pendingHighRiskCount > 0 && (
                    <div className='PluginApprovals__notice'>
                        <SectionNotice
                            type='warning'
                            title={<FormattedMessage {...messages.criticalSummaryTitle}/>}
                            description={
                                <FormattedMessage
                                    {...messages.criticalSummaryDescription}
                                    values={{count: pendingHighRiskCount}}
                                />
                            }
                        />
                    </div>
                )}

                {approvals.map((item) => {
                    const rowKey = `${item.plugin_id}:${item.permissions_sha256}`;
                    const expanded = Boolean(expandedKeys[rowKey]);
                    const detailsId = `plugin-approval-details-${item.plugin_id}-${item.permissions_sha256.slice(0, 8)}`;
                    const canApprove = item.approval_state !== 'approved' && item.approval_state !== 'auto_allowed';
                    const canRevoke = item.approval_state === 'approved';
                    const tierIcon = getTierIcon(item.risk_tier);

                    return (
                        <div
                            key={rowKey}
                            className='PluginApprovals__row'
                            data-testid={`plugin-approval-row-${item.plugin_id}`}
                        >
                            <div className='PluginApprovals__rowHeader'>
                                <div className='PluginApprovals__identity'>
                                    <div className='PluginApprovals__titleLine'>
                                        <span className='PluginApprovals__name'>
                                            {item.name || item.plugin_id}
                                        </span>
                                        <Tag
                                            size='small'
                                            type={getTierTagType(item.risk_tier)}
                                            leadingIcon={tierIcon}
                                            label={getTierLabel(item.risk_tier)}
                                        />
                                        <Tag
                                            size='small'
                                            type={getStateTagType(item.approval_state)}
                                            label={getStateLabel(item.approval_state)}
                                        />
                                    </div>
                                    <div className='PluginApprovals__meta'>
                                        <span>{item.plugin_id}</span>
                                        {item.version && (
                                            <span>{`v${item.version}`}</span>
                                        )}
                                        <WithTooltip title={item.permissions_sha256}>
                                            <code
                                                className='PluginApprovals__sha'
                                                data-testid={`plugin-approval-sha-${item.plugin_id}`}
                                            >
                                                {truncateSha(item.permissions_sha256)}
                                            </code>
                                        </WithTooltip>
                                        {item.database_tier && item.database_tier !== 'none' && (
                                            <span>
                                                <FormattedMessage
                                                    id='admin.plugin_approvals.meta.database_tier'
                                                    defaultMessage='DB tier: {tier}'
                                                    values={{tier: item.database_tier}}
                                                />
                                            </span>
                                        )}
                                    </div>
                                </div>

                                <div className='PluginApprovals__actions'>
                                    <Button
                                        type='button'
                                        size='small'
                                        compact={true}
                                        emphasis='quaternary'
                                        aria-expanded={expanded}
                                        aria-controls={detailsId}
                                        leadingIcon={<Icon glyph={expanded ? <ChevronDownIcon/> : <ChevronRightIcon/>}/>}
                                        onClick={() => toggleExpanded(rowKey)}
                                    >
                                        <FormattedMessage {...messages.detailsAction}/>
                                    </Button>
                                    {canApprove && (
                                        <Button
                                            type='button'
                                            size='small'
                                            compact={true}
                                            emphasis='tertiary'
                                            disabled={isDisabled || submitting}
                                            onClick={() => openApproveModal(item)}
                                        >
                                            <FormattedMessage {...messages.approveAction}/>
                                        </Button>
                                    )}
                                    {canRevoke && (
                                        <Button
                                            type='button'
                                            size='small'
                                            compact={true}
                                            emphasis='tertiary'
                                            destructive={true}
                                            disabled={isDisabled || submitting}
                                            onClick={() => openRevokeModal(item)}
                                        >
                                            <FormattedMessage {...messages.revokeAction}/>
                                        </Button>
                                    )}
                                </div>
                            </div>

                            {item.privileged && (
                                <div className='PluginApprovals__rowWarning'>
                                    <SectionNotice
                                        type='danger'
                                        title={<FormattedMessage {...messages.privilegedWarningTitle}/>}
                                        description={item.privileged_warning || intl.formatMessage(messages.privilegedWarningFallback)}
                                    />
                                </div>
                            )}

                            {!item.privileged && item.risk_tier === 'critical' && (
                                <div className='PluginApprovals__rowWarning'>
                                    <SectionNotice
                                        type='warning'
                                        title={<FormattedMessage {...messages.criticalWarningTitle}/>}
                                        description={<FormattedMessage {...messages.criticalWarningDescription}/>}
                                    />
                                </div>
                            )}

                            <div
                                id={detailsId}
                                className={expanded ? 'PluginApprovals__details PluginApprovals__details--open' : 'PluginApprovals__details'}
                                hidden={!expanded}
                            >
                                <div className='PluginApprovals__detailsInner'>
                                    <dl className='PluginApprovals__detailGrid'>
                                        <dt>
                                            <FormattedMessage
                                                id='admin.plugin_approvals.details.sha'
                                                defaultMessage='Permissions SHA-256'
                                            />
                                        </dt>
                                        <dd>
                                            <code className='PluginApprovals__shaFull'>{item.permissions_sha256}</code>
                                        </dd>
                                        <dt>
                                            <FormattedMessage
                                                id='admin.plugin_approvals.details.isolation'
                                                defaultMessage='Database isolation'
                                            />
                                        </dt>
                                        <dd>{item.isolation_level || 'none'}</dd>
                                        <dt>
                                            <FormattedMessage
                                                id='admin.plugin_approvals.details.scopes'
                                                defaultMessage='API scopes'
                                            />
                                        </dt>
                                        <dd>
                                            {item.scopes && item.scopes.length > 0 ? item.scopes.join(', ') : (
                                                <FormattedMessage
                                                    id='admin.plugin_approvals.details.no_scopes'
                                                    defaultMessage='None declared'
                                                />
                                            )}
                                        </dd>
                                        {item.approved_by && (
                                            <>
                                                <dt>
                                                    <FormattedMessage
                                                        id='admin.plugin_approvals.details.approved_by'
                                                        defaultMessage='Approved by'
                                                    />
                                                </dt>
                                                <dd>{item.approved_by}</dd>
                                            </>
                                        )}
                                    </dl>
                                </div>
                            </div>
                        </div>
                    );
                })}
            </div>
        );
    };

    const requiresExplicitAck = modalAction?.kind === 'approve' && (
        modalAction.plugin.privileged || modalAction.plugin.risk_tier === 'critical'
    );

    const confirmDisabled = submitting || (Boolean(requiresExplicitAck) && !acknowledged);

    return (
        <div
            className='wrapper--fixed PluginApprovals'
            data-testid='pluginApprovalsSection'
        >
            <AdminHeader>
                <FormattedMessage {...messages.pageTitle}/>
            </AdminHeader>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    {actionFailed && (
                        <div
                            className='PluginApprovals__topAlert'
                            role='alert'
                        >
                            <SectionNotice
                                type='danger'
                                title={<FormattedMessage {...messages.actionErrorTitle}/>}
                                description={<FormattedMessage {...messages.actionErrorDescription}/>}
                            />
                        </div>
                    )}
                    <AdminPanel
                        id='plugin_approvals'
                        title={messages.panelTitle}
                        subtitle={messages.panelSubtitle}
                        button={
                            <Button
                                type='button'
                                size='small'
                                emphasis='tertiary'
                                disabled={loading || submitting}
                                leadingIcon={<Icon glyph={<RefreshIcon/>}/>}
                                onClick={fetchApprovals}
                            >
                                <FormattedMessage {...messages.refresh}/>
                            </Button>
                        }
                    >
                        {renderBody()}
                    </AdminPanel>
                </div>
            </div>

            {modalAction && (
                <GenericModal
                    className='PluginApprovals__modal'
                    show={true}
                    onExited={closeModal}
                    onHide={closeModal}
                    compassDesign={true}
                    modalHeaderText={
                        modalAction.kind === 'approve' ? (
                            <FormattedMessage {...messages.approveModalTitle}/>
                        ) : (
                            <FormattedMessage {...messages.revokeModalTitle}/>
                        )
                    }
                    footerContent={
                        <div className='PluginApprovals__modalFooter'>
                            <Button
                                type='button'
                                size='small'
                                emphasis='tertiary'
                                disabled={submitting}
                                onClick={closeModal}
                            >
                                <FormattedMessage {...messages.cancelAction}/>
                            </Button>
                            <Button
                                type='button'
                                size='small'
                                emphasis='primary'
                                destructive={modalAction.kind === 'revoke'}
                                loading={submitting}
                                disabled={confirmDisabled}
                                onClick={handleConfirmModal}
                            >
                                {modalAction.kind === 'approve' ? (
                                    <FormattedMessage {...messages.approveModalConfirm}/>
                                ) : (
                                    <FormattedMessage {...messages.revokeModalConfirm}/>
                                )}
                            </Button>
                        </div>
                    }
                >
                    <div className='PluginApprovals__modalBody'>
                        {modalAction.kind === 'approve' ? (
                            <>
                                <p>
                                    <FormattedMessage
                                        id='admin.plugin_approvals.modal.approve_summary'
                                        defaultMessage='Approving {plugin} grants consent for permissions hash:'
                                        values={{plugin: <strong>{modalAction.plugin.name || modalAction.plugin.plugin_id}</strong>}}
                                    />
                                </p>
                                <code className='PluginApprovals__shaFull'>
                                    {modalAction.plugin.permissions_sha256}
                                </code>
                                {modalAction.plugin.privileged && (
                                    <SectionNotice
                                        type='danger'
                                        title={<FormattedMessage {...messages.privilegedWarningTitle}/>}
                                        description={modalAction.plugin.privileged_warning || intl.formatMessage(messages.privilegedWarningFallback)}
                                    />
                                )}
                                {!modalAction.plugin.privileged && modalAction.plugin.risk_tier === 'critical' && (
                                    <SectionNotice
                                        type='warning'
                                        title={<FormattedMessage {...messages.criticalWarningTitle}/>}
                                        description={<FormattedMessage {...messages.criticalWarningDescription}/>}
                                    />
                                )}
                                {requiresExplicitAck && (
                                    <Checkbox
                                        size='medium'
                                        checked={acknowledged}
                                        onChange={(e) => setAcknowledged(e.target.checked)}
                                    >
                                        {modalAction.plugin.privileged ? (
                                            <FormattedMessage {...messages.acknowledgePrivileged}/>
                                        ) : (
                                            <FormattedMessage {...messages.acknowledgeCritical}/>
                                        )}
                                    </Checkbox>
                                )}
                            </>
                        ) : (
                            <p>
                                <FormattedMessage
                                    id='admin.plugin_approvals.modal.revoke_summary'
                                    defaultMessage='Revoking approval for {plugin} prevents this permissions hash from being enabled or registering new replicas until approved again.'
                                    values={{plugin: <strong>{modalAction.plugin.name || modalAction.plugin.plugin_id}</strong>}}
                                />
                            </p>
                        )}
                    </div>
                </GenericModal>
            )}
        </div>
    );
}
