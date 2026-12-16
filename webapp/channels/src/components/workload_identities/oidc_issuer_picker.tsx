// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {CheckIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Select} from '@mattermost/compass-ui/components/select';

import {Field} from './common';
import {ProviderIcon} from './provider_icon';
import type {Issuer, TemplateInfo} from './types';
import {useT} from './util';

interface Props {
    enabledIssuers: Issuer[];
    templates: TemplateInfo[];
    issuerId: string;
    onChange: (id: string) => void;
}

export const OidcIssuerPicker: React.FC<Props> = ({enabledIssuers, templates, issuerId, onChange}) => {
    const t = useT();

    if (enabledIssuers.length <= 4) {
        return (
            <Field label={t('wi.methods.field_issuer')}>
                <div
                    className='wi-issuer-cards'
                    role='radiogroup'
                    aria-label={t('wi.methods.field_issuer')}
                >
                    {enabledIssuers.map((item) => {
                        const selected = item.id === issuerId;
                        const tpl = templates.find((x) => x.id === item.template);
                        return (
                            <button
                                key={item.id}
                                type='button'
                                role='radio'
                                aria-checked={selected}
                                className={`wi-issuer-card${selected ? ' wi-issuer-card--selected' : ''}`}
                                onClick={() => onChange(item.id)}
                                data-testid={`wi-oidc-issuer-card-${item.id}`}
                            >
                                <span className='wi-issuer-card-main'>
                                    <ProviderIcon template={item.template}/>
                                    <span className='wi-issuer-card-text'>
                                        <span className='wi-issuer-card-title'>{item.name}</span>
                                        <span className='wi-issuer-card-sub'>{tpl?.name || item.template}</span>
                                    </span>
                                </span>
                                {selected && (
                                    <span className='wi-issuer-card-check'>
                                        <Icon glyph={<CheckIcon/>}/>
                                    </span>
                                )}
                            </button>
                        );
                    })}
                </div>
            </Field>
        );
    }

    return (
        <Select
            label={t('wi.methods.field_issuer')}
            value={issuerId}
            options={enabledIssuers.map((i) => ({value: i.id, label: `${i.name} (${i.template})`}))}
            onChange={onChange}
            data-testid='wi-method-issuer'
        />
    );
};
