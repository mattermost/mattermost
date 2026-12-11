// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {Redirect} from 'react-router-dom';
import type {RouteComponentProps} from 'react-router-dom';

import type {SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {ConfigDriftBanner} from 'components/admin_console/sign_in_log/auth_status_banners';

import {getLicenseTier, LicenseSkus} from 'utils/constants';

import SessionPoliciesList from './session_policies_list';
import SessionPolicyEditor from './session_policy_editor';

type PageProps = {
    license?: ClientLicense;
};

type ViewState =
    {mode: 'list'} |
    {mode: 'create'} |
    {mode: 'edit'; policy: SessionPolicy};

export default function SessionPoliciesPage({license}: PageProps) {
    const [view, setView] = useState<ViewState>({mode: 'list'});
    const licensed = license?.IsLicensed === 'true' && getLicenseTier(license.SkuShortName) >= getLicenseTier(LicenseSkus.Enterprise);

    const handleCreate = useCallback(() => {
        setView({mode: 'create'});
    }, []);

    const handleEdit = useCallback((policy: SessionPolicy) => {
        setView({mode: 'edit', policy});
    }, []);

    const backToList = useCallback(() => {
        setView({mode: 'list'});
    }, []);

    const banner = <ConfigDriftBanner/>;

    return (
        <div className='wrapper--fixed'>
            {view.mode === 'list' ? (
                <SessionPoliciesList
                    licensed={licensed}
                    banner={banner}
                    onCreatePolicy={handleCreate}
                    onEditPolicy={handleEdit}
                />
            ) : (
                <SessionPolicyEditor
                    policy={view.mode === 'edit' ? view.policy : undefined}
                    licensed={licensed}
                    banner={banner}
                    onSaved={backToList}
                    onCancel={backToList}
                />
            )}
        </div>
    );
}

export const SessionLengthsRedirect: React.FC<RouteComponentProps> = ({match}) => (
    <Redirect to={match.url.replace(/environment\/session_lengths\/?$/, 'authentication/session_policies')}/>
);
