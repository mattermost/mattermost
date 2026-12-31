// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {RenderPermissionsState} from '@mattermost/types/render_permissions';

import {RenderPermissionTypes, UserTypes} from 'mattermost-redux/action_types';

import reducer from './render_permissions';

describe('reducers.entities.renderPermissions', () => {
    const received = (resourceId: string, actions: Record<string, {allowed: boolean; evaluated: boolean}>, generation: number) => ({
        type: RenderPermissionTypes.RECEIVED_RENDER_DECISIONS,
        data: {resourceType: 'channel', resourceId, actions, generation},
    });

    test('RECEIVED_RENDER_DECISIONS stores decisions by resource/action', () => {
        const state = reducer(undefined, received('chan1', {upload_file_attachment: {allowed: false, evaluated: true}}, 1));
        expect(state.byResource.channel.chan1.upload_file_attachment).toEqual({
            allowed: false,
            evaluated: true,
            generation: 1,
        });
    });

    test('newer generation overwrites, stale generation is ignored', () => {
        let state = reducer(undefined, received('chan1', {upload_file_attachment: {allowed: false, evaluated: true}}, 5));

        // Newer generation wins.
        state = reducer(state, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 6));
        expect(state.byResource.channel.chan1.upload_file_attachment.allowed).toBe(true);
        expect(state.byResource.channel.chan1.upload_file_attachment.generation).toBe(6);

        // Stale completion (older generation) must NOT overwrite.
        const before = state;
        state = reducer(state, received('chan1', {upload_file_attachment: {allowed: false, evaluated: true}}, 4));
        expect(state.byResource.channel.chan1.upload_file_attachment.allowed).toBe(true);
        expect(state.byResource.channel.chan1.upload_file_attachment.generation).toBe(6);
        expect(state).toBe(before); // unchanged reference when nothing applied
    });

    test('INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL drops only that channel', () => {
        let state = reducer(undefined, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 1));
        state = reducer(state, received('chan2', {upload_file_attachment: {allowed: true, evaluated: true}}, 2));

        state = reducer(state, {type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL, data: {channelId: 'chan1', generation: 2}});
        expect(state.byResource.channel.chan1).toBeUndefined();
        expect(state.byResource.channel.chan2).toBeDefined();
    });

    test('INVALIDATE_DM_GM_CONTEXT_DECISIONS drops those entries, keeps the session\'s, and discards their fetches in flight', () => {
        const permission = (resourceId: string, allowed: boolean, generation: number) => ({
            type: RenderPermissionTypes.RECEIVED_RENDER_DECISIONS,
            data: {resourceType: 'permission', resourceId, actions: {dm_gm_start: {allowed, evaluated: true}}, generation},
        });
        let state = reducer(undefined, permission('', true, 1));
        state = reducer(state, permission('users:a', false, 2));
        state = reducer(state, permission('users:b', false, 3));

        state = reducer(state, {type: RenderPermissionTypes.INVALIDATE_DM_GM_CONTEXT_DECISIONS, data: {resourceIds: ['users:a', ''], generation: 4}});
        expect(state.byResource.permission['users:a']).toBeUndefined();
        expect(state.byResource.permission['users:b']).toBeDefined();
        expect(state.byResource.permission['']).toBeDefined();

        state = reducer(state, permission('users:a', false, 4));
        expect(state.byResource.permission['users:a']).toBeUndefined();

        state = reducer(state, permission('users:a', true, 5));
        expect(state.byResource.permission['users:a'].dm_gm_start.allowed).toBe(true);
    });

    describe('session decisions', () => {
        const seeded: RenderPermissionsState = {
            byResource: {
                channel: {chan1: {upload_file_attachment: {allowed: true, evaluated: true, generation: 1}}},
                permission: {'': {dm_gm_write_access: {allowed: false, evaluated: true, generation: 1}}},
            },
            invalidatedAt: 0,
            invalidatedAtByResource: {},
        };

        test('CLEAR_RENDER_DECISIONS keeps them and drops channel entries', () => {
            const state = reducer(seeded, {type: RenderPermissionTypes.CLEAR_RENDER_DECISIONS, data: {generation: 1}});

            expect(state.byResource).toEqual({permission: seeded.byResource.permission});
        });

        test('CLEAR_RENDER_DECISIONS with includeSessionDecisions and LOGOUT_SUCCESS drop everything', () => {
            expect(reducer(seeded, {type: RenderPermissionTypes.CLEAR_RENDER_DECISIONS, data: {generation: 1, includeSessionDecisions: true}}).byResource).toEqual({});
            expect(reducer(seeded, {type: UserTypes.LOGOUT_SUCCESS, data: {}}).byResource).toEqual({});
        });

        test('a recorded denial survives a later completion from an older generation', () => {
            const sessionDecisions = (actions: Record<string, {allowed: boolean; evaluated: boolean}>, generation: number) => ({
                type: RenderPermissionTypes.RECEIVED_RENDER_DECISIONS,
                data: {resourceType: 'permission', resourceId: '', actions, generation},
            });

            // The 403 lands while the fetch started at generation 2 is still in flight.
            let state = reducer(undefined, sessionDecisions({dm_gm_write_access: {allowed: false, evaluated: true}}, 3));
            state = reducer(state, sessionDecisions({dm_gm_write_access: {allowed: true, evaluated: true}, dm_gm_start: {allowed: true, evaluated: true}}, 2));

            expect(state.byResource.permission[''].dm_gm_write_access).toEqual({allowed: false, evaluated: true, generation: 3});
            expect(state.byResource.permission[''].dm_gm_start).toEqual({allowed: true, evaluated: true, generation: 2});
        });
    });

    describe('decisions for particular conversations or people', () => {
        const permission = (resourceId: string, actions: Record<string, {allowed: boolean; evaluated: boolean}>, generation: number) => ({
            type: RenderPermissionTypes.RECEIVED_RENDER_DECISIONS,
            data: {resourceType: 'permission', resourceId, actions, generation},
        });

        test('are stored beside the session decisions', () => {
            let state = reducer(undefined, permission('', {dm_gm_write_access: {allowed: true, evaluated: true}}, 1));
            state = reducer(state, permission('dm1', {dm_gm_write_access: {allowed: false, evaluated: true}}, 2));

            expect(state.byResource.permission[''].dm_gm_write_access.allowed).toBe(true);
            expect(state.byResource.permission.dm1.dm_gm_write_access.allowed).toBe(false);
        });

        test('a session refresh drops the older ones and keeps newer ones', () => {
            let state = reducer(undefined, permission('dm1', {dm_gm_write_access: {allowed: false, evaluated: true}}, 1));
            state = reducer(state, permission('users:u1', {dm_gm_start: {allowed: false, evaluated: true}}, 4));
            state = reducer(state, permission('', {dm_gm_write_access: {allowed: true, evaluated: true}}, 3));

            expect(state.byResource.permission.dm1).toBeUndefined();
            expect(state.byResource.permission['users:u1'].dm_gm_start.allowed).toBe(false);
            expect(state.byResource.permission[''].dm_gm_write_access.allowed).toBe(true);
        });
    });

    describe('a completion that lands after an invalidation is discarded', () => {
        test('after a clear', () => {
            let state = reducer(undefined, {type: RenderPermissionTypes.CLEAR_RENDER_DECISIONS, data: {generation: 5}});

            // The in-flight fetch was dispatched before the clear, so it carries an older generation.
            state = reducer(state, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 5));
            expect(state.byResource).toEqual({});

            // A fetch started after the clear repopulates it.
            state = reducer(state, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 6));
            expect(state.byResource.channel.chan1.upload_file_attachment.allowed).toBe(true);
        });

        test('after a channel invalidation', () => {
            let state = reducer(undefined, {type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL, data: {channelId: 'chan1', generation: 5}});

            state = reducer(state, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 5));
            expect(state.byResource).toEqual({});

            state = reducer(state, received('chan1', {upload_file_attachment: {allowed: false, evaluated: true}}, 6));
            expect(state.byResource.channel.chan1.upload_file_attachment.allowed).toBe(false);
        });

        test('but a channel invalidation does not discard another channel in flight', () => {
            let state = reducer(undefined, {type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL, data: {channelId: 'chan1', generation: 5}});

            // chan2's fetch was issued before the invalidation of chan1 but is unaffected by it.
            state = reducer(state, received('chan2', {upload_file_attachment: {allowed: true, evaluated: true}}, 5));
            expect(state.byResource.channel.chan2.upload_file_attachment.allowed).toBe(true);
            expect(state.byResource.channel.chan1).toBeUndefined();
        });

        test('tolerating state rehydrated from before the invalidation stamps existed', () => {
            const rehydrated = {byResource: {}} as RenderPermissionsState;

            const received1 = reducer(rehydrated, received('chan1', {upload_file_attachment: {allowed: true, evaluated: true}}, 1));
            expect(received1.byResource.channel.chan1.upload_file_attachment.allowed).toBe(true);

            const invalidated = reducer(rehydrated, {type: RenderPermissionTypes.INVALIDATE_RENDER_DECISIONS_FOR_CHANNEL, data: {channelId: 'chan1', generation: 1}});
            expect(invalidated.invalidatedAtByResource.channel.chan1).toBe(1);
        });
    });
});
