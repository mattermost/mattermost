// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {
    renderWithContext,
    screen,
    userEvent,
} from 'tests/react_testing_utils';
import 'utils/a11y_controller_instance';

import SearchBoxTypeSelector from './search_box_type_selector';

describe('components/new_search/SearchBoxTypeSelector', () => {
    const baseProps = {
        setSearchType: jest.fn(),
        searchType: 'messages',
    };

    test('should have the built-in type options', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {entities: {general: {config: {EnableFileAttachments: 'true', EnableFileSearch: 'true'}}}},
        );
        expect(screen.getByText('Files')).toBeInTheDocument();
        expect(screen.getByText('Messages')).toBeInTheDocument();
    });

    test('should not have the files option when file search is disabled', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {entities: {general: {config: {EnableFileAttachments: 'true', EnableFileSearch: 'false'}}}},
        );
        expect(screen.queryByText('Files')).not.toBeInTheDocument();
        expect(screen.getByText('Messages')).toBeInTheDocument();
    });

    test('should not have the files option when file attachments are disabled', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {entities: {general: {config: {EnableFileAttachments: 'false', EnableFileSearch: 'true'}}}},
        );
        expect(screen.queryByText('Files')).not.toBeInTheDocument();
        expect(screen.getByText('Messages')).toBeInTheDocument();
    });

    test('on option clicked should call the setSearchType', () => {
        renderWithContext(<SearchBoxTypeSelector {...baseProps}/>);
        screen.getByText('Messages').click();
        expect(baseProps.setSearchType).toHaveBeenCalledWith('messages');
    });

    test('should not have the plugin options without license', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {
                plugins: {components: {SearchButtons: [{component: (() => <pre>{'test'}</pre>) as React.ComponentType, pluginId: 'test-id'}]}},
                entities: {general: {license: {IsLicensed: 'false'}}},
            },
        );
        expect(screen.queryByText('test')).not.toBeInTheDocument();
    });

    test('should have the plugin options', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {
                plugins: {components: {SearchButtons: [{component: (() => <pre>{'test'}</pre>) as React.ComponentType, pluginId: 'test-id'}]}},
                entities: {general: {license: {IsLicensed: 'true'}}},
            },
        );
        expect(screen.getByText('test')).toBeInTheDocument();
    });

    test('on plugin option clicked should call the setSearchType', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {
                plugins: {components: {SearchButtons: [{component: (() => <pre>{'test'}</pre>) as React.ComponentType, pluginId: 'test-id'}]}},
                entities: {general: {license: {IsLicensed: 'true'}}},
            },
        );
        screen.getByText('test').click();
        expect(baseProps.setSearchType).toHaveBeenCalledWith('test-id');
    });

    test('should show prioritized plugin options before Messages and Files, without a keyword label', () => {
        renderWithContext(
            <SearchBoxTypeSelector {...baseProps}/>,
            {
                plugins: {
                    components: {
                        SearchButtons: [
                            {component: (() => <span>{'low'}</span>) as React.ComponentType, pluginId: 'low-id', priority: 0},
                            {component: (() => <span>{'mid'}</span>) as React.ComponentType, pluginId: 'mid-id', priority: 5},
                            {component: (() => <span>{'high'}</span>) as React.ComponentType, pluginId: 'high-id', priority: 10},
                        ],
                    },
                },
                entities: {general: {license: {IsLicensed: 'true'}, config: {EnableFileAttachments: 'true', EnableFileSearch: 'true'}}},
            },
        );

        const options = screen.getAllByRole('radio').map((option) => option.textContent);
        expect(options).toEqual(['high', 'mid', 'Messages', 'Files', 'low']);
        expect(screen.queryByText('Keyword:')).not.toBeInTheDocument();
    });

    describe('keyboard', () => {
        const filesEnabledState = {entities: {general: {config: {EnableFileAttachments: 'true', EnableFileSearch: 'true'}}}};
        let offsetParentSpy: jest.SpyInstance;

        beforeEach(() => {
            // jsdom doesn't do layout, so the a11y controller would treat every element as hidden
            offsetParentSpy = jest.spyOn(HTMLElement.prototype, 'offsetParent', 'get').mockImplementation(() => document.body);
        });

        afterEach(() => {
            offsetParentSpy.mockRestore();
        });

        test('should be a labelled radio group with only the selected option in the tab order', async () => {
            renderWithContext(
                <>
                    <SearchBoxTypeSelector
                        {...baseProps}
                        searchType='files'
                    />
                    <button>{'next'}</button>
                </>,
                filesEnabledState,
            );

            expect(screen.getByRole('radiogroup', {name: 'Search type'})).toBeInTheDocument();
            expect(screen.getByRole('radio', {name: 'Files'})).toBeChecked();
            expect(screen.getByRole('radio', {name: 'Messages'})).not.toBeChecked();

            await userEvent.tab();
            expect(screen.getByRole('radio', {name: 'Files'})).toHaveFocus();

            await userEvent.tab();
            expect(screen.getByRole('button', {name: 'next'})).toHaveFocus();
        });

        test('should move focus between options with arrow, Home and End keys without selecting', async () => {
            const setSearchType = jest.fn();
            renderWithContext(
                <SearchBoxTypeSelector
                    searchType='messages'
                    setSearchType={setSearchType}
                />,
                {
                    plugins: {components: {SearchButtons: [{component: (() => <span>{'plugin'}</span>) as React.ComponentType, pluginId: 'plugin-id'}]}},
                    entities: {general: {license: {IsLicensed: 'true'}, config: {EnableFileAttachments: 'true', EnableFileSearch: 'true'}}},
                },
            );
            const messages = screen.getByRole('radio', {name: 'Messages'});
            const files = screen.getByRole('radio', {name: 'Files'});
            const plugin = screen.getByRole('radio', {name: 'plugin'});

            await userEvent.tab();
            expect(messages).toHaveFocus();

            await userEvent.keyboard('{ArrowRight}');
            expect(files).toHaveFocus();

            await userEvent.keyboard('{ArrowDown}');
            expect(plugin).toHaveFocus();

            await userEvent.keyboard('{ArrowRight}');
            expect(messages).toHaveFocus();

            await userEvent.keyboard('{ArrowLeft}');
            expect(plugin).toHaveFocus();

            await userEvent.keyboard('{Home}');
            expect(messages).toHaveFocus();

            await userEvent.keyboard('{End}');
            expect(plugin).toHaveFocus();

            await userEvent.keyboard('{ArrowUp}');
            expect(files).toHaveFocus();

            expect(setSearchType).not.toHaveBeenCalled();
        });

        test.each(['{Enter}', ' '])('should select the focused option with %s', async (key) => {
            const setSearchType = jest.fn();
            renderWithContext(
                <SearchBoxTypeSelector
                    searchType='messages'
                    setSearchType={setSearchType}
                />,
                filesEnabledState,
            );

            await userEvent.tab();
            await userEvent.keyboard('{ArrowRight}');
            await userEvent.keyboard(key);

            expect(setSearchType).toHaveBeenCalledWith('files');
        });
    });
});
