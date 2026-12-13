// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import AdminDefinition from './admin_definition';
import type {AdminDefinitionSetting, ConsoleAccess} from './types';

type DisabledCheck = (config: object, state: object, license: undefined, enterpriseReady: boolean, consoleAccess: ConsoleAccess) => boolean;

const samlWriteAccess: ConsoleAccess = {read: {}, write: {[RESOURCE_KEYS.AUTHENTICATION.SAML]: true}};
const readOnlyAccess: ConsoleAccess = {read: {[RESOURCE_KEYS.AUTHENTICATION.SAML]: true}, write: {}};

describe('AdminDefinition - SAML Verify Audience setting', () => {
    const getSamlSettings = (): AdminDefinitionSetting[] => {
        const schema = AdminDefinition.authentication.subsections.saml.schema;

        return schema && 'settings' in schema && schema.settings ? schema.settings : [];
    };

    const getSetting = () => getSamlSettings().find((setting) => setting.key === 'SamlSettings.VerifyAudience');

    test('is a toggle listed right after Verify Signature', () => {
        const keys = getSamlSettings().map((setting) => setting.key);
        const setting = getSetting();

        expect(setting).toBeDefined();
        expect(setting?.type).toBe('bool');
        expect(setting?.help_text).toMatchObject({
            id: 'admin.saml.verifyAudienceDescription',
            defaultMessage: expect.stringContaining('Service Provider Identifier'),
        });
        expect(keys.indexOf('SamlSettings.VerifyAudience')).toBe(keys.indexOf('SamlSettings.Verify') + 1);
    });

    test('is disabled while SAML is disabled or without write access to SAML settings', () => {
        const isDisabled = getSetting()?.isDisabled as DisabledCheck;
        expect(typeof isDisabled).toBe('function');

        const samlEnabled = {'SamlSettings.Enable': true};
        const samlDisabled = {'SamlSettings.Enable': false};

        expect(isDisabled({}, samlEnabled, undefined, true, samlWriteAccess)).toBe(false);
        expect(isDisabled({}, samlDisabled, undefined, true, samlWriteAccess)).toBe(true);
        expect(isDisabled({}, samlEnabled, undefined, true, readOnlyAccess)).toBe(true);
    });
});
