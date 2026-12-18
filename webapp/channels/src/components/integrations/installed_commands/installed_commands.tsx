// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import SlashCommandsSvg from '@mattermost/compass-ui/illustrations/slash-commands';
import type {Command} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {RelationOneToOne} from '@mattermost/types/utilities';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BackstageList, {BackstageListFooter} from 'components/backstage/components/backstage_list';
import BackstageLoadErrorBanner from 'components/backstage/components/backstage_load_error_banner';
import useBackstageListPaging from 'components/backstage/useBackstageListPaging';
import type {LoadError} from 'components/backstage/useBackstageListPaging';
import ExternalLink from 'components/external_link';

import {DeveloperLinks} from 'utils/constants';

import InstalledCommand, {matchesFilter} from '../installed_command';

type Props = {
    team: Team;
    user: UserProfile;
    users: RelationOneToOne<UserProfile, UserProfile>;

    // The current team's custom slash commands, loaded by the parent page
    commands: Command[];
    loading: boolean;
    loadError: LoadError;

    // Set to allow changes to installed slash commands
    canManageOthersSlashCommands: boolean;
    actions: {

        // The function to call when Regenerate Token link is clicked
        regenCommandToken: (id: string) => Promise<ActionResult>;

        // The function to call when Delete link is clicked
        deleteCommand: (id: string) => Promise<ActionResult>;
    };
};

export default function InstalledCommands({
    team,
    user,
    users,
    commands,
    loading,
    loadError,
    canManageOthersSlashCommands,
    actions,
}: Props) {
    const {formatMessage} = useIntl();
    const {regenCommandToken, deleteCommand} = actions;

    const sortedCommands = useMemo(() => {
        const unnamedCommand = formatMessage({id: 'installed_commands.unnamed_command', defaultMessage: 'Unnamed Slash Command'});
        return commands.
            map((command) => ({command, name: command.display_name || unnamedCommand})).
            sort((a, b) => a.name.localeCompare(b.name)).
            map(({command}) => command);
    }, [commands, formatMessage]);

    const {onSearchChange, pageItems, footerProps} = useBackstageListPaging({
        items: sortedCommands,
        matches: matchesFilter,
    });

    const handleRegenToken = useCallback((command: Command) => {
        regenCommandToken(command.id);
    }, [regenCommandToken]);

    const handleDelete = useCallback((command: Command) => {
        deleteCommand(command.id);
    }, [deleteCommand]);

    const rows = pageItems.map((command) => (
        <InstalledCommand
            key={command.id}
            team={team}
            command={command}
            onRegenToken={handleRegenToken}
            onDelete={handleDelete}
            creator={users[command.creator_id] || {}}
            canChange={canManageOthersSlashCommands || user.id === command.creator_id}
        />
    ));

    return (
        <BackstageList
            header={
                <FormattedMessage
                    id='installed_commands.header'
                    defaultMessage='Slash Commands'
                />
            }
            addText={
                <FormattedMessage
                    id='installed_commands.add'
                    defaultMessage='Add Slash Command'
                />
            }
            addLink={'/' + team.name + '/integrations/commands/add'}
            addButtonId='addSlashCommand'
            emptyIllustration={<SlashCommandsSvg/>}
            emptyText={
                <FormattedMessage
                    id='installed_commands.empty'
                    defaultMessage='No commands found'
                />
            }
            emptyTextSearch={
                <FormattedMessage
                    id='installed_commands.search.empty'
                    // eslint-disable-next-line formatjs/enforce-placeholders -- searchTerm provided by BackstageList
                    defaultMessage='No slash commands match <b>{searchTerm}</b>'
                    values={{
                        b: (chunks) => <b>{chunks}</b>,
                    }}
                />
            }
            helpText={
                <FormattedMessage
                    id='installed_commands.help'
                    defaultMessage='Use slash commands to connect external tools to Mattermost. {buildYourOwn} or visit the {appDirectory} to find self-hosted, third-party apps and integrations.'
                    values={{
                        buildYourOwn: (
                            <ExternalLink
                                href={DeveloperLinks.SETUP_CUSTOM_SLASH_COMMANDS}
                                location='installed_commands'
                            >
                                <FormattedMessage
                                    id='installed_commands.help.buildYourOwn'
                                    defaultMessage='Build Your Own'
                                />
                            </ExternalLink>
                        ),
                        appDirectory: (
                            <ExternalLink
                                href='https://mattermost.com/marketplace'
                                location='installed_commands'
                            >
                                <FormattedMessage
                                    id='installed_commands.help.appDirectory'
                                    defaultMessage='App Directory'
                                />
                            </ExternalLink>
                        ),
                    }}
                />
            }
            searchPlaceholder={formatMessage({id: 'installed_commands.search', defaultMessage: 'Search Slash Commands'})}
            loading={loading}
            loadFailed={loadError === 'full'}
            error={
                <BackstageLoadErrorBanner
                    loadError={loadError}
                    partialMessage={null}
                    fullMessage={
                        <FormattedMessage
                            id='installed_commands.load_error.full'
                            defaultMessage='Slash commands could not be loaded. Refresh the page to try again.'
                            description='Error banner on the Slash Commands list page when no commands could be loaded.'
                        />
                    }
                />
            }
            footer={footerProps ? <BackstageListFooter {...footerProps}/> : null}
            onSearchChange={onSearchChange}
        >
            {rows}
        </BackstageList>
    );
}
