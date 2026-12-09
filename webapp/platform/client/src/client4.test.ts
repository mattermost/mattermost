// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import Client4, {ClientError, HEADER_X_VERSION_ID} from './client4';
import {buildQueryString} from './helpers';

describe('Client4', () => {
    beforeAll(() => {
        if (!nock.isActive()) {
            nock.activate();
        }
    });

    afterAll(() => {
        nock.restore();
    });

    describe('property field routes', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        test('getPropertyFieldsRoute should build correct URL', () => {
            expect(client.getPropertyFieldsRoute('my_group', 'user')).toBe(
                'http://mattermost.example.com/api/v4/properties/groups/my_group/user/fields',
            );
        });

        test('getPropertyFieldRoute should build correct URL', () => {
            expect(client.getPropertyFieldRoute('my_group', 'user', 'field123')).toBe(
                'http://mattermost.example.com/api/v4/properties/groups/my_group/user/fields/field123',
            );
        });

        test('getPropertyFields should send GET with correct query params', async () => {
            const fields = [{id: 'f1', name: 'test'}];
            nock(client.getBaseRoute()).
                get('/properties/groups/grp/user/fields').
                query({target_type: 'system', per_page: '10', cursor_id: 'abc', cursor_create_at: '999'}).
                reply(200, fields);

            const result = await client.getPropertyFields('grp', 'user', {targetType: 'system',
                perPage: 10,
                cursorId: 'abc',
                cursorCreateAt: 999});

            expect(result).toEqual(fields);
        });

        test('getPropertyFields should include target_id when provided', async () => {
            nock(client.getBaseRoute()).
                get('/properties/groups/grp/user/fields').
                query({target_type: 'channel', target_id: 'ch1'}).
                reply(200, []);

            const result = await client.getPropertyFields('grp', 'user', {targetType: 'channel', targetId: 'ch1'});
            expect(result).toEqual([]);
        });

        test('getPropertyFields should send minimal params when no options', async () => {
            nock(client.getBaseRoute()).
                get('/properties/groups/grp/user/fields').
                query({target_type: 'system'}).
                reply(200, []);

            const result = await client.getPropertyFields('grp', 'user', {targetType: 'system'});
            expect(result).toEqual([]);
        });

        test('searchGlobalAttributes should POST the search body to the access_control listing route', async () => {
            const search = {term: 'clear', source: 'ldap' as const, resource_type: 'channel' as const};
            const listing = {rows: []};
            nock(client.getBaseRoute()).
                post('/properties/groups/access_control/attributes/search', search).
                reply(200, listing);

            const result = await client.searchGlobalAttributes(search);
            expect(result).toEqual(listing);
        });

        test('getPropertyFieldOptionsRoute should build correct URL', () => {
            expect(client.getPropertyFieldOptionsRoute('access_control', 'user', 'field123')).toBe(
                'http://mattermost.example.com/api/v4/properties/groups/access_control/user/fields/field123/options',
            );
        });

        test('getPropertyFieldOptions should send per_page and both cursor halves', async () => {
            const options = [{id: 'opt-10', name: 'Program', parents: [], create_at: 1010}];
            const page = {options, has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200', cursor_id: 'opt-9', cursor_create_at: '1009'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123', {
                perPage: 200,
                cursorId: 'opt-9',
                cursorCreateAt: 1009,
            });

            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should default per_page to 200 when called with no options argument', async () => {
            const page = {options: [], has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123');
            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should send per_page and omit both cursor keys on the first request', async () => {
            const page = {options: [], has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123', {perPage: 200});
            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should honour an explicit perPage', async () => {
            const page = {options: [], has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '25'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123', {perPage: 25});
            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should omit cursor_create_at when it is 0', async () => {
            const page = {options: [], has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200', cursor_id: 'opt-9'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123', {
                cursorId: 'opt-9',
                cursorCreateAt: 0,
            });

            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should omit cursor_id when it is empty', async () => {
            const page = {options: [], has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200', cursor_create_at: '1009'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123', {
                cursorId: '',
                cursorCreateAt: 1009,
            });

            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should return options carrying read_only and create_at', async () => {
            const options = [{id: 'o1', name: 'F-18 Program', parents: [], read_only: true, create_at: 1700000000000}];
            const page = {options, has_more: false};
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123');
            expect(result).toEqual(page);
        });

        test('getPropertyFieldOptions should return has_more and both cursor halves', async () => {
            const page = {
                options: [{id: 'opt-10', name: 'Program', parents: [], create_at: 1010}],
                has_more: true,
                next_cursor_create_at: 5000,
                next_cursor_id: 'examined-last',
            };
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(200, page);

            const result = await client.getPropertyFieldOptions('access_control', 'user', 'field123');
            expect(result).toEqual(page);
            expect(result.has_more).toBe(true);
            expect(result.next_cursor_create_at).toBe(5000);
            expect(result.next_cursor_id).toBe('examined-last');
        });

        test('getPropertyFieldOptions should throw ClientError on 403', async () => {
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(403, {
                    id: 'api.property_field.options.no_permission.app_error',
                    message: 'forbidden',
                    status_code: 403,
                }, {'Content-Type': 'application/json'});

            await expect(client.getPropertyFieldOptions('access_control', 'user', 'field123')).rejects.toThrow(ClientError);
        });

        test('getPropertyFieldOptions should throw ClientError on 404', async () => {
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/user/fields/field123/options').
                query({per_page: '200'}).
                reply(404, {
                    message: 'not found',
                    status_code: 404,
                }, {'Content-Type': 'application/json'});

            await expect(client.getPropertyFieldOptions('access_control', 'user', 'field123')).rejects.toThrow(ClientError);
        });

        test('createPropertyField should send POST with field body', async () => {
            const field = {name: 'classification', type: 'select' as const, target_type: 'system'};
            const created = {id: 'new1', ...field};

            nock(client.getBaseRoute()).
                post('/properties/groups/grp/user/fields', (body) => {
                    return body.name === 'classification' && body.type === 'select';
                }).
                reply(201, created);

            const result = await client.createPropertyField('grp', 'user', field);
            expect(result).toEqual(created);
        });

        test('patchPropertyField should send PATCH to field URL', async () => {
            const patch = {attrs: {options: []}};
            const patched = {id: 'f1', name: 'classification', attrs: {options: []}};

            nock(client.getBaseRoute()).
                patch('/properties/groups/grp/user/fields/f1', (body) => {
                    return body.attrs !== undefined;
                }).
                reply(200, patched);

            const result = await client.patchPropertyField('grp', 'user', 'f1', patch);
            expect(result).toEqual(patched);
        });

        test('deletePropertyField should send DELETE to field URL', async () => {
            nock(client.getBaseRoute()).
                delete('/properties/groups/grp/user/fields/f1').
                reply(200, {status: 'OK'});

            const result = await client.deletePropertyField('grp', 'user', 'f1');
            expect(result).toEqual({status: 'OK'});
        });
    });

    describe('access control field autocomplete', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        test('getAccessControlFields sends include_resource_fields when requested', async () => {
            const fields = [{id: 'f1', name: 'classification'}];
            nock(client.getBaseRoute()).
                get('/access_control_policies/cel/autocomplete/fields').
                query({after: '', limit: '100', include_resource_fields: 'true'}).
                reply(200, fields);

            const result = await client.getAccessControlFields('', 100, undefined, undefined, true);
            expect(result).toEqual(fields);
        });

        test('getAccessControlFields omits include_resource_fields by default', async () => {
            nock(client.getBaseRoute()).
                get('/access_control_policies/cel/autocomplete/fields').
                query((q) => q.include_resource_fields === undefined && q.after === '' && q.limit === '100').
                reply(200, []);

            const result = await client.getAccessControlFields('', 100);
            expect(result).toEqual([]);
        });
    });

    describe('content flagging routes', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        test('flagPost should send comment as a plain string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/flag', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.flagPost('post123', 'Spam', 'looks suspicious');

            expect(receivedBody).toEqual({reason: 'Spam', comment: 'looks suspicious'});
        });

        test('flagPost should preserve an empty comment as an empty string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/flag', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.flagPost('post123', 'Spam', '');

            expect(receivedBody).toEqual({reason: 'Spam', comment: ''});
        });

        test('removeFlaggedPost should send comment as a plain string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                put('/content_flagging/post/post123/remove', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.removeFlaggedPost('post123', 'violates policy');

            expect(receivedBody).toEqual({comment: 'violates policy'});
        });

        test('removeFlaggedPost should preserve an empty comment as an empty string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                put('/content_flagging/post/post123/remove', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.removeFlaggedPost('post123', '');

            expect(receivedBody).toEqual({comment: ''});
        });

        test('keepFlaggedPost should send comment as a plain string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                put('/content_flagging/post/post123/keep', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.keepFlaggedPost('post123', 'looks fine');

            expect(receivedBody).toEqual({comment: 'looks fine'});
        });

        test('keepFlaggedPost should preserve an empty comment as an empty string', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                put('/content_flagging/post/post123/keep', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            await client.keepFlaggedPost('post123', '');

            expect(receivedBody).toEqual({comment: ''});
        });

        test('getPostExposureReportUrl should build correct URL', () => {
            expect(client.getPostExposureReportUrl('post123')).toBe(
                'http://mattermost.example.com/api/v4/content_flagging/post/post123/exposure_report',
            );
        });

        test('generatePostExposureReport should return the CSV blob and the filename from Content-Disposition', async () => {
            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/exposure_report').
                reply(200, '#Post ID,post123\nUser ID,Username\nuid1,alice\n', {
                    'Content-Type': 'text/csv; charset=utf-8',
                    'Content-Disposition': 'attachment; filename="post-exposure-post123-1700000000000.csv"',
                });

            const result = await client.generatePostExposureReport('post123');

            expect(result.filename).toEqual('post-exposure-post123-1700000000000.csv');
            expect(typeof result.blob.text).toBe('function');
            expect(await result.blob.text()).toContain('uid1,alice');
        });

        test('generatePostExposureReport should fall back to a generated filename when the header is absent', async () => {
            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/exposure_report').
                reply(200, 'User ID,Username\n', {'Content-Type': 'text/csv; charset=utf-8'});

            const result = await client.generatePostExposureReport('post123');

            expect(result.filename).toMatch(/^post-exposure-post123-\d+\.csv$/);
        });

        test('generatePostExposureReport should surface server errors as ClientError', async () => {
            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/exposure_report').
                reply(400, {
                    id: 'api.data_spillage.error.post_not_in_progress',
                    message: 'The review of this post is already closed.',
                    status_code: 400,
                }, {'Content-Type': 'application/json'});

            await expect(client.generatePostExposureReport('post123')).rejects.toMatchObject({
                server_error_id: 'api.data_spillage.error.post_not_in_progress',
                status_code: 400,
            });
        });
    });

    describe('getSupportPacket', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        test('should request the selected contents and return the zip with its filename', async () => {
            nock(client.getBaseRoute()).
                get('/system/support_packet').
                query((query) => {
                    expect(query).toEqual({basic_server_logs: 'false', plugin_packets: ['com.mattermost.calls', 'com.mattermost.boards']});
                    return true;
                }).
                reply(200, 'zip-bytes', {
                    'Content-Type': 'application/zip',
                    'Content-Disposition': 'attachment; filename="mm_support_packet_2026-11-05T12-00.zip"',
                });

            const result = await client.getSupportPacket({basicServerLogs: false, pluginPackets: ['com.mattermost.calls', 'com.mattermost.boards']});

            expect(result.filename).toEqual('mm_support_packet_2026-11-05T12-00.zip');
            expect(await result.blob.text()).toEqual('zip-bytes');
        });

        test('should fall back to a generated filename when the header is absent', async () => {
            nock(client.getBaseRoute()).
                get('/system/support_packet').
                query({basic_server_logs: 'true'}).
                reply(200, 'zip-bytes', {'Content-Type': 'application/zip'});

            const result = await client.getSupportPacket({basicServerLogs: true});

            expect(result.filename).toMatch(/^mm_support_packet_\d{4}-\d{2}-\d{2}T\d{2}-\d{2}\.zip$/);
        });

        test.each([
            'application/zip; charset=binary',
            'Application/Zip',
            'application/octet-stream',
        ])('should return the zip unchanged when the Content-Type is %s', async (contentType) => {
            const zipBytes = Buffer.from([0x50, 0x4b, 0x03, 0x04, 0xff, 0xfe, 0x00, 0x80]);
            nock(client.getBaseRoute()).
                get('/system/support_packet').
                query(true).
                reply(200, zipBytes, {'Content-Type': contentType});

            const result = await client.getSupportPacket({basicServerLogs: true});

            expect(Buffer.from(await result.blob.arrayBuffer())).toEqual(zipBytes);
        });

        test('should surface server errors as ClientError', async () => {
            nock(client.getBaseRoute()).
                get('/system/support_packet').
                query(true).
                reply(403, {
                    id: 'api.no_license',
                    message: 'License required.',
                    detailed_error: 'no license',
                    status_code: 403,
                }, {'Content-Type': 'application/json'});

            await expect(client.getSupportPacket({basicServerLogs: true})).rejects.toMatchObject({
                message: 'License required.',
                detailed_error: 'no license',
                status_code: 403,
            });
        });
    });

    describe('team access control routes', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        test('assignTeamsToAccessControlPolicy POSTs team_ids to the assign route', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                post('/access_control_policies/pol1/assign', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            const result = await client.assignTeamsToAccessControlPolicy('pol1', ['team1', 'team2']);

            expect(receivedBody).toEqual({team_ids: ['team1', 'team2']});
            expect(result).toEqual({status: 'OK'});
        });

        test('unassignTeamsFromAccessControlPolicy DELETEs team_ids to the unassign route', async () => {
            let receivedBody: any;
            nock(client.getBaseRoute()).
                delete('/access_control_policies/pol1/unassign', (body) => {
                    receivedBody = body;
                    return true;
                }).
                reply(200, {status: 'OK'});

            const result = await client.unassignTeamsFromAccessControlPolicy('pol1', ['team1']);

            expect(receivedBody).toEqual({team_ids: ['team1']});
            expect(result).toEqual({status: 'OK'});
        });

        test('getTeamAccessControlPolicy GETs the per-team policy route', async () => {
            const response = {policy: null, enforced: false};
            nock(client.getBaseRoute()).
                get('/teams/team1/access_control/policy').
                reply(200, response);

            const result = await client.getTeamAccessControlPolicy('team1');
            expect(result).toEqual(response);
        });

        test('getProfilesMatchingTeamPolicy GETs users with not_in_team + abac_match_only', async () => {
            const profiles = [{id: 'u1'}];
            nock(client.getBaseRoute()).
                get('/users').
                query({not_in_team: 'team1', per_page: '60', abac_match_only: 'true'}).
                reply(200, profiles);

            const result = await client.getProfilesMatchingTeamPolicy('team1');
            expect(result).toEqual(profiles);
        });

        test('getProfilesMatchingTeamPolicy includes cursor_id when provided', async () => {
            const profiles: any[] = [];
            nock(client.getBaseRoute()).
                get('/users').
                query({not_in_team: 'team1', per_page: '60', abac_match_only: 'true', cursor_id: 'u9'}).
                reply(200, profiles);

            const result = await client.getProfilesMatchingTeamPolicy('team1', 60, 'u9');
            expect(result).toEqual(profiles);
        });

        test('getTeams sends for_directory=true so admins are filtered on the directory listing', async () => {
            const teams = [{id: 't1'}];
            nock(client.getBaseRoute()).
                get('/teams').
                query({page: '0', per_page: '60', include_total_count: 'true', exclude_policy_constrained: 'false', for_directory: 'true'}).
                reply(200, teams);

            const result = await client.getTeams(0, 60, true, false, true);
            expect(result).toEqual(teams);
        });

        test('getTeams defaults for_directory to false so the management listing stays complete', async () => {
            const teams = [{id: 't1'}];
            nock(client.getBaseRoute()).
                get('/teams').
                query({page: '0', per_page: '60', include_total_count: 'false', exclude_policy_constrained: 'false', for_directory: 'false'}).
                reply(200, teams);

            const result = await client.getTeams(0, 60);
            expect(result).toEqual(teams);
        });
    });

    describe('requests that load the current user\'s channels ask for spaces', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
            nock.cleanAll();
        });

        test('getAllTeamsChannels sends include_spaces', async () => {
            const scope = nock(client.getBaseRoute()).
                get('/users/me/channels').
                query({include_spaces: 'true'}).
                reply(200, []);

            await client.getAllTeamsChannels();
            expect(scope.isDone()).toBe(true);
        });

        test('getMyChannels sends include_spaces along with include_deleted', async () => {
            const scope = nock(client.getBaseRoute()).
                get('/users/me/teams/team1/channels').
                query({include_deleted: 'true', include_spaces: 'true'}).
                reply(200, []);

            await client.getMyChannels('team1', true);
            expect(scope.isDone()).toBe(true);
        });

        test('getMyChannelMembers sends include_spaces', async () => {
            const scope = nock(client.getBaseRoute()).
                get('/users/me/teams/team1/channels/members').
                query({include_spaces: 'true'}).
                reply(200, []);

            await client.getMyChannelMembers('team1');
            expect(scope.isDone()).toBe(true);
        });

        test('getChannelCategories sends include_spaces', async () => {
            const scope = nock(client.getBaseRoute()).
                get('/users/user1/teams/team1/channels/categories').
                query({include_spaces: 'true'}).
                reply(200, {});

            await client.getChannelCategories('user1', 'team1');
            expect(scope.isDone()).toBe(true);
        });

        test('searchAllChannels sends include_spaces only when asked, and never in the body', async () => {
            let body: Record<string, unknown> = {};
            const scope = nock(client.getBaseRoute()).
                post('/channels/search', (b) => {
                    body = b;
                    return true;
                }).
                query({include_deleted: 'false', exclude_remote: 'false', include_spaces: 'true'}).
                reply(200, []);

            await client.searchAllChannels('road', {includeSpaces: true});
            expect(scope.isDone()).toBe(true);
            expect(body).toEqual({term: 'road'});
        });

        test('searchAllChannels leaves include_spaces out by default', async () => {
            let query: Record<string, unknown> = {};
            const scope = nock(client.getBaseRoute()).
                post('/channels/search').
                query((q) => {
                    query = q;
                    return true;
                }).
                reply(200, []);

            await client.searchAllChannels('road', {});
            expect(scope.isDone()).toBe(true);
            expect(query).not.toHaveProperty('include_spaces');
        });

        test('the memberships of the user always ask for the spaces, which the permission checks need', async () => {
            let query: Record<string, unknown> = {};
            const scope = nock(client.getBaseRoute()).
                get('/users/user1/channel_members').
                query((q) => {
                    query = q;
                    return true;
                }).
                reply(200, []);

            await client.getAllChannelsMembers('user1');
            expect(scope.isDone()).toBe(true);
            expect(query).toHaveProperty('include_spaces', 'true');
        });
    });

    describe('doFetchWithResponse', () => {
        test('serverVersion should be set from response header', async () => {
            const client = new Client4();
            client.setUrl('http://mattermost.example.com');

            expect(client.serverVersion).toEqual('');

            nock(client.getBaseRoute()).
                get('/users/me').
                reply(200, '{}', {[HEADER_X_VERSION_ID]: '5.0.0.5.0.0.abc123'});

            await client.getMe();

            expect(client.serverVersion).toEqual('5.0.0.5.0.0.abc123');

            nock(client.getBaseRoute()).
                get('/users/me').
                reply(200, '{}', {[HEADER_X_VERSION_ID]: '5.3.0.5.3.0.abc123'});

            await client.getMe();

            expect(client.serverVersion).toEqual('5.3.0.5.3.0.abc123');
        });

        test('should parse NDJSON responses correctly', async () => {
            const client = new Client4();
            client.setUrl('http://mattermost.example.com');

            const userId = 'dummy-user-id';
            const page = -1; // Special value to trigger NDJSON response

            // Sample NDJSON data with multiple channel memberships on separate lines
            const ndjsonData = '{"user_id":"dummy-user-id","channel_id":"channel1","roles":"channel_user"}\n' +
                '{"user_id":"dummy-user-id","channel_id":"channel2","roles":"channel_user channel_admin"}\n' +
                '{"user_id":"dummy-user-id","channel_id":"channel3","roles":"channel_user"}';

            // Create a mock endpoint for getAllChannelsMembers that returns NDJSON data
            nock(client.getBaseRoute()).
                get(`/users/${userId}/channel_members${buildQueryString({page, per_page: 60, include_spaces: true})}`).
                reply(200, ndjsonData, {'Content-Type': 'application/x-ndjson'});

            // Call the getAllChannelsMembers method which will use our implementation for NDJSON
            const result = await client.getAllChannelsMembers(userId, page);

            // Verify the response was parsed as an array of objects
            expect(Array.isArray(result)).toBe(true);
            expect(result).toHaveLength(3);
            expect(result[0]).toEqual({user_id: 'dummy-user-id', channel_id: 'channel1', roles: 'channel_user'});
            expect(result[1]).toEqual({user_id: 'dummy-user-id', channel_id: 'channel2', roles: 'channel_user channel_admin'});
            expect(result[2]).toEqual({user_id: 'dummy-user-id', channel_id: 'channel3', roles: 'channel_user'});
        });

        test('should parse ZIP responses as blobs', async () => {
            const client = new Client4();
            client.setUrl('http://mattermost.example.com');

            const postId = 'dummy-post-id';
            const zipData = Buffer.from('zip contents');

            nock(client.getBaseRoute()).
                post(`/content_flagging/post/${postId}/report`, {comment: 'investigation note'}).
                reply(200, zipData, {'Content-Type': 'application/zip'});

            const {blob} = await client.generateFlaggedPostReport(postId, 'investigation note');

            expect(typeof blob.text).toBe('function');
            expect(blob.size).toEqual(zipData.length);
            expect(blob.type).toEqual('application/zip');
            expect(await blob.text()).toEqual('zip contents');
        });

        test('generateFlaggedPostReport should return the filename from Content-Disposition', async () => {
            const client = new Client4();
            client.setUrl('http://mattermost.example.com');

            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/report').
                reply(200, Buffer.from('zip contents'), {
                    'Content-Type': 'application/zip',
                    'Content-Disposition': 'attachment; filename="flagged-post-post123-1700000000000.zip"',
                });

            const result = await client.generateFlaggedPostReport('post123', '');

            expect(result.filename).toEqual('flagged-post-post123-1700000000000.zip');
        });

        test('generateFlaggedPostReport should fall back to a generated filename when the header is absent', async () => {
            const client = new Client4();
            client.setUrl('http://mattermost.example.com');

            nock(client.getBaseRoute()).
                post('/content_flagging/post/post123/report').
                reply(200, Buffer.from('zip contents'), {'Content-Type': 'application/zip'});

            const result = await client.generateFlaggedPostReport('post123', '');

            expect(result.filename).toMatch(/^flagged-post-post123-\d+\.zip$/);
        });
    });
});

describe('ClientError', () => {
    test('standard fields should be enumerable', () => {
        const error = new ClientError('https://example.com', {
            message: 'This is a message',
            server_error_id: 'test.app_error',
            status_code: 418,
            url: 'https://example.com/api/v4/error',
        });

        const copy = {...error};

        expect(copy.message).toEqual(error.message);
        expect(copy.server_error_id).toEqual(error.server_error_id);
        expect(copy.status_code).toEqual(error.status_code);
        expect(copy.url).toEqual(error.url);
    });

    test('cause should be preserved when provided', () => {
        const cause = new Error('the original error');
        const error = new ClientError('https://example.com', {
            message: 'This is a message',
            server_error_id: 'test.app_error',
            status_code: 418,
            url: 'https://example.com/api/v4/error',
        }, cause);

        const copy = {...error};

        expect(copy.message).toEqual(error.message);
        expect(copy.server_error_id).toEqual(error.server_error_id);
        expect(copy.status_code).toEqual(error.status_code);
        expect(copy.url).toEqual(error.url);
        expect(error.cause).toEqual(cause);
    });
});

