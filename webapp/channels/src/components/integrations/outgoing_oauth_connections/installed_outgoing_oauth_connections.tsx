// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import type {OutgoingOAuthConnection} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';

import {deleteOutgoingOAuthConnection} from 'mattermost-redux/actions/integrations';
import {Permissions} from 'mattermost-redux/constants';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getOutgoingOAuthConnections} from 'mattermost-redux/selectors/entities/integrations';
import {haveITeamPermission} from 'mattermost-redux/selectors/entities/roles';

import {loadOutgoingOAuthConnectionsAndProfiles} from 'actions/integration_actions';

import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import BackstageLoadErrorBanner from 'components/backstage/components/backstage_load_error_banner';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import OutgoingOauthConnectionsSvg from 'components/common/svg_images_components/outgoing_oauth_connections_svg';
import ExternalLink from 'components/external_link';

import {DeveloperLinks} from 'utils/constants';

import type {GlobalState} from 'types/store';

import InstalledOutgoingOAuthConnection, {matchesFilter} from './installed_outgoing_oauth_connection';

// The server rejects a larger limit for this endpoint.
const OUTGOING_OAUTH_CONNECTIONS_PAGE_SIZE = 100;

type Props = {
    team: Team;
};

const InstalledOutgoingOAuthConnections = (props: Props) => {
    const canManageOutgoingOAuthConnections = useSelector((state: GlobalState) => haveITeamPermission(state, props.team.id, Permissions.MANAGE_OUTGOING_OAUTH_CONNECTIONS));
    const enableOutgoingOAuthConnections = (useSelector(getConfig).EnableOutgoingOAuthConnections === 'true');
    const connections = useSelector(getOutgoingOAuthConnections);

    const dispatch = useDispatch();
    const intl = useIntl();

    const teamId = props.team.id;
    const fetchPage = useCallback(
        (_page: number, perPage: number, previousPage: OutgoingOAuthConnection[]) => dispatch(loadOutgoingOAuthConnectionsAndProfiles(teamId, previousPage[previousPage.length - 1]?.id ?? '', perPage)),
        [dispatch, teamId],
    );

    const sortedConnections = useMemo(() => {
        const unnamed = intl.formatMessage({id: 'installed_integrations.unnamed_outgoing_oauth_connection', defaultMessage: 'Unnamed Outgoing OAuth Connection'});
        return Object.values(connections).
            map((connection) => ({connection, name: connection.name || unnamed})).
            sort((a, b) => a.name.localeCompare(b.name)).
            map(({connection}) => connection);
    }, [connections, intl]);

    const {loading, loadError, onSearchChange, pageItems, footerProps} = useBackstageListPaging({
        fetchPage,
        serverPageSize: OUTGOING_OAUTH_CONNECTIONS_PAGE_SIZE,
        items: sortedConnections,
        matches: matchesFilter,
        enabled: canManageOutgoingOAuthConnections,
    });

    const deleteOutgoingOAuthConnectionLocal = useCallback((connection: OutgoingOAuthConnection): void => {
        if (connection && connection.id) {
            dispatch(deleteOutgoingOAuthConnection(connection.id));
        }
    }, [dispatch]);

    const rows = pageItems.map((connection) => (
        <InstalledOutgoingOAuthConnection
            key={connection.id}
            outgoingOAuthConnection={connection}
            onDelete={deleteOutgoingOAuthConnectionLocal}
            team={props.team}
            creatorName=''
        />
    ));

    const integrationsEnabled = enableOutgoingOAuthConnections && canManageOutgoingOAuthConnections;
    let childProps;
    if (integrationsEnabled) {
        childProps = {
            addLink: '/' + props.team.name + '/integrations/outgoing-oauth2-connections/add',
            addText: intl.formatMessage({id: 'installed_outgoing_oauth_connections.add', defaultMessage: 'Add Outgoing OAuth Connection'}),
            addButtonId: 'addOutgoingOauthConnection',
        };
    }

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='installed_outgoing_oauth_connections.header'
                    defaultMessage='Outgoing OAuth Connections'
                />
            }
            helpText={
                <FormattedMessage
                    id='installed_outgoing_oauth_connections.help'
                    defaultMessage='Create {outgoingOauthConnections} to securely integrate bots and third-party apps with Mattermost.'
                    values={{
                        outgoingOauthConnections: (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_OAUTH2}
                                location='installed_outgoing_oauth_connections'
                            >
                                <FormattedMessage
                                    id='installed_outgoing_oauth_connections.help.outgoingOauthConnections'
                                    defaultMessage='Outgoing OAuth Connections'
                                />
                            </ExternalLink>
                        ),
                    }}
                />
            }
            emptyIllustration={<OutgoingOauthConnectionsSvg/>}
            emptyText={
                <FormattedMessage
                    id='installed_outgoing_oauth_connections.empty'
                    defaultMessage='No Outgoing OAuth Connections found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='installed_outgoing_oauth_connections.emptySearch'
                    // eslint-disable-next-line formatjs/enforce-placeholders -- searchTerm provided by BackstageList
                    defaultMessage='No Outgoing OAuth Connections match {searchTerm}'
                />
            }
            searchPlaceholder={intl.formatMessage({id: 'installed_outgoing_oauth_connections.search', defaultMessage: 'Search Outgoing OAuth Connections'})}
            loading={loading}
            loadFailed={loadError === 'full'}
            error={
                <BackstageLoadErrorBanner
                    loadError={loadError}
                    partialMessage={
                        <FormattedMessage
                            id='installed_outgoing_oauth_connections.load_error.partial'
                            defaultMessage='Some outgoing OAuth connections could not be loaded, so this list may be incomplete. Refresh the page to try again.'
                            description='Warning banner on the Outgoing OAuth Connections list page when some, but not all, connections failed to load.'
                        />
                    }
                    fullMessage={
                        <FormattedMessage
                            id='installed_outgoing_oauth_connections.load_error.full'
                            defaultMessage='Outgoing OAuth connections could not be loaded. Refresh the page to try again.'
                            description='Error banner on the Outgoing OAuth Connections list page when no connections could be loaded.'
                        />
                    }
                />
            }
            footer={footerProps ? <BackstageListFooter {...footerProps}/> : null}
            onSearchChange={onSearchChange}
            {...childProps}
        >
            {rows}
        </BackstageList>
    );
};

export default InstalledOutgoingOAuthConnections;
