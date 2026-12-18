// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import type {GlobalState} from 'types/store';

import {DEFAULT_VALUE_RULES, parseValueRules} from './value_rules';
import type {ValueRules} from './value_rules';
import ValueRulesFields from './value_rules_fields';

const licensedState: DeepPartial<GlobalState> = {
    entities: {general: {license: {IsLicensed: 'true', SkuShortName: 'advanced'}}},
};
const unlicensedState: DeepPartial<GlobalState> = {
    entities: {general: {license: {IsLicensed: 'true', SkuShortName: 'enterprise'}}},
};

describe('ValueRulesFields', () => {
    const onChange = jest.fn();

    beforeEach(() => {
        jest.clearAllMocks();
    });

    const renderFields = (props: Partial<React.ComponentProps<typeof ValueRulesFields>> = {}, state = licensedState) => renderWithContext(
        <ValueRulesFields
            resource='channel'
            value={DEFAULT_VALUE_RULES}
            onChange={onChange}
            ordered={true}
            {...props}
        />,
        state,
    );

    const menuItems = async (buttonTestId: string) => {
        await userEvent.click(screen.getByTestId(buttonTestId));
        return screen.getAllByRole('menuitemradio').map((item) => item.textContent);
    };

    describe('Limit', () => {
        it('is not offered on channels without a server field', () => {
            renderFields({serverField: false});

            expect(screen.queryByTestId('channelValueLimitButton')).not.toBeInTheDocument();
        });

        it('is not offered on an attribute that is not a rank', () => {
            renderFields({ordered: false, serverField: true});

            expect(screen.queryByTestId('channelValueLimitButton')).not.toBeInTheDocument();
        });

        it('offers the server limit on a rank attribute with a server field', async () => {
            renderFields({serverField: true, value: {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'}, serverLevelName: 'Secret'});

            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
            expect(await menuItems('channelValueLimitButton')).toEqual(['No limit', 'Can\'t be higher than the server']);
        });

        it('offers the channel limit on posts only while the attribute applies to channels', () => {
            const {unmount} = renderFields({resource: 'post', appliesToChannels: false});
            expect(screen.queryByTestId('postValueLimitButton')).not.toBeInTheDocument();
            unmount();

            renderFields({resource: 'post', appliesToChannels: true, value: {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'}});
            expect(screen.getByTestId('postValueLimitButton')).toHaveTextContent('Can\'t be higher than its channel');
        });

        it('keeps showing a stored limit where it is not offered, so it can be removed', () => {
            renderFields({serverField: false, value: {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'}});

            expect(screen.getByTestId('channelValueLimitButton')).toBeInTheDocument();
        });

        it('reports the pick', async () => {
            renderFields({serverField: true});

            await userEvent.click(screen.getByTestId('channelValueLimitButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Can\'t be higher than the server'}));

            expect(onChange).toHaveBeenCalledWith({...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'});
        });
    });

    describe('Limit hints and notices', () => {
        const limited: ValueRules = {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'};

        describe('on Classification', () => {
            it('warns when the server has no level to compare against, pointing at Classification Markings', () => {
                renderFields({serverField: true, classification: true, value: limited});

                expect(screen.getByText('This server has no classification level')).toBeInTheDocument();
                expect(screen.getByText(/Set the server classification level on/)).toBeInTheDocument();
                expect(screen.getByRole('link', {name: 'Classification Markings'})).toBeInTheDocument();
            });

            it('explains the limit, naming the server level, when the server has a level', () => {
                renderFields({serverField: true, classification: true, value: limited, serverLevelName: 'Secret'});

                expect(screen.getByText(/A channel can't be set above the server level, Secret\. The server level is set on Classification Markings\./)).toBeInTheDocument();
                expect(screen.queryByText('This server has no classification level')).not.toBeInTheDocument();
            });
        });

        describe('on any other attribute', () => {
            it('warns when the server has no level, pointing at the System row', () => {
                renderFields({serverField: true, value: limited});

                expect(screen.getByText('This server has no level set')).toBeInTheDocument();
                expect(screen.getByText(/Set the server level in the System row/)).toBeInTheDocument();
                expect(screen.queryByText(/classification/i)).not.toBeInTheDocument();
                expect(screen.queryByRole('link')).not.toBeInTheDocument();
            });

            it('names the server level and points at the System row', () => {
                renderFields({serverField: true, value: limited, serverLevelName: 'Secret'});

                expect(screen.getByText('A channel can\'t be set above the server level, Secret. The server level is set in the System row.')).toBeInTheDocument();
                expect(screen.queryByText(/Classification Markings/)).not.toBeInTheDocument();
            });

            it('shows no hint or notice where the limit is not offered', () => {
                renderFields({serverField: true, ordered: false, value: limited});

                expect(screen.queryByText(/server has no/)).not.toBeInTheDocument();
                expect(screen.queryByText(/above the server level/)).not.toBeInTheDocument();
            });
        });

        it('warns when a limit is being removed', () => {
            renderFields({serverField: true, serverLevelName: 'Secret', warnWithoutLimit: true});

            expect(screen.getByText('Channels can be marked above the server level')).toBeInTheDocument();
            expect(screen.getByText(/higher than Secret, the highest level/)).toBeInTheDocument();
        });

        it('says it once when the removed limit had no level to compare with', () => {
            renderFields({serverField: true, warnWithoutLimit: true});

            expect(screen.getByText('Without this limit, a channel can be marked higher than the server level.')).toBeInTheDocument();
        });

        it('does not warn about no limit where none was stored and none is the default', () => {
            renderFields({serverField: true, serverLevelName: 'Secret'});

            expect(screen.queryByText('Channels can be marked above the server level')).not.toBeInTheDocument();
        });

        it('says whether posts in a channel with no value fall back to the server', () => {
            const limited: ValueRules = {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'};
            const {unmount} = renderFields({resource: 'post', appliesToChannels: true, value: limited, channelsLimited: true, attributeDisplayName: 'Program'});
            expect(screen.getByText(/A post can't be set above its channel\. In a channel with no program, posts can't be higher than the server/)).toBeInTheDocument();
            unmount();

            renderFields({resource: 'post', appliesToChannels: true, value: limited, channelsLimited: false, attributeDisplayName: 'Program'});
            expect(screen.getByText(/A post can't be set above its channel\. In a channel with no program, posts have no limit/)).toBeInTheDocument();
        });

        it('says it in full when the attribute has no name yet', () => {
            const limited: ValueRules = {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent'};
            const {unmount} = renderFields({resource: 'post', appliesToChannels: true, value: limited, channelsLimited: true, attributeDisplayName: ' '});
            expect(screen.getByText('A post can\'t be set above its channel. In a channel with no value for this attribute, posts can\'t be higher than the server.')).toBeInTheDocument();
            unmount();

            renderFields({resource: 'post', appliesToChannels: true, value: limited, channelsLimited: false});
            expect(screen.getByText('A post can\'t be set above its channel. In a channel with no value for this attribute, posts have no limit.')).toBeInTheDocument();
        });
    });

    describe('Changing the value', () => {
        it('offers raise and lower only on a rank attribute', async () => {
            const {unmount} = renderFields({ordered: true});
            expect(await menuItems('channelValueChangeButton')).toEqual([
                'Can be changed at any time',
                'Can only be raised',
                'Can only be lowered',
                'Locked after it\'s first set',
                'Set when the channel is created',
            ]);
            unmount();

            renderFields({ordered: false});
            expect(await menuItems('channelValueChangeButton')).toEqual(['Can be changed at any time', 'Locked after it\'s first set', 'Set when the channel is created']);
        });

        // The create dialog asks for set_on_create fields, so a channel can be given one.
        it('offers set-on-create on channels and reports the pick', async () => {
            renderFields();

            await userEvent.click(screen.getByTestId('channelValueChangeButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Set when the channel is created'}));

            expect(onChange).toHaveBeenCalledWith({...DEFAULT_VALUE_RULES, change: 'set_on_create'});
        });

        // The composer gives a new post its values, so a post can be given one.
        it('offers set-on-create on posts and reports the pick', async () => {
            renderFields({resource: 'post', ordered: false});

            await userEvent.click(screen.getByTestId('postValueChangeButton'));
            const item = screen.getByRole('menuitemradio', {name: 'Set when posting'});
            expect(item).not.toHaveAttribute('aria-disabled', 'true');
            await userEvent.click(item);

            expect(onChange).toHaveBeenCalledWith({...DEFAULT_VALUE_RULES, change: 'set_on_create'});
        });

        it('shows a stored post set-on-create as its choice, with its hint', () => {
            renderFields({resource: 'post', value: parseValueRules({mutability: 'set_on_create'})});

            expect(screen.getByTestId('postValueChangeButton')).toHaveTextContent('Set when posting');
            expect(screen.getByText('Only the person creating the post can set it. A post created without a value can\'t be given one later.')).toBeInTheDocument();
        });

        it('shows the hint for the chosen setting', () => {
            renderFields({value: {...DEFAULT_VALUE_RULES, change: 'write_once'}});

            expect(screen.getByText(/A channel created without a value can still be given one, once/)).toBeInTheDocument();
        });

        it('shows a stored channel set-on-create as its choice, with its hint', () => {
            renderFields({value: parseValueRules({mutability: 'set_on_create'})});

            expect(screen.getByTestId('channelValueChangeButton')).toHaveTextContent('Set when the channel is created');
            expect(screen.getByText('Only the person creating the channel can set it. A channel created without a value can\'t be given one later, unless the attribute is required and the channel is unarchived.')).toBeInTheDocument();
        });

        it('labels rules set outside System Console', () => {
            renderFields({
                serverField: true,
                value: parseValueRules({bounds: [{operator: 'at_or_above', reference: 'parent'}, {operator: 'at_or_above', reference: 'self'}, {operator: 'at_or_below', reference: 'self'}]}),
            });

            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Set outside System Console');
            expect(screen.getByTestId('channelValueChangeButton')).toHaveTextContent('Set outside System Console');
            expect(screen.getByText('This rule was set outside System Console. Saving keeps it unless you pick another option.')).toBeInTheDocument();
        });
    });

    describe('without Enterprise Advanced', () => {
        it('shows the stored settings, disabled, with the license hint', () => {
            renderFields({serverField: true, value: {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent', change: 'raise_only'}, serverLevelName: 'Secret'}, unlicensedState);

            expect(screen.getByTestId('channelValueLimitButton')).toBeDisabled();
            expect(screen.getByTestId('channelValueLimitButton')).toHaveTextContent('Can\'t be higher than the server');
            expect(screen.getByTestId('channelValueChangeButton')).toBeDisabled();
            expect(screen.getByTestId('channelValueChangeButton')).toHaveTextContent('Can only be raised');
            expect(screen.getAllByText('Changing this needs an Enterprise Advanced license.')).toHaveLength(2);
        });

        it('does not warn about a removed limit it cannot add back', () => {
            renderFields({serverField: true, warnWithoutLimit: true}, unlicensedState);

            expect(screen.queryByText('Channels can be marked above the server level')).not.toBeInTheDocument();
        });
    });
});
