// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ACCESS_CONTROL_ACTION_COMPLIANCE_EXPORT} from '@mattermost/types/access_control';
import type {ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {LicenseSkus} from 'utils/constants';

import AdminDefinition from './admin_definition';
import type {Check, ConsoleAccess} from './types';

const enterpriseLicense = {
    IsLicensed: 'true',
    SkuShortName: LicenseSkus.Enterprise,
    MessageExport: 'true',
} as ClientLicense;

const unlicensed = {
    IsLicensed: 'false',
} as ClientLicense;

type Viewer = {
    canReadRole: boolean;
    canWriteRole: boolean;
    hasDelegatedAction?: boolean;
};

function makeConsoleAccess(viewer: Viewer): ConsoleAccess {
    return {
        read: {
            [RESOURCE_KEYS.COMPLIANCE.COMPLIANCE_EXPORT]: viewer.canReadRole,
            [RESOURCE_KEYS.COMPLIANCE.DATA_RETENTION_POLICY]: false,
            [RESOURCE_KEYS.COMPLIANCE.COMPLIANCE_MONITORING]: false,
            [RESOURCE_KEYS.COMPLIANCE.CUSTOM_TERMS_OF_SERVICE]: false,
        },
        write: {
            [RESOURCE_KEYS.COMPLIANCE.COMPLIANCE_EXPORT]: viewer.canWriteRole,
        },
        actions: viewer.hasDelegatedAction === undefined ? undefined : {
            [ACCESS_CONTROL_ACTION_COMPLIANCE_EXPORT]: viewer.hasDelegatedAction,
        },
    };
}

function evalCheck(check: Check | undefined, license: ClientLicense, viewer: Viewer): boolean {
    if (typeof check !== 'function') {
        return Boolean(check);
    }
    return check({}, {}, license, true, makeConsoleAccess(viewer), undefined, false);
}

describe('AdminDefinition - Compliance Export delegation', () => {
    const complianceSection = AdminDefinition.compliance;
    const messageExport = complianceSection.subsections.message_export;

    test('hides Compliance section and Compliance Export from unprivileged users', () => {
        const viewer: Viewer = {canReadRole: false, canWriteRole: false, hasDelegatedAction: false};
        expect(evalCheck(complianceSection.isHidden, enterpriseLicense, viewer)).toBe(true);
        expect(evalCheck(messageExport.isHidden, enterpriseLicense, viewer)).toBe(true);
        expect(evalCheck(messageExport.isDisabled, enterpriseLicense, viewer)).toBe(true);
    });

    test('shows Compliance Export as editable when delegated via compliance_export policy', () => {
        const viewer: Viewer = {canReadRole: false, canWriteRole: false, hasDelegatedAction: true};
        expect(evalCheck(complianceSection.isHidden, enterpriseLicense, viewer)).toBe(false);
        expect(evalCheck(messageExport.isHidden, enterpriseLicense, viewer)).toBe(false);
        expect(evalCheck(messageExport.isDisabled, enterpriseLicense, viewer)).toBe(false);
        expect(evalCheck(complianceSection.subsections.data_retention_feature_discovery.isHidden, enterpriseLicense, viewer)).toBe(true);
        expect(evalCheck(complianceSection.subsections.compliance_export_feature_discovery.isHidden, enterpriseLicense, viewer)).toBe(true);
        expect(evalCheck(complianceSection.subsections.custom_terms_of_service_feature_discovery.isHidden, enterpriseLicense, viewer)).toBe(true);
    });

    test('hides Compliance Export even when delegated if MessageExport is unlicensed', () => {
        const viewer: Viewer = {canReadRole: false, canWriteRole: false, hasDelegatedAction: true};
        expect(evalCheck(complianceSection.isHidden, unlicensed, viewer)).toBe(true);
        expect(evalCheck(messageExport.isHidden, unlicensed, viewer)).toBe(true);
    });

    test('preserves read-only access for role holders without write permission or policy delegation', () => {
        const viewer: Viewer = {canReadRole: true, canWriteRole: false, hasDelegatedAction: false};
        expect(evalCheck(complianceSection.isHidden, enterpriseLicense, viewer)).toBe(false);
        expect(evalCheck(messageExport.isHidden, enterpriseLicense, viewer)).toBe(false);
        expect(evalCheck(messageExport.isDisabled, enterpriseLicense, viewer)).toBe(true);
    });
});
