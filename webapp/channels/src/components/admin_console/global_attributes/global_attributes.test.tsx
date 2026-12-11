// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {GlobalAttributeListing, GlobalAttributeListingRow} from '@mattermost/types/global_attributes';
import type {PropertyField} from '@mattermost/types/properties';
import type {GlobalState} from '@mattermost/types/store';
import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import GlobalAttributes from './global_attributes';

const mockHistoryPush = jest.fn();
jest.mock('utils/browser_history', () => ({
    getHistory: () => ({
        push: mockHistoryPush,
    }),
}));

describe('components/admin_console/global_attributes/GlobalAttributes', () => {
    const searchGlobalAttributes = jest.spyOn(Client4, 'searchGlobalAttributes');
    const emptyListing: GlobalAttributeListing = {rows: []};

    beforeEach(() => {
        searchGlobalAttributes.mockReset();
        searchGlobalAttributes.mockResolvedValue(emptyListing);
        mockHistoryPush.mockReset();
    });

    test('renders a "New attribute" button that navigates to the create page', async () => {
        renderWithContext(<GlobalAttributes/>);

        await userEvent.click(screen.getByRole('button', {name: 'New attribute'}));

        expect(mockHistoryPush).toHaveBeenCalledWith('/admin_console/system_attributes/manage_attributes/attribute_details');
    });

    test('disables the New attribute button when the page is read-only', async () => {
        renderWithContext(<GlobalAttributes disabled={true}/>);

        expect(screen.getByRole('button', {name: 'New attribute'})).toBeDisabled();
    });

    test('renders the header and section frame, and renders the attributes table', async () => {
        renderWithContext(<GlobalAttributes/>);

        // * Title, subtitle, and the create action all live inside the AdminHeader
        // bar (not a separate boxed section below it) — the page has one title,
        // not a repeated one, and the button sits top-right of that header.
        const header = within(screen.getByTestId('admin-console-header'));
        expect(header.getByText('Attribute Management')).toBeInTheDocument();
        expect(header.getByText('Define an attribute once, then choose which resources can use it.')).toBeInTheDocument();
        expect(header.getByRole('button', {name: 'New attribute'})).toBeInTheDocument();
        expect(screen.getByRole('heading', {name: 'Attribute Management'})).toBeInTheDocument();

        // Content container is a real AdminPanel, scoped with GlobalAttributes__panel
        // for this page's wider max-width and table-radius overflow clipping.
        expect(screen.getByTestId('global_attributes')).toHaveClass(
            'AdminPanel',
            'GlobalAttributes__panel',
        );

        await waitFor(() => {
            expect(screen.getByTestId('global-attributes-empty')).toBeInTheDocument();
        });
    });

    test('renders a search field above the table that filters attributes', async () => {
        const fields = [
            {
                id: 'field-clearance',
                name: 'clearance',
                type: 'select',
                group_id: 'accesscontrolgroupuuid001',
                object_type: 'template',
                target_id: '',
                target_type: 'system',
                create_at: 1700000000000,
                update_at: 0,
                delete_at: 0,
                created_by: '',
                updated_by: '',
                attrs: {display_name: 'Clearance'},
            },
            {
                id: 'field-department',
                name: 'department',
                type: 'text',
                group_id: 'accesscontrolgroupuuid001',
                object_type: 'template',
                target_id: '',
                target_type: 'system',
                create_at: 1700000000000,
                update_at: 0,
                delete_at: 0,
                created_by: '',
                updated_by: '',
                attrs: {display_name: 'Department'},
            },
        ] as PropertyField[];
        const rowFor = (field: PropertyField): GlobalAttributeListingRow => ({
            field,
            applies_to: [],
            owners: [],
            source_kind: 'managed',
            sync_sources: [],
            is_classification: false,
        });

        // The server does the matching, so the mock answers by the term it is sent.
        searchGlobalAttributes.mockImplementation(async ({term}) => {
            const rows = fields.
                filter((field) => !term || String(field.attrs?.display_name).toLowerCase().includes(term)).
                map(rowFor);
            return {rows};
        });

        renderWithContext(<GlobalAttributes/>);

        expect(await screen.findByText('Clearance')).toBeInTheDocument();
        expect(screen.getByText('Department')).toBeInTheDocument();

        const header = within(screen.getByTestId('admin-console-header'));
        expect(header.getByTestId('newAttributeButton')).toBeInTheDocument();
        expect(header.queryByTestId('global-attributes-search')).not.toBeInTheDocument();

        const search = screen.getByTestId('global-attributes-search');

        // The server rejects a term longer than a field name can be.
        expect(search).toHaveAttribute('maxLength', '255');

        await userEvent.type(search, 'clear');

        await waitFor(() => {
            expect(searchGlobalAttributes).toHaveBeenLastCalledWith(expect.objectContaining({term: 'clear'}));
        });
        await waitFor(() => {
            expect(screen.queryByText('Department')).not.toBeInTheDocument();
        });
        expect(screen.getByText('Clearance')).toBeInTheDocument();
    });

    describe('source filter', () => {
        const pickSource = async (label: string) => {
            await userEvent.click(screen.getByTestId('global-attributes-source-filter'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: label}));
        };
        const shownSource = () => within(screen.getByTestId('global-attributes-source-filter')).getByRole('textbox', {hidden: true});

        test('renders beside the search field, defaulting to All, and sends no source', async () => {
            renderWithContext(<GlobalAttributes/>);

            expect(screen.getByTestId('global-attributes-search').closest('.GlobalAttributes__actions')).toContainElement(screen.getByTestId('global-attributes-source-filter'));
            expect(shownSource()).toHaveValue('All');
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));
            expect(searchGlobalAttributes.mock.calls[0][0].source).toBeUndefined();
        });

        test('picking a source requests it, and All drops it again', async () => {
            renderWithContext(<GlobalAttributes/>);
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickSource('AD/LDAP');
            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith(expect.objectContaining({source: 'ldap'}));
            });
            expect(shownSource()).toHaveValue('AD/LDAP');

            await pickSource('All');
            await waitFor(() => {
                expect(searchGlobalAttributes.mock.calls[searchGlobalAttributes.mock.calls.length - 1][0].source).toBeUndefined();
            });
        });

        test('combines with the search term', async () => {
            renderWithContext(<GlobalAttributes/>);
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickSource('SAML');
            await userEvent.type(screen.getByTestId('global-attributes-search'), 'dept');

            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith({term: 'dept', source: 'saml'});
            });
        });

        test('stays usable when the page is read-only, like the search field', async () => {
            renderWithContext(<GlobalAttributes disabled={true}/>);
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickSource('Plugin');

            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith(expect.objectContaining({source: 'plugin'}));
            });
        });

        test('Clear filters in the no-match state resets the search and the source', async () => {
            renderWithContext(<GlobalAttributes/>);
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await userEvent.type(screen.getByTestId('global-attributes-search'), 'zzz');
            await pickSource('OpenID Connect');

            expect(await screen.findByTestId('global-attributes-empty-search')).toBeInTheDocument();
            expect(screen.queryByTestId('global-attributes-empty')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Clear filters'}));

            expect(screen.getByTestId('global-attributes-search')).toHaveValue('');
            expect(shownSource()).toHaveValue('All');
            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith({term: undefined, source: undefined});
            });
            expect(await screen.findByTestId('global-attributes-empty')).toBeInTheDocument();
        });
    });

    describe('resource type filter', () => {
        // Channels need the ChannelAttributes flag and Enterprise Advanced, posts
        // the PostAttributes flag; users are always offered.
        function stateOffering({channel = true, post = true, valueRules = false} = {}): DeepPartial<GlobalState> {
            return {
                entities: {
                    general: {
                        config: {
                            FeatureFlagChannelAttributes: String(channel),
                            FeatureFlagPostAttributes: String(post),
                            FeatureFlagPropertyFieldBounds: String(valueRules),
                            FeatureFlagPropertyFieldPermissionsV3: String(valueRules),
                        },
                        license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                    },
                },
            };
        }

        const trigger = () => screen.getByTestId('global-attributes-resource-type-filter');
        const pickResourceType = async (label: string) => {
            await userEvent.click(trigger());
            await userEvent.click(screen.getByRole('menuitemradio', {name: label}));
        };
        const shownResourceType = () => within(trigger()).getByRole('textbox', {hidden: true});
        const lastSearch = () => searchGlobalAttributes.mock.calls[searchGlobalAttributes.mock.calls.length - 1][0];

        test('renders beside the source filter, defaulting to All, and sends no resource type', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering());

            expect(screen.getByTestId('global-attributes-source-filter').closest('.GlobalAttributes__actions')).toContainElement(trigger());
            expect(shownResourceType()).toHaveValue('All');
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));
            expect(searchGlobalAttributes.mock.calls[0][0].resource_type).toBeUndefined();
        });

        test('offers only the resource types the server allows', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering({channel: false}));

            await userEvent.click(trigger());

            expect(screen.getAllByRole('menuitemradio').map((item) => item.textContent)).toEqual(['All', 'Users', 'Posts']);
        });

        test('never offers System, even with the value-rules flags on', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering({valueRules: true}));

            await userEvent.click(trigger());

            expect(screen.getAllByRole('menuitemradio').map((item) => item.textContent)).toEqual(['All', 'Users', 'Channels', 'Posts']);
        });

        test('is not shown when users are the only resource type on offer', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering({channel: false, post: false}));
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            expect(screen.queryByTestId('global-attributes-resource-type-filter')).not.toBeInTheDocument();
            expect(lastSearch().resource_type).toBeUndefined();
        });

        test('picking a resource type requests it, and All drops it again', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering());
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickResourceType('Channels');
            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith(expect.objectContaining({resource_type: 'channel'}));
            });
            expect(shownResourceType()).toHaveValue('Channels');

            await pickResourceType('All');
            await waitFor(() => expect(lastSearch().resource_type).toBeUndefined());
        });

        test('combines with the search term and the source', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering());
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickResourceType('Posts');
            await pickSourceIn('SAML');
            await userEvent.type(screen.getByTestId('global-attributes-search'), 'dept');

            await waitFor(() => {
                expect(searchGlobalAttributes).toHaveBeenLastCalledWith({term: 'dept', source: 'saml', resource_type: 'post'});
            });
        });

        test('Clear filters in the no-match state resets the resource type with the search and source', async () => {
            renderWithContext(<GlobalAttributes/>, stateOffering());
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickResourceType('Users');
            expect(await screen.findByTestId('global-attributes-empty-search')).toHaveTextContent('No attributes match your search or filters.');
            expect(screen.queryByTestId('global-attributes-empty')).not.toBeInTheDocument();

            await userEvent.type(screen.getByTestId('global-attributes-search'), 'zzz');
            await pickSourceIn('Plugin');
            await userEvent.click(screen.getByRole('button', {name: 'Clear filters'}));

            expect(screen.getByTestId('global-attributes-search')).toHaveValue('');
            expect(shownResourceType()).toHaveValue('All');
            await waitFor(() => {
                expect(lastSearch()).toEqual({term: undefined, source: undefined, resource_type: undefined});
            });
            expect(await screen.findByTestId('global-attributes-empty')).toBeInTheDocument();
        });

        test('drops a picked type the server stops offering', async () => {
            const {replaceStoreState} = renderWithContext(<GlobalAttributes/>, stateOffering());
            await waitFor(() => expect(searchGlobalAttributes).toHaveBeenCalledTimes(1));

            await pickResourceType('Channels');
            await waitFor(() => expect(lastSearch().resource_type).toBe('channel'));

            replaceStoreState(stateOffering({channel: false}));

            await waitFor(() => expect(lastSearch().resource_type).toBeUndefined());
            expect(shownResourceType()).toHaveValue('All');
        });

        async function pickSourceIn(label: string) {
            await userEvent.click(screen.getByTestId('global-attributes-source-filter'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: label}));
        }
    });
});
