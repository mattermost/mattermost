// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {Button} from '@mattermost/compass-ui/components/button';
import {Select} from '@mattermost/compass-ui/components/select';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {get, post} from './api';
import {FormFooter, Page, Panel, RequiredLabel, SegmentedControl} from './common';
import {EMPTY_OIDC_DRAFT, isOidcDraftComplete, oidcDraftToBody} from './oidc_method_draft';
import type {OidcMethodDraft} from './oidc_method_draft';
import {OidcMethodFields} from './oidc_method_fields';
import type {BotToken, IssuedCredential, Issuer, TemplateInfo} from './types';
import {ErrorText, Stack, useLoader, useT} from './util';

type MethodType = 'oidc_federation' | 'client_credentials' | 'static_token';

interface Props {
    identityId: string;
    hasBot: boolean;
    expiryRequired?: boolean;
    onDone: (issued?: IssuedCredential) => void;
    onBack: () => void;
}

export const AddMethodPage: React.FC<Props> = ({identityId, hasBot, expiryRequired, onDone, onBack}) => {
    const t = useT();
    const issuers = useLoader(() => get<Issuer[]>('/issuers'));
    const templates = useLoader(() => get<TemplateInfo[]>('/templates'));
    const staticTokens = useLoader(() => (hasBot ? get<BotToken[]>(`/identities/${identityId}/bot-tokens`) : Promise.resolve([])), [identityId, hasBot]);

    const [methodType, setMethodType] = useState<MethodType>('oidc_federation');
    const [name, setName] = useState('');
    const [oidcDraft, setOidcDraft] = useState<OidcMethodDraft>(EMPTY_OIDC_DRAFT);
    const [credExpiryDays, setCredExpiryDays] = useState<string>('90');
    const [staticMode, setStaticMode] = useState<'mint' | 'adopt'>('mint');
    const [tokenId, setTokenId] = useState('');
    const [error, setError] = useState('');
    const [saving, setSaving] = useState(false);

    const enabledIssuers = (issuers.data || []).filter((i) => i.enabled);
    const adoptableTokens = (staticTokens.data || []).filter((tok) => !tok.adopted);
    const effectiveStaticMode = adoptableTokens.length > 0 ? staticMode : 'mint';

    const effectiveExpiryMs = () => {
        const days = Number(credExpiryDays);
        if (!days || days <= 0) {
            return expiryRequired ? Date.now() + (90 * 24 * 60 * 60 * 1000) : 0;
        }
        return Date.now() + (days * 24 * 60 * 60 * 1000);
    };

    const save = async () => {
        setSaving(true);
        setError('');
        try {
            if (methodType === 'oidc_federation') {
                await post(`/identities/${identityId}/methods`, {
                    name,
                    type: 'oidc_federation',
                    ...oidcDraftToBody(oidcDraft),
                });
                onDone();
                return;
            }
            if (methodType === 'client_credentials') {
                const exp = effectiveExpiryMs();
                const res = await post<{id: string; client_id?: string; client_secret?: string}>(`/identities/${identityId}/methods`, {
                    name,
                    type: 'client_credentials',
                    ...(exp > 0 ? {expires_at: exp} : {}),
                });
                onDone({
                    method_id: res.id,
                    type: 'client_credentials',
                    client_id: res.client_id,
                    client_secret: res.client_secret,
                });
                return;
            }
            if (effectiveStaticMode === 'adopt') {
                await post(`/identities/${identityId}/methods`, {
                    name,
                    type: 'static_token',
                    token_id: tokenId || adoptableTokens[0]?.id || '',
                });
                onDone();
                return;
            }
            const exp = effectiveExpiryMs();
            const res = await post<{id: string; token?: string; token_id?: string}>(`/identities/${identityId}/methods`, {
                name,
                type: 'static_token',
                create_token: true,
                ...(exp > 0 ? {expires_at: exp} : {}),
            });
            onDone({
                method_id: res.id,
                type: 'static_token',
                token: res.token,
                token_id: res.token_id,
            });
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const canSave = Boolean(name.trim()) && (
        methodType !== 'oidc_federation' ||
        isOidcDraftComplete(oidcDraft, enabledIssuers, templates.data || [])
    );

    const expiryOptions = [
        {value: '30', label: t('wi.methods.expiry_days', {days: 30})},
        {value: '90', label: t('wi.methods.expiry_days', {days: 90})},
        {value: '180', label: t('wi.methods.expiry_days', {days: 180})},
        {value: '365', label: t('wi.methods.expiry_days', {days: 365})},
        ...(expiryRequired ? [] : [{value: '0', label: t('wi.methods.expiry_never')}]),
    ];

    return (
        <Page
            title={t('wi.methods.add')}
            onBack={onBack}
        >
            <Stack>
                <ErrorText message={error}/>
                <Panel title={t('wi.methods.form_title')}>
                    <div className='wi-form'>
                        <Stack gap='xxl'>
                            {hasBot && (
                                <SegmentedControl
                                    role='radiogroup'
                                    aria-label={t('wi.methods.form_title')}
                                    options={[
                                        {key: 'oidc_federation', label: t('wi.methods.type_oidc')},
                                        {key: 'client_credentials', label: t('wi.wizard.cred_client_credentials')},
                                        {key: 'static_token', label: t('wi.wizard.cred_static_token')},
                                    ]}
                                    value={methodType}
                                    onChange={(key) => setMethodType(key as MethodType)}
                                />
                            )}

                            <TextInput
                                label={<RequiredLabel text={t('wi.methods.field_name')}/>}
                                required={true}
                                value={name}
                                placeholder={t('wi.placeholder.method_name')}
                                onChange={(e) => setName(e.target.value)}
                                data-testid='wi-method-name'
                            />

                            {methodType === 'oidc_federation' && (
                                <OidcMethodFields
                                    enabledIssuers={enabledIssuers}
                                    templates={templates.data || []}
                                    value={oidcDraft}
                                    onChange={setOidcDraft}
                                    identityId={identityId}
                                    showSnippet={true}
                                />
                            )}
                            {methodType === 'client_credentials' && (
                                <Select
                                    label={t('wi.methods.expiry_label')}
                                    value={credExpiryDays}
                                    options={expiryOptions}
                                    onChange={setCredExpiryDays}
                                    data-testid='wi-method-expiry-select'
                                />
                            )}
                            {methodType === 'static_token' && (
                                <Stack gap='l'>
                                    {adoptableTokens.length > 0 && (
                                        <SegmentedControl
                                            role='radiogroup'
                                            aria-label={t('wi.wizard.cred_static_token')}
                                            options={[
                                                {key: 'mint', label: t('wi.methods.mint_static_key')},
                                                {key: 'adopt', label: t('wi.targets.mode_adopt')},
                                            ]}
                                            value={effectiveStaticMode}
                                            onChange={(key) => setStaticMode(key as 'mint' | 'adopt')}
                                        />
                                    )}
                                    {effectiveStaticMode === 'mint' ? (
                                        <Select
                                            label={t('wi.methods.expiry_label')}
                                            value={credExpiryDays}
                                            options={expiryOptions}
                                            onChange={setCredExpiryDays}
                                            data-testid='wi-method-expiry-select'
                                        />
                                    ) : (
                                        <Select
                                            label={t('wi.methods.field_static_token')}
                                            value={tokenId || adoptableTokens[0].id}
                                            options={adoptableTokens.map((tok) => ({
                                                value: tok.id,
                                                label: tok.description || tok.id,
                                            }))}
                                            onChange={setTokenId}
                                            data-testid='wi-method-token'
                                        />
                                    )}
                                </Stack>
                            )}
                        </Stack>
                    </div>
                </Panel>

                <FormFooter>
                    <Button
                        emphasis='primary'
                        size='small'
                        loading={saving}
                        disabled={!canSave}
                        onClick={save}
                        data-testid='wi-method-save'
                    >
                        {t('wi.common.save')}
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
