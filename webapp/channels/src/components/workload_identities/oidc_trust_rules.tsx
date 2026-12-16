// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Tag} from '@mattermost/compass-ui/components/tag';

import {Field} from './common';
import type {Rule} from './types';
import {useT} from './util';

const OP_LABELS: Record<NonNullable<Rule['op']>, string> = {
    is: 'is',
    is_one_of: 'is one of',
    matches: 'matches',
    matches_one_of: 'matches one of',
    pinned: 'pinned on first use',
};

const OP_TYPES: Record<NonNullable<Rule['op']>, 'info-dim' | 'warning' | 'default'> = {
    is: 'info-dim',
    is_one_of: 'info-dim',
    matches: 'warning',
    matches_one_of: 'warning',
    pinned: 'default',
};

export const OidcTrustRules: React.FC<{rules: Rule[]}> = ({rules}) => {
    const t = useT();
    if (rules.length === 0) {
        return null;
    }

    return (
        <Field label={t('wi.methods.preview_rules')}>
            <dl
                className='wi-rules'
                data-testid='wi-trust-rules'
            >
                {rules.map((r, idx) => (
                    <div
                        key={r.key || `${r.check}-${idx}`}
                        className='wi-rule-row'
                    >
                        <dt className='wi-rule-key'>{r.check}</dt>
                        <dd className='wi-rule-values'>
                            {r.op ? (
                                <Tag
                                    label={OP_LABELS[r.op]}
                                    type={OP_TYPES[r.op]}
                                    size='small'
                                />
                            ) : null}
                        </dd>
                        <dd className='wi-rule-values'>
                            {r.values && r.values.length > 0 ? (
                                r.values.map((val) => (
                                    <code
                                        key={val}
                                        className='wi-rule-chip'
                                    >
                                        {val}
                                    </code>
                                ))
                            ) : (
                                !r.op && <code className='wi-rule-chip'>{r.must}</code>
                            )}
                        </dd>
                    </div>
                ))}
            </dl>
        </Field>
    );
};
