// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {DotsVerticalIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import * as Menu from 'components/menu';

import {AddMethodPage} from './add_method_page';
import {WORKLOAD_API_BASE, del, get, listTeamChannels, post, put} from './api';
import {BotMembershipsPanel} from './bot_memberships_panel';
import {ConfirmDialog, CopyButton, Field, FormFooter, Notice, OwnerAutocompleteInput, Page, Panel, RequiredLabel, SegmentedControl, StatusTag, Table, Tabs} from './common';
import {ProviderIcon} from './provider_icon';
import type {ActivityEvent, Binding, ChannelOption, Identity, IssuedCredential, Policy, UnmanagedInventory} from './types';
import {ErrorText, Muted, Stack, TimeCell, useLoader, useT} from './util';

interface Props {
    identityId: string;
    teamId?: string;
    initialCredential?: IssuedCredential;
    onBack: () => void;
    onDeleted: () => void;
}

export const IdentityDetail: React.FC<Props> = ({identityId, teamId, initialCredential, onBack, onDeleted}) => {
    const t = useT();
    const detail = useLoader(() => get<Identity>(`/identities/${identityId}`), [identityId]);
    const policy = useLoader(() => get<Policy>(`/identities/${identityId}/policy`), [identityId]);
    const activity = useLoader(() => get<ActivityEvent[]>(`/activity?identity_id=${encodeURIComponent(identityId)}&limit=50`), [identityId]);
    const unmanaged = useLoader(() => get<UnmanagedInventory>('/unmanaged'));
    const channels = useLoader<ChannelOption[]>(() => (teamId ? listTeamChannels(teamId) : Promise.resolve([])), [teamId]);

    const [sub, setSub] = useState<'detail' | 'add_method'>('detail');
    const [detailTab, setDetailTab] = useState<'overview' | 'activity'>('overview');
    const [revealedCred, setRevealedCred] = useState<IssuedCredential | undefined>(initialCredential);
    const [notice, setNotice] = useState('');
    const [error, setError] = useState('');
    const [ownerInput, setOwnerInput] = useState('');
    const [credExpiryDays, setCredExpiryDays] = useState<string>('90');

    // Inline metadata editor
    const [editingMeta, setEditingMeta] = useState(false);
    const [editName, setEditName] = useState('');
    const [editDescription, setEditDescription] = useState('');
    const [editLabels, setEditLabels] = useState('');

    // Confirmation dialog state
    const [confirmAction, setConfirmAction] = useState<{title: string; message: string; confirmLabel: string; run: () => void} | null>(null);

    // Target binding form state
    const [targetMode, setTargetMode] = useState<'create' | 'adopt'>(teamId ? 'create' : 'adopt');
    const [channelId, setChannelId] = useState('');
    const [webhookName, setWebhookName] = useState('');
    const [adoptWebhookRef, setAdoptWebhookRef] = useState('');
    const [savingTarget, setSavingTarget] = useState(false);

    if (sub === 'add_method' && detail.data) {
        return (
            <AddMethodPage
                identityId={identityId}
                hasBot={Boolean(detail.data.bot_user_id)}
                onBack={() => setSub('detail')}
                onDone={() => {
                    setSub('detail');
                    detail.reload();
                }}
            />
        );
    }

    const id = detail.data;
    if (!id) {
        return (
            <Page
                title={t('wi.identities.detail_title')}
                onBack={onBack}
            >
                <ErrorText message={detail.error}/>
            </Page>
        );
    }

    const governing = policy.data && policy.data.id ? policy.data : undefined;
    const callerUrl = (b: Binding) => `${window.location.origin}${WORKLOAD_API_BASE}/hooks/${b.id}`;

    const runAction = async (fn: () => Promise<unknown>, okMsg?: string) => {
        setError('');
        setNotice('');
        try {
            await fn();
            if (okMsg) {
                setNotice(okMsg);
            }
            detail.reload();
            unmanaged.reload();
        } catch (err) {
            setError((err as Error).message);
        }
    };

    const addOwner = () => {
        const value = ownerInput.trim();
        if (!value) {
            return;
        }
        runAction(async () => {
            await post(`/identities/${identityId}/owners`, {username: value});
            setOwnerInput('');
        });
    };

    const createInlineWebhook = async () => {
        const chosenChannel = channelId || channels.data?.[0]?.id || '';
        if (!chosenChannel) {
            setError(t('wi.targets.channel_required'));
            return;
        }
        setSavingTarget(true);
        setError('');
        try {
            await post(`/identities/${identityId}/bindings`, {
                kind: 'incoming_webhook',
                create_webhook: {
                    channel_id: chosenChannel,
                    display_name: webhookName.trim(),
                },
            });
            setWebhookName('');
            setNotice(t('wi.targets.created'));
            detail.reload();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSavingTarget(false);
        }
    };

    const adoptExistingWebhook = async () => {
        const chosenRef = adoptWebhookRef || unmanaged.data?.webhooks?.[0]?.ref || '';
        if (!chosenRef) {
            setError(t('wi.targets.webhook_required'));
            return;
        }
        setSavingTarget(true);
        setError('');
        try {
            await post(`/unmanaged/webhooks/${encodeURIComponent(chosenRef)}/adopt`, {identity_id: identityId});
            setAdoptWebhookRef('');
            setNotice(t('wi.targets.adopted'));
            detail.reload();
            unmanaged.reload();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSavingTarget(false);
        }
    };

    const deleteIdentity = () => {
        setConfirmAction({
            title: t('wi.common.delete'),
            message: t('wi.identities.delete_confirm', {name: id.name}),
            confirmLabel: t('wi.common.delete'),
            run: () => runAction(async () => {
                await del(`/identities/${identityId}`);
                onDeleted();
            }),
        });
    };

    const startEditMeta = () => {
        setEditName(id.name);
        setEditDescription(id.description || '');
        setEditLabels((id.labels || []).join(', '));
        setEditingMeta(true);
    };

    const saveMeta = () => runAction(async () => {
        await put(`/identities/${identityId}`, {
            name: editName.trim(),
            description: editDescription.trim(),
            labels: editLabels.split(',').map((s) => s.trim()).filter(Boolean),
        });
        setEditingMeta(false);
    }, t('wi.detail.edit_saved'));

    const methods = id.methods || [];
    const bindings = id.bindings || [];
    const owners = id.owners || [];
    const activeOwnerCount = owners.filter((o) => o.active).length;
    const events = activity.data || [];
    const expiryRequired = Boolean(governing?.static_rules?.expiry_required);

    const effectiveExpiryMs = () => {
        const days = Number(credExpiryDays);
        if (!days || days <= 0) {
            return expiryRequired ? Date.now() + (90 * 24 * 60 * 60 * 1000) : 0;
        }
        return Date.now() + (days * 24 * 60 * 60 * 1000);
    };

    const mintClientCredentials = () => runAction(async () => {
        const exp = effectiveExpiryMs();
        const res = await post<{id: string; client_id?: string; client_secret?: string}>(`/identities/${identityId}/methods`, {
            name: `${id.name} client credentials`,
            type: 'client_credentials',
            ...(exp > 0 ? {expires_at: exp} : {}),
        });
        setRevealedCred({
            method_id: res.id,
            type: 'client_credentials',
            client_id: res.client_id,
            client_secret: res.client_secret,
        });
    });

    const mintStaticKey = () => runAction(async () => {
        const exp = effectiveExpiryMs();
        const res = await post<{id: string; token?: string; token_id?: string}>(`/identities/${identityId}/methods`, {
            name: `${id.name} static key`,
            type: 'static_token',
            create_token: true,
            ...(exp > 0 ? {expires_at: exp} : {}),
        });
        setRevealedCred({
            method_id: res.id,
            type: 'static_token',
            token: res.token,
            token_id: res.token_id,
        });
    });

    const rotateClientSecret = (methodId: string) => runAction(async () => {
        const res = await post<{id: string; client_id?: string; client_secret?: string}>(`/identities/${identityId}/methods/${methodId}/rotate`, {
            overlap_hours: 24,
        });
        setRevealedCred({
            method_id: res.id,
            type: 'client_credentials',
            client_id: res.client_id,
            client_secret: res.client_secret,
        });
    });

    const formatTelemetryTime = (ms?: number) => (ms ? new Date(ms).toLocaleString() : t('wi.common.never'));

    return (
        <Page
            title={id.name}
            subtitle={id.description || undefined}
            onBack={onBack}
            trailing={
                <>
                    <Button
                        emphasis='tertiary'
                        size='small'
                        onClick={startEditMeta}
                        data-testid='wi-edit-identity'
                    >
                        {t('wi.detail.edit_button')}
                    </Button>
                    {id.status === 'suspended' ? (
                        <Button
                            emphasis='tertiary'
                            size='small'
                            onClick={() => runAction(() => post(`/identities/${identityId}/resume`), t('wi.identities.resumed'))}
                            data-testid='wi-resume-identity'
                        >
                            {t('wi.identities.resume')}
                        </Button>
                    ) : (
                        <Button
                            emphasis='tertiary'
                            size='small'
                            destructive={true}
                            onClick={() => setConfirmAction({
                                title: t('wi.detail.confirm_suspend_title'),
                                message: t('wi.detail.confirm_suspend_body'),
                                confirmLabel: t('wi.identities.suspend'),
                                run: () => runAction(() => post(`/identities/${identityId}/suspend`), t('wi.identities.suspended')),
                            })}
                            data-testid='wi-suspend-identity'
                        >
                            {t('wi.identities.suspend')}
                        </Button>
                    )}
                    <Menu.Container
                        menuButton={{
                            id: `wi-detail-menu-${id.id}`,
                            class: 'btn btn-icon btn-sm',
                            'aria-label': t('wi.common.more_actions'),
                            children: <Icon glyph={<DotsVerticalIcon/>}/>,
                        }}
                        menu={{
                            id: `wi-detail-menu-dropdown-${id.id}`,
                            'aria-label': t('wi.common.more_actions'),
                        }}
                    >
                        <Menu.Item
                            id={`wi-end-tokens-${id.id}`}
                            data-testid='wi-end-tokens'
                            isDestructive={true}
                            onClick={() => setConfirmAction({
                                title: t('wi.detail.confirm_end_tokens_title'),
                                message: t('wi.detail.confirm_end_tokens_body'),
                                confirmLabel: t('wi.identities.end_tokens'),
                                run: () => runAction(() => post(`/identities/${identityId}/end-tokens`), t('wi.identities.tokens_ended')),
                            })}
                            labels={<span>{t('wi.identities.end_tokens')}</span>}
                        />
                        <Menu.Item
                            id={`wi-delete-identity-${id.id}`}
                            isDestructive={true}
                            onClick={deleteIdentity}
                            labels={<span>{t('wi.common.delete')}</span>}
                        />
                    </Menu.Container>
                </>
            }
        >
            <Stack>
                <div className='wi-row'>
                    <StatusTag status={id.status}/>
                    {id.bot_username && (
                        <Tag
                            label={`@${id.bot_username}`}
                            size='small'
                        />
                    )}
                    {!id.bot_user_id && (
                        <Tag
                            label={t('wi.identities.webhook_only')}
                            size='small'
                        />
                    )}
                    {id.bot_user_id && (
                        <Tag
                            label={id.use_workload_identity ? t('wi.identities.bot_enforced') : t('wi.identities.bot_legacy_allowed')}
                            type={id.use_workload_identity ? 'success' : 'warning'}
                            size='small'
                        />
                    )}
                    {governing && <Muted>{t('wi.identities.governed_by', {name: governing.name})}</Muted>}
                </div>

                {(id.status === 'degraded' || id.status === 'suspended') && (
                    <div data-testid='wi-status-banner'>
                        <Notice
                            type={id.status === 'degraded' ? 'warning' : 'danger'}
                            title={id.status === 'degraded' ? t('wi.detail.status_degraded_title') : t('wi.detail.status_suspended_title')}
                            description={id.status_reason || undefined}
                        />
                    </div>
                )}

                {id.bot_user_id && !id.use_workload_identity && (
                    <div>
                        <Notice
                            type='warning'
                            title={t('wi.identities.bot_enforcement_notice')}
                            description={t('wi.identities.bot_enforcement_hint')}
                        />
                        <div className='wi-notice-action'>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                onClick={() => runAction(() => put(`/identities/${identityId}/bot-enforcement`, {use_workload_identity: true}), t('wi.identities.bot_enforcement_enabled'))}
                                data-testid='wi-enable-bot-enforcement'
                            >
                                {t('wi.identities.enable_bot_enforcement')}
                            </Button>
                        </div>
                    </div>
                )}

                {editingMeta && (
                    <Panel title={t('wi.detail.edit_button')}>
                        <div className='wi-form'>
                            <Stack gap='xxl'>
                                <TextInput
                                    label={<RequiredLabel text={t('wi.identities.field_name')}/>}
                                    required={true}
                                    value={editName}
                                    onChange={(e) => setEditName(e.target.value)}
                                />
                                <TextInput
                                    label={t('wi.identities.field_description')}
                                    value={editDescription}
                                    onChange={(e) => setEditDescription(e.target.value)}
                                />
                                <TextInput
                                    label={t('wi.identities.field_labels')}
                                    value={editLabels}
                                    placeholder={t('wi.placeholder.labels')}
                                    onChange={(e) => setEditLabels(e.target.value)}
                                />
                                <FormFooter>
                                    <Button
                                        emphasis='primary'
                                        size='small'
                                        disabled={!editName.trim()}
                                        onClick={saveMeta}
                                    >
                                        {t('wi.common.save')}
                                    </Button>
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        onClick={() => setEditingMeta(false)}
                                    >
                                        {t('wi.common.cancel')}
                                    </Button>
                                </FormFooter>
                            </Stack>
                        </div>
                    </Panel>
                )}

                {revealedCred && (revealedCred.client_secret || revealedCred.token) && (
                    <div className='wi-secret-card'>
                        <Notice
                            type='warning'
                            title={t('wi.methods.secret_once_title')}
                        />
                        {revealedCred.client_id && (
                            <div className='wi-secret-row'>
                                <code className='wi-secret-value'>{`client_id: ${revealedCred.client_id}`}</code>
                                <CopyButton
                                    value={revealedCred.client_id}
                                    label={t('wi.common.copy_client_id')}
                                    testId='wi-copy-client-id'
                                />
                            </div>
                        )}
                        {revealedCred.client_secret && (
                            <div className='wi-secret-row'>
                                <code className='wi-secret-value'>{`client_secret: ${revealedCred.client_secret}`}</code>
                                <CopyButton
                                    value={revealedCred.client_secret}
                                    label={t('wi.common.copy_client_secret')}
                                    testId='wi-copy-client-secret'
                                />
                            </div>
                        )}
                        {revealedCred.token && (
                            <div className='wi-secret-row'>
                                <code className='wi-secret-value'>{`token: ${revealedCred.token}`}</code>
                                <CopyButton
                                    value={revealedCred.token}
                                    label={t('wi.common.copy_token')}
                                    testId='wi-copy-token'
                                />
                            </div>
                        )}
                        <div>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                onClick={() => setRevealedCred(undefined)}
                            >
                                {t('wi.common.dismiss')}
                            </Button>
                        </div>
                    </div>
                )}

                {notice && (
                    <Notice
                        type='success'
                        title={notice}
                        onDismiss={() => setNotice('')}
                    />
                )}
                <ErrorText message={error || detail.error}/>

                <Tabs
                    appearance='underlined'
                    activeKey={detailTab}
                    onChange={(key) => setDetailTab(key as 'overview' | 'activity')}
                    tabs={[
                        {key: 'overview', label: t('wi.detail.tab_overview')},
                        {key: 'activity', label: t('wi.detail.tab_activity', {count: events.length})},
                    ]}
                />

                {detailTab === 'activity' ? (
                    <Panel>
                        {events.length === 0 ? (
                            <Muted>{t('wi.activity.empty_title')}</Muted>
                        ) : (
                            <Table
                                headers={[t('wi.activity.col_time'), t('wi.activity.col_method'), t('wi.activity.col_target'), t('wi.activity.col_result'), t('wi.activity.col_reason')]}
                                testId='wi-identity-activity-table'
                            >
                                {events.map((ev) => (
                                    <tr key={ev.id}>
                                        <td><TimeCell millis={ev.timestamp}/></td>
                                        <td>{ev.method_name || ev.issuer_name || '—'}</td>
                                        <td>{ev.target_kind || '—'}</td>
                                        <td>
                                            <Tag
                                                label={ev.result === 'allowed' ? t('wi.activity.result_allowed') : t('wi.activity.result_refused')}
                                                type={ev.result === 'allowed' ? 'success' : 'danger'}
                                                size='small'
                                            />
                                        </td>
                                        <td>{ev.reason || ev.report_only_reason || '—'}</td>
                                    </tr>
                                ))}
                            </Table>
                        )}
                    </Panel>
                ) : (
                    <>
                        <Panel
                            title={t('wi.methods.panel_title')}
                            actions={
                                <Button
                                    emphasis='primary'
                                    size='small'
                                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                    onClick={() => setSub('add_method')}
                                    data-testid='wi-add-method'
                                >
                                    {t('wi.methods.add')}
                                </Button>
                            }
                        >
                            {methods.length === 0 ? (
                                <EmptyState
                                    title={t('wi.methods.empty_title')}
                                    description={t('wi.methods.empty_description')}
                                />
                            ) : (
                                <Table
                                    headers={[t('wi.methods.col_name'), t('wi.methods.col_type'), t('wi.methods.col_status'), t('wi.methods.col_last_used'), '']}
                                    testId='wi-methods-table'
                                >
                                    {methods.map((m) => {
                                        const pinned = m.oidc_config?.pinned_ids;
                                        let typeLabel = t('wi.methods.type_static');
                                        if (m.type === 'oidc_federation') {
                                            typeLabel = t('wi.methods.type_oidc');
                                        } else if (m.type === 'client_credentials') {
                                            typeLabel = t('wi.methods.type_client_credentials');
                                        }
                                        return (
                                            <tr key={m.id}>
                                                <td>
                                                    <div className='wi-issuer-cell'>
                                                        {m.template && <ProviderIcon template={m.template}/>}
                                                        <div>
                                                            <div className='wi-primary'>{m.name}</div>
                                                            {m.client_credentials_config?.client_id && (
                                                                <div className='wi-sub'>
                                                                    <code>{m.client_credentials_config.client_id}</code>
                                                                    {m.client_credentials_config.secret_prefix ? ` · ${m.client_credentials_config.secret_prefix}…` : ''}
                                                                </div>
                                                            )}
                                                            {pinned && Object.keys(pinned).length > 0 && (
                                                                <div className='wi-sub'>
                                                                    {t('wi.methods.pinned_claims', {
                                                                        claims: Object.entries(pinned).map(([k, v]) => `${k}=${v}`).join(', '),
                                                                    })}
                                                                </div>
                                                            )}
                                                        </div>
                                                    </div>
                                                </td>
                                                <td>{typeLabel}</td>
                                                <td><StatusTag status={m.enabled ? 'active' : 'disabled'}/></td>
                                                <td><TimeCell millis={m.last_used_at}/></td>
                                                <td>
                                                    <div className='wi-actions'>
                                                        {m.type === 'oidc_federation' && pinned && Object.keys(pinned).length > 0 && (
                                                            <Button
                                                                emphasis='quaternary'
                                                                size='small'
                                                                compact={true}
                                                                onClick={() => runAction(() => put(`/identities/${identityId}/methods/${m.id}`, {
                                                                    oidc_config: {...m.oidc_config, pinned_ids: {}},
                                                                }), t('wi.methods.pins_reset'))}
                                                            >
                                                                {t('wi.methods.reset_pins')}
                                                            </Button>
                                                        )}
                                                        {m.type === 'client_credentials' && (
                                                            <Button
                                                                emphasis='quaternary'
                                                                size='small'
                                                                compact={true}
                                                                onClick={() => rotateClientSecret(m.id)}
                                                                data-testid={`wi-rotate-secret-${m.id}`}
                                                            >
                                                                {t('wi.methods.rotate_secret')}
                                                            </Button>
                                                        )}
                                                        <Button
                                                            emphasis='quaternary'
                                                            size='small'
                                                            compact={true}
                                                            onClick={() => runAction(() => put(`/identities/${identityId}/methods/${m.id}`, {enabled: !m.enabled}))}
                                                        >
                                                            {m.enabled ? t('wi.methods.disable') : t('wi.methods.enable')}
                                                        </Button>
                                                        <Button
                                                            emphasis='quaternary'
                                                            size='small'
                                                            compact={true}
                                                            destructive={true}
                                                            onClick={() => setConfirmAction({
                                                                title: t('wi.common.delete'),
                                                                message: m.name,
                                                                confirmLabel: t('wi.common.delete'),
                                                                run: () => runAction(() => del(`/identities/${identityId}/methods/${m.id}`)),
                                                            })}
                                                        >
                                                            {t('wi.common.delete')}
                                                        </Button>
                                                    </div>
                                                </td>
                                            </tr>
                                        );
                                    })}
                                </Table>
                            )}
                            {id.bot_user_id && (
                                <div className='wi-mint-bar'>
                                    <div className='wi-expiry-select'>
                                        <Select
                                            label={t('wi.methods.expiry_label')}
                                            value={credExpiryDays}
                                            options={[
                                                {value: '30', label: t('wi.methods.expiry_days', {days: 30})},
                                                {value: '90', label: t('wi.methods.expiry_days', {days: 90})},
                                                {value: '180', label: t('wi.methods.expiry_days', {days: 180})},
                                                {value: '365', label: t('wi.methods.expiry_days', {days: 365})},
                                                ...(expiryRequired ? [] : [{value: '0', label: t('wi.methods.expiry_never')}]),
                                            ]}
                                            onChange={setCredExpiryDays}
                                            data-testid='wi-method-expiry-select'
                                        />
                                    </div>
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        onClick={mintClientCredentials}
                                        data-testid='wi-add-client-credentials'
                                    >
                                        {t('wi.methods.add_client_credentials')}
                                    </Button>
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        onClick={mintStaticKey}
                                        data-testid='wi-mint-static-key'
                                    >
                                        {t('wi.methods.mint_static_key')}
                                    </Button>
                                </div>
                            )}
                        </Panel>

                        <Panel
                            title={t('wi.targets.panel_title')}
                            subtitle={t('wi.targets.panel_subtitle')}
                        >
                            <Stack>
                                {bindings.length > 0 && (
                                    <Table
                                        headers={[t('wi.targets.col_target'), t('wi.targets.col_caller_url'), t('wi.targets.col_legacy'), '']}
                                        testId='wi-bindings-table'
                                    >
                                        {bindings.map((b) => (
                                            <tr key={b.id}>
                                                <td>
                                                    <div className='wi-primary'>{b.display_name || b.kind}</div>
                                                    <div className='wi-sub'>{b.target_ref}</div>
                                                </td>
                                                <td>
                                                    {b.kind === 'incoming_webhook' ? (
                                                        <div className='wi-copy-row'>
                                                            <code
                                                                className='wi-subject'
                                                                data-testid={`wi-caller-url-${b.id}`}
                                                            >
                                                                {callerUrl(b)}
                                                            </code>
                                                            <CopyButton
                                                                value={callerUrl(b)}
                                                                testId={`wi-copy-caller-url-${b.id}`}
                                                            />
                                                        </div>
                                                    ) : '—'}
                                                </td>
                                                <td>
                                                    {b.kind === 'incoming_webhook' && b.legacy_url_active && (
                                                        <Tag
                                                            label={t('wi.targets.legacy_url_active')}
                                                            type='warning'
                                                            size='small'
                                                        />
                                                    )}
                                                    {b.kind === 'incoming_webhook' && !b.legacy_url_active && (
                                                        <Tag
                                                            label={t('wi.targets.legacy_url_disabled')}
                                                            type='success'
                                                            size='small'
                                                        />
                                                    )}
                                                    {b.kind === 'incoming_webhook' && (
                                                        <div className='wi-sub'>
                                                            {t('wi.targets.telemetry', {
                                                                federated: formatTelemetryTime(b.federated_last_used_at),
                                                                legacy: formatTelemetryTime(b.legacy_last_used_at),
                                                            })}
                                                        </div>
                                                    )}
                                                </td>
                                                <td>
                                                    <div className='wi-actions'>
                                                        {b.kind === 'incoming_webhook' && (
                                                            <Button
                                                                emphasis='quaternary'
                                                                size='small'
                                                                compact={true}
                                                                onClick={() => runAction(() => post(`/identities/${identityId}/bindings/${b.id}/rotate`), t('wi.targets.rotated'))}
                                                                data-testid={`wi-rotate-binding-${b.id}`}
                                                            >
                                                                {t('wi.targets.rotate')}
                                                            </Button>
                                                        )}
                                                        <Button
                                                            emphasis='quaternary'
                                                            size='small'
                                                            compact={true}
                                                            destructive={true}
                                                            onClick={() => runAction(() => del(`/identities/${identityId}/bindings/${b.id}${b.kind === 'incoming_webhook' && !b.legacy_url_active ? '?delete_webhook=true' : ''}`))}
                                                        >
                                                            {t('wi.common.remove')}
                                                        </Button>
                                                    </div>
                                                </td>
                                            </tr>
                                        ))}
                                    </Table>
                                )}

                                {teamId && (
                                    <Field label={t('wi.targets.add_webhook')}>
                                        <SegmentedControl
                                            role='radiogroup'
                                            aria-label={t('wi.targets.add_webhook')}
                                            options={[
                                                {key: 'create', label: t('wi.targets.mode_create')},
                                                {key: 'adopt', label: t('wi.targets.mode_adopt')},
                                            ]}
                                            value={targetMode}
                                            onChange={(key) => setTargetMode(key as 'create' | 'adopt')}
                                        />
                                    </Field>
                                )}

                                {teamId && targetMode === 'create' && (
                                    <div className='wi-form'>
                                        <Stack gap='l'>
                                            <Select
                                                label={t('wi.targets.field_channel')}
                                                value={channelId || channels.data?.[0]?.id || ''}
                                                options={(channels.data || []).map((c) => ({value: c.id, label: c.display_name || c.name}))}
                                                onChange={(value) => setChannelId(value)}
                                                data-testid='wi-webhook-channel'
                                            />
                                            <TextInput
                                                label={t('wi.targets.field_name')}
                                                value={webhookName}
                                                onChange={(e) => setWebhookName(e.target.value)}
                                                data-testid='wi-webhook-name'
                                            />
                                            <div>
                                                <Button
                                                    emphasis='tertiary'
                                                    size='small'
                                                    loading={savingTarget}
                                                    onClick={createInlineWebhook}
                                                    data-testid='wi-create-webhook-submit'
                                                >
                                                    {t('wi.targets.create_button')}
                                                </Button>
                                            </div>
                                        </Stack>
                                    </div>
                                )}
                                {(!teamId || targetMode !== 'create') && (
                                    (unmanaged.data?.webhooks || []).length === 0 ? (
                                        <Muted>{t('wi.targets.no_unmanaged_webhooks')}</Muted>
                                    ) : (
                                        <div className='wi-form'>
                                            <Stack gap='l'>
                                                <Select
                                                    label={t('wi.targets.field_existing_webhook')}
                                                    value={adoptWebhookRef || unmanaged.data?.webhooks?.[0]?.ref || ''}
                                                    options={(unmanaged.data?.webhooks || []).map((w) => ({
                                                        value: w.ref,
                                                        label: w.display_name || t('wi.unmanaged.unnamed_webhook'),
                                                    }))}
                                                    onChange={(value) => setAdoptWebhookRef(value)}
                                                    data-testid='wi-adopt-webhook-select'
                                                />
                                                <div>
                                                    <Button
                                                        emphasis='tertiary'
                                                        size='small'
                                                        loading={savingTarget}
                                                        onClick={adoptExistingWebhook}
                                                        data-testid='wi-adopt-webhook-submit'
                                                    >
                                                        {t('wi.targets.adopt_button')}
                                                    </Button>
                                                </div>
                                            </Stack>
                                        </div>
                                    )
                                )}
                            </Stack>
                        </Panel>

                        {id.bot_user_id && (
                            <BotMembershipsPanel
                                botUserId={id.bot_user_id}
                                defaultTeamId={teamId}
                            />
                        )}

                        <Panel title={t('wi.owners.panel_title')}>
                            <Stack>
                                <Table
                                    headers={[t('wi.owners.col_owner'), t('wi.owners.col_status'), '']}
                                    testId='wi-owners-table'
                                >
                                    {owners.map((o) => (
                                        <tr key={o.user_id}>
                                            <td>{o.username ? `@${o.username}` : o.user_id}</td>
                                            <td>
                                                {o.active ? (
                                                    <StatusTag status='active'/>
                                                ) : (
                                                    <Tag
                                                        label={t('wi.status.deactivated')}
                                                        type='warning'
                                                        size='small'
                                                    />
                                                )}
                                            </td>
                                            <td>
                                                <div className='wi-actions'>
                                                    <Button
                                                        emphasis='quaternary'
                                                        size='small'
                                                        compact={true}
                                                        destructive={true}
                                                        onClick={() => {
                                                            const doRemove = () => runAction(() => del(`/identities/${identityId}/owners/${o.user_id}`));
                                                            if (o.active && activeOwnerCount <= 1) {
                                                                setConfirmAction({
                                                                    title: t('wi.detail.confirm_remove_last_owner_title'),
                                                                    message: t('wi.detail.confirm_remove_last_owner_body'),
                                                                    confirmLabel: t('wi.common.remove'),
                                                                    run: doRemove,
                                                                });
                                                                return;
                                                            }
                                                            doRemove();
                                                        }}
                                                    >
                                                        {t('wi.common.remove')}
                                                    </Button>
                                                </div>
                                            </td>
                                        </tr>
                                    ))}
                                </Table>
                                <div className='wi-row'>
                                    <OwnerAutocompleteInput
                                        label={t('wi.owners.add_label')}
                                        value={ownerInput}
                                        onChange={setOwnerInput}
                                        placeholder={t('wi.owners.add_placeholder')}
                                        testId='wi-owner-autocomplete'
                                    />
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        onClick={addOwner}
                                    >
                                        {t('wi.owners.add_button')}
                                    </Button>
                                </div>
                            </Stack>
                        </Panel>
                    </>
                )}
            </Stack>
            {confirmAction && (
                <ConfirmDialog
                    show={true}
                    title={confirmAction.title}
                    message={confirmAction.message}
                    confirmLabel={confirmAction.confirmLabel}
                    onConfirm={() => {
                        const fn = confirmAction.run;
                        setConfirmAction(null);
                        fn();
                    }}
                    onCancel={() => setConfirmAction(null)}
                />
            )}
        </Page>
    );
};
