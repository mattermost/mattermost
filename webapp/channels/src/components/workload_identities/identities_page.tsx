// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {useHistory, useLocation} from 'react-router-dom';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SearchInput} from '@mattermost/compass-ui/components/search-input';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import BotDefaultIcon from 'images/bot_default_icon.png';
import {imageURLForUser} from 'utils/utils';

import {get, listTeamChannels, post, uploadBotAvatar} from './api';
import {FormFooter, Notice, OwnerAutocompleteInput, Page, Panel, RequiredLabel, SegmentedControl, StatusTag, Table, Tabs} from './common';
import {IdentityDetail} from './identity_detail';
import {EMPTY_OIDC_DRAFT, isOidcDraftComplete, oidcDraftToBody} from './oidc_method_draft';
import type {OidcMethodDraft} from './oidc_method_draft';
import {OidcMethodFields} from './oidc_method_fields';
import type {ChannelOption, Identity, IssuedCredential, Issuer, TemplateInfo, UnmanagedInventory} from './types';
import {ErrorText, Muted, Stack, TimeCell, useLoader, useT} from './util';

type View =
    | {name: 'list'} |
    {name: 'detail'; id: string; issuedCredential?: IssuedCredential} |
    {name: 'add'; initialBotUserId?: string; initialName?: string; capabilityPreset?: 'bot' | 'webhook'};

type StatusFilter = 'all' | 'attention' | 'active';
type BotMode = 'new' | 'existing' | 'none';
type WebhookMode = 'enabled' | 'none';
type InitialCredMode = 'none' | 'oidc_federation' | 'client_credentials' | 'static_token' | 'webhook_secret';

interface Props {
    teamId?: string;
    teamName?: string;
}

function parseSubRoute(pathname: string, search: string, teamName?: string): View | null {
    const base = teamName ? `/${teamName}/integrations/workload_identities` : '/admin_console/integrations/workload_identities';
    if (!pathname.startsWith(base)) {
        return null;
    }
    const rest = pathname.slice(base.length).replace(/^\/+/, '');
    if (!rest) {
        return {name: 'list'};
    }
    if (rest === 'new') {
        const params = new URLSearchParams(search);
        const cap = params.get('capability');
        return {
            name: 'add',
            capabilityPreset: cap === 'bot' || cap === 'webhook' ? cap : undefined,
        };
    }
    const id = rest.split('/')[0];
    return {name: 'detail', id};
}

export const IdentitiesPage: React.FC<Props> = ({teamId, teamName}) => {
    const t = useT();
    const history = useHistory();
    const location = useLocation();
    const [localView, setLocalView] = useState<View>({name: 'list'});
    const [pendingCred, setPendingCred] = useState<IssuedCredential | undefined>(undefined);
    const [tab, setTab] = useState<'managed' | 'unmanaged'>('managed');
    const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
    const [searchQuery, setSearchQuery] = useState('');
    const [showSystemBots, setShowSystemBots] = useState(false);
    const [notice, setNotice] = useState('');
    const identities = useLoader(() => get<Identity[]>('/identities'));
    const unmanaged = useLoader(() => get<UnmanagedInventory>('/unmanaged'));

    const routeView = parseSubRoute(location.pathname, location.search, teamName);
    const view: View = routeView || localView;

    const navigateTo = (next: View) => {
        if (next.name === 'detail') {
            setPendingCred(next.issuedCredential);
        } else {
            setPendingCred(undefined);
        }
        const base = teamName ? `/${teamName}/integrations/workload_identities` : '/admin_console/integrations/workload_identities';
        if (location.pathname.startsWith(base)) {
            if (next.name === 'list') {
                history.push(base);
                return;
            }
            if (next.name === 'detail') {
                history.push(`${base}/${next.id}`);
                return;
            }
            if (next.name === 'add' && teamName) {
                setLocalView(next);
                history.push(next.capabilityPreset ? `${base}/new?capability=${next.capabilityPreset}` : `${base}/new`);
                return;
            }
        }
        setLocalView(next);
    };

    if (view.name === 'detail') {
        return (
            <IdentityDetail
                identityId={view.id}
                teamId={teamId}
                initialCredential={view.issuedCredential || pendingCred}
                onBack={() => {
                    navigateTo({name: 'list'});
                    identities.reload();
                    unmanaged.reload();
                }}
                onDeleted={() => {
                    navigateTo({name: 'list'});
                    identities.reload();
                    unmanaged.reload();
                }}
            />
        );
    }

    if (view.name === 'add') {
        const adoptState = localView.name === 'add' ? localView : undefined;
        return (
            <AddIdentity
                teamId={teamId}
                unmanaged={unmanaged.data}
                initialBotUserId={view.initialBotUserId || adoptState?.initialBotUserId}
                initialName={view.initialName || adoptState?.initialName}
                capabilityPreset={view.capabilityPreset || adoptState?.capabilityPreset}
                onBack={() => navigateTo({name: 'list'})}
                onCreated={(created) => {
                    identities.reload();
                    unmanaged.reload();
                    navigateTo({name: 'detail', id: created.id, issuedCredential: created.issued_credential});
                }}
            />
        );
    }

    const adoptWebhookAsNew = async (ref: string, displayName: string) => {
        setNotice('');
        try {
            const created = await post<Identity>('/identities', {
                name: displayName || t('wi.identities.adopted_webhook_name'),
            });
            await post(`/unmanaged/webhooks/${encodeURIComponent(ref)}/adopt`, {
                identity_id: created.id,
            });
            identities.reload();
            unmanaged.reload();
            navigateTo({name: 'detail', id: created.id});
        } catch (err) {
            setNotice((err as Error).message);
        }
    };

    const list = identities.data || [];
    const attentionCount = list.filter((i) => i.status === 'degraded' || i.status === 'suspended').length;
    const activeCount = list.filter((i) => i.status === 'active').length;
    const activeStatusFilter: StatusFilter = statusFilter === 'attention' && attentionCount === 0 ? 'all' : statusFilter;

    const statusRank = (status: string): number => {
        if (status === 'degraded') {
            return 0;
        }
        if (status === 'suspended') {
            return 1;
        }
        return 2;
    };

    const q = searchQuery.trim().toLowerCase();
    const filteredList = [...list].
        filter((i) => {
            if (activeStatusFilter === 'attention') {
                return i.status === 'degraded' || i.status === 'suspended';
            }
            if (activeStatusFilter === 'active') {
                return i.status === 'active';
            }
            return true;
        }).
        filter((i) => {
            if (!q) {
                return true;
            }
            const ownerMatch = (i.owners || []).some((o) => (o.username || o.user_id).toLowerCase().includes(q));
            return i.name.toLowerCase().includes(q) || (i.bot_username || '').toLowerCase().includes(q) || ownerMatch;
        }).
        sort((a, b) => statusRank(a.status) - statusRank(b.status) || a.name.localeCompare(b.name));

    const unmanagedBots = unmanaged.data?.bots || [];
    const visibleUnmanagedBots = showSystemBots ? unmanagedBots : unmanagedBots.filter((b) => b.adoptable);
    const unmanagedWebhooks = unmanaged.data?.webhooks || [];

    return (
        <Page
            title={t('wi.nav.identities')}
            subtitle={t('wi.identities.intro')}
            trailing={
                <Button
                    emphasis='primary'
                    size='small'
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                    onClick={() => navigateTo({name: 'add'})}
                    data-testid='wi-add-identity'
                >
                    {t('wi.identities.add')}
                </Button>
            }
        >
            <Stack>
                {notice && (
                    <Notice
                        type='danger'
                        title={notice}
                    />
                )}
                <ErrorText message={identities.error || unmanaged.error}/>

                <Tabs
                    appearance='underlined'
                    activeKey={tab}
                    onChange={(key) => setTab(key as 'managed' | 'unmanaged')}
                    tabs={[
                        {key: 'managed', label: t('wi.identities.tab_managed', {count: list.length})},
                        {key: 'unmanaged', label: t('wi.identities.tab_unmanaged', {count: visibleUnmanagedBots.length + unmanagedWebhooks.length})},
                    ]}
                />

                {tab === 'managed' ? (
                    <Stack>
                        {attentionCount > 0 && (
                            <div data-testid='wi-attention-banner'>
                                <Notice
                                    type='warning'
                                    title={t('wi.identities.warning_banner_title', {count: attentionCount})}
                                    description={t('wi.identities.warning_banner_body')}
                                />
                            </div>
                        )}
                        <Panel loading={identities.loading && !identities.data}>
                            {list.length === 0 && !identities.loading ? (
                                <EmptyState
                                    title={t('wi.identities.empty_title')}
                                    description={t('wi.identities.empty_description')}
                                />
                            ) : (
                                <>
                                    <div className='wi-toolbar'>
                                        <SegmentedControl
                                            role='tablist'
                                            aria-label={t('wi.identities.col_status')}
                                            options={[
                                                {key: 'all', label: t('wi.identities.filter_all', {count: list.length})},
                                                ...(attentionCount > 0 ? [{key: 'attention', label: t('wi.identities.filter_attention', {count: attentionCount})}] : []),
                                                {key: 'active', label: t('wi.identities.filter_active', {count: activeCount})},
                                            ]}
                                            value={activeStatusFilter}
                                            onChange={(key) => setStatusFilter(key as StatusFilter)}
                                        />
                                        <div className='wi-toolbar-search'>
                                            <SearchInput
                                                size='small'
                                                value={searchQuery}
                                                aria-label={t('wi.identities.search_placeholder')}
                                                placeholder={t('wi.identities.search_placeholder')}
                                                onChange={(e) => setSearchQuery(e.target.value)}
                                                onClear={() => setSearchQuery('')}
                                                data-testid='wi-identities-search'
                                            />
                                        </div>
                                    </div>
                                    <Table
                                        headers={[t('wi.identities.col_name'), t('wi.identities.col_bot'), t('wi.identities.col_owners'), t('wi.identities.col_status'), t('wi.identities.col_last_used'), '']}
                                        cols={['24%', '18%', '24%', '16%', '10%', '8%']}
                                        testId='wi-identities-table'
                                    >
                                        {filteredList.map((i) => {
                                            const owners = i.owners || [];
                                            const activeOwners = owners.filter((o) => o.active);
                                            const ownersText = owners.map((o) => `${o.username ? `@${o.username}` : o.user_id}${o.active ? '' : ` (${t('wi.status.deactivated')})`}`).join(', ');
                                            return (
                                                <tr key={i.id}>
                                                    <td>
                                                        <div className='wi-primary'>{i.name}</div>
                                                        {i.description && <div className='wi-sub'>{i.description}</div>}
                                                    </td>
                                                    <td>
                                                        <div className='wi-sub-plain'>{i.bot_username ? `@${i.bot_username}` : <Muted>{t('wi.identities.webhook_only')}</Muted>}</div>
                                                    </td>
                                                    <td>
                                                        <div className='wi-primary'>{`${activeOwners.length}/${owners.length}`}</div>
                                                        {owners.length > 0 && (
                                                            <div
                                                                className='wi-sub'
                                                                title={ownersText}
                                                            >
                                                                {ownersText}
                                                            </div>
                                                        )}
                                                    </td>
                                                    <td>
                                                        <StatusTag status={i.status}/>
                                                        {i.status_reason && <div className='wi-sub'>{i.status_reason}</div>}
                                                    </td>
                                                    <td><TimeCell millis={i.last_authenticated}/></td>
                                                    <td>
                                                        <div className='wi-actions'>
                                                            <Button
                                                                emphasis='quaternary'
                                                                size='small'
                                                                compact={true}
                                                                onClick={() => navigateTo({name: 'detail', id: i.id})}
                                                                data-testid={`wi-manage-${i.id}`}
                                                            >
                                                                {t('wi.identities.manage')}
                                                            </Button>
                                                        </div>
                                                    </td>
                                                </tr>
                                            );
                                        })}
                                    </Table>
                                </>
                            )}
                        </Panel>
                    </Stack>
                ) : (
                    <Stack>
                        <Panel
                            title={t('wi.unmanaged.bots_title')}
                            actions={
                                <Checkbox
                                    checked={showSystemBots}
                                    onChange={(e) => setShowSystemBots(e.target.checked)}
                                    data-testid='wi-show-system-bots'
                                >
                                    {t('wi.unmanaged.show_system_bots')}
                                </Checkbox>
                            }
                        >
                            {visibleUnmanagedBots.length === 0 ? (
                                <Muted>{t('wi.unmanaged.bots_empty')}</Muted>
                            ) : (
                                <Table
                                    cols={['auto', '200px', '110px']}
                                    headers={[t('wi.unmanaged.col_bot'), t('wi.identities.col_status'), '']}
                                    testId='wi-unmanaged-bots-table'
                                >
                                    {visibleUnmanagedBots.map((b) => (
                                        <tr key={b.user_id}>
                                            <td>
                                                <div className='wi-bot-cell'>
                                                    <img
                                                        className='wi-bot-avatar'
                                                        src={imageURLForUser(b.user_id)}
                                                        alt=''
                                                    />
                                                    <div>
                                                        <div className='wi-primary'>{b.display_name || `@${b.username}`}</div>
                                                        <div className='wi-sub'>{`@${b.username}`}</div>
                                                    </div>
                                                </div>
                                            </td>
                                            <td>
                                                <Tag
                                                    label={b.adoptable ? t('wi.status.active') : (b.reason || t('wi.status.disabled'))}
                                                    type={b.adoptable ? 'success' : 'default'}
                                                    size='small'
                                                />
                                            </td>
                                            <td>
                                                <div className='wi-actions'>
                                                    {b.adoptable && (
                                                        <Button
                                                            emphasis='tertiary'
                                                            size='small'
                                                            compact={true}
                                                            onClick={() => navigateTo({name: 'add', initialBotUserId: b.user_id, initialName: b.display_name || b.username})}
                                                            data-testid={`wi-adopt-bot-${b.user_id}`}
                                                        >
                                                            {t('wi.unmanaged.adopt')}
                                                        </Button>
                                                    )}
                                                </div>
                                            </td>
                                        </tr>
                                    ))}
                                </Table>
                            )}
                        </Panel>

                        <Panel title={t('wi.unmanaged.webhooks_title')}>
                            {unmanagedWebhooks.length === 0 ? (
                                <Muted>{t('wi.unmanaged.webhooks_empty')}</Muted>
                            ) : (
                                <Table
                                    cols={['auto', '110px']}
                                    headers={[t('wi.unmanaged.col_webhook'), '']}
                                    testId='wi-unmanaged-webhooks-table'
                                >
                                    {unmanagedWebhooks.map((w) => (
                                        <tr key={w.ref}>
                                            <td>
                                                <div className='wi-primary'>{w.display_name || t('wi.unmanaged.unnamed_webhook')}</div>
                                            </td>
                                            <td>
                                                <div className='wi-actions'>
                                                    <Button
                                                        emphasis='tertiary'
                                                        size='small'
                                                        compact={true}
                                                        onClick={() => adoptWebhookAsNew(w.ref, w.display_name)}
                                                        data-testid={`wi-adopt-webhook-${w.ref}`}
                                                    >
                                                        {t('wi.unmanaged.adopt')}
                                                    </Button>
                                                </div>
                                            </td>
                                        </tr>
                                    ))}
                                </Table>
                            )}
                        </Panel>
                    </Stack>
                )}
            </Stack>
        </Page>
    );
};

interface AddIdentityProps {
    teamId?: string;
    unmanaged?: UnmanagedInventory;
    initialBotUserId?: string;
    initialName?: string;
    capabilityPreset?: 'bot' | 'webhook';
    onBack: () => void;
    onCreated: (identity: Identity) => void;
}

const AddIdentity: React.FC<AddIdentityProps> = ({teamId, unmanaged, initialBotUserId, initialName, capabilityPreset, onBack, onCreated}) => {
    const t = useT();
    const adoptableBots = (unmanaged?.bots || []).filter((b) => b.adoptable);
    const channels = useLoader<ChannelOption[]>(() => (teamId ? listTeamChannels(teamId) : Promise.resolve([])), [teamId]);
    const issuers = useLoader(() => get<Issuer[]>('/issuers'));
    const templates = useLoader(() => get<TemplateInfo[]>('/templates'));
    const enabledIssuers = (issuers.data || []).filter((i) => i.enabled);

    const [name, setName] = useState(initialName || '');
    const [description, setDescription] = useState('');
    const [labelsText, setLabelsText] = useState('');
    const [ownersText, setOwnersText] = useState('');

    // Capabilities
    let defaultBotMode: BotMode = 'new';
    if (initialBotUserId) {
        defaultBotMode = 'existing';
    } else if (capabilityPreset === 'webhook') {
        defaultBotMode = 'none';
    }
    const [botMode, setBotMode] = useState<BotMode>(defaultBotMode);
    const [botUsername, setBotUsername] = useState('');
    const [botDisplayName, setBotDisplayName] = useState('');
    const [botAvatarFile, setBotAvatarFile] = useState<File | null>(null);
    const [botAvatarPreview, setBotAvatarPreview] = useState<string>('');
    const [botPostAll, setBotPostAll] = useState(false);
    const [botPostChannels, setBotPostChannels] = useState(false);
    const [existingBotId, setExistingBotId] = useState(initialBotUserId || adoptableBots[0]?.user_id || '');

    const [webhookMode, setWebhookMode] = useState<WebhookMode>(capabilityPreset === 'webhook' ? 'enabled' : 'none');
    const createWebhook = Boolean(teamId) && webhookMode === 'enabled';
    const [webhookChannelId, setWebhookChannelId] = useState('');
    const [webhookDisplayName, setWebhookDisplayName] = useState('');
    const [webhookLocked, setWebhookLocked] = useState(false);
    const [webhookActAsBot, setWebhookActAsBot] = useState(false);

    // Authentication
    const [credMode, setCredMode] = useState<InitialCredMode>('none');
    const [credExpiryDays, setCredExpiryDays] = useState<string>('90');
    const [oidcDraft, setOidcDraft] = useState<OidcMethodDraft>(EMPTY_OIDC_DRAFT);

    const [error, setError] = useState('');
    const [saving, setSaving] = useState(false);

    const hasBot = botMode === 'new' || botMode === 'existing';
    const credOptions = [
        {key: 'none', label: t('wi.wizard.cred_none')},
        {key: 'oidc_federation', label: t('wi.wizard.cred_oidc')},
        ...(hasBot ? [
            {key: 'client_credentials', label: t('wi.wizard.cred_client_credentials')},
            {key: 'static_token', label: t('wi.wizard.cred_static_token')},
        ] : []),
        ...(createWebhook ? [{key: 'webhook_secret', label: t('wi.wizard.cred_webhook_secret')}] : []),
    ];
    const effectiveCredMode: InitialCredMode = credOptions.some((o) => o.key === credMode) ? credMode : 'none';
    const selectedOidcIssuer = enabledIssuers.find((i) => i.id === oidcDraft.issuerId);
    const oidcIncomplete = effectiveCredMode === 'oidc_federation' && !isOidcDraftComplete(oidcDraft, enabledIssuers, templates.data || []);

    const submit = async () => {
        setSaving(true);
        setError('');
        try {
            const labels = labelsText.split(',').map((s) => s.trim()).filter(Boolean);
            const ownerUsernames = ownersText.split(',').map((s) => s.trim()).filter(Boolean);
            const body: Record<string, unknown> = {
                name: name.trim(),
                description: description.trim(),
                labels,
            };
            if (ownerUsernames.length > 0) {
                body.owner_usernames = ownerUsernames;
            }
            if (botMode === 'new') {
                body.create_bot = {
                    username: botUsername.trim(),
                    display_name: botDisplayName.trim() || name.trim(),
                    post_all: botPostAll,
                    post_channels: botPostChannels,
                };
            } else if (botMode === 'existing') {
                body.bot_user_id = existingBotId || adoptableBots[0]?.user_id || '';
            }
            if (createWebhook) {
                const chosenChannel = webhookChannelId || channels.data?.[0]?.id || '';
                if (!chosenChannel) {
                    setError(t('wi.targets.channel_required'));
                    setSaving(false);
                    return;
                }
                body.create_webhooks = [{
                    channel_id: chosenChannel,
                    display_name: webhookDisplayName.trim() || name.trim(),
                    channel_locked: webhookLocked,
                    legacy_secret_url: effectiveCredMode === 'webhook_secret',
                    act_as_bot: hasBot && webhookActAsBot,
                }];
            }
            const expiryMs = credExpiryDays === '0' ? 0 : Date.now() + (Number(credExpiryDays) * 24 * 60 * 60 * 1000);
            if (effectiveCredMode === 'oidc_federation' && selectedOidcIssuer) {
                body.initial_method = {
                    name: selectedOidcIssuer.name,
                    type: 'oidc_federation',
                    ...oidcDraftToBody(oidcDraft),
                };
            } else if (effectiveCredMode === 'client_credentials' && hasBot) {
                body.initial_method = {
                    name: `${name.trim()} client credentials`,
                    type: 'client_credentials',
                    ...(expiryMs > 0 ? {expires_at: expiryMs} : {}),
                };
            } else if (effectiveCredMode === 'static_token' && hasBot) {
                body.initial_method = {
                    name: `${name.trim()} static key`,
                    type: 'static_token',
                    create_token: true,
                    ...(expiryMs > 0 ? {expires_at: expiryMs} : {}),
                };
            }
            const created = await post<Identity>('/identities', body);
            if (botMode === 'new' && botAvatarFile && created.bot_user_id) {
                try {
                    await uploadBotAvatar(created.bot_user_id, botAvatarFile);
                } catch {
                    // Avatar upload failure is non-fatal after identity creation.
                }
            }
            onCreated(created);
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const minOwners = unmanaged?.min_owners ?? 1;
    const requiredAdditionalOwners = Math.max(0, minOwners - 1);
    const additionalOwnerCount = ownersText.split(',').map((s) => s.trim()).filter(Boolean).length;

    return (
        <Page
            title={t('wi.identities.add')}
            onBack={onBack}
        >
            <Stack>
                <ErrorText message={error}/>
                <Panel title={t('wi.identities.form_title')}>
                    <div className='wi-form'>
                        <Stack gap='xxl'>
                            <TextInput
                                label={<RequiredLabel text={t('wi.identities.field_name')}/>}
                                required={true}
                                value={name}
                                onChange={(e) => setName(e.target.value)}
                                data-testid='wi-identity-name'
                            />
                            <TextInput
                                label={t('wi.identities.field_description')}
                                value={description}
                                onChange={(e) => setDescription(e.target.value)}
                            />
                            <TextInput
                                label={t('wi.identities.field_labels')}
                                value={labelsText}
                                placeholder={t('wi.placeholder.labels')}
                                onChange={(e) => setLabelsText(e.target.value)}
                            />
                            <OwnerAutocompleteInput
                                label={requiredAdditionalOwners > 0 ?
                                    `${t('wi.wizard.field_owners_required')} *` :
                                    t('wi.wizard.field_owners')}
                                message={requiredAdditionalOwners > 0 ?
                                    t('wi.wizard.field_owners_required_hint', {total: minOwners, additional: requiredAdditionalOwners}) :
                                    t('wi.wizard.field_owners_hint')}
                                value={ownersText}
                                placeholder={t('wi.placeholder.owners')}
                                multi={true}
                                onChange={setOwnersText}
                                testId='wi-identity-owners'
                            />
                        </Stack>
                    </div>
                </Panel>

                <Panel
                    title={t('wi.identities.field_bot_mode')}
                    subtitle={t('wi.identities.field_bot_mode_hint')}
                >
                    <div className='wi-form'>
                        <Stack gap='xxl'>
                            <SegmentedControl
                                role='radiogroup'
                                aria-label={t('wi.identities.field_bot_mode')}
                                options={[
                                    {key: 'new', label: t('wi.identities.bot_mode_new')},
                                    {key: 'existing', label: t('wi.identities.bot_mode_existing')},
                                    {key: 'none', label: t('wi.identities.bot_mode_none')},
                                ]}
                                value={botMode}
                                onChange={(key) => setBotMode(key as BotMode)}
                            />

                            {botMode === 'new' && (
                                <>
                                    <div className='wi-avatar-picker'>
                                        <img
                                            className='wi-bot-avatar wi-bot-avatar--lg'
                                            src={botAvatarPreview || BotDefaultIcon}
                                            alt=''
                                        />
                                        <div className='wi-avatar-picker-actions'>
                                            <label className='wi-file-button'>
                                                <input
                                                    type='file'
                                                    accept='.jpg,.jpeg,.png,.bmp'
                                                    className='wi-sr-only'
                                                    onChange={(e) => {
                                                        const file = e.target.files?.[0];
                                                        if (!file) {
                                                            return;
                                                        }
                                                        if (botAvatarPreview) {
                                                            URL.revokeObjectURL(botAvatarPreview);
                                                        }
                                                        setBotAvatarFile(file);
                                                        setBotAvatarPreview(URL.createObjectURL(file));
                                                    }}
                                                    data-testid='wi-bot-avatar-input'
                                                />
                                                <span>{t('wi.identities.bot_avatar_choose')}</span>
                                            </label>
                                            {botAvatarFile && (
                                                <Button
                                                    emphasis='tertiary'
                                                    size='small'
                                                    compact={true}
                                                    onClick={() => {
                                                        if (botAvatarPreview) {
                                                            URL.revokeObjectURL(botAvatarPreview);
                                                        }
                                                        setBotAvatarFile(null);
                                                        setBotAvatarPreview('');
                                                    }}
                                                >
                                                    {t('wi.identities.bot_avatar_reset')}
                                                </Button>
                                            )}
                                        </div>
                                    </div>
                                    <TextInput
                                        label={<RequiredLabel text={t('wi.identities.field_bot_username')}/>}
                                        required={true}
                                        value={botUsername}
                                        placeholder={t('wi.placeholder.bot_username')}
                                        onChange={(e) => setBotUsername(e.target.value)}
                                        data-testid='wi-bot-username'
                                    />
                                    <TextInput
                                        label={t('wi.identities.field_bot_display_name')}
                                        value={botDisplayName}
                                        onChange={(e) => setBotDisplayName(e.target.value)}
                                    />
                                    <div className='wi-checkbox-group'>
                                        <Checkbox
                                            checked={botPostAll}
                                            onChange={(e) => setBotPostAll(e.target.checked)}
                                        >
                                            {t('wi.wizard.cap_bot_post_all')}
                                        </Checkbox>
                                        <Checkbox
                                            checked={botPostChannels}
                                            onChange={(e) => setBotPostChannels(e.target.checked)}
                                        >
                                            {t('wi.wizard.cap_bot_post_channels')}
                                        </Checkbox>
                                    </div>
                                </>
                            )}

                            {botMode === 'existing' && (
                                adoptableBots.length > 0 ? (
                                    (() => {
                                        const chosenId = existingBotId || adoptableBots[0].user_id;
                                        const chosenBot = adoptableBots.find((b) => b.user_id === chosenId) || adoptableBots[0];
                                        return (
                                            <Stack gap='m'>
                                                <Select
                                                    label={t('wi.identities.field_existing_bot')}
                                                    value={chosenId}
                                                    options={adoptableBots.map((b) => ({
                                                        value: b.user_id,
                                                        label: `${b.display_name || b.username} (@${b.username})`,
                                                    }))}
                                                    onChange={(value) => setExistingBotId(value)}
                                                />
                                                <div className='wi-bot-cell'>
                                                    <img
                                                        className='wi-bot-avatar'
                                                        src={imageURLForUser(chosenBot.user_id)}
                                                        alt=''
                                                    />
                                                    <div>
                                                        <div className='wi-primary'>{chosenBot.display_name || `@${chosenBot.username}`}</div>
                                                        <div className='wi-sub'>{`@${chosenBot.username}`}</div>
                                                    </div>
                                                </div>
                                            </Stack>
                                        );
                                    })()
                                ) : (
                                    <Muted>{t('wi.unmanaged.bots_empty')}</Muted>
                                )
                            )}
                        </Stack>
                    </div>
                </Panel>

                {teamId && (
                    <Panel
                        title={t('wi.wizard.webhook_section_title')}
                        subtitle={t('wi.wizard.webhook_section_subtitle')}
                    >
                        <div className='wi-form'>
                            <Stack gap='xxl'>
                                <SegmentedControl
                                    role='radiogroup'
                                    aria-label={t('wi.wizard.webhook_section_title')}
                                    options={[
                                        {key: 'enabled', label: t('wi.wizard.webhook_mode_enable')},
                                        {key: 'none', label: t('wi.wizard.webhook_mode_none')},
                                    ]}
                                    value={webhookMode}
                                    onChange={(key) => setWebhookMode(key as WebhookMode)}
                                />
                                {createWebhook && (
                                    <>
                                        <Select
                                            label={t('wi.wizard.cap_webhook_channel')}
                                            value={webhookChannelId || channels.data?.[0]?.id || ''}
                                            options={(channels.data || []).map((c) => ({value: c.id, label: c.display_name || c.name}))}
                                            onChange={(value) => setWebhookChannelId(value)}
                                            data-testid='wi-wizard-webhook-channel'
                                        />
                                        <TextInput
                                            label={t('wi.targets.field_name')}
                                            value={webhookDisplayName}
                                            onChange={(e) => setWebhookDisplayName(e.target.value)}
                                        />
                                        <div className='wi-checkbox-group'>
                                            <Checkbox
                                                checked={webhookLocked}
                                                onChange={(e) => setWebhookLocked(e.target.checked)}
                                            >
                                                {t('wi.wizard.cap_webhook_locked')}
                                            </Checkbox>
                                            {hasBot && (
                                                <Checkbox
                                                    checked={webhookActAsBot}
                                                    onChange={(e) => setWebhookActAsBot(e.target.checked)}
                                                >
                                                    {t('wi.wizard.cap_webhook_act_as_bot')}
                                                </Checkbox>
                                            )}
                                        </div>
                                    </>
                                )}
                            </Stack>
                        </div>
                    </Panel>
                )}

                <Panel title={t('wi.wizard.credentials_title')}>
                    <div className='wi-form'>
                        <Stack gap='xxl'>
                            <SegmentedControl
                                role='radiogroup'
                                aria-label={t('wi.wizard.credentials_title')}
                                options={credOptions}
                                value={effectiveCredMode}
                                onChange={(key) => setCredMode(key as InitialCredMode)}
                            />
                            {effectiveCredMode === 'oidc_federation' && (
                                <OidcMethodFields
                                    enabledIssuers={enabledIssuers}
                                    templates={templates.data || []}
                                    value={oidcDraft}
                                    onChange={setOidcDraft}
                                />
                            )}
                            {(effectiveCredMode === 'client_credentials' || effectiveCredMode === 'static_token') && (
                                <Select
                                    label={t('wi.methods.expiry_label')}
                                    value={credExpiryDays}
                                    options={[
                                        {value: '30', label: t('wi.methods.expiry_days', {days: 30})},
                                        {value: '90', label: t('wi.methods.expiry_days', {days: 90})},
                                        {value: '180', label: t('wi.methods.expiry_days', {days: 180})},
                                        {value: '365', label: t('wi.methods.expiry_days', {days: 365})},
                                        {value: '0', label: t('wi.methods.expiry_never')},
                                    ]}
                                    onChange={setCredExpiryDays}
                                    data-testid='wi-wizard-cred-expiry'
                                />
                            )}
                        </Stack>
                    </div>
                </Panel>

                <FormFooter>
                    <Button
                        emphasis='primary'
                        size='small'
                        loading={saving}
                        disabled={
                            !name.trim() ||
                            (botMode === 'new' && !botUsername.trim()) ||
                            (botMode === 'existing' && adoptableBots.length === 0) ||
                            additionalOwnerCount < requiredAdditionalOwners ||
                            oidcIncomplete
                        }
                        onClick={submit}
                        data-testid='wi-identity-save'
                    >
                        {t('wi.common.create')}
                    </Button>
                    <Button
                        emphasis='tertiary'
                        size='small'
                        onClick={onBack}
                    >
                        {t('wi.common.cancel')}
                    </Button>
                </FormFooter>
            </Stack>
        </Page>
    );
};
