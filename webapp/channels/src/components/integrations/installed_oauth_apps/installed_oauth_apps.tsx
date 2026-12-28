// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import type {OAuthApp} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import BackstageLoadErrorBanner from 'components/backstage/components/backstage_load_error_banner';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import OauthApplicationsSvg from 'components/common/svg_images_components/oauth_applications_svg';
import ExternalLink from 'components/external_link';

import {DeveloperLinks} from 'utils/constants';

import InstalledOAuthApp from '../installed_oauth_app';
import {matchesFilter} from '../installed_oauth_app/installed_oauth_app';

type Props = {

    /**
    * The team data
    */
    team?: Team;

    /**
    * The oauthApps data
    */
    oauthApps: {
        [key: string]: OAuthApp;
    };

    /**
     * List of IDs for apps managed by the App Framwork
     */
    appsOAuthAppIDs: string[];

    /**
    * Set if user can manage oath
    */
    canManageOauth: boolean;

    /**
    * Whether or not OAuth applications are enabled.
    */
    enableOAuthServiceProvider: boolean;

    actions: ({

        /**
        * The function to call to fetch a page of OAuth apps
        */
        loadOAuthAppsAndProfiles: (page: number, perPage: number) => Promise<ActionResult<OAuthApp[]>>;

        /**
        * The function to call when Regenerate Secret link is clicked
        */
        regenOAuthAppSecret: (appId: string) => Promise<ActionResult>;

        /**
        * The function to call when Delete link is clicked
        */
        deleteOAuthApp: (appId: string) => Promise<ActionResult>;
    });
};

export default function InstalledOAuthApps({
    team,
    oauthApps,
    appsOAuthAppIDs,
    canManageOauth,
    enableOAuthServiceProvider,
    actions,
}: Props) {
    const {formatMessage} = useIntl();
    const {loadOAuthAppsAndProfiles, regenOAuthAppSecret, deleteOAuthApp} = actions;

    const sortedApps = useMemo(() => {
        const unnamed = formatMessage({id: 'installed_integrations.unnamed_oauth_app', defaultMessage: 'Unnamed OAuth 2.0 Application'});
        return Object.values(oauthApps).
            map((app) => ({app, name: app.name || unnamed})).
            sort((a, b) => a.name.localeCompare(b.name)).
            map(({app}) => app);
    }, [oauthApps, formatMessage]);

    const {loading, loadError, onSearchChange, pageItems, footerProps} = useBackstageListPaging({
        fetchPage: loadOAuthAppsAndProfiles,
        items: sortedApps,
        matches: matchesFilter,
        enabled: enableOAuthServiceProvider,
    });

    const handleDelete = useCallback((app: OAuthApp) => {
        deleteOAuthApp(app.id);
    }, [deleteOAuthApp]);

    if (!team) {
        return null;
    }

    const rows = pageItems.map((app) => (
        <InstalledOAuthApp
            key={app.id}
            oauthApp={app}
            onRegenerateSecret={regenOAuthAppSecret}
            onDelete={handleDelete}
            team={team}
            creatorName=''
            fromApp={appsOAuthAppIDs.includes(app.id)}
        />
    ));

    const addProps = enableOAuthServiceProvider && canManageOauth ? {
        addLink: '/' + team.name + '/integrations/oauth2-apps/add',
        addText: formatMessage({id: 'installed_oauth_apps.add', defaultMessage: 'Add OAuth 2.0 Application'}),
        addButtonId: 'addOauthApp',
    } : undefined;

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='installed_oauth2_apps.header'
                    defaultMessage='OAuth 2.0 Applications'
                />
            }
            helpText={
                <FormattedMessage
                    id='installed_oauth_apps.help'
                    defaultMessage='Create {oauthApplications} to securely integrate bots and third-party apps with Mattermost. Visit the {appDirectory} to find available self-hosted apps.'
                    values={{
                        oauthApplications: (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_OAUTH2}
                                location='installed_oauth_apps'
                            >
                                <FormattedMessage
                                    id='installed_oauth_apps.help.oauthApplications'
                                    defaultMessage='OAuth 2.0 applications'
                                />
                            </ExternalLink>
                        ),
                        appDirectory: (
                            <ExternalLink
                                href='https://mattermost.com/marketplace/'
                                location='installed_oauth_apps'
                            >
                                <FormattedMessage
                                    id='installed_oauth_apps.help.appDirectory'
                                    defaultMessage='App Directory'
                                />
                            </ExternalLink>
                        ),
                    }}
                />
            }
            emptyIllustration={<OauthApplicationsSvg/>}
            emptyText={
                <FormattedMessage
                    id='installed_oauth_apps.empty'
                    defaultMessage='No OAuth 2.0 Applications found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='installed_oauth_apps.emptySearch'

                    // searchTerm injected internally
                    // eslint-disable-next-line formatjs/enforce-placeholders
                    defaultMessage='No OAuth 2.0 Applications match <strong>{searchTerm}</strong>'
                    values={{
                        strong: (chunks) => <strong>{chunks}</strong>,
                    }}
                />
            }
            searchPlaceholder={formatMessage({id: 'installed_oauth_apps.search', defaultMessage: 'Search OAuth 2.0 Applications'})}
            loading={loading}
            loadFailed={loadError === 'full'}
            error={
                <BackstageLoadErrorBanner
                    loadError={loadError}
                    partialMessage={
                        <FormattedMessage
                            id='installed_oauth_apps.load_error.partial'
                            defaultMessage='Some OAuth 2.0 applications could not be loaded, so this list may be incomplete. Refresh the page to try again.'
                            description='Warning banner on the OAuth 2.0 Applications list page when some, but not all, applications failed to load.'
                        />
                    }
                    fullMessage={
                        <FormattedMessage
                            id='installed_oauth_apps.load_error.full'
                            defaultMessage='OAuth 2.0 applications could not be loaded. Refresh the page to try again.'
                            description='Error banner on the OAuth 2.0 Applications list page when no applications could be loaded.'
                        />
                    }
                />
            }
            footer={footerProps ? <BackstageListFooter {...footerProps}/> : null}
            onSearchChange={onSearchChange}
            {...addProps}
        >
            {rows}
        </BackstageList>
    );
}
