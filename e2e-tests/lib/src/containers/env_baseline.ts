// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {MATTERMOST_ALIAS, MATTERMOST_PORT} from './constants';

// Test-oriented MM_* config the Mattermost server container starts with by default,
// merged under testConfig.serverEnv (MM_ENV) so callers can still override any of it.
//
// SiteURL defaults to the Docker network alias but, unlike structuralEnv() in
// mattermost_container.ts, lives at this overridable tier so pw.ensureSiteUrl() can flip it
// to a host-reachable URL via restart when a spec needs one.
// Added to the boot env when PW_SERVER_LICENSE=none: MM_LICENSE overrides every other license source, and an
// enterprise server without a license is otherwise given a Mattermost Entry license (reported as licensed)
// unless that flag is off.
export const UNLICENSED_BOOT_ENV: Record<string, string> = {
    MM_LICENSE: '',
    MM_FEATUREFLAGS_ENABLEMATTERMOSTENTRY: 'false',
};

export const SERVER_ENV_BASELINE: Record<string, string> = {
    MM_SERVICEENVIRONMENT: 'test',
    MM_CLUSTERSETTINGS_READONLYCONFIG: 'false',
    MM_CONNECTEDWORKSPACESSETTINGS_ENABLEREMOTECLUSTERSERVICE: 'true',
    MM_CONNECTEDWORKSPACESSETTINGS_ENABLESHAREDWORKSPACES: 'true',
    MM_LOGSETTINGS_CONSOLELEVEL: 'DEBUG',
    MM_LOGSETTINGS_ENABLEDIAGNOSTICS: 'false',
    MM_PLUGINSETTINGS_ENABLEUPLOADS: 'true',
    MM_SERVICESETTINGS_ALLOWCORSFROM: '*',
    MM_SERVICESETTINGS_ALLOWEDUNTRUSTEDINTERNALCONNECTIONS: 'keycloak elasticsearch opensearch minio azurite',
    MM_SERVICESETTINGS_ENABLELOCALMODE: 'true',
    MM_SERVICESETTINGS_ENABLESECURITYFIXALERT: 'false',
    MM_SERVICESETTINGS_ENABLETESTING: 'true',
    MM_SERVICESETTINGS_SITEURL: `http://${MATTERMOST_ALIAS}:${MATTERMOST_PORT}`,
    // A dummy Split key makes the server's feature flags writable through the config API, so ensureFeatureFlag() can
    // change them without a restart. The sync with the real service fails and only logs.
    MM_SERVICESETTINGS_SPLITKEY: '1234567890',
};
