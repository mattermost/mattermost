// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {Button} from '@mattermost/compass-ui/components/button';
import {Select} from '@mattermost/compass-ui/components/select';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {get, post} from './api';
import {FormFooter, Notice, Page, Panel, RequiredLabel, SegmentedControl} from './common';
import {EMPTY_OIDC_DRAFT, isOidcDraftComplete, oidcDraftToBody} from './oidc_method_draft';
import type {OidcMethodDraft} from './oidc_method_draft';
import {OidcMethodFields} from './oidc_method_fields';
import type {BotToken, Issuer, TemplateInfo} from './types';
import {ErrorText, Stack, useLoader, useT} from './util';

interface Props {
    identityId: string;
    hasBot: boolean;
    onDone: () => void;
    onBack: () => void;
}

export const AddMethodPage: React.FC<Props> = ({identityId, hasBot, onDone, onBack}) => {
    const t = useT();
    const issuers = useLoader(() => get<Issuer[]>('/issuers'));
    const templates = useLoader(() => get<TemplateInfo[]>('/templates'));
    const staticTokens = useLoader(() => (hasBot ? get<BotToken[]>(`/identities/${identityId}/bot-tokens`) : Promise.resolve([])), [identityId, hasBot]);

    const [methodType, setMethodType] = useState<'oidc_federation' | 'static_token'>('oidc_federation');
    const [name, setName] = useState('');
    const [oidcDraft, setOidcDraft] = useState<OidcMethodDraft>(EMPTY_OIDC_DRAFT);
    const [tokenId, setTokenId] = useState('');
    const [error, setError] = useState('');
    const [saving, setSaving] = useState(false);

    const enabledIssuers = (issuers.data || []).filter((i) => i.enabled);
    const adoptableTokens = (staticTokens.data || []).filter((tok) => !tok.adopted);

    const save = async () => {
        setSaving(true);
        setError('');
        try {
            const body = methodType === 'oidc_federation' ? {
                name,
                type: 'oidc_federation',
                ...oidcDraftToBody(oidcDraft),
            } : {
                name,
                type: 'static_token',
                token_id: tokenId || adoptableTokens[0]?.id || '',
            };
            await post(`/identities/${identityId}/methods`, body);
            onDone();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const canSave = Boolean(name.trim()) && (
        methodType === 'oidc_federation' ?
            isOidcDraftComplete(oidcDraft, enabledIssuers, templates.data || []) :
            adoptableTokens.length > 0
    );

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
                                        {key: 'static_token', label: t('wi.methods.type_static')},
                                    ]}
                                    value={methodType}
                                    onChange={(key) => setMethodType(key as 'oidc_federation' | 'static_token')}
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
                            {methodType === 'static_token' && (
                                adoptableTokens.length > 0 ? (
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
                                ) : (
                                    <Notice
                                        type='info'
                                        title={t('wi.methods.no_tokens')}
                                    />
                                )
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
