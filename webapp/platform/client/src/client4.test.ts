// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import Client4, {ClientError, HEADER_X_VERSION_ID, parseAndMergeNestedHeaders} from './client4';
import {buildQueryString} from './helpers';

const makeClient = () => {
    const client = new Client4();
    client.setUrl('http://mattermost.example.com');
    return client;
};

// Exposes the protected doFetch so options such as ignoreStatus can be exercised.
class ExposedClient extends Client4 {
    fetchData = (url: string, options: Parameters<Client4['getOptions']>[0]) => this.doFetch<unknown>(url, options);
}

beforeAll(() => {
    if (!nock.isActive()) {
        nock.activate();
    }
});

afterAll(() => {
    nock.restore();
});

afterEach(() => {
    nock.cleanAll();
    jest.restoreAllMocks();
});

describe('Client4', () => {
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

        test('getSystemPropertyValues should ask for a page of 200, not the default 60', async () => {
            const values = [{field_id: 'f1', value: 'v1'}];
            nock(client.getBaseRoute()).
                get('/properties/groups/access_control/system/values').
                query({per_page: '200'}).
                reply(200, values);

            const result = await client.getSystemPropertyValues('access_control');
            expect(result).toEqual(values);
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
                get(`/users/${userId}/channel_members${buildQueryString({page, per_page: 60})}`).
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

describe('Client4 response handling', () => {
    // getServerLimits is a public method that returns the full {response, headers, data} result
    const getLimits = (client: Client4) => client.getServerLimits();

    test('parses JSON and returns response, headers and data on success', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).get('/limits/server').reply(200, {maxUsersLimit: 5}, {'Content-Type': 'application/json'});

        const result = await getLimits(client);

        expect(scope.isDone()).toBe(true);
        expect(result.data).toEqual({maxUsersLimit: 5});
        expect(result.response.status).toBe(200);
        expect(result.headers.get('Content-Type')).toBe('application/json');
    });

    test('returns text for other content types', async () => {
        const client = makeClient();
        nock(client.getBaseRoute()).get('/limits/server').reply(200, 'plain body', {'Content-Type': 'text/plain'});

        const result = await getLimits(client);

        expect(result.data).toBe('plain body');
    });

    test('returns a blob for text/csv with charset', async () => {
        const client = makeClient();
        nock(client.getBaseRoute()).get('/limits/server').reply(200, 'a,b', {'Content-Type': 'text/csv; charset=utf-8'});

        const result = await getLimits(client);
        const blob = result.data as unknown as Blob;

        expect(typeof blob.text).toBe('function');
        expect(await blob.text()).toBe('a,b');
    });

    test('throws ClientError with a cause for an invalid JSON body', async () => {
        const client = makeClient();
        nock(client.getBaseRoute()).get('/limits/server').reply(200, '{not json', {'Content-Type': 'application/json'});

        const err = await getLimits(client).catch((e) => e);

        expect(err).toBeInstanceOf(ClientError);
        expect(err.message).toBe('Received invalid response from the server.');
        expect(err.url).toBe(client.getServerLimitsRoute());
        expect(err.cause).toBeDefined();
    });

    describe('non-ok responses', () => {
        test('throws ClientError carrying the server error fields', async () => {
            const client = makeClient();
            jest.spyOn(console, 'error').mockImplementation(() => {});
            nock(client.getBaseRoute()).get('/limits/server').reply(403, {
                message: 'nope',
                id: 'api.err',
                status_code: 403,
                detailed_error: 'details',
                props: {k: 'v'},
            }, {'Content-Type': 'application/json'});

            const err = await getLimits(client).catch((e) => e);

            expect(err).toBeInstanceOf(ClientError);
            expect(err.message).toBe('nope');
            expect(err.server_error_id).toBe('api.err');
            expect(err.status_code).toBe(403);
            expect(err.detailed_error).toBe('details');
            expect(err.props).toEqual({k: 'v'});
            expect(err.url).toBe(client.getServerLimitsRoute());
        });

        test('does not log to the console by default', async () => {
            const client = makeClient();
            const errSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
            nock(client.getBaseRoute()).get('/limits/server').reply(403, {message: 'nope'}, {'Content-Type': 'application/json'});

            await expect(getLimits(client)).rejects.toBeInstanceOf(ClientError);

            expect(errSpy).not.toHaveBeenCalled();
        });

        test('uses an empty message when the server sends none', async () => {
            const client = makeClient();
            nock(client.getBaseRoute()).get('/limits/server').reply(500, {}, {'Content-Type': 'application/json'});

            const err = await getLimits(client).catch((e) => e);

            expect(err).toBeInstanceOf(ClientError);
            expect(err.message).toBe('');
        });

        test('logs the error message to the console when logToConsole is set', async () => {
            const client = makeClient();
            client.logToConsole = true;
            const errSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
            nock(client.getBaseRoute()).get('/limits/server').reply(400, {message: 'bad'}, {'Content-Type': 'application/json'});

            await expect(getLimits(client)).rejects.toBeInstanceOf(ClientError);

            expect(errSpy).toHaveBeenCalledTimes(1);
            expect(errSpy).toHaveBeenCalledWith('bad');
        });

        test('ignoreStatus returns the data instead of throwing', async () => {
            const client = new ExposedClient();
            client.setUrl('http://mattermost.example.com');
            nock(client.getBaseRoute()).get('/limits/server').reply(404, {message: 'missing'}, {'Content-Type': 'application/json'});

            const data = await client.fetchData(client.getServerLimitsRoute(), {method: 'get', ignoreStatus: true});

            expect(data).toEqual({message: 'missing'});
        });

        test('without ignoreStatus the same 404 throws', async () => {
            const client = new ExposedClient();
            client.setUrl('http://mattermost.example.com');
            nock(client.getBaseRoute()).get('/limits/server').reply(404, {message: 'missing'}, {'Content-Type': 'application/json'});

            await expect(client.fetchData(client.getServerLimitsRoute(), {method: 'get'})).rejects.toBeInstanceOf(ClientError);
        });
    });

    describe('cluster id header', () => {
        test('is stored from the response header', async () => {
            const client = makeClient();
            expect(client.clusterId).toBe('');
            nock(client.getBaseRoute()).get('/limits/server').reply(200, '{}', {'X-Cluster-Id': 'c1'});

            await getLimits(client);

            expect(client.clusterId).toBe('c1');
        });

        test('is updated when the header changes', async () => {
            const client = makeClient();
            client.clusterId = 'c1';
            nock(client.getBaseRoute()).get('/limits/server').reply(200, '{}', {'X-Cluster-Id': 'c2'});

            await getLimits(client);

            expect(client.clusterId).toBe('c2');
        });

        test('is left unchanged when the header is absent', async () => {
            const client = makeClient();
            client.clusterId = 'c2';
            nock(client.getBaseRoute()).get('/limits/server').reply(200, '{}');

            await getLimits(client);

            expect(client.clusterId).toBe('c2');
        });
    });

    describe('server version header', () => {
        test('is ignored when Cache-Control is present', async () => {
            const client = makeClient();
            nock(client.getBaseRoute()).get('/limits/server').reply(200, '{}', {[HEADER_X_VERSION_ID]: '9.0.0', 'Cache-Control': 'no-cache'});

            await getLimits(client);

            expect(client.serverVersion).toBe('');
        });

        test('is left unchanged when the header is absent', async () => {
            const client = makeClient();
            client.serverVersion = '1.0.0';
            nock(client.getBaseRoute()).get('/limits/server').reply(200, '{}');

            await getLimits(client);

            expect(client.serverVersion).toBe('1.0.0');
        });
    });
});

describe('Client4 getOptions', () => {
    // Installs a fake document for the callback and always restores the previous global.
    const withDocument = (cookie: string, fn: () => void) => {
        const original = Object.getOwnPropertyDescriptor(globalThis, 'document');
        Object.defineProperty(globalThis, 'document', {value: {cookie}, configurable: true, writable: true});
        try {
            fn();
        } finally {
            if (original) {
                Object.defineProperty(globalThis, 'document', original);
            } else {
                delete (globalThis as any).document;
            }
        }
    };

    test('defaults: requested-with header, cookies included, no auth/csrf/content-type, input not mutated', () => {
        const client = makeClient();
        const input = {method: 'get'};
        const result = client.getOptions(input);

        expect(result.headers).toEqual({'X-Requested-With': 'XMLHttpRequest'});
        expect(result.credentials).toBe('include');
        expect(result.method).toBe('get');
        expect(input).toEqual({method: 'get'});
    });

    test('sends no auth header without a token', () => {
        expect(makeClient().getOptions({method: 'get'}).headers.Authorization).toBeUndefined();
    });

    test('sends a bearer auth header when a token is set', () => {
        const client = makeClient();
        client.setToken('tok');
        expect(client.getOptions({method: 'get'}).headers.Authorization).toBe('BEARER tok');
    });

    test('sends no auth header when setAuthHeader is false', () => {
        const client = makeClient();
        client.setToken('tok');
        client.setAuthHeader = false;
        expect(client.getOptions({method: 'get'}).headers.Authorization).toBeUndefined();
    });

    test('includes default headers', () => {
        const client = makeClient();
        client.setHeader('Accept-Language', 'fr');
        expect(client.getOptions({method: 'get'}).headers).toEqual({
            'X-Requested-With': 'XMLHttpRequest',
            'Accept-Language': 'fr',
        });
    });

    describe('CSRF header', () => {
        test('is not sent without a token', () => {
            expect(makeClient().getOptions({method: 'post'}).headers['X-CSRF-Token']).toBeUndefined();
        });

        test.each(['post', 'POST', 'DELETE', 'PUT'])('is sent for %s when a token is set', (method) => {
            const client = makeClient();
            client.setCSRF('csrf-1');
            expect(client.getOptions({method}).headers['X-CSRF-Token']).toBe('csrf-1');
        });

        test.each(['get', 'GET'])('is not sent for %s even when a token is set', (method) => {
            const client = makeClient();
            client.setCSRF('csrf-1');
            expect(client.getOptions({method}).headers['X-CSRF-Token']).toBeUndefined();
        });

        test('is not sent when no method is given', () => {
            const client = makeClient();
            client.setCSRF('csrf-1');
            expect(client.getOptions({}).headers['X-CSRF-Token']).toBeUndefined();
        });

        test('falls back to the MMCSRF cookie for non-GET requests', () => {
            const client = makeClient();
            withDocument('other=1; MMCSRF=cookie-token', () => {
                expect(client.getOptions({method: 'post'}).headers['X-CSRF-Token']).toBe('cookie-token');
                expect(client.getOptions({method: 'get'}).headers['X-CSRF-Token']).toBeUndefined();
            });
        });

        test('prefers an explicit token over the cookie', () => {
            const client = makeClient();
            client.setCSRF('explicit');
            withDocument('MMCSRF=cookie-token', () => {
                expect(client.getOptions({method: 'post'}).headers['X-CSRF-Token']).toBe('explicit');
            });
        });
    });

    test('credentials are omitted when includeCookies is false', () => {
        const client = makeClient();
        client.setIncludeCookies(false);
        const result = client.getOptions({method: 'get'});
        expect('credentials' in result).toBe(false);
    });

    test('credentials are included when includeCookies is true', () => {
        const client = makeClient();
        client.setIncludeCookies(false);
        client.setIncludeCookies(true);
        expect(client.getOptions({method: 'get'}).credentials).toBe('include');
    });

    test('User-Agent header is absent by default', () => {
        expect(makeClient().getOptions({method: 'get'}).headers['User-Agent']).toBeUndefined();
    });

    test('User-Agent header is sent once set', () => {
        const client = makeClient();
        client.setUserAgent('MyAgent/1.0');
        expect(client.getOptions({method: 'get'}).headers['User-Agent']).toBe('MyAgent/1.0');
    });

    test('Content-Type json is set for string bodies', () => {
        expect(makeClient().getOptions({method: 'post', body: '{"a":1}'}).headers['Content-Type']).toBe('application/json');
    });

    test('Content-Type is not set without a body', () => {
        expect(makeClient().getOptions({method: 'post'}).headers['Content-Type']).toBeUndefined();
    });

    test('Content-Type is not set for FormData bodies', () => {
        const client = makeClient();
        const result = client.getOptions({method: 'post', body: new FormData()});
        expect(result.headers['Content-Type']).toBeUndefined();
    });

    test('existing Content-Type default header is preserved', () => {
        const client = makeClient();
        client.setHeader('Content-Type', 'text/plain');
        expect(client.getOptions({method: 'post', body: 'x'}).headers['Content-Type']).toBe('text/plain');
    });

    test('per-request headers override computed ones and are merged, body/method preserved', () => {
        const client = makeClient();
        client.setToken('tok');
        client.setHeader('Accept-Language', 'fr');
        const result = client.getOptions({
            method: 'post',
            body: 'raw',
            headers: {Authorization: 'Custom', 'Content-Type': 'text/csv', 'X-Extra': 'y'},
        });

        expect(result.headers).toEqual({
            'X-Requested-With': 'XMLHttpRequest',
            'Accept-Language': 'fr',
            Authorization: 'Custom',
            'Content-Type': 'text/csv',
            'X-Extra': 'y',
        });
        expect(result.body).toBe('raw');
        expect(result.method).toBe('post');
    });
});

describe('parseAndMergeNestedHeaders', () => {
    test('capitalizes each word of header keys and keeps plain values', () => {
        const result = parseAndMergeNestedHeaders(new Map([
            ['content-type', 'text/plain'],
            ['x-version-id', '5'],
        ]));

        expect(Array.from(result.entries())).toEqual([
            ['Content-Type', 'text/plain'],
            ['X-Version-Id', '5'],
        ]);
    });

    test('empty values are kept as is and not parsed', () => {
        const result = parseAndMergeNestedHeaders(new Map([['x-empty', '']]));

        expect(Array.from(result.entries())).toEqual([['X-Empty', '']]);
    });

    test('values with newline but no nested header are not split', () => {
        const result = parseAndMergeNestedHeaders(new Map([['x-multi', 'line1\nnot a header']]));

        expect(Array.from(result.entries())).toEqual([['X-Multi', 'line1\nnot a header']]);
    });

    test('nested headers are extracted and merged, leaving first line as value', () => {
        const result = parseAndMergeNestedHeaders(new Map([
            ['content-type', 'text/plain\nX-Request-Id: abc123\nX-Other: def'],
            ['x-plain', 'v'],
        ]));

        expect(result.get('Content-Type')).toEqual('text/plain');
        expect(result.get('X-Request-Id')).toEqual('abc123');
        expect(result.get('X-Other')).toEqual('def');
        expect(result.get('X-Plain')).toEqual('v');
        expect(result.size).toBe(4);
    });

    test('nested headers from multiple headers accumulate', () => {
        const result = parseAndMergeNestedHeaders(new Map([
            ['a', 'one\nX-A: 1'],
            ['b', 'two\nX-B: 2'],
        ]));

        expect(result.get('A')).toEqual('one');
        expect(result.get('B')).toEqual('two');
        expect(result.get('X-A')).toEqual('1');
        expect(result.get('X-B')).toEqual('2');
        expect(result.size).toBe(4);
    });

    test('nested headers override top-level headers with the same key', () => {
        const result = parseAndMergeNestedHeaders(new Map([
            ['x-token', 'outer'],
            ['other', 'val\nX-Token: inner'],
        ]));

        expect(result.get('X-Token')).toEqual('inner');
        expect(result.get('Other')).toEqual('val');
    });
});

describe('Client4 createUserAccessToken', () => {
    const token = {id: 't1', token: 'abc', user_id: 'user1', description: 'my token', is_active: true};

    test('POSTs only the description to the user tokens route when expiresAt is omitted', async () => {
        const client = makeClient();
        let body: unknown;
        const scope = nock(client.getBaseRoute()).
            post('/users/user1/tokens', (b) => {
                body = b;
                return true;
            }).
            reply(200, token);

        const result = await client.createUserAccessToken('user1', 'my token');

        expect(scope.isDone()).toBe(true);
        expect(result).toEqual(token);
        expect(body).toEqual({description: 'my token'});
    });

    test('includes expires_at when provided', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).
            post('/users/user2/tokens', {description: 'desc', expires_at: 1234567890}).
            reply(200, {...token, user_id: 'user2'});

        const result = await client.createUserAccessToken('user2', 'desc', 1234567890);

        expect(scope.isDone()).toBe(true);
        expect(result.user_id).toBe('user2');
    });

    test('includes expires_at of 0 (falsy but defined)', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).
            post('/users/user3/tokens', {description: 'desc', expires_at: 0}).
            reply(200, token);

        await client.createUserAccessToken('user3', 'desc', 0);

        expect(scope.isDone()).toBe(true);
    });

    test('rejects with a ClientError carrying the server message on 403', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).
            post('/users/user1/tokens').
            reply(403, {id: 'api.context.permissions.app_error', message: 'forbidden', status_code: 403}, {'Content-Type': 'application/json'});

        const err = await client.createUserAccessToken('user1', 'd').catch((e) => e);

        expect(scope.isDone()).toBe(true);
        expect(err).toBeInstanceOf(ClientError);
        expect(err.status_code).toBe(403);
        expect(err.message).toBe('forbidden');
    });
});

describe('Client4 createChannel', () => {
    const channel = {name: 'n', display_name: 'N', type: 'O' as const, team_id: 't1'};

    test('POSTs the channel to the channels route and returns the created channel', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).
            post('/channels', channel).
            reply(201, {id: 'c1', ...channel});

        const result = await client.createChannel(channel);

        expect(scope.isDone()).toBe(true);
        expect(result).toEqual({id: 'c1', ...channel});
    });

    test('rejects with a ClientError on 403', async () => {
        const client = makeClient();
        const scope = nock(client.getBaseRoute()).
            post('/channels').
            reply(403, {message: 'no permission', status_code: 403}, {'Content-Type': 'application/json'});

        const err = await client.createChannel(channel).catch((e) => e);

        expect(scope.isDone()).toBe(true);
        expect(err).toBeInstanceOf(ClientError);
        expect(err.status_code).toBe(403);
    });

    describe('getOptions header merging', () => {
        let client: Client4;

        beforeEach(() => {
            client = new Client4();
            client.setUrl('http://mattermost.example.com');
        });

        const contentTypeKeys = (headers: {[x: string]: string}) =>
            Object.keys(headers).filter((key) => key.toLowerCase() === 'content-type');

        test('dedupes a differently-cased content-type from the caller', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: JSON.stringify({}),
                headers: {'content-type': 'application/json'},
            });

            expect(contentTypeKeys(headers)).toHaveLength(1);
            expect(headers[contentTypeKeys(headers)[0]]).toEqual('application/json');
        });

        test('caller header overwrites a canonical header case-insensitively', () => {
            const {headers} = client.getOptions({
                method: 'get',
                headers: {'x-requested-with': 'custom'},
            });

            const requestedWithKeys = Object.keys(headers).filter((key) => key.toLowerCase() === 'x-requested-with');
            expect(requestedWithKeys).toHaveLength(1);
            expect(headers[requestedWithKeys[0]]).toEqual('custom');
        });

        test('does not add a second Content-Type when caller supplies a lowercase one', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: JSON.stringify({}),
                headers: {'content-type': 'text/plain'},
            });

            expect(contentTypeKeys(headers)).toHaveLength(1);
            expect(headers[contentTypeKeys(headers)[0]]).toEqual('text/plain');
        });

        test('does not set Content-Type for a FormData body', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: new FormData(),
            });

            expect(contentTypeKeys(headers)).toHaveLength(0);
        });

        test('sets canonical headers and adds JSON Content-Type when caller supplies none', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: JSON.stringify({}),
            });

            expect(headers['X-Requested-With']).toEqual('XMLHttpRequest');
            expect(contentTypeKeys(headers)).toHaveLength(1);
            expect(headers[contentTypeKeys(headers)[0]]).toEqual('application/json');
        });

        test('overwrites the value when caller header casing matches exactly', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: JSON.stringify({}),
                headers: {'Content-Type': 'application/xml'},
            });

            expect(contentTypeKeys(headers)).toHaveLength(1);
            expect(headers['Content-Type']).toEqual('application/xml');
        });

        test('collapses caller headers that differ only in case to a single entry', () => {
            const {headers} = client.getOptions({
                method: 'post',
                body: JSON.stringify({}),
                headers: {'Content-Type': 'application/xml', 'content-type': 'application/json'},
            });

            expect(contentTypeKeys(headers)).toHaveLength(1);
            expect(headers[contentTypeKeys(headers)[0]]).toEqual('application/json');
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

