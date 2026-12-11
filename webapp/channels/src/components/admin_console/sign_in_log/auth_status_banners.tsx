// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Switch} from '@mattermost/compass-ui/components/switch';
import type {CopiedSettingsStatus, IdTokenCheckStats} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import '../authentication_policies/auth_console.scss';

export function ConfigDriftBanner() {
    const [status, setStatus] = useState<CopiedSettingsStatus | null>(null);

    useEffect(() => {
        Client4.getCopiedSettingsStatus().then(setStatus).catch(() => {});
    }, []);

    if (!status || !status.drifted_keys?.length) {
        return null;
    }

    return (
        <div className='AuthConsoleBannerWrap'>
            <SectionNotice
                role='alert'
                type='warning'
                title={
                    <FormattedMessage
                        id='admin.config_drift.title'
                        defaultMessage='Config file differs from database-managed settings'
                    />
                }
                description={
                    <FormattedMessage
                        id='admin.config_drift.banner'
                        defaultMessage='Config file differs from database-managed authentication settings for: {keys}'
                        values={{keys: status.drifted_keys.join(', ')}}
                    />
                }
            />
        </div>
    );
}

export function OidcIdTokenWarningBanner() {
    const [stats, setStats] = useState<IdTokenCheckStats | null>(null);

    useEffect(() => {
        Client4.getOIDCIDTokenWarnings().then(setStats).catch(() => {});
    }, []);

    if (!stats || (stats.failed === 0 && stats.unverifiable === 0)) {
        return null;
    }

    return (
        <div className='AuthConsoleBannerWrap'>
            <SectionNotice
                role='alert'
                type='warning'
                title={
                    <FormattedMessage
                        id='admin.oidc.id_token_warning_title'
                        defaultMessage='OpenID Connect ID-token verification warnings'
                    />
                }
                description={
                    <FormattedMessage
                        id='admin.oidc.id_token_warning_banner'
                        defaultMessage='OpenID Connect ID-token verification warnings: {failed} failed, {unverifiable} unverifiable.'
                        values={{failed: stats.failed, unverifiable: stats.unverifiable}}
                    />
                }
            />
        </div>
    );
}

type AskMfaProps = {
    value: boolean;
    envOverridden?: boolean;
    onChange: (next: boolean) => void;
};

export function AskMfaAfterSsoToggle({value, envOverridden = false, onChange}: AskMfaProps) {
    return (
        <Switch
            size='small'
            checked={value}
            disabled={envOverridden}
            onChange={(e) => onChange(e.target.checked)}
        >
            <FormattedMessage
                id='admin.mfa.ask_after_sso'
                defaultMessage='Also ask after a single sign-on sign-in'
            />
        </Switch>
    );
}
