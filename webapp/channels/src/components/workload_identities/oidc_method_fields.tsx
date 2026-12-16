// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';

import {Select} from '@mattermost/compass-ui/components/select';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {Collapsible, CopyButton, Notice, RequiredLabel} from './common';
import {OidcAudienceField} from './oidc_audience_field';
import {OidcIssuerPicker} from './oidc_issuer_picker';
import type {OidcMethodDraft} from './oidc_method_draft';
import {isOidcDraftComplete, useMethodPreview} from './oidc_method_draft';
import {OidcMethodTester} from './oidc_method_tester';
import {OidcTrustRules} from './oidc_trust_rules';
import type {Issuer, MethodTestResult, TemplateInfo} from './types';
import {ErrorText, Stack, useT} from './util';

export interface OidcMethodFieldsProps {
    enabledIssuers: Issuer[];
    templates: TemplateInfo[];
    value: OidcMethodDraft;
    onChange: React.Dispatch<React.SetStateAction<OidcMethodDraft>>;
    identityId?: string;
    showSnippet?: boolean;
}

export const OidcMethodFields: React.FC<OidcMethodFieldsProps> = ({
    enabledIssuers,
    templates,
    value,
    onChange,
    identityId = '',
    showSnippet = false,
}) => {
    const t = useT();
    const [advancedOpen, setAdvancedOpen] = useState(false);
    const [testOpen, setTestOpen] = useState(false);
    const [snippetOpen, setSnippetOpen] = useState(false);
    const [testResult, setTestResult] = useState<MethodTestResult | null>(null);

    const issuer = enabledIssuers.find((i) => i.id === value.issuerId);
    const template = templates.find((x) => x.id === issuer?.template);
    const {preview, error: previewError} = useMethodPreview(value, enabledIssuers, identityId);
    const complete = isOidcDraftComplete(value, enabledIssuers, templates);

    useEffect(() => {
        if (!value.issuerId && enabledIssuers.length > 0) {
            onChange((prev) => ({...prev, issuerId: enabledIssuers[0].id}));
        }
    }, [enabledIssuers, value.issuerId, onChange]);

    useEffect(() => {
        if (!template) {
            return;
        }
        onChange((prev) => {
            const nextParams = {...prev.params};
            let changed = false;
            for (const field of template.fields) {
                if (field.options && field.options.length > 0 && !nextParams[field.key]) {
                    nextParams[field.key] = field.options[0];
                    changed = true;
                }
            }
            return changed ? {...prev, params: nextParams} : prev;
        });
    }, [template, onChange]);

    useEffect(() => {
        if (previewError?.field === 'audiences' || previewError?.field === 'audience_match') {
            setAdvancedOpen(true);
        }
    }, [previewError]);

    if (enabledIssuers.length === 0) {
        return (
            <Notice
                type='info'
                title={t('wi.methods.no_issuers')}
            />
        );
    }

    const resolvedAud = preview?.audience;
    let audienceSummary = resolvedAud?.values[0] || issuer?.default_audience || '';
    if (value.audienceMode === 'custom') {
        audienceSummary = value.audiences.length > 0 ? `${value.audiences.length} custom (${value.audienceMatch})` : 'Custom';
    }

    let testSummary = t('wi.methods.test_summary_idle');
    if (testResult) {
        const failedCount = testResult.checks.filter((c) => c.result === 'fail').length;
        testSummary = testResult.passed ?
            t('wi.methods.test_summary_passed') :
            t('wi.methods.test_summary_failed', {failed: failedCount, total: testResult.checks.length});
    }

    return (
        <Stack gap='xxl'>
            <OidcIssuerPicker
                enabledIssuers={enabledIssuers}
                templates={templates}
                issuerId={value.issuerId}
                onChange={(id) => onChange((prev) => ({...prev, issuerId: id}))}
            />

            {template && template.fields.map((field) => {
                const label = field.required ? <RequiredLabel text={field.label}/> : field.label;
                if (field.options && field.options.length > 0) {
                    return (
                        <Select
                            key={field.key}
                            label={label}
                            value={value.params[field.key] || field.options[0]}
                            options={field.options.map((o) => ({value: o, label: o}))}
                            onChange={(val) => onChange((prev) => ({...prev, params: {...prev.params, [field.key]: val}}))}
                            data-testid={`wi-param-${field.key}`}
                        />
                    );
                }
                return (
                    <TextInput
                        key={field.key}
                        label={label}
                        required={field.required}
                        value={value.params[field.key] || ''}
                        onChange={(e) => onChange((prev) => ({...prev, params: {...prev.params, [field.key]: e.target.value}}))}
                        data-testid={`wi-param-${field.key}`}
                    />
                );
            })}

            {previewError && !previewError.field && <ErrorText message={previewError.message}/>}

            {preview && <OidcTrustRules rules={preview.rules}/>}

            <Stack gap='m'>
                <Collapsible
                    title={t('wi.methods.advanced_title')}
                    summary={audienceSummary ? `${t('wi.methods.field_audience')}: ${audienceSummary}` : undefined}
                    open={advancedOpen}
                    onToggle={() => setAdvancedOpen((o) => !o)}
                    testId='wi-oidc-advanced'
                >
                    <OidcAudienceField
                        draft={value}
                        onChange={(patch) => onChange((prev) => ({...prev, ...patch}))}
                        resolvedAudience={resolvedAud}
                        defaultAudienceHint={issuer?.default_audience}
                        fieldError={previewError?.field === 'audiences' || previewError?.field === 'audience_match' ? previewError.message : undefined}
                    />
                </Collapsible>

                <Collapsible
                    title={t('wi.methods.test_title')}
                    summary={testSummary}
                    open={testOpen}
                    onToggle={() => setTestOpen((o) => !o)}
                    testId='wi-oidc-tester'
                >
                    <OidcMethodTester
                        draft={value}
                        disabled={!complete}
                        onResultChange={setTestResult}
                    />
                </Collapsible>

                {showSnippet && preview?.snippet && (
                    <Collapsible
                        title={t('wi.methods.preview_snippet')}
                        open={snippetOpen}
                        onToggle={() => setSnippetOpen((o) => !o)}
                        testId='wi-oidc-snippet'
                    >
                        <Stack gap='m'>
                            <pre className='wi-pre'>{preview.snippet}</pre>
                            <div>
                                <CopyButton value={preview.snippet}/>
                            </div>
                        </Stack>
                    </Collapsible>
                )}
            </Stack>
        </Stack>
    );
};
