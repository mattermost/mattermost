// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages, type MessageDescriptor} from 'react-intl';

import type {PluginV2Permission, PluginV2RiskTier} from '@mattermost/types/plugins';

export const PRIVILEGED_TIER: PluginV2RiskTier = 'privileged';

type PermissionMessages = {
    name: MessageDescriptor;
    description: MessageDescriptor;
};

export const permissionMessages: Record<string, PermissionMessages> = {
    'database_access:all_tables': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.all_tables.name', defaultMessage: 'Full control of the server'},
        description: {id: 'admin.plugin_approvals.permission.all_tables.description', defaultMessage: 'Reads and changes every table in the Mattermost database. The plugin can read all messages and can make anyone a system admin.'},
    }),
    legacy_full: defineMessages({
        name: {id: 'admin.plugin_approvals.permission.legacy_full.name', defaultMessage: 'Read all settings and secrets'},
        description: {id: 'admin.plugin_approvals.permission.legacy_full.description', defaultMessage: 'Gets the whole Mattermost configuration, including the database address and password, the S3 keys and all other secrets. As a v1 plugin, it can also use the complete plugin API.'},
    }),
    core_metrics: defineMessages({
        name: {id: 'admin.plugin_approvals.permission.core_metrics.name', defaultMessage: 'Read server metrics'},
        description: {id: 'admin.plugin_approvals.permission.core_metrics.description', defaultMessage: 'Reads Mattermost\'s performance metrics. The same address also serves memory dumps, which can contain passwords, keys and messages.'},
    }),
    'egress_hosts:any': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.egress_hosts_any.name', defaultMessage: 'Connect to any public server'},
        description: {id: 'admin.plugin_approvals.permission.egress_hosts_any.description', defaultMessage: 'Connects to any server on the internet and can send it data.'},
    }),
    egress_hosts: defineMessages({
        name: {id: 'admin.plugin_approvals.permission.egress_hosts.name', defaultMessage: 'Connect to other servers'},
        description: {id: 'admin.plugin_approvals.permission.egress_hosts.description', defaultMessage: 'Connects to these servers on the internet and can send them data: {values}.'},
    }),
    fail_closed: defineMessages({
        name: {id: 'admin.plugin_approvals.permission.fail_closed.name', defaultMessage: 'Block actions when it\'s down'},
        description: {id: 'admin.plugin_approvals.permission.fail_closed.description', defaultMessage: 'Actions it checks are blocked while the plugin isn\'t running.'},
    }),
    'hook:UserWillLogIn': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.hook_user_will_log_in.name', defaultMessage: 'Check every login'},
        description: {id: 'admin.plugin_approvals.permission.hook_user_will_log_in.description', defaultMessage: 'Sees each user who logs in and can stop them. It can lock everyone out, including system admins.'},
    }),
    'hook:OnSAMLLogin': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.hook_on_saml_login.name', defaultMessage: 'Check SAML logins'},
        description: {id: 'admin.plugin_approvals.permission.hook_on_saml_login.description', defaultMessage: 'Sees what the SAML identity provider sends about each user who logs in, and can stop the login.'},
    }),
    'hook:ConfigurationWillBeSaved': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.hook_configuration_will_be_saved.name', defaultMessage: 'Check server settings'},
        description: {id: 'admin.plugin_approvals.permission.hook_configuration_will_be_saved.description', defaultMessage: 'Sees all server settings before they are saved, including passwords and keys. It can change them or stop the save.'},
    }),
    'hook:FileWillBeUploaded': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.hook_file_will_be_uploaded.name', defaultMessage: 'Check every upload'},
        description: {id: 'admin.plugin_approvals.permission.hook_file_will_be_uploaded.description', defaultMessage: 'Sees each file that someone uploads, including in private channels and direct messages. It can change the file or stop the upload.'},
    }),
    'files:read_all_bypass_membership': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.files_read_all.name', defaultMessage: 'Read every file'},
        description: {id: 'admin.plugin_approvals.permission.files_read_all.description', defaultMessage: 'Opens any file on the server, including files in private channels and direct messages.'},
    }),
    'files:write_prefix:other': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.files_write_other.name', defaultMessage: 'Write to other file folders'},
        description: {id: 'admin.plugin_approvals.permission.files_write_other.description', defaultMessage: 'Writes to these folders in Mattermost\'s file storage: {values}. This can overwrite files the plugin doesn\'t own.'},
    }),
    'files:write_prefix': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.files_write_own.name', defaultMessage: 'Write to its file folder'},
        description: {id: 'admin.plugin_approvals.permission.files_write_own.description', defaultMessage: 'Writes to its own folder in Mattermost\'s file storage: {values}.'},
    }),
    'posts:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.posts_read.name', defaultMessage: 'Read all messages'},
        description: {id: 'admin.plugin_approvals.permission.posts_read.description', defaultMessage: 'Reads messages in every channel, including private channels and direct messages.'},
    }),
    'posts:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.posts_write.name', defaultMessage: 'Post and edit messages'},
        description: {id: 'admin.plugin_approvals.permission.posts_write.description', defaultMessage: 'Posts and edits messages in any channel or direct message, as its own bots or as the person who is using it. Can also change messages while people send them.'},
    }),
    'posts:delete': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.posts_delete.name', defaultMessage: 'Delete any message'},
        description: {id: 'admin.plugin_approvals.permission.posts_delete.description', defaultMessage: 'Deletes messages in any channel or direct message.'},
    }),
    'users:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.users_write.name', defaultMessage: 'Edit user profiles'},
        description: {id: 'admin.plugin_approvals.permission.users_write.description', defaultMessage: 'Changes any user\'s name, language and other profile details. Changes the username and email address only for its own bots and for the person who is using it.'},
    }),
    'hooks:filter': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.hooks_filter.name', defaultMessage: 'Choose the channels it controls'},
        description: {id: 'admin.plugin_approvals.permission.hooks_filter.description', defaultMessage: 'Picks the channels where it can check or block actions. If the plugin stops, actions in those channels can be blocked.'},
    }),
    'commands:register_dynamic': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.commands_register_dynamic.name', defaultMessage: 'Add any slash command'},
        description: {id: 'admin.plugin_approvals.permission.commands_register_dynamic.description', defaultMessage: 'Adds slash commands that aren\'t listed here.'},
    }),
    'audit:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.audit_write.name', defaultMessage: 'Write audit records'},
        description: {id: 'admin.plugin_approvals.permission.audit_write.description', defaultMessage: 'Adds entries to the audit log under the plugin\'s name.'},
    }),
    'audit:delivery': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.audit_delivery.name', defaultMessage: 'Record message delivery'},
        description: {id: 'admin.plugin_approvals.permission.audit_delivery.description', defaultMessage: 'Records in the audit log that it received a message.'},
    }),
    'bots:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.bots_write.name', defaultMessage: 'Use bots'},
        description: {id: 'admin.plugin_approvals.permission.bots_write.description', defaultMessage: 'Creates and updates its own bots.'},
    }),
    'cache:own': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.cache_own.name', defaultMessage: 'Use its own cache'},
        description: {id: 'admin.plugin_approvals.permission.cache_own.description', defaultMessage: 'Stores temporary data of its own.'},
    }),
    'channels:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.channels_read.name', defaultMessage: 'Read channels'},
        description: {id: 'admin.plugin_approvals.permission.channels_read.description', defaultMessage: 'Reads the name, type and members of any channel, including private channels.'},
    }),
    'channels:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.channels_write.name', defaultMessage: 'Open direct messages'},
        description: {id: 'admin.plugin_approvals.permission.channels_write.description', defaultMessage: 'Opens a direct message channel between two users.'},
    }),
    'cluster:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.cluster_read.name', defaultMessage: 'List servers'},
        description: {id: 'admin.plugin_approvals.permission.cluster_read.description', defaultMessage: 'Reads the IDs of the servers in the cluster.'},
    }),
    'cluster:broadcast': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.cluster_broadcast.name', defaultMessage: 'Message its own copies'},
        description: {id: 'admin.plugin_approvals.permission.cluster_broadcast.description', defaultMessage: 'Sends messages between its own running copies.'},
    }),
    'commands:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.commands_write.name', defaultMessage: 'Add slash commands'},
        description: {id: 'admin.plugin_approvals.permission.commands_write.description', defaultMessage: 'Adds these slash commands: {values}.'},
    }),
    'config:own': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.config_own.name', defaultMessage: 'Manage its own settings'},
        description: {id: 'admin.plugin_approvals.permission.config_own.description', defaultMessage: 'Reads and changes its own settings.'},
    }),
    'config:site': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.config_site.name', defaultMessage: 'Read server details'},
        description: {id: 'admin.plugin_approvals.permission.config_site.description', defaultMessage: 'Reads the site URL, file limits, license type and server version.'},
    }),
    'dialogs:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.dialogs_write.name', defaultMessage: 'Open dialogs'},
        description: {id: 'admin.plugin_approvals.permission.dialogs_write.description', defaultMessage: 'Opens a dialog for a user.'},
    }),
    'files:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.files_read.name', defaultMessage: 'Read files for a user'},
        description: {id: 'admin.plugin_approvals.permission.files_read.description', defaultMessage: 'Reads details of any file, and opens a file only when the user it acts for can.'},
    }),
    'files:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.files_write.name', defaultMessage: 'Upload files'},
        description: {id: 'admin.plugin_approvals.permission.files_write.description', defaultMessage: 'Uploads files to any channel.'},
    }),
    'leases:own': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.leases_own.name', defaultMessage: 'Coordinate its own copies'},
        description: {id: 'admin.plugin_approvals.permission.leases_own.description', defaultMessage: 'Makes sure only one of its copies does a job at a time.'},
    }),
    'permissions:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.permissions_read.name', defaultMessage: 'Check permissions'},
        description: {id: 'admin.plugin_approvals.permission.permissions_read.description', defaultMessage: 'Asks whether a user is allowed to do something.'},
    }),
    'plugins:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.plugins_read.name', defaultMessage: 'Read plugin status'},
        description: {id: 'admin.plugin_approvals.permission.plugins_read.description', defaultMessage: 'Reads whether a plugin is running.'},
    }),
    'plugins:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.plugins_write.name', defaultMessage: 'Turn itself off'},
        description: {id: 'admin.plugin_approvals.permission.plugins_write.description', defaultMessage: 'Disables itself. It can\'t change other plugins.'},
    }),
    'properties:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.properties_read.name', defaultMessage: 'Read properties'},
        description: {id: 'admin.plugin_approvals.permission.properties_read.description', defaultMessage: 'Reads property fields and values it has access to.'},
    }),
    'properties:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.properties_write.name', defaultMessage: 'Edit properties'},
        description: {id: 'admin.plugin_approvals.permission.properties_write.description', defaultMessage: 'Changes property fields and values it has access to.'},
    }),
    'reactions:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.reactions_read.name', defaultMessage: 'Read reactions'},
        description: {id: 'admin.plugin_approvals.permission.reactions_read.description', defaultMessage: 'Reads reactions on any message.'},
    }),
    'reactions:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.reactions_write.name', defaultMessage: 'Add reactions'},
        description: {id: 'admin.plugin_approvals.permission.reactions_write.description', defaultMessage: 'Adds reactions to any message.'},
    }),
    'teams:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.teams_read.name', defaultMessage: 'Read teams'},
        description: {id: 'admin.plugin_approvals.permission.teams_read.description', defaultMessage: 'Reads teams and which users belong to them.'},
    }),
    'users:read': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.users_read.name', defaultMessage: 'Read user profiles'},
        description: {id: 'admin.plugin_approvals.permission.users_read.description', defaultMessage: 'Reads any user\'s profile, email address and roles.'},
    }),
    'websocket:write': defineMessages({
        name: {id: 'admin.plugin_approvals.permission.websocket_write.name', defaultMessage: 'Update open apps'},
        description: {id: 'admin.plugin_approvals.permission.websocket_write.description', defaultMessage: 'Sends its own live updates to users\' Mattermost apps.'},
    }),
};

const noAnswerMessages: Record<string, MessageDescriptor> = defineMessages({
    'hook:OnSAMLLogin:fail_closed': {id: 'admin.plugin_approvals.no_answer.saml_login.fail_closed', defaultMessage: 'If the plugin doesn\'t respond, nobody can log in with SAML.'},
    'hook:OnSAMLLogin:fail_open': {id: 'admin.plugin_approvals.no_answer.saml_login.fail_open', defaultMessage: 'If the plugin doesn\'t respond, users log in without this check.'},
    'hook:ConfigurationWillBeSaved:fail_closed': {id: 'admin.plugin_approvals.no_answer.settings.fail_closed', defaultMessage: 'If the plugin doesn\'t respond, server settings can\'t be saved.'},
    'hook:ConfigurationWillBeSaved:fail_open': {id: 'admin.plugin_approvals.no_answer.settings.fail_open', defaultMessage: 'If the plugin doesn\'t respond, server settings are saved without this check.'},
});

// getNoAnswerMessage says what happens when a plugin that checks logins or settings is down.
export function getNoAnswerMessage(permission: PluginV2Permission): MessageDescriptor | undefined {
    return noAnswerMessages[`${permission.key}:${permission.values?.[0]}`];
}

export function getPermissionMessages(permission: PluginV2Permission): PermissionMessages | undefined {
    switch (permission.key) {
    case 'database_access':
        return permissionMessages[`database_access:${permission.values?.[0]}`];
    case 'egress_hosts':
        return permissionMessages[permission.values?.includes('*') ? 'egress_hosts:any' : 'egress_hosts'];
    case 'files:write_prefix':
        return permissionMessages[permission.tier === PRIVILEGED_TIER ? 'files:write_prefix:other' : 'files:write_prefix'];
    default:
        return permissionMessages[permission.key];
    }
}

export function givesFullControl(permissions: PluginV2Permission[]) {
    return permissions.some((p) => p.change !== 'removed' && p.key === 'database_access' && p.values?.includes('all_tables'));
}

// isV1Plugin reports whether a v1 plugin asks to run outside of the server.
export function isV1Plugin(permissions: PluginV2Permission[]) {
    return permissions.some((p) => p.change !== 'removed' && p.key === 'legacy_full');
}
