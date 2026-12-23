// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from '@mattermost/types/store';

import {
    canReadDmGm,
    canStartDmGm,
    canWriteDmGm,
    hasDeniedSessionDecision,
    isDmGmReadDenied,
    isDmGmReadDeniedWith,
    isDmGmStartDenied,
    isDmGmStartDeniedForUsers,
    isDmGmWriteDenied,
    needsDmGmDecisionWith,
} from './render_permissions';

describe('Selectors.RenderPermissions DM/GM session decisions', () => {
    function makeState(decisions: Record<string, {allowed: boolean; evaluated: boolean}>, permissionPolicies = 'true') {
        const entries = Object.fromEntries(Object.entries(decisions).map(([action, decision]) => [action, {...decision, generation: 1}]));

        return {
            entities: {
                general: {config: {FeatureFlagPermissionPolicies: permissionPolicies}},
                renderPermissions: {
                    byResource: {permission: {'': entries}},
                    invalidatedAt: 0,
                    invalidatedAtByResource: {},
                },
            },
        } as unknown as GlobalState;
    }

    const denied = {allowed: false, evaluated: true};
    const allowed = {allowed: true, evaluated: true};

    it('treats unknown decisions as allowed', () => {
        const state = makeState({});

        expect(isDmGmStartDenied(state)).toBe(false);
        expect(isDmGmReadDenied(state)).toBe(false);
        expect(isDmGmWriteDenied(state)).toBe(false);
        expect(canStartDmGm(state)).toBe(true);
        expect(canReadDmGm(state)).toBe(true);
        expect(canWriteDmGm(state)).toBe(true);
        expect(hasDeniedSessionDecision(state)).toBe(false);
    });

    it('reports each denial on its own', () => {
        const state = makeState({dm_gm_write_access: denied, dm_gm_read_access: allowed});

        expect(isDmGmWriteDenied(state)).toBe(true);
        expect(canWriteDmGm(state)).toBe(false);
        expect(canReadDmGm(state)).toBe(true);
        expect(isDmGmStartDenied(state)).toBe(false);
        expect(hasDeniedSessionDecision(state)).toBe(true);
    });

    it('treats denials as allowed while permission policies are off', () => {
        const state = makeState({dm_gm_start: denied, dm_gm_read_access: denied, dm_gm_write_access: denied}, 'false');

        expect(canStartDmGm(state)).toBe(true);
        expect(canReadDmGm(state)).toBe(true);
        expect(canWriteDmGm(state)).toBe(true);
        expect(hasDeniedSessionDecision(state)).toBe(false);
    });

    it('allows starting a conversation only when Start and Read are both allowed', () => {
        expect(canStartDmGm(makeState({dm_gm_start: allowed, dm_gm_read_access: allowed}))).toBe(true);
        expect(canStartDmGm(makeState({dm_gm_start: denied, dm_gm_read_access: allowed}))).toBe(false);
        expect(canStartDmGm(makeState({dm_gm_start: allowed, dm_gm_read_access: denied}))).toBe(false);
    });
});

describe('Selectors.RenderPermissions DM/GM decisions with other people', () => {
    type Decision = {allowed: boolean; evaluated: boolean; depends_on_other_users?: boolean};
    function makeState(byId: Record<string, Record<string, Decision>>) {
        const permission = Object.fromEntries(Object.entries(byId).map(([id, decisions]) => [
            id,
            Object.fromEntries(Object.entries(decisions).map(([action, decision]) => [action, {...decision, generation: 1}])),
        ]));

        return {
            entities: {
                general: {config: {FeatureFlagPermissionPolicies: 'true'}},
                renderPermissions: {byResource: {permission}, invalidatedAt: 0, invalidatedAtByResource: {}},
            },
        } as unknown as GlobalState;
    }

    const depends = {allowed: true, evaluated: true, depends_on_other_users: true};
    const denied = {allowed: false, evaluated: true};

    it('denies Write only in the conversation its members deny', () => {
        const state = makeState({'': {dm_gm_write_access: depends}, dm1: {dm_gm_write_access: denied}});

        expect(isDmGmWriteDenied(state)).toBe(false);
        expect(isDmGmWriteDenied(state, 'dm1')).toBe(true);
        expect(isDmGmWriteDenied(state, 'dm2')).toBe(false);
        expect(canWriteDmGm(state, 'dm1')).toBe(false);
    });

    it('ignores a conversation decision when the session decision no longer depends on the people', () => {
        const state = makeState({'': {dm_gm_write_access: {allowed: true, evaluated: true}}, dm1: {dm_gm_write_access: denied}});

        expect(isDmGmWriteDenied(state, 'dm1')).toBe(false);
    });

    it('denies Start only with the people a rule about them denies, in any order', () => {
        const state = makeState({'': {dm_gm_start: depends}, 'users:u1,u2': {dm_gm_start: denied}});

        expect(canStartDmGm(state)).toBe(true);
        expect(canStartDmGm(state, ['u2', 'u1'])).toBe(false);
        expect(isDmGmStartDeniedForUsers(state, ['u1', 'u2'])).toBe(true);
        expect(canStartDmGm(state, ['u3'])).toBe(true);
    });

    it('refuses starting, and opening an existing conversation, with people a Read rule about them denies', () => {
        const state = makeState({'': {dm_gm_start: {allowed: true, evaluated: true}, dm_gm_read_access: depends}, 'users:u1': {dm_gm_read_access: denied}});

        expect(canStartDmGm(state)).toBe(true);
        expect(canStartDmGm(state, ['u1'])).toBe(false);
        expect(isDmGmReadDeniedWith(state, ['u1'])).toBe(true);
        expect(isDmGmReadDeniedWith(state, ['u2'])).toBe(false);
        expect(isDmGmStartDeniedForUsers(state, ['u1'])).toBe(true);
    });

    it('does not blame the people for a denial of the session', () => {
        const state = makeState({'': {dm_gm_start: denied}, 'users:u1': {dm_gm_start: denied}});

        expect(isDmGmStartDeniedForUsers(state, ['u1'])).toBe(false);
    });

    it('asks for a decision only when the session decision depends on the people and none is cached', () => {
        const state = makeState({'': {dm_gm_write_access: depends, dm_gm_start: {allowed: true, evaluated: true}}, dm1: {dm_gm_write_access: denied}});

        expect(needsDmGmDecisionWith(state, 'dm_gm_write_access', {channel_id: 'dm2'})).toBe(true);
        expect(needsDmGmDecisionWith(state, 'dm_gm_write_access', {channel_id: 'dm1'})).toBe(false);
        expect(needsDmGmDecisionWith(state, 'dm_gm_start', {other_user_ids: ['u1']})).toBe(false);
    });
});
