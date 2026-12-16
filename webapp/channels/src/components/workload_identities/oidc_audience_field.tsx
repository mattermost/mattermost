// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {Button} from '@mattermost/compass-ui/components/button';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {SegmentedControl} from './common';
import type {OidcMethodDraft} from './oidc_method_draft';
import type {PreviewAudience} from './types';
import {ErrorText, Muted, Stack, useT} from './util';

interface Props {
    draft: OidcMethodDraft;
    onChange: (patch: Partial<OidcMethodDraft>) => void;
    resolvedAudience?: PreviewAudience;
    defaultAudienceHint?: string;
    fieldError?: string;
}

export const OidcAudienceField: React.FC<Props> = ({
    draft,
    onChange,
    resolvedAudience,
    defaultAudienceHint,
    fieldError,
}) => {
    const t = useT();
    const [inputVal, setInputVal] = useState('');

    const addAudience = () => {
        const trimmed = inputVal.trim();
        if (!trimmed) {
            return;
        }
        if (!draft.audiences.includes(trimmed)) {
            onChange({audiences: [...draft.audiences, trimmed]});
        }
        setInputVal('');
    };

    const removeAudience = (val: string) => {
        onChange({audiences: draft.audiences.filter((a) => a !== val)});
    };

    const defaultVal = resolvedAudience?.values[0] || defaultAudienceHint || '';
    const sourceLabel = resolvedAudience?.source === 'issuer_default' ?
        t('wi.methods.audience_source_issuer') :
        t('wi.methods.audience_source_site');

    return (
        <Stack gap='l'>
            <SegmentedControl
                role='radiogroup'
                aria-label={t('wi.methods.field_audience')}
                options={[
                    {key: 'default', label: t('wi.methods.audience_mode_default')},
                    {key: 'custom', label: t('wi.methods.audience_mode_custom')},
                ]}
                value={draft.audienceMode}
                onChange={(key) => onChange({audienceMode: key as 'default' | 'custom'})}
            />

            {draft.audienceMode === 'default' ? (
                <div className='wi-row'>
                    <code className='wi-rule-chip'>{defaultVal || '—'}</code>
                    {defaultVal && (
                        <Tag
                            label={sourceLabel}
                            type='default'
                            size='small'
                        />
                    )}
                </div>
            ) : (
                <Stack gap='m'>
                    <Select
                        label={t('wi.methods.audience_match_label')}
                        value={draft.audienceMatch}
                        options={[
                            {value: 'exact', label: t('wi.methods.audience_match_exact')},
                            {value: 'pattern', label: t('wi.methods.audience_match_pattern')},
                        ]}
                        onChange={(value) => onChange({audienceMatch: value as 'exact' | 'pattern'})}
                        data-testid='wi-audience-match'
                    />
                    {draft.audienceMatch === 'pattern' && (
                        <Muted>{t('wi.methods.audience_pattern_hint')}</Muted>
                    )}

                    <div className='wi-audience-add-row'>
                        <TextInput
                            label={t('wi.methods.audience_values_label')}
                            value={inputVal}
                            placeholder={draft.audienceMatch === 'pattern' ? 'api://mattermost-*' : (defaultVal || 'https://mattermost.example.com')}
                            onChange={(e) => setInputVal(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key === 'Enter') {
                                    e.preventDefault();
                                    addAudience();
                                }
                            }}
                            data-testid='wi-audience-input'
                        />
                        <Button
                            emphasis='secondary'
                            size='small'
                            disabled={!inputVal.trim()}
                            onClick={addAudience}
                            data-testid='wi-audience-add'
                        >
                            {t('wi.common.add')}
                        </Button>
                    </div>

                    {draft.audiences.length > 0 && (
                        <div className='wi-chip-list'>
                            {draft.audiences.map((val) => (
                                <span
                                    key={val}
                                    className='wi-audience-chip'
                                >
                                    <span>{val}</span>
                                    <button
                                        type='button'
                                        className='wi-audience-chip-remove'
                                        aria-label={`Remove ${val}`}
                                        onClick={() => removeAudience(val)}
                                    >
                                        {'×'}
                                    </button>
                                </span>
                            ))}
                        </div>
                    )}

                    <ErrorText message={fieldError}/>
                </Stack>
            )}
        </Stack>
    );
};
