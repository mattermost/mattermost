// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {Team} from '@mattermost/types/teams';
import type {Page} from '@playwright/test';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';

// Channel attributes share the access_control group with Classification Markings.
export const GROUP = 'access_control';
export const TARGET_TYPE = 'system';

// Prefix on every field these specs create, so cleanup never touches real ones.
export const FIELD_PREFIX = 'chanattr_e2e';

// Mirrors the allow-list in model/property_field_attrs_validation.go.
export const DISPLAY_LABEL_HEADER = 'display_label_header';
export const DISPLAY_LABEL_INFO = 'display_label_info';
export const DISPLAY_BANNER_TOP = 'display_banner_top';

type CreateOptions = {
    objectType?: 'channel' | 'user';
    type?: 'select' | 'multiselect' | 'text' | 'rank';
    options?: string[];

    required?: boolean;

    // Omit to leave unset, which reads as editable. Pass false to lock.
    editable?: boolean;

    // Undesignated attributes are stored but never shown.
    actions?: string[];

    // Defaults to member, so an ordinary channel member can set a value.
    permissionValues?: 'none' | 'sysadmin' | 'admin' | 'member';

    sortOrder?: number;
    optionColors?: Record<string, string>;

    // Rank fields only. The server requires a positive, unique rank on every option,
    // so unlisted options take their 1-based position.
    optionRanks?: Record<string, number>;
};

// The server validates field names as CEL identifiers, so anything that is not
// a word character has to be folded away before it reaches the API.
export function attributeName(suffix: string, uniqueId: string): string {
    return `${FIELD_PREFIX}_${suffix}_${uniqueId}`.replace(/[^A-Za-z0-9_]/g, '_');
}

export async function backfillChannelAttribute(
    adminClient: Client4,
    field: PropertyField,
    value: unknown,
): Promise<void> {
    const perPage = 200;
    let page = 0;
    let visited = 0;
    const localChannelIDs: string[] = [];

    for (;;) {
        const result = await adminClient.getChannelsMissingAttributeValue(GROUP, field.id, page, perPage);
        for (const channel of result.channels) {
            if (channel.is_local) {
                localChannelIDs.push(channel.channel_id);
            }
        }

        visited += result.channels.length;
        if (visited >= result.total_count || result.channels.length < perPage) {
            break;
        }
        page++;
    }

    // Collect every page before writing values. Updating while traversing an
    // offset-paginated "missing" result would remove rows from earlier pages
    // and cause later offsets to skip channels.
    // Writes to different channels are independent, so they go in chunks: the count is server-wide.
    const chunkSize = 20;
    for (let i = 0; i < localChannelIDs.length; i += chunkSize) {
        await Promise.all(
            localChannelIDs.slice(i, i + chunkSize).map((id) => setChannelValue(adminClient, id, field, value)),
        );
    }
}

export async function backfillAndRequireChannelAttribute(
    adminClient: Client4,
    field: PropertyField,
    value: unknown,
): Promise<PropertyField> {
    await backfillChannelAttribute(adminClient, field, value);

    return adminClient.patchPropertyField(GROUP, 'channel', field.id, {
        attrs: {...field.attrs, required: true},
    });
}

export async function createAttribute(
    adminClient: Client4,
    name: string,
    {
        objectType = 'channel',
        type,
        options = [],
        required,
        editable,
        actions,
        permissionValues = 'member',
        sortOrder,
        optionColors,
        optionRanks,
    }: CreateOptions = {},
): Promise<PropertyField> {
    const field: Record<string, unknown> = {
        name,
        type: type ?? (options.length ? 'select' : 'text'),
        target_type: TARGET_TYPE,
        target_id: '',
        permission_field: 'admin',
        permission_values: permissionValues,
        permission_options: 'admin',
    };

    const attrs: Record<string, unknown> = {};

    if (options.length) {
        attrs.options = options.map((optionName, index) => ({
            id: '',
            name: optionName,
            ...(optionColors?.[optionName] ? {color: optionColors[optionName]} : {}),
            ...(type === 'rank' ? {rank: optionRanks?.[optionName] ?? index + 1} : {}),
        }));
    }
    const requiresBackfill = objectType === 'channel' && required === true;
    if (required !== undefined && !requiresBackfill) {
        attrs.required = required;
    }
    if (editable !== undefined) {
        attrs.editable = editable;
    }
    if (actions) {
        attrs.actions = actions;
    }
    if (sortOrder !== undefined) {
        attrs.sort_order = sortOrder;
    }

    if (Object.keys(attrs).length) {
        field.attrs = attrs;
    }

    const created = await adminClient.createPropertyField(
        GROUP,
        objectType,
        field as Parameters<Client4['createPropertyField']>[2],
    );
    if (!requiresBackfill) {
        return created;
    }

    const createdOptions = (created.attrs?.options ?? []) as Array<{id: string}>;
    let backfillValue: unknown = 'e2e backfill';
    if (created.type === 'select' || created.type === 'rank') {
        backfillValue = createdOptions[0].id;
    } else if (created.type === 'multiselect') {
        backfillValue = [createdOptions[0].id];
    }

    return backfillAndRequireChannelAttribute(adminClient, created, backfillValue);
}

// Sets up channel state without driving the UI.
export async function setChannelValue(
    client: Client4,
    channelId: string,
    field: PropertyField,
    value: unknown,
): Promise<void> {
    await client.patchPropertyValues(GROUP, 'channel', channelId, [
        {field_id: field.id, value} as Parameters<Client4['patchPropertyValues']>[3][number],
    ]);
}

/**
 * Hands an attribute's values to an integration, so the server refuses every
 * later write by a session user.
 *
 * Applied after the fixture's own writes rather than at create time, because
 * once the owners land not even a system admin can seed a value.
 */
export async function assignAttributeOwner(
    adminClient: Client4,
    field: PropertyField,
    ownerId: string,
): Promise<PropertyField> {
    return adminClient.patchPropertyField(GROUP, field.object_type, field.id, {
        attrs: {owners: [{id: ownerId, type: 'plugin', scopes: []}]},
    });
}

/**
 * Unarchives a channel through a team admin who is not a channel member, so
 * required attributes stay unset. That admin can restore the channel but cannot
 * set a member-tier value, so the restore skips it. Fields must be member-tier.
 */
export async function unarchiveWithoutRequiredValues(
    pw: PlaywrightExtended,
    adminClient: Client4,
    teamId: string,
    channelId: string,
): Promise<void> {
    const restorer = await pw.createNewUserProfile(adminClient, {prefix: 'restorer'});
    await adminClient.addToTeam(teamId, restorer.id);
    await adminClient.updateTeamMemberSchemeRoles(teamId, restorer.id, true, true);
    const {client} = await pw.makeClient({username: restorer.username, password: restorer.password});
    await client.unarchiveChannel(channelId);
}

export async function createChannelForAttributes(
    adminClient: Client4,
    team: Team,
    suffix: string,
    displayName = `Attr ${suffix}`,
    propertyValues?: Array<{field_id: string; value: unknown}>,
): Promise<Channel> {
    return adminClient.createChannel({
        team_id: team.id,
        name: `attr-${suffix}`.toLowerCase(),
        display_name: displayName,
        type: 'O',

        // Required attributes are refused server-side, so a channel seeded for a
        // spec has to carry them in the create call.
        ...(propertyValues?.length ? {property_values: propertyValues} : {}),
    } as Channel);
}

export async function setBannerTemplate(
    client: Client4,
    channelId: string,
    text: string,
    backgroundColor = '#1E325C',
): Promise<void> {
    await client.patchChannel(channelId, {
        banner_info: {enabled: true, text, background_color: backgroundColor},
    } as Partial<Channel>);
}

// Mirrors attributeToken() in components/channel_attributes/banner_template.ts.
export function attributeToken(name: string): string {
    return `{{${name}}}`;
}

// Values are typed loosely because a multiselect stores an array where a select
// stores a single option id. The endpoint answers a bare null, not an empty
// array, when a channel has no values at all.
export async function readChannelValues(client: Client4, channelId: string): Promise<Array<PropertyValue<unknown>>> {
    const values = await client.getPropertyValues<unknown>(GROUP, 'channel', channelId);
    return values ?? [];
}

export function valueFor(values: Array<PropertyValue<unknown>>, field: PropertyField): unknown {
    return values.find((value) => value.field_id === field.id)?.value;
}

// Counts channel-create requests, for proving a key press did or didn't confirm the modal.
export function trackChannelCreates(page: Page): () => number {
    let count = 0;
    page.on('request', (request) => {
        if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith('/api/v4/channels')) {
            count++;
        }
    });
    return () => count;
}

export async function deleteAttributes(adminClient: Client4, fields: PropertyField[]): Promise<void> {
    for (const field of fields) {
        try {
            await adminClient.deletePropertyField(GROUP, field.object_type, field.id);
        } catch {} // eslint-disable-line no-empty
    }
}

// Best-effort cleanup of fields left behind by an interrupted run.
export async function purgeAttributes(adminClient: Client4): Promise<void> {
    for (const objectType of ['channel', 'user'] as const) {
        try {
            const fields = await adminClient.getPropertyFields(GROUP, objectType, {targetType: TARGET_TYPE});
            const stale = (fields ?? []).filter(
                (field) => field.name.startsWith(FIELD_PREFIX) && field.delete_at === 0,
            );
            await deleteAttributes(adminClient, stale);
        } catch {} // eslint-disable-line no-empty
    }
}

/**
 * Throws when the server carries a required channel attribute these specs did not
 * create.
 *
 * A stray one breaks every fixture that creates a channel — as a 400 from the API,
 * as a 30s timeout on a disabled Create button here — and neither failure names the
 * cause. purgeAttributes cannot clear them: it is scoped to FIELD_PREFIX so it never
 * deletes a field someone meant to keep.
 */
export async function assertNoForeignRequiredAttributes(adminClient: Client4): Promise<void> {
    const fields = await adminClient.getPropertyFields(GROUP, 'channel', {targetType: TARGET_TYPE, perPage: 200});
    const foreign = (fields ?? []).filter(
        (field) => field.delete_at === 0 && field.attrs?.required === true && !field.name.startsWith(FIELD_PREFIX),
    );

    if (foreign.length) {
        const names = foreign.map((field) => field.name).join(', ');
        throw new Error(
            `Required channel attributes not owned by these specs are present: ${names}. ` +
                'Channel creation cannot complete until each has a value. Delete them, or turn off Required, and re-run.',
        );
    }
}

/**
 * Creates a user, adds it to the team and channel, and makes it the channel admin. Editing attributes in Channel Info
 * and Channel Settings is admin-only, whatever an attribute's own setter tier says.
 */
export async function promoteToChannelAdmin(
    pw: PlaywrightExtended,
    adminClient: Client4,
    team: Team,
    channelId: string,
    prefix: string,
) {
    const channelAdmin = await pw.createNewUserProfile(adminClient, {prefix});
    await adminClient.addToTeam(team.id, channelAdmin.id);
    await adminClient.addToChannel(channelAdmin.id, channelId);
    await adminClient.updateChannelMemberSchemeRoles(channelId, channelAdmin.id, true, true);
    return channelAdmin;
}
