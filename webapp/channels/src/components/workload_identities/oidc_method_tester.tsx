// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';

import {Button} from '@mattermost/compass-ui/components/button';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextArea} from '@mattermost/compass-ui/components/text-area';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {post} from './api';
import {Notice, SegmentedControl} from './common';
import type {OidcMethodDraft} from './oidc_method_draft';
import {oidcDraftToBody} from './oidc_method_draft';
import type {MethodTestResult} from './types';
import {ErrorText, Muted, Stack, useT} from './util';

interface Props {
    draft: OidcMethodDraft;
    disabled?: boolean;
    onResultChange?: (result: MethodTestResult | null) => void;
}

export const OidcMethodTester: React.FC<Props> = ({draft, disabled, onResultChange}) => {
    const t = useT();
    const [mode, setMode] = useState<'claims' | 'token'>('claims');
    const [sampleSub, setSampleSub] = useState('');
    const [sampleAud, setSampleAud] = useState('');
    const [sampleToken, setSampleToken] = useState('');
    const [result, setResult] = useState<MethodTestResult | null>(null);
    const [error, setError] = useState('');
    const [running, setRunning] = useState(false);

    // Clear stale results when the draft configuration changes.
    useEffect(() => {
        setResult(null);
        setError('');
        onResultChange?.(null);
    }, [draft, onResultChange]);

    // Auto-run sample claims test on debounce when inputs are present.
    useEffect(() => {
        if (mode !== 'claims' || disabled || (!sampleSub.trim() && !sampleAud.trim())) {
            return undefined;
        }
        const timer = window.setTimeout(async () => {
            setError('');
            try {
                const res = await post<MethodTestResult>('/method-test', {
                    ...oidcDraftToBody(draft),
                    claims: {
                        sub: sampleSub.trim(),
                        aud: sampleAud.trim(),
                    },
                });
                setResult(res);
                onResultChange?.(res);
            } catch (err) {
                setResult(null);
                onResultChange?.(null);
                setError((err as Error).message);
            }
        }, 250);
        return () => window.clearTimeout(timer);
    }, [mode, disabled, draft, sampleSub, sampleAud, onResultChange]);

    const runTokenTest = async () => {
        if (!sampleToken.trim() || disabled) {
            return;
        }
        setRunning(true);
        setError('');
        try {
            const res = await post<MethodTestResult>('/method-test', {
                ...oidcDraftToBody(draft),
                token: sampleToken.trim(),
            });
            setResult(res);
            onResultChange?.(res);
        } catch (err) {
            setResult(null);
            onResultChange?.(null);
            setError((err as Error).message);
        } finally {
            setRunning(false);
        }
    };

    const resultTagType = (r: 'pass' | 'fail' | 'skip'): 'success' | 'danger' | 'default' => {
        if (r === 'pass') {
            return 'success';
        }
        if (r === 'fail') {
            return 'danger';
        }
        return 'default';
    };

    return (
        <Stack gap='l'>
            <SegmentedControl
                role='radiogroup'
                aria-label={t('wi.methods.test_title')}
                options={[
                    {key: 'claims', label: t('wi.methods.test_mode_claims')},
                    {key: 'token', label: t('wi.methods.test_mode_token')},
                ]}
                value={mode}
                onChange={(key) => {
                    setMode(key as 'claims' | 'token');
                    setResult(null);
                    setError('');
                    onResultChange?.(null);
                }}
            />

            {mode === 'claims' ? (
                <Stack gap='m'>
                    <Muted>{t('wi.methods.test_claims_hint')}</Muted>
                    <TextInput
                        label={t('wi.methods.test_sample_sub')}
                        value={sampleSub}
                        placeholder='repo:acme/app:ref:refs/heads/main'
                        onChange={(e) => setSampleSub(e.target.value)}
                        data-testid='wi-test-sample-sub'
                    />
                    <TextInput
                        label={t('wi.methods.test_sample_aud')}
                        value={sampleAud}
                        placeholder='https://mattermost.example.com'
                        onChange={(e) => setSampleAud(e.target.value)}
                        data-testid='wi-test-sample-aud'
                    />
                </Stack>
            ) : (
                <Stack gap='m'>
                    <TextArea
                        label={t('wi.methods.test_sample_token')}
                        value={sampleToken}
                        placeholder={t('wi.methods.test_placeholder')}
                        rows={3}
                        onChange={(e) => setSampleToken(e.target.value)}
                        data-testid='wi-test-sample-token'
                    />
                    <div>
                        <Button
                            emphasis='tertiary'
                            size='small'
                            loading={running}
                            disabled={disabled || !sampleToken.trim()}
                            onClick={runTokenTest}
                            data-testid='wi-test-run-token'
                        >
                            {t('wi.methods.test_token_button')}
                        </Button>
                    </div>
                </Stack>
            )}

            <ErrorText message={error}/>

            {result && (
                <div
                    role='status'
                    data-testid='wi-test-results'
                >
                    <Stack gap='m'>
                        <Notice
                            type={result.passed ? 'success' : 'danger'}
                            title={result.passed ? t('wi.methods.test_matched') : t('wi.methods.test_failed')}
                        />
                        <div className='wi-check-list'>
                            {result.checks.map((c, idx) => (
                                <div
                                    key={c.key || `${c.name}-${idx}`}
                                    className='wi-check-row'
                                >
                                    <div className='wi-check-head'>
                                        <span className='wi-check-name'>{c.name}</span>
                                        <Tag
                                            label={c.result}
                                            type={resultTagType(c.result)}
                                            size='small'
                                        />
                                    </div>
                                    <Muted>{c.detail}</Muted>
                                    {c.result === 'fail' && (c.expected?.length || c.actual?.length) ? (
                                        <div className='wi-check-diff'>
                                            {c.expected && c.expected.length > 0 && (
                                                <span>{`Expected: ${c.expected.join(', ')}`}</span>
                                            )}
                                            <span>{`Actual: ${c.actual && c.actual.length > 0 ? c.actual.join(', ') : '(empty)'}`}</span>
                                        </div>
                                    ) : null}
                                </div>
                            ))}
                        </div>
                    </Stack>
                </div>
            )}
        </Stack>
    );
};
