// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4, ClientError} from '@mattermost/client';
import type {Channel, ChannelType} from '@mattermost/types/channels';
import type {AdminConfig, ClientLicense} from '@mattermost/types/config';
import type {GroupSyncable} from '@mattermost/types/groups';
import type {Post} from '@mattermost/types/posts';
import type {UserProfile} from '@mattermost/types/users';
import type {PartialExcept} from '@mattermost/types/utilities';

import {createRandomChannel} from './channel';
import {guardConfigPatch} from './patch_config';
import type {ConfigPatch, RestoreConfig} from './patch_config';
import {createNewUserProfile} from './user';

import {getFileFromAsset} from '@/file';

/**
 * Client4 extended with Playwright test-setup helpers.
 * Prefer not adding general Mattermost API wrappers here — keep those on Client4 —
 * except for test-only compatibility shims needed against older server images.
 */
export class PlaywrightClient4 extends Client4 {
    // Captures Client4.patchConfig; must stay above the override.
    private readonly patchConfigRequest = (this as Client4).patchConfig;

    /** Client4.patchConfig that warns on lockout-capable settings and returns `restore` with the config. */
    patchConfig = async (patch: ConfigPatch): Promise<AdminConfig & {restore: RestoreConfig}> => {
        const restore = guardConfigPatch(this, patch);
        const config = await this.patchConfigRequest(patch);
        return Object.defineProperty(config, 'restore', {value: restore, enumerable: false}) as AdminConfig & {
            restore: RestoreConfig;
        };
    };

    /**
     * Same as Client4.getClientLicenseOld, but keeps `format=old` for older from-images
     * that still require it. Current servers ignore the parameter.
     */
    getClientLicenseOld = () => {
        return this.doFetch<ClientLicense>(`${this.getBaseRoute()}/license/client?format=old`, {method: 'get'});
    };

    /**
     * Sends a JSON request to an endpoint the client has no method for, or whose response Client4.doFetch cannot
     * parse (an empty 200 body with a JSON content type). Throws a ClientError unless the server answered 2xx; resolves to the
     * parsed body, or undefined when it is empty.
     */
    private sendJson = async <T = undefined>(url: string, method: 'get' | 'post' | 'delete', body?: unknown) => {
        const response = await fetch(url, this.getOptions({method, body: body && JSON.stringify(body)}));
        const text = await response.text();
        if (!response.ok) {
            // The same error Client4.doFetch throws, so callers read status_code and server_error_id from it
            let error: {id?: string; message?: string; detailed_error?: string} = {};
            try {
                error = JSON.parse(text);
            } catch {
                // Not an AppError body; keep the raw text as the message
            }
            throw new ClientError(this.getUrl(), {
                message: error.message ?? text,
                url,
                server_error_id: error.id,
                status_code: response.status,
                detailed_error: error.detailed_error,
            });
        }
        return (text ? JSON.parse(text) : undefined) as T;
    };

    private accessControlPolicyRequest = async (
        policyId: string,
        action: 'assign' | 'unassign',
        method: 'post' | 'delete',
        body: Record<string, unknown>,
    ) => {
        await this.sendJson(`${this.getBaseRoute()}/access_control_policies/${policyId}/${action}`, method, body);
        return {status: 'OK'} as const;
    };

    /** Client4.assignChannelsToAccessControlPolicy that tolerates the empty response body. */
    assignChannelsToAccessControlPolicy = (policyId: string, channelIds: string[], teamId?: string) =>
        this.accessControlPolicyRequest(policyId, 'assign', 'post', {
            channel_ids: channelIds,
            ...(teamId && {team_id: teamId}),
        });

    /** Client4.unassignChannelsFromAccessControlPolicy that tolerates the empty response body. */
    unassignChannelsFromAccessControlPolicy = (policyId: string, channelIds: string[], teamId?: string) =>
        this.accessControlPolicyRequest(policyId, 'unassign', 'delete', {
            channel_ids: channelIds,
            ...(teamId && {team_id: teamId}),
        });

    /** Client4.assignTeamsToAccessControlPolicy that tolerates the empty response body. */
    assignTeamsToAccessControlPolicy = (policyId: string, teamIds: string[]) =>
        this.accessControlPolicyRequest(policyId, 'assign', 'post', {team_ids: teamIds});

    /** Client4.unassignTeamsFromAccessControlPolicy that tolerates the empty response body. */
    unassignTeamsFromAccessControlPolicy = (policyId: string, teamIds: string[]) =>
        this.accessControlPolicyRequest(policyId, 'unassign', 'delete', {team_ids: teamIds});

    /**
     * GET /groups/{groupId}/teams/{id} or /channels/{id}. Unlike Client4.getGroupSyncables, which lists only the
     * syncables still linked, this also returns a soft-deleted one (`delete_at` set).
     */
    getGroupSyncable = (groupId: string, syncableId: string, syncableType: 'team' | 'channel') =>
        this.sendJson<GroupSyncable>(`${this.getGroupRoute(groupId)}/${syncableType}s/${syncableId}`, 'get');

    /** Permanently deletes a post (DELETE /posts/{id}?permanent=true); needs ServiceSettings.EnableAPIPostDeletion. */
    permanentDeletePost = async (postId: string) => {
        await this.sendJson(`${this.getPostRoute(postId)}?permanent=true`, 'delete');
    };

    /** Permanently deletes a user (DELETE /users/{id}?permanent=true); needs ServiceSettings.EnableAPIUserDeletion. */
    permanentDeleteUser = async (userId: string) => {
        await this.sendJson(`${this.getUserRoute(userId)}?permanent=true`, 'delete');
    };

    /** Adds options to a select property field (POST .../options), which Client4 has no method for. */
    addPropertyFieldOptions = async (
        groupName: string,
        objectType: string,
        fieldId: string,
        options: Array<{name: string}>,
    ) => {
        await this.sendJson(this.getPropertyFieldOptionsRoute(groupName, objectType, fieldId), 'post', options);
    };

    /** POST /users/trigger-notify-admin-posts (admin only). Returns the HTTP status instead of throwing. */
    triggerNotifyAdminPosts = async (trialNotification: boolean) => {
        const response = await fetch(
            `${this.getUsersRoute()}/trigger-notify-admin-posts`,
            this.getOptions({method: 'post', body: JSON.stringify({trial_notification: trialNotification})}),
        );
        return response.status;
    };

    /** Marks a user's email verified (admin only). */
    verifyUserEmailById = (userId: string) => {
        return this.doFetch<UserProfile>(`${this.getUserRoute(userId)}/email/verify/member`, {method: 'post'});
    };

    private createChannelOfType(
        teamId: string,
        displayName: string,
        type: ChannelType,
        name?: string,
    ): Promise<Channel> {
        return this.createChannel(
            createRandomChannel({
                teamId,
                name: name ?? displayName.toLowerCase().replace(/[^a-z0-9]+/g, '-'),
                displayName,
                type,
                unique: true,
            }),
        );
    }

    async createPublicChannel(teamId: string, displayName = 'Public', name?: string): Promise<Channel> {
        return this.createChannelOfType(teamId, displayName, 'O', name);
    }

    async createPrivateChannel(teamId: string, displayName = 'Private', name?: string): Promise<Channel> {
        return this.createChannelOfType(teamId, displayName, 'P', name);
    }

    async createUsers(teamId: string, count: number, prefix = 'user'): Promise<UserProfile[]> {
        const users: UserProfile[] = [];
        for (let i = 0; i < count; i++) {
            const user = await createNewUserProfile(this, {prefix});
            await this.addToTeam(teamId, user.id);
            users.push(user);
        }
        return users;
    }

    /**
     * Creates a post with a default message and any number of files from the assets folder.
     */
    async createTestPost(override: PartialExcept<Post, 'channel_id'>, files: string[] = []) {
        const post = {
            message: 'test post',
            ...override,
        };

        if (!post.file_ids) {
            post.file_ids = await Promise.all(
                files.map((filename) => {
                    return new Promise<string>((resolve) => {
                        const formData = new FormData();
                        formData.set('channel_id', post.channel_id);
                        formData.set('files', getFileFromAsset(filename), filename);

                        this.uploadFile(formData).then((data) => {
                            resolve(data.file_infos[0].id);
                        });
                    });
                }),
            );
        }

        return this.createPost(post);
    }
}
