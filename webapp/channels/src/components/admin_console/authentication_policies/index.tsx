// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';

import type {AuthenticationPolicy, SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {ConfigDriftBanner} from 'components/admin_console/sign_in_log/auth_status_banners';

import {getLicenseTier, LicenseSkus} from 'utils/constants';

import AuthenticationPoliciesList from './authentication_policies_list';
import AuthenticationPolicyEditor from './authentication_policy_editor';

import './auth_console.scss';

type PageProps = {
    license?: ClientLicense;
    disabled?: boolean;
};

type ViewState =
    {mode: 'list'} |
    {mode: 'create'} |
    {mode: 'edit'; policy: AuthenticationPolicy};

export function isAuthPolicyLicensed(license?: ClientLicense): boolean {
    return license?.IsLicensed === 'true' && getLicenseTier(license.SkuShortName) >= getLicenseTier(LicenseSkus.Enterprise);
}

export function isEnterpriseAdvancedOnly(license?: ClientLicense): boolean {
    return license?.IsLicensed === 'true' && license.SkuShortName === LicenseSkus.EnterpriseAdvanced;
}

export default function AuthenticationPoliciesPage({license, disabled}: PageProps) {
    const [view, setView] = useState<ViewState>({mode: 'list'});
    const [sessionPolicies, setSessionPolicies] = useState<SessionPolicy[]>([]);
    const licensed = isAuthPolicyLicensed(license);
    const enterpriseAdvanced = isEnterpriseAdvancedOnly(license);

    const loadSessionPolicies = useCallback(async () => {
        try {
            const list = await Client4.getSessionPolicies();
            setSessionPolicies(list);
        } catch {
            setSessionPolicies([]);
        }
    }, []);

    const handleCreate = useCallback(async () => {
        await loadSessionPolicies();
        setView({mode: 'create'});
    }, [loadSessionPolicies]);

    const handleEdit = useCallback(async (policy: AuthenticationPolicy) => {
        await loadSessionPolicies();
        setView({mode: 'edit', policy});
    }, [loadSessionPolicies]);

    const backToList = useCallback(() => {
        setView({mode: 'list'});
    }, []);

    const banner = <ConfigDriftBanner/>;

    return (
        <div className='wrapper--fixed'>
            {view.mode === 'list' && (
                <AuthenticationPoliciesList
                    licensed={licensed}
                    disabled={disabled}
                    banner={banner}
                    onCreatePolicy={handleCreate}
                    onEditPolicy={handleEdit}
                />
            )}
            {(view.mode === 'create' || view.mode === 'edit') && (
                <AuthenticationPolicyEditor
                    policy={view.mode === 'edit' ? view.policy : undefined}
                    sessionPolicies={sessionPolicies}
                    licensed={licensed}
                    disabled={disabled}
                    enterpriseAdvanced={enterpriseAdvanced}
                    banner={banner}
                    onSaved={backToList}
                    onCancel={backToList}
                />
            )}
        </div>
    );
}
