// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {CheckIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Select} from '@mattermost/compass-ui/components/select';
import {TextArea} from '@mattermost/compass-ui/components/text-area';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {del, get, post, put} from './api';
import {Collapsible, ConfirmDialog, Field, FormFooter, Notice, Page, Panel, RequiredLabel, Table} from './common';
import type {WIMessageKey} from './messages';
import {ProviderIcon} from './provider_icon';
import type {ClaimCondition, Issuer, IssuerTemplate, TemplateInfo} from './types';
import {ErrorText, Muted, Stack, formatTime, relativeTime, useLoader, useT} from './util';

const DEFAULT_ISSUER_URLS: Record<string, string> = {
    github_actions: 'https://token.actions.githubusercontent.com',
    gitlab_ci: 'https://gitlab.com',
};

const DEFAULT_ISSUER_NAMES: Record<string, string> = {
    github_actions: 'GitHub Actions',
    gitlab_ci: 'GitLab CI',
    entra_id: 'Microsoft Entra ID',
    kubernetes: 'Kubernetes Cluster',
};

const SAAS_TEMPLATES = new Set<string>(['github_actions', 'gitlab_ci', 'entra_id']);

type View = {name: 'list'} | {name: 'form'; issuer?: Issuer};

const emptyIssuer = (): Partial<Issuer> => ({
    name: '',
    template: 'generic_oidc',
    issuer_url: '',
    key_source_type: 'discovery',
    jwks_url: '',
    uploaded_jwks: '',
    allowed_algs: ['RS256', 'ES256', 'PS256'],
    default_audience: '',
    constraints: [],
    enabled: true,
});

function parseCSV(raw: string): string[] {
    return raw.split(',').map((s) => s.trim()).filter(Boolean);
}

function constraintsToInitialText(issuer?: Issuer): {githubOrgs: string; gitlabGroups: string; entraTenant: string; k8sNamespaces: string; genericRows: ClaimCondition[]} {
    const conds = issuer?.constraints || [];
    const githubOrgs = conds.find((c) => c.claim === 'repository_owner')?.values.join(', ') || '';
    const gitlabGroups = conds.find((c) => c.claim === 'namespace_path')?.values.join(', ') || '';
    const entraTenant = conds.find((c) => c.claim === 'tid')?.values[0] || '';
    const k8sNamespaces = (conds.find((c) => c.claim === 'sub')?.values || []).
        map((v) => v.replace(/^system:serviceaccount:/, '').replace(/:\*$/, '')).
        filter(Boolean).
        join(', ');
    const genericRows = issuer?.template === 'generic_oidc' ? conds : [];
    return {githubOrgs, gitlabGroups, entraTenant, k8sNamespaces, genericRows};
}

function buildConstraints(
    template: IssuerTemplate | undefined,
    state: {githubOrgs: string; gitlabGroups: string; entraTenant: string; k8sNamespaces: string; genericRows: ClaimCondition[]},
): ClaimCondition[] {
    switch (template) {
    case 'github_actions': {
        const orgs = parseCSV(state.githubOrgs);
        return orgs.length > 0 ? [{claim: 'repository_owner', operator: 'in', values: orgs}] : [];
    }
    case 'gitlab_ci': {
        const groups = parseCSV(state.gitlabGroups);
        return groups.length > 0 ? [{claim: 'namespace_path', operator: 'matches', values: groups}] : [];
    }
    case 'entra_id': {
        const tenant = state.entraTenant.trim();
        return tenant ? [{claim: 'tid', operator: 'equals', values: [tenant]}] : [];
    }
    case 'kubernetes': {
        const ns = parseCSV(state.k8sNamespaces);
        return ns.length > 0 ? [{claim: 'sub', operator: 'matches', values: ns.map((n) => `system:serviceaccount:${n}:*`)}] : [];
    }
    default:
        return state.genericRows.
            map((r) => ({claim: r.claim.trim(), operator: r.operator, values: r.values.map((v) => v.trim()).filter(Boolean)})).
            filter((r) => r.claim && r.values.length > 0);
    }
}

export const IssuersPage: React.FC = () => {
    const t = useT();
    const [view, setView] = useState<View>({name: 'list'});
    const issuers = useLoader(() => get<Issuer[]>('/issuers'));
    const templates = useLoader(() => get<TemplateInfo[]>('/templates'), []);
    const [notice, setNotice] = useState<{type: 'success' | 'danger'; message: string} | null>(null);
    const [testing, setTesting] = useState<string>('');
    const [confirmDelete, setConfirmDelete] = useState<Issuer | null>(null);

    const visibleTemplates = (templates.data || []).filter((x) => (x.id as string) !== 'spiffe');

    const runTest = async (issuer: Issuer) => {
        setTesting(issuer.id);
        try {
            const res = await post<{ok: boolean; error?: string; key_count?: number}>(`/issuers/${issuer.id}/test`);
            setNotice(res.ok ?
                {type: 'success', message: t('wi.issuers.test_ok', {count: res.key_count ?? 0})} :
                {type: 'danger', message: `${t('wi.issuers.test_failed')}: ${res.error}`},
            );
        } catch (err) {
            setNotice({type: 'danger', message: (err as Error).message});
        } finally {
            setTesting('');
            issuers.reload();
        }
    };

    const remove = async (issuer: Issuer) => {
        try {
            await del(`/issuers/${issuer.id}`);
            setConfirmDelete(null);
            issuers.reload();
        } catch (err) {
            setConfirmDelete(null);
            setNotice({type: 'danger', message: (err as Error).message});
        }
    };

    if (view.name === 'form') {
        return (
            <IssuerForm
                issuer={view.issuer}
                templates={visibleTemplates}
                onDone={() => {
                    setView({name: 'list'});
                    issuers.reload();
                }}
                onBack={() => setView({name: 'list'})}
            />
        );
    }

    const list = issuers.data || [];

    return (
        <Page
            title={t('wi.nav.issuers')}
            subtitle={t('wi.issuers.intro')}
            trailing={
                <Button
                    emphasis='primary'
                    size='small'
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                    onClick={() => setView({name: 'form'})}
                    data-testid='wi-add-issuer'
                >
                    {t('wi.issuers.add')}
                </Button>
            }
        >
            <Stack>
                {notice && (
                    <Notice
                        type={notice.type}
                        title={notice.message}
                    />
                )}
                <ErrorText message={issuers.error}/>
                <Panel loading={issuers.loading && !issuers.data}>
                    {list.length === 0 && !issuers.loading ? (
                        <EmptyState
                            title={t('wi.issuers.empty_title')}
                            description={t('wi.issuers.empty_description')}
                        />
                    ) : (
                        <Table
                            headers={[t('wi.issuers.col_name'), t('wi.issuers.col_used_by'), t('wi.issuers.col_last_test'), '']}
                            cols={['46%', '14%', '20%', '20%']}
                            testId='wi-issuers-table'
                        >
                            {list.map((i) => {
                                const inUse = (i.used_by ?? 0) > 0;
                                return (
                                    <tr key={i.id}>
                                        <td>
                                            <div className='wi-issuer-cell'>
                                                <ProviderIcon template={i.template}/>
                                                <div>
                                                    <div className='wi-primary'>{i.name}</div>
                                                    <div className='wi-sub'>{i.issuer_url}</div>
                                                </div>
                                            </div>
                                        </td>
                                        <td>{i.used_by ?? 0}</td>
                                        <td>
                                            {i.last_tested_at ? (
                                                <span
                                                    className='wi-nowrap'
                                                    title={formatTime(i.last_tested_at)}
                                                >
                                                    {i.last_test_error ? `${t('wi.issuers.test_failed')} · ` : ''}
                                                    {relativeTime(i.last_tested_at)}
                                                </span>
                                            ) : '—'}
                                        </td>
                                        <td>
                                            <div className='wi-actions'>
                                                <Button
                                                    emphasis='quaternary'
                                                    size='small'
                                                    compact={true}
                                                    loading={testing === i.id}
                                                    onClick={() => runTest(i)}
                                                >
                                                    {t('wi.issuers.test')}
                                                </Button>
                                                <Button
                                                    emphasis='quaternary'
                                                    size='small'
                                                    compact={true}
                                                    onClick={() => setView({name: 'form', issuer: i})}
                                                >
                                                    {t('wi.common.edit')}
                                                </Button>
                                                <Button
                                                    emphasis='quaternary'
                                                    size='small'
                                                    compact={true}
                                                    destructive={true}
                                                    disabled={inUse}
                                                    title={inUse ? t('wi.issuers.delete_in_use_tooltip') : undefined}
                                                    onClick={() => setConfirmDelete(i)}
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
                </Panel>
            </Stack>
            <ConfirmDialog
                show={Boolean(confirmDelete)}
                title={t('wi.common.delete')}
                message={confirmDelete ? t('wi.issuers.delete_confirm', {name: confirmDelete.name}) : ''}
                confirmLabel={t('wi.common.delete')}
                onConfirm={() => {
                    if (confirmDelete) {
                        remove(confirmDelete);
                    }
                }}
                onCancel={() => setConfirmDelete(null)}
            />
        </Page>
    );
};

const IssuerForm: React.FC<{issuer?: Issuer; templates: TemplateInfo[]; onDone: () => void; onBack: () => void}> = ({issuer, templates, onDone, onBack}) => {
    const t = useT();
    const initialConstraints = constraintsToInitialText(issuer);
    const [form, setForm] = useState<Partial<Issuer>>(issuer ? {...issuer} : emptyIssuer());
    const [githubOrgs, setGithubOrgs] = useState(initialConstraints.githubOrgs);
    const [gitlabGroups, setGitlabGroups] = useState(initialConstraints.gitlabGroups);
    const [entraTenant, setEntraTenant] = useState(initialConstraints.entraTenant);
    const [k8sNamespaces, setK8sNamespaces] = useState(initialConstraints.k8sNamespaces);
    const [genericRows, setGenericRows] = useState<ClaimCondition[]>(initialConstraints.genericRows);
    const [advancedOpen, setAdvancedOpen] = useState(!SAAS_TEMPLATES.has(issuer?.template || 'generic_oidc') || Boolean(issuer?.default_audience || issuer?.key_source_type !== 'discovery'));
    const [testResult, setTestResult] = useState<{type: 'success' | 'danger'; message: string} | null>(null);
    const [testingConn, setTestingConn] = useState(false);
    const [error, setError] = useState('');
    const [saving, setSaving] = useState(false);
    const set = (patch: Partial<Issuer>) => {
        setTestResult(null);
        setForm((f) => ({...f, ...patch}));
    };

    const selectTemplate = (id: IssuerTemplate) => {
        const patch: Partial<Issuer> = {template: id};
        const isDefaultURL = !form.issuer_url || Object.values(DEFAULT_ISSUER_URLS).includes(form.issuer_url) || form.issuer_url.startsWith('https://login.microsoftonline.com/');
        if (!issuer && isDefaultURL) {
            patch.issuer_url = DEFAULT_ISSUER_URLS[id] || '';
        }
        const isDefaultName = !form.name || Object.values(DEFAULT_ISSUER_NAMES).includes(form.name);
        if (!issuer && isDefaultName && DEFAULT_ISSUER_NAMES[id]) {
            patch.name = DEFAULT_ISSUER_NAMES[id];
        }
        setAdvancedOpen(!SAAS_TEMPLATES.has(id));
        set(patch);
    };

    const buildPayload = (): Partial<Issuer> => ({
        ...form,
        constraints: buildConstraints(form.template, {githubOrgs, gitlabGroups, entraTenant, k8sNamespaces, genericRows}),
    });

    const testConnection = async () => {
        setTestingConn(true);
        setTestResult(null);
        setError('');
        try {
            const res = await post<{ok: boolean; error?: string; key_count?: number}>('/issuers/test', buildPayload());
            setTestResult(res.ok ?
                {type: 'success', message: t('wi.issuers.test_ok', {count: res.key_count ?? 0})} :
                {type: 'danger', message: `${t('wi.issuers.test_failed')}: ${res.error}`},
            );
        } catch (err) {
            setTestResult({type: 'danger', message: (err as Error).message});
        } finally {
            setTestingConn(false);
        }
    };

    const save = async () => {
        setSaving(true);
        setError('');
        try {
            const payload = buildPayload();
            if (issuer) {
                await put(`/issuers/${issuer.id}`, payload);
            } else {
                await post('/issuers', payload);
            }
            onDone();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const hintKey = `wi.issuers.template_hint_${form.template || 'generic_oidc'}` as WIMessageKey;
    const keySourceLabel = t(`wi.issuers.keys_${form.key_source_type || 'discovery'}` as 'wi.issuers.keys_discovery');

    return (
        <Page
            title={issuer ? t('wi.issuers.edit_title') : t('wi.issuers.add')}
            onBack={onBack}
        >
            <Stack>
                <ErrorText message={error}/>
                <Panel title={t('wi.issuers.form_title')}>
                    <div className='wi-form'>
                        <Stack gap='xxl'>
                            <Field label={t('wi.issuers.field_template')}>
                                <div
                                    className='wi-template-grid'
                                    role='radiogroup'
                                    aria-label={t('wi.issuers.field_template')}
                                >
                                    {templates.map((x, idx) => {
                                        const selected = form.template === x.id;
                                        return (
                                            <button
                                                key={x.id}
                                                type='button'
                                                role='radio'
                                                aria-checked={selected}
                                                tabIndex={selected ? 0 : -1}
                                                className={`wi-template-card${selected ? ' wi-template-card--selected' : ''}`}
                                                data-testid={`wi-template-${x.id}`}
                                                onClick={() => selectTemplate(x.id)}
                                                onKeyDown={(e) => {
                                                    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
                                                        e.preventDefault();
                                                        const next = templates[(idx + 1) % templates.length].id;
                                                        selectTemplate(next);
                                                        (e.currentTarget.parentElement?.querySelector(`[data-testid="wi-template-${next}"]`) as HTMLElement | null)?.focus();
                                                    } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
                                                        e.preventDefault();
                                                        const prev = templates[((idx - 1) + templates.length) % templates.length].id;
                                                        selectTemplate(prev);
                                                        (e.currentTarget.parentElement?.querySelector(`[data-testid="wi-template-${prev}"]`) as HTMLElement | null)?.focus();
                                                    }
                                                }}
                                            >
                                                <ProviderIcon template={x.id}/>
                                                <span className='wi-template-card-name'>{x.name}</span>
                                                {selected && <Icon glyph={<CheckIcon/>}/>}
                                            </button>
                                        );
                                    })}
                                </div>
                                <Muted>{t(hintKey)}</Muted>
                            </Field>

                            <TextInput
                                label={<RequiredLabel text={t('wi.issuers.field_name')}/>}
                                required={true}
                                value={form.name || ''}
                                onChange={(e) => set({name: e.target.value})}
                                data-testid='wi-issuer-name'
                            />

                            {form.template === 'entra_id' && (
                                <Stack gap='xs'>
                                    <TextInput
                                        label={t('wi.issuers.constraint_entra_tenant')}
                                        value={entraTenant}
                                        placeholder='00000000-0000-0000-0000-000000000000'
                                        onChange={(e) => {
                                            const val = e.target.value;
                                            setEntraTenant(val);
                                            const trimmed = val.trim();
                                            if (trimmed && (!form.issuer_url || form.issuer_url.startsWith('https://login.microsoftonline.com/'))) {
                                                set({issuer_url: `https://login.microsoftonline.com/${trimmed}/v2.0`});
                                            }
                                        }}
                                        data-testid='wi-issuer-entra-tenant'
                                    />
                                    <Muted>{t('wi.issuers.constraint_entra_tenant_hint')}</Muted>
                                </Stack>
                            )}

                            <TextInput
                                type='url'
                                label={<RequiredLabel text={t('wi.issuers.field_url')}/>}
                                required={true}
                                value={form.issuer_url || ''}
                                onChange={(e) => set({issuer_url: e.target.value})}
                                data-testid='wi-issuer-url'
                            />

                            {form.template === 'github_actions' && (
                                <Stack gap='xs'>
                                    <TextInput
                                        label={t('wi.issuers.constraint_github_orgs')}
                                        value={githubOrgs}
                                        placeholder='mattermost, acme'
                                        onChange={(e) => setGithubOrgs(e.target.value)}
                                        data-testid='wi-issuer-github-orgs'
                                    />
                                    <Muted>{t('wi.issuers.constraint_github_orgs_hint')}</Muted>
                                </Stack>
                            )}

                            {form.template === 'gitlab_ci' && (
                                <Stack gap='xs'>
                                    <TextInput
                                        label={t('wi.issuers.constraint_gitlab_groups')}
                                        value={gitlabGroups}
                                        placeholder='acme, acme/*'
                                        onChange={(e) => setGitlabGroups(e.target.value)}
                                        data-testid='wi-issuer-gitlab-groups'
                                    />
                                    <Muted>{t('wi.issuers.constraint_gitlab_groups_hint')}</Muted>
                                </Stack>
                            )}

                            {form.template === 'kubernetes' && (
                                <Stack gap='xs'>
                                    <TextInput
                                        label={t('wi.issuers.constraint_k8s_namespaces')}
                                        value={k8sNamespaces}
                                        placeholder='prod, ci-*'
                                        onChange={(e) => setK8sNamespaces(e.target.value)}
                                        data-testid='wi-issuer-k8s-namespaces'
                                    />
                                    <Muted>{t('wi.issuers.constraint_k8s_namespaces_hint')}</Muted>
                                </Stack>
                            )}

                            {form.template === 'generic_oidc' && (
                                <Field label={t('wi.issuers.constraints_title')}>
                                    <Stack gap='m'>
                                        {genericRows.map((row, idx) => (
                                            <div
                                                key={idx}
                                                className='wi-constraint-row'
                                            >
                                                <TextInput
                                                    label={t('wi.issuers.constraint_generic_claim')}
                                                    value={row.claim}
                                                    placeholder='tenant_id'
                                                    onChange={(e) => setGenericRows((rows) => rows.map((r, i) => (i === idx ? {...r, claim: e.target.value} : r)))}
                                                />
                                                <Select
                                                    label={t('wi.methods.audience_match_label')}
                                                    value={row.operator}
                                                    options={[
                                                        {value: 'in', label: t('wi.methods.audience_match_exact')},
                                                        {value: 'matches', label: t('wi.methods.audience_match_pattern')},
                                                    ]}
                                                    onChange={(val) => setGenericRows((rows) => rows.map((r, i) => (i === idx ? {...r, operator: val as ClaimCondition['operator']} : r)))}
                                                />
                                                <TextInput
                                                    label={t('wi.issuers.constraint_generic_value')}
                                                    value={row.values.join(', ')}
                                                    placeholder='org-a, org-b'
                                                    onChange={(e) => setGenericRows((rows) => rows.map((r, i) => (i === idx ? {...r, values: e.target.value.split(',').map((s) => s.trim())} : r)))}
                                                />
                                                <Button
                                                    emphasis='quaternary'
                                                    size='small'
                                                    destructive={true}
                                                    onClick={() => setGenericRows((rows) => rows.filter((_, i) => i !== idx))}
                                                >
                                                    {t('wi.common.remove')}
                                                </Button>
                                            </div>
                                        ))}
                                        <div>
                                            <Button
                                                emphasis='tertiary'
                                                size='small'
                                                onClick={() => setGenericRows((rows) => [...rows, {claim: '', operator: 'in', values: ['']}])}
                                                data-testid='wi-issuer-add-constraint'
                                            >
                                                {t('wi.issuers.constraint_add')}
                                            </Button>
                                        </div>
                                    </Stack>
                                </Field>
                            )}

                            <Collapsible
                                title={t('wi.issuers.advanced_title')}
                                summary={keySourceLabel}
                                open={advancedOpen}
                                onToggle={() => setAdvancedOpen((o) => !o)}
                                testId='wi-issuer-advanced'
                            >
                                <Stack gap='l'>
                                    <Select
                                        label={t('wi.issuers.field_keys')}
                                        value={form.key_source_type}
                                        options={[
                                            {value: 'discovery', label: t('wi.issuers.keys_discovery')},
                                            {value: 'jwks_url', label: t('wi.issuers.keys_jwks_url')},
                                            {value: 'uploaded', label: t('wi.issuers.keys_uploaded')},
                                        ]}
                                        onChange={(value) => set({key_source_type: value as Issuer['key_source_type']})}
                                    />
                                    {form.key_source_type === 'jwks_url' && (
                                        <TextInput
                                            type='url'
                                            label={t('wi.issuers.field_jwks_url')}
                                            value={form.jwks_url || ''}
                                            onChange={(e) => set({jwks_url: e.target.value})}
                                        />
                                    )}
                                    {form.key_source_type === 'uploaded' && (
                                        <TextArea
                                            label={t('wi.issuers.field_uploaded')}
                                            value={form.uploaded_jwks || ''}
                                            onChange={(e) => set({uploaded_jwks: e.target.value})}
                                            rows={6}
                                        />
                                    )}
                                    <TextInput
                                        label={t('wi.issuers.field_algs')}
                                        value={(form.allowed_algs || []).join(', ')}
                                        onChange={(e) => set({allowed_algs: e.target.value.split(',').map((s) => s.trim()).filter(Boolean)})}
                                    />
                                    <TextInput
                                        label={t('wi.issuers.field_audience')}
                                        value={form.default_audience || ''}
                                        onChange={(e) => set({default_audience: e.target.value})}
                                    />
                                </Stack>
                            </Collapsible>

                            {testResult && (
                                <Notice
                                    type={testResult.type}
                                    title={testResult.message}
                                />
                            )}

                            <Checkbox
                                checked={form.enabled ?? true}
                                onChange={(e) => set({enabled: e.target.checked})}
                            >
                                {t('wi.issuers.field_enabled')}
                            </Checkbox>
                        </Stack>
                    </div>
                </Panel>
                <FormFooter>
                    <Button
                        emphasis='primary'
                        size='small'
                        loading={saving}
                        onClick={save}
                        data-testid='wi-issuer-save'
                    >
                        {t('wi.common.save')}
                    </Button>
                    <Button
                        emphasis='secondary'
                        size='small'
                        loading={testingConn}
                        disabled={!form.issuer_url?.trim()}
                        onClick={testConnection}
                        data-testid='wi-issuer-test-inline'
                    >
                        {t('wi.issuers.test_connection')}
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
