// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import type {GlobalState} from 'types/store';

import AttributeAppliesToPostItem from './attribute_applies_to_post_item';

import {DEFAULT_VALUE_RULES} from '../applies_to/value_rules';

describe('AttributeAppliesToPostItem', () => {
    const onRemove = jest.fn();
    const onRulesChange = jest.fn();

    beforeEach(() => {
        jest.clearAllMocks();
    });

    const renderComponent = (props: Partial<React.ComponentProps<typeof AttributeAppliesToPostItem>> = {}, state: DeepPartial<GlobalState> = {}) => {
        return renderWithContext(
            <AttributeAppliesToPostItem
                onRemove={onRemove}
                rules={DEFAULT_VALUE_RULES}
                onRulesChange={onRulesChange}
                {...props}
            />,
            state,
        );
    };

    it('renders the Posts label', () => {
        renderComponent();
        expect(screen.getByTestId('attributeAppliesToRow-post')).toHaveTextContent('Posts');
    });

    it('starts collapsed, with no Remove button, and clicking the toggle reveals the placeholder body and Remove', async () => {
        renderComponent();

        expect(screen.queryByTestId('attributeAppliesToRow-post-body')).not.toBeInTheDocument();
        expect(screen.queryByTestId('attributeAppliesToRow-post-remove')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
        expect(screen.getByTestId('attributeAppliesToRow-post-body')).toHaveTextContent('No additional settings for this resource yet.');
        expect(screen.getByTestId('attributeAppliesToRow-post-remove')).toBeVisible();

        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
        expect(screen.queryByTestId('attributeAppliesToRow-post-body')).not.toBeInTheDocument();
        expect(screen.queryByTestId('attributeAppliesToRow-post-remove')).not.toBeInTheDocument();
    });

    it('calls onRemove exactly once when Remove is clicked, once expanded', async () => {
        renderComponent();

        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));
        expect(onRemove).toHaveBeenCalledTimes(1);
    });

    it('disables the toggle, and the Remove button once expanded', async () => {
        const {rerender} = renderComponent();

        // Expand while enabled, then disable -- isOpen is local state, so it survives
        // the prop change, letting Remove's own disabled state be asserted directly.
        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
        const disabledProps = {onRemove, disabled: true, rules: DEFAULT_VALUE_RULES, onRulesChange};
        rerender(<AttributeAppliesToPostItem {...disabledProps}/>);

        expect(screen.getByTestId('attributeAppliesToRow-post-toggle')).toBeDisabled();
        expect(screen.getByTestId('attributeAppliesToRow-post-remove')).toBeDisabled();
    });

    it('makes no Client4 calls and no data-mutating dispatch', async () => {
        const createPropertyField = jest.spyOn(Client4, 'createPropertyField');
        const deletePropertyField = jest.spyOn(Client4, 'deletePropertyField');

        renderComponent();
        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
        await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-remove'));

        expect(createPropertyField).not.toHaveBeenCalled();
        expect(deletePropertyField).not.toHaveBeenCalled();
    });

    describe('with value rules enabled', () => {
        const rulesState: DeepPartial<GlobalState> = {
            entities: {
                general: {
                    config: {FeatureFlagPropertyFieldBounds: 'true', FeatureFlagPropertyFieldPermissionsV3: 'true'},
                    license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                },
            },
        };

        it('replaces the placeholder with Changing the value', async () => {
            renderComponent({}, rulesState);
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));

            expect(screen.getByTestId('attributeAppliesToRow-post-body')).not.toHaveTextContent('No additional settings');
            expect(screen.getByTestId('postValueChangeButton')).toBeInTheDocument();
        });

        it('offers the channel limit on a rank attribute that also applies to channels', async () => {
            renderComponent({ordered: true, appliesToChannels: true}, rulesState);
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));

            expect(screen.getByTestId('postValueLimitButton')).toHaveTextContent('No limit');
        });

        it('does not offer the channel limit without Channels', async () => {
            renderComponent({ordered: true, appliesToChannels: false}, rulesState);
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));

            expect(screen.queryByTestId('postValueLimitButton')).not.toBeInTheDocument();
        });

        it('reports a pick', async () => {
            renderComponent({ordered: true}, rulesState);
            await userEvent.click(screen.getByTestId('attributeAppliesToRow-post-toggle'));
            await userEvent.click(screen.getByTestId('postValueChangeButton'));
            await userEvent.click(screen.getByRole('menuitemradio', {name: 'Locked after it\'s first set'}));

            expect(onRulesChange).toHaveBeenCalledWith({...DEFAULT_VALUE_RULES, change: 'write_once'});
        });
    });
});
