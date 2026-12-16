// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {ClientError} from '@mattermost/client';
import type {PropertyField} from '@mattermost/types/properties';

import {Client4} from 'mattermost-redux/client';

import ModalController from 'components/modal_controller';

import {act, fireEvent, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import ClassificationAttribute from './classification_attribute';

const mockSetNavigationBlocked = jest.fn();
jest.mock('actions/admin_actions', () => ({
    setNavigationBlocked: (blocked: boolean) => {
        mockSetNavigationBlocked(blocked);
        return {type: 'SET_NAVIGATION_BLOCKED', blocked};
    },
}));

const TEMPLATE: PropertyField = {
    id: 'template_field_id_123456789',
    group_id: 'group_id_1234567890123456',
    name: 'classification',
    type: 'rank',
    target_type: 'system',
    target_id: '',
    object_type: 'template',
    attrs: {
        options: [
            {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
            {id: 'lvl2', name: 'SECRET', color: '#C8102E', rank: 2},
        ],
    },
    create_at: 1,
    update_at: 1,
    delete_at: 0,
} as unknown as PropertyField;

function channelField(attrs: Record<string, unknown> = {}): PropertyField {
    return {
        ...TEMPLATE,
        id: 'channel_field_id_1234567890',
        object_type: 'channel',
        linked_field_id: TEMPLATE.id,
        permission_values: 'admin',
        attrs,
    } as unknown as PropertyField;
}

// The `clearance` user field Classification Markings links to the template. Its
// name is not the template's, which is the only reason this page has to show it.
function userField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        ...TEMPLATE,
        id: 'user_field_id_123456789012',
        name: 'clearance',
        object_type: 'user',
        linked_field_id: TEMPLATE.id,
        attrs: {},
        ...overrides,
    } as unknown as PropertyField;
}

// The page loads the template, the channel field, and the template's other linked
// fields with one paged call per object type.
function mockLoad(existingChannelField?: PropertyField, linkedUserFields: PropertyField[] = []) {
    return jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
        if (objectType === 'template') {
            return [TEMPLATE];
        }
        if (objectType === 'user') {
            return linkedUserFields;
        }
        return existingChannelField ? [existingChannelField] : [];
    });
}

const SYSTEM_FIELD = {
    ...TEMPLATE,
    id: 'system_field_id_1234567890',
    object_type: 'system',
    linked_field_id: TEMPLATE.id,
    attrs: {},
} as unknown as PropertyField;

function mockLoadWithServer(systemField: PropertyField | undefined, levelId?: string) {
    jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue(
        levelId && systemField ? [{field_id: systemField.id, value: levelId}] as never : [],
    );
    return jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
        if (objectType === 'template') {
            return [TEMPLATE];
        }
        if (objectType === 'system') {
            return systemField ? [systemField] : [];
        }
        return [];
    });
}

// Channels needs an Enterprise Advanced licence as well as its flag, or
// useAllowedResourceTypes leaves the channel scope out of the linked-field
// lookup altogether -- which would make every "no channel row" assertion below
// true for the wrong reason.
function render() {
    return renderWithContext(
        <>
            <ClassificationAttribute/>
            <ModalController/>
        </>,
        {entities: {general: {
            config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'},
            license: {IsLicensed: 'true', SkuShortName: 'advanced'},
        }}},
    );
}

// Add resource always opens a menu, and its item acts once the menu closes, so
// wait for the added row before going on.
async function addFromMenu(type: 'channel' | 'post') {
    await userEvent.click(await screen.findByTestId('appliesToAddResource'));
    await userEvent.click(await screen.findByTestId(`appliesToAddResource-${type}`));
    await screen.findByTestId(type === 'channel' ? 'channelsResourceRow' : 'attributeAppliesToRow-post');
}

describe('ClassificationAttribute', () => {
    beforeEach(() => {
        jest.clearAllMocks();

        // The Channels row's missing-values banner (MM-70717) fetches on
        // every render; stub it to zero so it never blocks the Required
        // toggle in the tests below, none of which are about that fetch.
        jest.spyOn(Client4, 'getChannelAttributeComplianceSummary').mockResolvedValue({
            required: false,
            missing_channel_count: 0,
            shared_channel_count: 0,
            unique_admin_count: 0,
            channels_without_admin_count: 0,
            message_preview: '',
            notify_cooldown_ms: 0,
        });
    });

    it('shows the definition without offering any way to edit it', async () => {
        mockLoad();

        render();

        expect(await screen.findByRole('heading', {name: 'Edit Classification Attribute'})).toBeInTheDocument();
        expect(await screen.findByTestId('classificationAttributeName')).toHaveValue('Classification');
        expect(screen.getByTestId('classificationAttributeName')).toBeDisabled();
        expect(screen.getByTestId('classificationAttributeUniqueName')).toHaveTextContent('classification');
        expect(screen.getByTestId('classificationAttributeType')).toHaveTextContent('Ranked');
        expect(screen.getByTestId('classificationAttributeType')).toBeDisabled();
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('1');
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('UNCLASSIFIED');
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('2');
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('SECRET');
        expect(screen.getByText('Presets and marking colors are configured on Classification Markings.')).toBeInTheDocument();
        expect(screen.getByTestId('classificationAttributeMarkingsLink')).toHaveAttribute(
            'href',
            '/admin_console/site_config/classification_markings',
        );
        expect(screen.getByTestId('classificationAttributeMarkingsLink')).toHaveTextContent('Open');
    });

    it('paints option chips with contrasting text so a bright marking stays readable', async () => {
        jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            if (objectType === 'template') {
                return [{
                    ...TEMPLATE,
                    attrs: {
                        options: [
                            {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
                            {id: 'lvl2', name: 'TOP SECRET//SCI', color: '#FFCC00', rank: 2},
                        ],
                    },
                } as PropertyField];
            }
            return [];
        });

        render();

        const chips = await screen.findAllByText(/UNCLASSIFIED|TOP SECRET\/\/SCI/);
        expect(chips[0].closest('.ClassificationAttribute__optionChip')).toHaveStyle({color: '#FFFFFF'});
        expect(chips[1].closest('.ClassificationAttribute__optionChip')).toHaveStyle({color: '#000000'});
    });

    it('says so when classification has not been set up yet', async () => {
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValue([]);

        render();

        expect(await screen.findByTestId('classificationAttributeMissing')).toBeInTheDocument();
        expect(screen.queryByTestId('classificationAttributeName')).not.toBeInTheDocument();
    });

    it('refuses to describe a wrong-typed template named classification', async () => {
        // * The name alone is not this feature's: a text attribute called
        // `classification` belongs to Attribute Management, and rendering it here
        // would label it "Ranked" and let Save attach channel settings to it.
        jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            return objectType === 'template' ? [{...TEMPLATE, type: 'text', attrs: {}} as PropertyField] : [];
        });

        render();

        expect(await screen.findByTestId('classificationAttributeConflict')).toHaveTextContent(
            'An attribute named "classification" already exists but is not part of classification.',
        );
        expect(screen.queryByTestId('classificationAttributeType')).not.toBeInTheDocument();
        expect(screen.queryByTestId('saveSetting')).not.toBeInTheDocument();
    });

    it('refuses to adopt a channel field named classification that is linked elsewhere', async () => {
        // * Its options come from whatever template it is linked to, so the Applies-to
        // card would be editing another attribute's channel behaviour.
        mockLoad({...channelField(), linked_field_id: 'some_other_template_id'});

        render();

        expect(await screen.findByTestId('classificationAttributeConflict')).toBeInTheDocument();
        expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument();
        expect(screen.queryByTestId('saveSetting')).not.toBeInTheDocument();
    });

    it('treats a 404 from the property routes as absent rather than broken', async () => {
        // How those routes say "no such field", and both loads have legitimate reasons
        // to hit it: classification may not be set up, or set up without applying to
        // channels. Surfacing an error here told an admin the page was broken.
        const notFound = new ClientError('https://example.com', {
            message: 'Not found',
            status_code: 404,
            url: '/api/v4/properties/groups/access_control/template/fields',
        });
        jest.spyOn(Client4, 'getPropertyFields').mockRejectedValue(notFound);

        render();

        expect(await screen.findByTestId('classificationAttributeMissing')).toBeInTheDocument();
        expect(screen.queryByTestId('classificationAttributeLoadError')).not.toBeInTheDocument();
    });

    it('shows the channel field as absent when only that lookup 404s', async () => {
        const notFound = new ClientError('https://example.com', {
            message: 'Not found',
            status_code: 404,
            url: '/api/v4/properties/groups/access_control/channel/fields',
        });
        jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            if (objectType === 'template') {
                return [TEMPLATE];
            }
            throw notFound;
        });

        render();

        // Classification exists, it just does not apply to channels yet.
        expect(await screen.findByTestId('appliesToAddResource')).toBeInTheDocument();
        expect(screen.queryByTestId('classificationAttributeLoadError')).not.toBeInTheDocument();
    });

    it('surfaces the server message when a load genuinely fails', async () => {
        // Suppress the expected console.error from the load failure this test triggers.
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});

        jest.spyOn(Client4, 'getPropertyFields').mockRejectedValue(new ClientError('https://example.com', {
            message: 'Property group not found.',
            status_code: 500,
            url: '/api/v4/properties/groups/access_control/template/fields',
        }));

        render();

        // The canned copy cannot say which call failed, so the reason is shown.
        expect(await screen.findByTestId('classificationAttributeLoadError')).toHaveTextContent('Property group not found.');

        consoleSpy.mockRestore();
    });

    it('reads an existing channel field back into the row', async () => {
        mockLoad(channelField({required: true, actions: ['display_label_header']}));

        render();

        expect(await screen.findByTestId('channelsResourceRow')).toBeInTheDocument();
        expect(screen.getByTestId('channelsResourceRowSummary')).toHaveTextContent('Required · Display: Header');
        expect(screen.getByTestId('channelsResourceLocation-display_label_header')).toBeChecked();
    });

    it('offers Add resource when classification does not apply to channels', async () => {
        mockLoad();

        render();

        expect(await screen.findByTestId('appliesToAddResource')).toBeInTheDocument();
        expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument();
    });

    it('gives the linked user field a home under the name it actually carries', async () => {
        // Attribute Management lists no row for a linked field, so the `clearance`
        // name Classification Markings created is otherwise nowhere to be found.
        mockLoad(undefined, [userField()]);

        render();

        const rows = within(await screen.findByTestId('appliesToReadOnlyResources')).getAllByRole('listitem');
        expect(rows).toHaveLength(1);
        expect(rows[0]).toHaveTextContent('Applied to Users as clearance');

        // Not the template's own name: the two differ, which is the point of the row.
        expect(rows[0]).not.toHaveTextContent('classification');
    });

    it('leaves the channel field out of the read-only list, since its own editable row already represents it', async () => {
        const getPropertyFields = mockLoad(channelField({required: true, actions: ['display_label_header']}), [userField()]);

        render();

        expect(await screen.findByTestId('channelsResourceRow')).toBeInTheDocument();

        // A check on the fixture rather than on behaviour: channel is among the
        // scopes the linked-field lookup lists (that call passes no target id,
        // unlike the by-name channel lookup), so the template's channel field
        // really does come back and really is being excluded below.
        expect(getPropertyFields).toHaveBeenCalledWith('access_control', 'channel', expect.objectContaining({targetType: 'system'}));

        const rows = within(screen.getByTestId('appliesToReadOnlyResources')).getAllByRole('listitem');
        expect(rows).toHaveLength(1);
        expect(rows[0]).toHaveTextContent('Applied to Users as clearance');
    });

    it('keeps the empty state when the template applies to nothing yet', async () => {
        mockLoad();

        render();

        expect(await screen.findByTestId('appliesToEmpty')).toBeInTheDocument();
        expect(screen.queryByTestId('appliesToReadOnlyResources')).not.toBeInTheDocument();
    });

    it('treats a 404 from the linked-field listing as nothing linked', async () => {
        // Same convention as the two lookups above: 404 is how the property routes
        // say "no such field", not that the page is broken. The empty state alone
        // would also hold without that convention, so the spy is what separates
        // "handled" from "logged as a failure and rendered the same way".
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});

        const notFound = new ClientError('https://example.com', {
            message: 'Not found',
            status_code: 404,
            url: '/api/v4/properties/groups/access_control/user/fields',
        });
        jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            if (objectType === 'template') {
                return [TEMPLATE];
            }
            if (objectType === 'user') {
                throw notFound;
            }
            return [];
        });

        render();

        expect(await screen.findByTestId('appliesToEmpty')).toBeInTheDocument();
        expect(screen.queryByTestId('appliesToReadOnlyResources')).not.toBeInTheDocument();
        expect(screen.queryByTestId('classificationAttributeLoadError')).not.toBeInTheDocument();
        expect(consoleSpy).not.toHaveBeenCalled();
    });

    it('keeps the page usable when the linked-field listing genuinely fails, and loses only its rows', async () => {
        // That listing decides one read-only sentence and nothing else on the page,
        // so it runs outside the load the page waits on: inside it, any non-404 from
        // the user or post scope would replace the levels, the channel row and Save
        // with the load-error screen.
        const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});

        const existingChannelField = channelField({required: true, actions: ['display_label_header']});
        const getPropertyFields = jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            if (objectType === 'template') {
                return [TEMPLATE];
            }
            if (objectType === 'user') {
                throw new ClientError('https://example.com', {
                    message: 'Internal Server Error',
                    status_code: 500,
                    url: '/api/v4/properties/groups/access_control/user/fields',
                });
            }
            return [existingChannelField];
        });

        render();

        // The listing runs in its own effect, so the page can be on screen before it
        // has failed -- waiting on the page alone would make the "no read-only rows"
        // assertion below a statement about the state the page starts in.
        await waitFor(() => {
            expect(getPropertyFields).toHaveBeenCalledWith('access_control', 'user', expect.objectContaining({targetType: 'system'}));
        });
        await act(async () => {});

        // Everything the page is for, none of which the failed listing has any say
        // over. Spelled out rather than left to the load-error check alone, because
        // the error screen is not the only way this could go wrong.
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('UNCLASSIFIED');
        expect(screen.getByTestId('classificationAttributeLevels')).toHaveTextContent('SECRET');
        expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument();
        expect(screen.getByTestId('channelsResourceRowSummary')).toHaveTextContent('Required · Display: Header');
        expect(screen.getByTestId('saveSetting')).toBeInTheDocument();
        expect(screen.getByTestId('classificationAttributeCancelLink')).toBeInTheDocument();
        expect(screen.queryByTestId('classificationAttributeLoadError')).not.toBeInTheDocument();

        // The only casualty. The same fixture plus a listed user field produces the
        // row in the test above, so its absence here is the failure and nothing else.
        expect(screen.queryByTestId('appliesToReadOnlyResources')).not.toBeInTheDocument();
        expect(screen.queryByText(/Applied to Users as/)).not.toBeInTheDocument();

        consoleSpy.mockRestore();
    });

    it('creates the channel field when the resource is added and saved', async () => {
        mockLoad();
        const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(channelField());

        render();

        await addFromMenu('channel');
        await userEvent.click(screen.getByTestId('channelsResourceLocation-display_label_header'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        await waitFor(() => {
            expect(createSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                expect.objectContaining({
                    linked_field_id: TEMPLATE.id,
                    permission_values: 'admin',
                    attrs: {actions: ['display_label_header']},
                }),
            );
        });
    });

    it('keeps Save inert until something actually changes', async () => {
        // Every save is a full write of the channel keys, so an idle click would
        // rewrite the field with what it already holds.
        mockLoad(channelField({required: true, actions: ['display_label_header']}));
        const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());

        render();

        await waitFor(() => expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument());
        expect(screen.getByTestId('saveSetting')).toBeDisabled();

        await userEvent.click(screen.getByTestId('channelsResourceRequired-button'));
        expect(screen.getByTestId('saveSetting')).toBeEnabled();

        await userEvent.click(screen.getByTestId('saveSetting'));

        // Back to inert once the write lands, which is what the e2e helper waits on.
        await waitFor(() => expect(patchSpy).toHaveBeenCalled());
        await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
    });

    it('patches an existing field rather than creating a second one', async () => {
        // The off states are written explicitly because the server merges attrs; the
        // shape of that patch is covered in channel_field_payload.test.
        mockLoad(channelField({required: true, actions: ['display_label_header']}));
        const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
        const createSpy = jest.spyOn(Client4, 'createPropertyField');

        render();

        await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
        await userEvent.click(screen.getByTestId('channelsResourceLocation-display_label_header'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        await waitFor(() => {
            expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                'channel_field_id_1234567890',
                {attrs: {required: false, change_policy: 'any', actions: []}},
            );
        });
        expect(createSpy).not.toHaveBeenCalled();
    });

    it('asks before removing the resource, and does nothing when cancelled', async () => {
        mockLoad(channelField({actions: ['display_label_header']}));
        const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

        render();

        await userEvent.click(await screen.findByTestId('channelsResourceRowRemove'));

        expect(await screen.findByText('Stop applying Classification to channels?')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));

        expect(deleteSpy).not.toHaveBeenCalled();
        expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument();
    });

    it('deletes the channel field once the removal is confirmed', async () => {
        mockLoad(channelField({actions: ['display_label_header']}));
        const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

        render();

        await userEvent.click(await screen.findByTestId('channelsResourceRowRemove'));
        await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));

        await waitFor(() => {
            expect(deleteSpy).toHaveBeenCalledWith('access_control', 'channel', 'channel_field_id_1234567890');
        });
        await waitFor(() => {
            expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument();
        });
    });

    it('surfaces a failed save and keeps the form as it was', async () => {
        mockLoad(channelField({actions: ['display_label_header']}));
        jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new Error('nope'));

        render();

        await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(await screen.findByTestId('classificationAttributeSaveError')).toBeInTheDocument();
        expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument();
    });

    describe('with value rules enabled', () => {
        function renderWithRules(license = 'advanced') {
            return renderWithContext(
                <>
                    <ClassificationAttribute/>
                    <ModalController/>
                </>,
                {entities: {general: {
                    config: {
                        FeatureFlagChannelAttributes: 'true',
                        FeatureFlagPropertyFieldBounds: 'true',
                        FeatureFlagPropertyFieldPermissionsV3: 'true',
                    },
                    license: {IsLicensed: 'true', SkuShortName: license},
                }}},
            );
        }

        // Add stays disabled until the server-field lookup settles, and a click
        // on a disabled button does nothing, so wait for it.
        async function clickAdd() {
            const add = await screen.findByTestId('appliesToAddResource');
            await waitFor(() => expect(add).toBeEnabled());
            await userEvent.click(add);
            await userEvent.click(await screen.findByTestId('appliesToAddResource-channel'));
            await screen.findByTestId('channelsResourceRow');
        }

        it('starts a new Channels binding capped by the server, and saves the cap', async () => {
            mockLoadWithServer(SYSTEM_FIELD, 'lvl2');
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(channelField());

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());

            await clickAdd();

            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
            expect(screen.getByText(/A channel can't be set above the server level, SECRET\./)).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledWith('access_control', 'channel', expect.objectContaining({
                bounds: [{operator: 'at_or_below', reference: 'parent'}],
                mutability: 'mutable',
            })));
            expect(createSpy.mock.calls[0][2]).not.toHaveProperty('attrs.change_policy');
        });

        it('lists the channels above the server when the limit is refused', async () => {
            jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([{field_id: SYSTEM_FIELD.id, value: 'lvl1'}] as never);
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                if (objectType === 'template') {
                    return [TEMPLATE];
                }
                if (objectType === 'system') {
                    return [SYSTEM_FIELD];
                }
                return objectType === 'channel' ? [channelField()] : [];
            });
            const refusal = '1 stored values already break this rule, for example on c1. Change those values first.';
            jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
                message: refusal,
                server_error_id: 'app.property_field.bounds_stored_values.app_error',
                status_code: 409,
                url: '',
            }));
            const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({
                total_count: 1,
                target_type_counts: {channel: 1},
                breaches: [{field_id: 'channel_field_id_1234567890', target_type: 'channel', target_id: 'c1', value: 'lvl2'}],
                targets: {c1: {name: 'ops', display_name: 'Ops', type: 'O', team_id: 't1', team_display_name: 'Team One'}},
            });

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());
            await userEvent.click(await screen.findByTestId('channelValueLimitButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Can\'t be higher than the server'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByText('1 channel is above UNCLASSIFIED')).toBeInTheDocument();
            expect(getBreaches).toHaveBeenCalledWith('access_control', {field: {id: 'channel_field_id_1234567890', bounds: [{operator: 'at_or_below', reference: 'parent'}], mutability: 'mutable'}}, 'channel', 0, 1);

            // The notice replaces the server's message, which says the same with raw IDs; a short line by Save says it failed.
            expect(screen.getByTestId('classificationAttributeSaveError')).toHaveTextContent('The Limit or Changing the value setting couldn\'t be saved. Lower the channels or posts above the limit first.');
            expect(screen.getByTestId('classificationAttributeSaveError')).not.toHaveTextContent(refusal);

            await userEvent.click(screen.getByRole('button', {name: 'Review channels'}));
            const modal = await screen.findByTestId('channelsAboveLevelModal');
            expect(await within(modal).findByText('Ops')).toBeInTheDocument();
            expect(within(modal).getByText('Team One')).toBeInTheDocument();
            expect(within(modal).getByText('SECRET')).toBeInTheDocument();
        });

        it('drops the refused limit\'s report once the Channels resource is removed', async () => {
            jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([{field_id: SYSTEM_FIELD.id, value: 'lvl1'}] as never);
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                if (objectType === 'template') {
                    return [TEMPLATE];
                }
                if (objectType === 'system') {
                    return [SYSTEM_FIELD];
                }
                return objectType === 'channel' ? [channelField()] : [];
            });
            jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
                message: 'refused',
                server_error_id: 'app.property_field.bounds_stored_values.app_error',
                status_code: 409,
                url: '',
            }));
            jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({
                total_count: 1,
                target_type_counts: {channel: 1},
                breaches: [{field_id: 'channel_field_id_1234567890', target_type: 'channel', target_id: 'c1', value: 'lvl2'}],
                targets: null,
            });
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());
            await userEvent.click(await screen.findByTestId('channelValueLimitButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Can\'t be higher than the server'}));
            await userEvent.click(screen.getByTestId('saveSetting'));
            expect(await screen.findByText('1 channel is above UNCLASSIFIED')).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelsResourceRowRemove'));
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));
            await waitFor(() => expect(deleteSpy).toHaveBeenCalled());
            await waitFor(() => expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument());

            // The re-added row starts capped by the server, which is where the old notice would show.
            await clickAdd();
            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
            expect(screen.queryByText('1 channel is above UNCLASSIFIED')).not.toBeInTheDocument();
            expect(screen.getByText(/A channel can't be set above the server level, UNCLASSIFIED\./)).toBeInTheDocument();
        });

        it.each([
            ['finds only users above the level', () => Promise.resolve({total_count: 2, target_type_counts: {user: 2}, breaches: [], targets: null})],
            ['fails', () => Promise.reject(new Error('network'))],
        ])('shows the server\'s message for a refused limit when the breaches read %s', async (_name, read) => {
            jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([{field_id: SYSTEM_FIELD.id, value: 'lvl1'}] as never);
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                if (objectType === 'template') {
                    return [TEMPLATE];
                }
                if (objectType === 'system') {
                    return [SYSTEM_FIELD];
                }
                return objectType === 'channel' ? [channelField()] : [];
            });
            const refusal = '2 stored values already break this rule, for example on u1, u2. Change those values first.';
            jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
                message: refusal,
                server_error_id: 'app.property_field.bounds_stored_values.app_error',
                status_code: 409,
                url: '',
            }));
            const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockImplementation(read as never);

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());
            await userEvent.click(await screen.findByTestId('channelValueLimitButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Can\'t be higher than the server'}));
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByTestId('classificationAttributeSaveError')).toHaveTextContent(refusal);
            expect(getBreaches).toHaveBeenCalled();
            expect(screen.queryByRole('button', {name: 'Review channels'})).not.toBeInTheDocument();
        });

        it('names the server level when the limit is removed', async () => {
            mockLoadWithServer(SYSTEM_FIELD, 'lvl2');

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());
            await clickAdd();
            await userEvent.click(screen.getByTestId('channelValueLimitButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'No limit'}));

            expect(screen.getByText(/higher than SECRET, the highest level/)).toBeInTheDocument();
        });

        it('shows the System row read-only, with the level and a link to Classification Markings', async () => {
            mockLoadWithServer(SYSTEM_FIELD, 'lvl2');

            renderWithRules();

            const row = await screen.findByTestId('appliesToSystemResource');
            await waitFor(() => expect(row).toHaveTextContent('Applied to System, set to SECRET on Classification Markings'));
            expect(within(row).getByRole('link', {name: 'Classification Markings'})).toHaveAttribute('href', '/admin_console/site_config/classification_markings');
            expect(within(row).queryByRole('button')).not.toBeInTheDocument();
        });

        it('says when the server has no level', async () => {
            mockLoadWithServer(SYSTEM_FIELD);

            renderWithRules();

            expect(await screen.findByTestId('appliesToSystemResource')).toHaveTextContent('Applied to System, with no level set on Classification Markings');
        });

        it('finds the server field by its link, even under a name Classification Markings would not adopt', async () => {
            mockLoadWithServer({...SYSTEM_FIELD, name: 'renamed'} as PropertyField, 'lvl1');

            renderWithRules();

            expect(await screen.findByTestId('appliesToSystemResource')).toHaveTextContent('set to UNCLASSIFIED');
            await clickAdd();
            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
        });

        it('ignores a system field named classification that is linked elsewhere', async () => {
            mockLoadWithServer({...SYSTEM_FIELD, linked_field_id: 'another_template_id_12345'} as PropertyField, 'lvl2');

            renderWithRules();
            await clickAdd();

            expect(screen.queryByTestId('appliesToSystemResource')).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelValueLimitButton')).not.toBeInTheDocument();
        });

        it('starts with no limit, and offers none, when the server has no level field', async () => {
            mockLoadWithServer(undefined);

            renderWithRules();
            await clickAdd();

            expect(screen.queryByTestId('channelValueLimitButton')).not.toBeInTheDocument();
        });

        it('keeps Add disabled until the server-field lookup settles, so the row starts capped', async () => {
            let resolveValues: (values: never) => void = () => {};
            mockLoadWithServer(SYSTEM_FIELD);
            jest.spyOn(Client4, 'getSystemPropertyValues').mockReturnValue(new Promise((resolve) => {
                resolveValues = resolve;
            }) as never);

            renderWithRules();
            await waitFor(() => expect(Client4.getSystemPropertyValues).toHaveBeenCalled());
            expect(screen.getByTestId('appliesToAddResource')).toBeDisabled();

            await act(async () => resolveValues([{field_id: SYSTEM_FIELD.id, value: 'lvl2'}] as never));
            await clickAdd();

            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
        });

        it('enables Add uncapped when the server-field lookup fails', async () => {
            jest.spyOn(console, 'error').mockImplementation(() => {});
            mockLoadWithServer(SYSTEM_FIELD);
            jest.spyOn(Client4, 'getSystemPropertyValues').mockRejectedValue(new Error('boom'));

            renderWithRules();
            await clickAdd();

            expect(screen.queryByTestId('channelValueLimitButton')).not.toBeInTheDocument();
        });

        it('doesn\'t wait for the lookup without an Enterprise Advanced license', async () => {
            mockLoadWithServer(SYSTEM_FIELD);
            jest.spyOn(Client4, 'getSystemPropertyValues').mockReturnValue(new Promise(() => {}) as never);

            renderWithRules('professional');

            expect(await screen.findByTestId('appliesToAddResource')).toBeEnabled();
        });
    });

    it('doesn\'t wait for a server-field lookup with value rules off', async () => {
        mockLoadWithServer(SYSTEM_FIELD, 'lvl2');
        const getSystemPropertyValues = jest.spyOn(Client4, 'getSystemPropertyValues');

        render();

        expect(await screen.findByTestId('appliesToAddResource')).toBeEnabled();
        expect(getSystemPropertyValues).not.toHaveBeenCalled();
        expect(screen.queryByTestId('appliesToSystemResource')).not.toBeInTheDocument();
    });

    it("shows the server's message and turns Required back off when channel creators can't set the attribute", async () => {
        mockLoad(channelField({actions: ['display_label_header']}));
        jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
            message: "Channel creators can't set this attribute, so it can't be required.",
            server_error_id: 'app.property_field.required_unfillable.app_error',
            status_code: 400,
            url: 'https://example.com/api/v4/properties',
        }));

        render();

        await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
        expect(screen.getByTestId('channelsResourceRequired-button')).toBeChecked();
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(await screen.findByTestId('classificationAttributeSaveError')).toHaveTextContent("Channel creators can't set this attribute, so it can't be required.");
        expect(screen.getByTestId('channelsResourceRequired-button')).not.toBeChecked();
    });

    it('keeps a stored Required on when a save of the field is refused because channel creators cannot set it', async () => {
        mockLoad(channelField({required: true, actions: ['display_label_header']}));
        jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
            message: "Channel creators can't set this attribute, so it can't be required.",
            server_error_id: 'app.property_field.required_unfillable.app_error',
            status_code: 400,
            url: 'https://example.com/api/v4/properties',
        }));

        render();

        expect(await screen.findByTestId('channelsResourceRequired-button')).toBeChecked();
        await userEvent.click(screen.getByLabelText('Header'));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(await screen.findByTestId('classificationAttributeSaveError')).toBeInTheDocument();
        expect(screen.getByTestId('channelsResourceRequired-button')).toBeChecked();
    });

    it('warns about a required field channel creators cannot set', async () => {
        mockLoad({...channelField({required: true, actions: ['display_label_header']}), permission_values: 'sysadmin'});

        render();

        expect(await screen.findByTestId('requiredUnfillableWarning')).toHaveTextContent("Channel creators can't set this attribute");
    });
});

describe('ClassificationAttribute posts', () => {
    function postField(): PropertyField {
        return {
            ...TEMPLATE,
            id: 'post_field_id_12345678901',
            object_type: 'post',
            linked_field_id: TEMPLATE.id,
            permission_values: 'creator',
            attrs: {},
        } as unknown as PropertyField;
    }

    // Unlike mockLoad, answers each scope on its own, so a post scope can hold a
    // field without the channel scope seeing it.
    function mockScopes({channel, post}: {channel?: PropertyField; post?: PropertyField} = {}) {
        return jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
            switch (objectType) {
            case 'template':
                return [TEMPLATE];
            case 'channel':
                return channel ? [channel] : [];
            case 'post':
                return post ? [post] : [];
            default:
                return [];
            }
        });
    }

    function renderPosts({postAttributes = true, valueRules = false}: {postAttributes?: boolean; valueRules?: boolean} = {}) {
        return renderWithContext(
            <>
                <ClassificationAttribute/>
                <ModalController/>
            </>,
            {entities: {general: {
                config: {
                    FeatureFlagChannelAttributes: 'true',
                    FeatureFlagChannelAttributesRequired: 'true',
                    FeatureFlagPostAttributes: postAttributes ? 'true' : 'false',
                    ...(valueRules ? {FeatureFlagPropertyFieldBounds: 'true', FeatureFlagPropertyFieldPermissionsV3: 'true'} : {}),
                },
                license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            }}},
        );
    }

    beforeEach(() => {
        jest.clearAllMocks();
        jest.spyOn(Client4, 'getChannelAttributeComplianceSummary').mockResolvedValue({
            required: false,
            missing_channel_count: 0,
            shared_channel_count: 0,
            unique_admin_count: 0,
            channels_without_admin_count: 0,
            message_preview: '',
            notify_cooldown_ms: 0,
        });
    });

    describe('loading', () => {
        it('shows the Posts row for a linked post field, and not as a read-only row', async () => {
            mockScopes({post: postField()});

            renderPosts();

            expect(await screen.findByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(screen.queryByTestId('appliesToReadOnlyResources')).not.toBeInTheDocument();
        });

        it('offers Posts in Add resource when no post field exists', async () => {
            mockScopes({channel: channelField()});

            renderPosts();

            expect(await screen.findByTestId('channelsResourceRow')).toBeInTheDocument();
            expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument();

            // Posts is the only free type, so the menu offers it alone.
            await addFromMenu('post');
            expect(await screen.findByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });
    });

    describe('adding and saving', () => {
        it('creates the post field on Save, and leaves the page clean', async () => {
            mockScopes({channel: channelField()});

            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();

            await addFromMenu('post');

            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(createSpy).not.toHaveBeenCalled();

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => {
                expect(createSpy).toHaveBeenCalledWith(
                    'access_control',
                    'post',
                    expect.objectContaining({
                        name: 'classification',
                        type: 'rank',
                        target_type: 'system',
                        target_id: '',
                        linked_field_id: TEMPLATE.id,
                        permission_values: 'creator',
                    }),
                );
            });
            const payload = createSpy.mock.calls[0][2];
            expect(payload.attrs?.display_name).toBe('Classification');
            expect(payload.attrs).not.toHaveProperty('options');

            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(false);
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });

        it('blocks navigation once Posts is added, and removing the unsaved row asks nothing and deletes nothing', async () => {
            mockScopes({channel: channelField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts();

            await addFromMenu('post');
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(true);

            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));

            expect(screen.queryByTestId('removePostResourceModal')).not.toBeInTheDocument();
            expect(deleteSpy).not.toHaveBeenCalled();
            expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument();
        });

        it('keeps the row pending and shows the server message when the create fails, then retries', async () => {
            mockScopes({channel: channelField()});

            const createSpy = jest.spyOn(Client4, 'createPropertyField').
                mockRejectedValueOnce(new ClientError('https://example.com', {
                    message: 'Post field limit reached',
                    status_code: 400,
                    url: '/api/v4/properties/groups/access_control/post/fields',
                })).
                mockResolvedValueOnce(postField());

            renderPosts();

            await addFromMenu('post');
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByTestId('classificationAttributeSaveError')).toHaveTextContent('Post field limit reached');
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(screen.getByTestId('saveSetting')).toBeEnabled();

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(2));
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
            expect(screen.queryByTestId('classificationAttributeSaveError')).not.toBeInTheDocument();
        });

        it('creates the channel field first, and no post field when that fails', async () => {
            mockScopes();
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockRejectedValue(new Error('channel nope'));

            renderPosts();

            // Channels and Posts are both free, so the menu offers both.
            await addFromMenu('channel');
            await screen.findByTestId('channelsResourceRow');
            await waitFor(() => expect(screen.queryByTestId('appliesToAddResource-post')).not.toBeInTheDocument());

            // Posts is the only free type left.
            await addFromMenu('post');
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByTestId('classificationAttributeSaveError')).toBeInTheDocument();
            expect(createSpy).toHaveBeenCalledTimes(1);
            expect(createSpy.mock.calls[0][1]).toBe('channel');
        });

        it('creates both fields in one Save, channel first', async () => {
            mockScopes();
            const createSpy = jest.spyOn(Client4, 'createPropertyField').
                mockResolvedValueOnce(channelField()).
                mockResolvedValueOnce(postField());

            renderPosts();

            await addFromMenu('channel');
            await screen.findByTestId('channelsResourceRow');
            await waitFor(() => expect(screen.queryByTestId('appliesToAddResource-post')).not.toBeInTheDocument());

            // Posts is the only free type left.
            await addFromMenu('post');
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(2));
            expect(createSpy.mock.calls.map((call) => call[1])).toEqual(['channel', 'post']);
        });
        it('keeps Add resource disabled until the linked-field listing answers', async () => {
            let answerPostListing: (fields: PropertyField[]) => void = () => {};
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                switch (objectType) {
                case 'template':
                    return [TEMPLATE];
                case 'channel':
                    return [channelField()];
                case 'post':
                    return new Promise<PropertyField[]>((resolve) => {
                        answerPostListing = resolve;
                    });
                default:
                    return [];
                }
            });
            jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();

            // A Posts row added before the listing answers would not know about a
            // stored post field.
            expect(await screen.findByTestId('appliesToAddResource')).toBeDisabled();

            await act(async () => {
                answerPostListing([]);
            });
            await waitFor(() => expect(screen.getByTestId('appliesToAddResource')).toBeEnabled());

            await addFromMenu('post');
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());

            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(screen.queryByTestId('appliesToAddResource')).not.toBeInTheDocument();
        });

        it('goes back to clean when an unsaved Posts row is removed and nothing else changed', async () => {
            mockScopes({channel: channelField()});

            renderPosts();

            await addFromMenu('post');
            expect(screen.getByTestId('saveSetting')).toBeEnabled();

            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(false);
        });

        it('stays dirty when an unsaved Posts row is removed after Channels was edited', async () => {
            mockScopes({channel: channelField()});

            renderPosts();

            await addFromMenu('post');
            await userEvent.click(screen.getByTestId('channelsResourceRequired-button'));

            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));

            expect(screen.getByTestId('saveSetting')).toBeEnabled();
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(true);
        });
    });

    describe('saving with a saved channel field', () => {
        async function addPosts() {
            await addFromMenu('post');
        }

        it('creates the post field without patching an unedited channel field', async () => {
            mockScopes({channel: channelField()});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();
            await addPosts();
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
            expect(createSpy.mock.calls[0][1]).toBe('post');
            expect(patchSpy).not.toHaveBeenCalled();
        });

        it('does not patch the channel field when retrying a failed post create', async () => {
            mockScopes({channel: channelField()});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
            const createSpy = jest.spyOn(Client4, 'createPropertyField').
                mockRejectedValueOnce(new Error('post nope')).
                mockResolvedValueOnce(postField());

            renderPosts();
            await addPosts();
            await userEvent.click(screen.getByTestId('saveSetting'));
            expect(await screen.findByTestId('classificationAttributeSaveError')).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(2));
            expect(patchSpy).not.toHaveBeenCalled();
        });

        it('does not patch the channel field again when retrying a failed post create after both changed', async () => {
            mockScopes({channel: channelField({required: true})});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
            const createSpy = jest.spyOn(Client4, 'createPropertyField').
                mockRejectedValueOnce(new Error('post nope')).
                mockResolvedValueOnce(postField());

            renderPosts();
            await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
            await addPosts();
            await userEvent.click(screen.getByTestId('saveSetting'));
            expect(await screen.findByTestId('classificationAttributeSaveError')).toBeInTheDocument();
            expect(patchSpy).toHaveBeenCalledTimes(1);

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(2));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });

        it('patches the channel field once and creates the post field when both changed', async () => {
            mockScopes({channel: channelField({required: true})});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();
            await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
            await addPosts();
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });

        it('does not patch the channel field again in a Posts-only save after a Channels save', async () => {
            mockScopes({channel: channelField({required: true})});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();
            await userEvent.click(await screen.findByTestId('channelsResourceRequired-button'));
            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());

            await addPosts();
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });
    });

    describe('removing saved Channels with Posts pending', () => {
        it('keeps Save enabled for the unsaved Posts, and Save creates the post field', async () => {
            mockScopes({channel: channelField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts();
            await addFromMenu('post');
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelsResourceRowRemove'));
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));
            await waitFor(() => {
                expect(deleteSpy).toHaveBeenCalledWith('access_control', 'channel', 'channel_field_id_1234567890');
            });
            await waitFor(() => expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument());

            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(screen.getByTestId('saveSetting')).toBeEnabled();

            await userEvent.click(screen.getByTestId('saveSetting'));
            await waitFor(() => expect(createSpy).toHaveBeenCalledTimes(1));
            expect(createSpy.mock.calls[0][1]).toBe('post');
        });
    });

    describe('removing a saved field', () => {
        async function openRemove() {
            await userEvent.click(await screen.findByTestId('attributeAppliesToRow-post-toggle'));
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));
        }

        it('deletes the field and the row once confirmed', async () => {
            mockScopes({post: postField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts();
            await openRemove();

            expect(await screen.findByText('Stop applying Classification to posts?')).toBeInTheDocument();
            expect(deleteSpy).not.toHaveBeenCalled();

            await userEvent.click(screen.getByRole('button', {name: 'Remove and delete values'}));

            await waitFor(() => {
                expect(deleteSpy).toHaveBeenCalledWith('access_control', 'post', 'post_field_id_12345678901');
            });
            await waitFor(() => {
                expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument();
            });
        });

        it('deletes nothing when cancelled', async () => {
            mockScopes({post: postField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts();
            await openRemove();
            await userEvent.click(await screen.findByRole('button', {name: 'Cancel'}));

            await waitFor(() => expect(screen.queryByTestId('removePostResourceModal')).not.toBeInTheDocument());
            expect(deleteSpy).not.toHaveBeenCalled();
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });

        it('deletes nothing when dismissed with Escape', async () => {
            mockScopes({post: postField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts();
            await openRemove();
            await screen.findByTestId('removePostResourceModal');
            fireEvent.keyDown(screen.getByTestId('removePostResourceModal'), {key: 'Escape', code: 'Escape', keyCode: 27});

            await waitFor(() => expect(screen.queryByTestId('removePostResourceModal')).not.toBeInTheDocument());
            expect(deleteSpy).not.toHaveBeenCalled();
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });

        it('shows the server message and keeps the row when the delete fails', async () => {
            mockScopes({post: postField()});
            jest.spyOn(Client4, 'deletePropertyField').mockRejectedValue(new ClientError('https://example.com', {
                message: 'Cannot delete',
                status_code: 500,
                url: '/api/v4/properties/groups/access_control/post/fields/x',
            }));

            renderPosts();
            await openRemove();
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));

            expect(await screen.findByTestId('classificationAttributeSaveError')).toHaveTextContent('Cannot delete');
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });
    });

    describe('post attributes off', () => {
        it('hides an existing post field, never lists the post scope, and offers only Channels', async () => {
            const getPropertyFields = mockScopes({post: postField()});

            renderPosts({postAttributes: false});

            // The empty state is the page's way of saying nothing is applied, so
            // waiting for it also waits for the linked-field listing.
            expect(await screen.findByTestId('appliesToEmpty')).toBeInTheDocument();
            await act(async () => {});

            expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument();
            expect(screen.queryByTestId('appliesToReadOnlyResources')).not.toBeInTheDocument();
            expect(getPropertyFields).not.toHaveBeenCalledWith('access_control', 'post', expect.anything());

            // Channels is the only type offered.
            await addFromMenu('channel');
            expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument();
            expect(screen.queryByTestId('appliesToAddResource-post')).not.toBeInTheDocument();
        });

        it('renders as it does without any post field, and Add offers only Channels', async () => {
            mockScopes({channel: channelField({actions: ['display_label_header']})});
            jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts({postAttributes: false});

            const row = await screen.findByTestId('channelsResourceRow');
            expect(row).toBeInTheDocument();
            expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument();
            expect(screen.queryByTestId('appliesToAddResource')).not.toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelsResourceRowRemove'));
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));

            // With Channels gone, the menu offers Channels again.
            await waitFor(() => expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument());
            await addFromMenu('channel');
            expect(screen.getByTestId('channelsResourceRow')).toBeInTheDocument();
        });
    });

    describe('with Posts applied', () => {
        it('keeps the Channels Required toggle, and clearance stays a read-only row', async () => {
            mockScopes({channel: channelField({required: true}), post: postField()});
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                switch (objectType) {
                case 'template':
                    return [TEMPLATE];
                case 'channel':
                    return [channelField({required: true})];
                case 'post':
                    return [postField()];
                case 'user':
                    return [userField()];
                default:
                    return [];
                }
            });
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(channelField());

            renderPosts();

            expect(await screen.findByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
            expect(screen.getByTestId('appliesToReadOnlyResources')).toHaveTextContent('Applied to Users as clearance');
            expect(screen.queryByText('Applied to Posts as classification')).not.toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelsResourceRequired-button'));
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => {
                expect(patchSpy).toHaveBeenCalledWith(
                    'access_control',
                    'channel',
                    'channel_field_id_1234567890',
                    expect.objectContaining({attrs: expect.objectContaining({required: false})}),
                );
            });
        });

        it('still asks before removing the Channels resource', async () => {
            mockScopes({channel: channelField(), post: postField()});
            const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts();

            await userEvent.click(await screen.findByTestId('channelsResourceRowRemove'));
            expect(await screen.findByText('Stop applying Classification to channels?')).toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Remove and delete values'}));

            await waitFor(() => {
                expect(deleteSpy).toHaveBeenCalledWith('access_control', 'channel', 'channel_field_id_1234567890');
            });
            expect(screen.getByTestId('attributeAppliesToRow-post')).toBeInTheDocument();
        });
    });

    describe('with value rules enabled', () => {
        const POST_LIMIT = [{operator: 'at_or_below', reference: 'parent'}];

        // The Posts row starts collapsed; its rules are in the body.
        async function openPostsRow() {
            await userEvent.click(await screen.findByTestId('attributeAppliesToRow-post-toggle'));
        }

        async function pickPostLimit(label: string) {
            await userEvent.click(await screen.findByTestId('postValueLimitButton'));
            await userEvent.click(await screen.findByRole('menuitemradio', {name: label}));
            await waitFor(() => expect(screen.getByTestId('postValueLimitButton')).toHaveTextContent(label));
        }

        it('reads the stored post rules back into the row', async () => {
            mockScopes({channel: channelField(), post: {...postField(), bounds: POST_LIMIT} as PropertyField});

            renderPosts({valueRules: true});
            await openPostsRow();

            expect(screen.getByTestId('postValueLimitButton')).toHaveTextContent('Can\'t be higher than its channel');
        });

        it('creates the post field with the rules picked before Save', async () => {
            mockScopes({channel: channelField()});
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue({...postField(), bounds: POST_LIMIT} as PropertyField);

            renderPosts({valueRules: true});
            await addFromMenu('post');
            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledWith('access_control', 'post', expect.objectContaining({
                bounds: POST_LIMIT,
                mutability: 'mutable',
            })));
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
        });

        it('patches only the post field when only its rules change', async () => {
            mockScopes({channel: channelField(), post: postField()});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue({...postField(), bounds: POST_LIMIT} as PropertyField);

            renderPosts({valueRules: true});
            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'post', 'post_field_id_12345678901', expect.objectContaining({
                bounds: POST_LIMIT,
                mutability: 'mutable',
            })));
            expect(patchSpy).toHaveBeenCalledTimes(1);
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(false);
        });

        it('drops the post limit with an unsaved Channels row, since it compares with the channel', async () => {
            mockScopes();
            const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(postField());

            renderPosts({valueRules: true});
            await addFromMenu('channel');
            await addFromMenu('post');
            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');

            await userEvent.click(screen.getByTestId('channelsResourceRowRemove'));
            await waitFor(() => expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument());

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(createSpy).toHaveBeenCalledWith('access_control', 'post', expect.objectContaining({bounds: []})));
            expect(createSpy).toHaveBeenCalledTimes(1);
        });

        it('edits a late-listed post field from its stored rules, keeping what was not changed', async () => {
            let answerPostListing: (fields: PropertyField[]) => void = () => {};
            const latePostListing = new Promise<PropertyField[]>((resolve) => {
                answerPostListing = resolve;
            });
            jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType) => {
                switch (objectType) {
                case 'template':
                    return [TEMPLATE];
                case 'channel':
                    return [channelField()];
                case 'post':
                    return latePostListing;
                default:
                    return [];
                }
            });
            const createSpy = jest.spyOn(Client4, 'createPropertyField');
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue({...postField(), bounds: POST_LIMIT, mutability: 'write_once'} as PropertyField);

            renderPosts({valueRules: true});

            // No Posts row can start from the default rules before the stored field is known.
            expect(await screen.findByTestId('appliesToAddResource')).toBeDisabled();

            await act(async () => {
                answerPostListing([{...postField(), mutability: 'write_once'} as PropertyField]);
            });

            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');
            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'post', 'post_field_id_12345678901', expect.objectContaining({
                bounds: POST_LIMIT,
                mutability: 'write_once',
            })));
            expect(createSpy).not.toHaveBeenCalled();
            await waitFor(() => expect(screen.getByTestId('saveSetting')).toBeDisabled());
        });

        it('drops the post limit with a saved Channels resource, and leaves it for Save', async () => {
            mockScopes({channel: channelField(), post: {...postField(), bounds: POST_LIMIT} as PropertyField});
            jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(postField());

            renderPosts({valueRules: true});
            await userEvent.click(await screen.findByTestId('channelsResourceRowRemove'));
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));
            await waitFor(() => expect(screen.queryByTestId('channelsResourceRow')).not.toBeInTheDocument());

            expect(screen.getByTestId('saveSetting')).toBeEnabled();
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(true);

            await userEvent.click(screen.getByTestId('saveSetting'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'post', 'post_field_id_12345678901', expect.objectContaining({bounds: []})));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });

        it('shows the server\'s message, not a channels-above notice, when the post limit is refused', async () => {
            mockScopes({channel: channelField(), post: postField()});
            const refusal = '1 stored values already break this rule, for example on p1. Change those values first.';
            const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
                message: refusal,
                server_error_id: 'app.property_field.bounds_stored_values.app_error',
                status_code: 409,
                url: '',
            }));
            const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches');

            renderPosts({valueRules: true});
            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');
            await userEvent.click(screen.getByTestId('saveSetting'));

            expect(await screen.findByTestId('classificationAttributeSaveError')).toHaveTextContent(refusal);
            expect(patchSpy).toHaveBeenCalledWith('access_control', 'post', 'post_field_id_12345678901', expect.anything());
            expect(getBreaches).not.toHaveBeenCalled();
            expect(screen.queryByRole('button', {name: 'Review channels'})).not.toBeInTheDocument();
        });

        it('leaves the page clean after removing a saved post field whose rules were edited', async () => {
            mockScopes({channel: channelField(), post: postField()});
            jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

            renderPosts({valueRules: true});
            await openPostsRow();
            await pickPostLimit('Can\'t be higher than its channel');
            expect(screen.getByTestId('saveSetting')).toBeEnabled();

            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));
            await userEvent.click(await screen.findByRole('button', {name: 'Remove and delete values'}));
            await waitFor(() => expect(screen.queryByTestId('attributeAppliesToRow-post')).not.toBeInTheDocument());

            expect(screen.getByTestId('saveSetting')).toBeDisabled();
            expect(mockSetNavigationBlocked).toHaveBeenLastCalledWith(false);
        });
    });
});
