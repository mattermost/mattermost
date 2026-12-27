// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import AdminDefinition from './admin_definition';
import type {Check, ConsoleAccess} from './types';

const searchPage = AdminDefinition.environment.subsections.elasticsearch;

const readAccess = {
    read: {[RESOURCE_KEYS.ENVIRONMENT.ELASTICSEARCH]: true},
    write: {},
} as ConsoleAccess;

const noAccess = {read: {}, write: {}} as ConsoleAccess;

const config = {ExperimentalSettings: {RestrictSystemAdmin: false}} as Partial<AdminConfig>;
const restrictedConfig = {ExperimentalSettings: {RestrictSystemAdmin: true}} as Partial<AdminConfig>;

const unlicensed = {IsLicensed: 'false'} as ClientLicense;
const licensedWithoutElasticsearch = {IsLicensed: 'true', SkuShortName: 'entry', Elasticsearch: 'false'} as ClientLicense;
const licensedWithElasticsearch = {IsLicensed: 'true', SkuShortName: 'enterprise', Elasticsearch: 'true'} as ClientLicense;

function isHidden(cfg: Partial<AdminConfig>, license: ClientLicense, access: ConsoleAccess) {
    const check = searchPage.isHidden as Extract<Check, (...args: any[]) => boolean>;
    return check(cfg, {}, license, true, access);
}

describe('AdminDefinition - Search page', () => {
    test('is named Search and keeps the Elasticsearch URL', () => {
        expect(searchPage.url).toBe('environment/elasticsearch');
        expect(searchPage.title).toMatchObject({id: 'admin.sidebar.search', defaultMessage: 'Search'});
    });

    test.each([
        ['unlicensed', unlicensed],
        ['licensed without Elasticsearch', licensedWithoutElasticsearch],
        ['licensed with Elasticsearch', licensedWithElasticsearch],
    ])('is visible to admins who can read it when %s', (_, license) => {
        expect(isHidden(config, license, readAccess)).toBe(false);
    });

    test('is hidden when RestrictSystemAdmin is on', () => {
        expect(isHidden(restrictedConfig, licensedWithElasticsearch, readAccess)).toBe(true);
    });

    test('is hidden without read permission', () => {
        expect(isHidden(config, licensedWithElasticsearch, noAccess)).toBe(true);
    });
});
