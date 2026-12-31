// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import BackstageList from './backstage_list';

const Item = ({name}: {name: string}) => <div>{name}</div>;

describe('components/backstage/components/BackstageList', () => {
    const baseProps = {
        header: 'Things',
        loading: false,
        children: [] as JSX.Element[],
        emptyText: 'No things yet',
        emptyTextSearch: (
            <FormattedMessage
                id='backstage_list.test.noMatch'
                defaultMessage='No things match {searchTerm}'
                values={{searchTerm: ''}}
            />
        ),
    };

    it('shows the empty text with the illustration when there are no items', () => {
        renderWithContext(
            <BackstageList
                {...baseProps}
                emptyIllustration={<span data-testid='empty-illustration'/>}
            />,
        );

        expect(screen.getByText('No things yet')).toBeInTheDocument();
        expect(screen.getByTestId('empty-illustration')).toBeInTheDocument();
    });

    it('shows the empty text without an illustration when none is given', () => {
        const withIllustration = renderWithContext(
            <BackstageList
                {...baseProps}
                emptyIllustration={<span data-testid='empty-illustration'/>}
            />,
        );
        const nodesWithIllustration = withIllustration.container.querySelectorAll('*').length;
        withIllustration.unmount();

        const {container} = renderWithContext(<BackstageList {...baseProps}/>);

        expect(screen.getByText('No things yet')).toBeInTheDocument();
        expect(container.querySelectorAll('*').length).toBeLessThan(nodesWithIllustration);
    });

    it('shows the search empty state with the illustration when a filter matches nothing', async () => {
        renderWithContext(
            <BackstageList
                {...baseProps}
                emptyIllustration={<span data-testid='empty-illustration'/>}
            />,
        );

        await userEvent.type(screen.getByRole('searchbox'), 'zzz');

        expect(screen.getByText('No things match zzz')).toBeInTheDocument();
        expect(screen.getByTestId('empty-illustration')).toBeInTheDocument();
    });

    describe('search shortcut', () => {
        it('focuses the search field and selects its text on Ctrl+Shift+F', async () => {
            renderWithContext(<BackstageList {...baseProps}/>);
            const search = screen.getByRole<HTMLInputElement>('searchbox');
            await userEvent.type(search, 'zzz');
            search.blur();

            await userEvent.keyboard('{Control>}{Shift>}f{/Shift}{/Control}');

            expect(search).toHaveFocus();
            expect([search.selectionStart, search.selectionEnd]).toEqual([0, 3]);
        });

        it('leaves plain Ctrl+F to the browser', async () => {
            renderWithContext(<BackstageList {...baseProps}/>);

            await userEvent.keyboard('{Control>}f{/Control}');

            expect(screen.getByRole('searchbox')).not.toHaveFocus();
        });
    });

    describe('footer', () => {
        const items = [
            <Item
                key='1'
                name='Thing 1'
            />,
            <Item
                key='2'
                name='Thing 2'
            />,
        ];

        it('shows the item count in the footer by default', () => {
            renderWithContext(
                <BackstageList {...baseProps}>
                    {items}
                </BackstageList>,
            );

            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Next page'})).toBeInTheDocument();
        });

        it('leaves out the footer when hideFooter is set', () => {
            renderWithContext(
                <BackstageList
                    {...baseProps}
                    hideFooter={true}
                >
                    {items}
                </BackstageList>,
            );

            expect(screen.getByText('Thing 1')).toBeInTheDocument();
            expect(screen.queryByText('1 - 2 of 2')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Next page'})).not.toBeInTheDocument();
        });

        it('renders the footer returned by a children function below the list when hideFooter is set', () => {
            const {container} = renderWithContext(
                <BackstageList
                    {...baseProps}
                    hideFooter={true}
                >
                    {() => [items, true, (
                        <div
                            key='footer'
                            data-testid='customFooter'
                        />
                    )]}
                </BackstageList>,
            );

            const footer = screen.getByTestId('customFooter');
            expect(container.querySelector('.backstage-list')).not.toContainElement(footer);
            expect(container.querySelector('.backstage-list')!.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
            expect(screen.queryByText('1 - 2 of 2')).not.toBeInTheDocument();
        });

        it('renders the footer prop below the list in place of the built-in footer', () => {
            const {container} = renderWithContext(
                <BackstageList
                    {...baseProps}
                    footer={<div data-testid='customFooter'/>}
                >
                    {items}
                </BackstageList>,
            );

            const footer = screen.getByTestId('customFooter');
            expect(container.querySelector('.backstage-list')).not.toContainElement(footer);
            expect(container.querySelector('.backstage-list')!.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
            expect(screen.queryByText('1 - 2 of 2')).not.toBeInTheDocument();
        });

        it('does not render the footer prop while loading', () => {
            renderWithContext(
                <BackstageList
                    {...baseProps}
                    loading={true}
                    footer={<div data-testid='customFooter'/>}
                >
                    {items}
                </BackstageList>,
            );

            expect(screen.queryByTestId('customFooter')).not.toBeInTheDocument();
        });

        it('renders no footer when the footer prop is null', () => {
            renderWithContext(
                <BackstageList
                    {...baseProps}
                    footer={null}
                >
                    {items}
                </BackstageList>,
            );

            expect(screen.getByText('Thing 1')).toBeInTheDocument();
            expect(screen.queryByText('1 - 2 of 2')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Next page'})).not.toBeInTheDocument();
        });
    });

    it('reports each change to the search text', async () => {
        const onSearchChange = jest.fn();
        renderWithContext(
            <BackstageList
                {...baseProps}
                onSearchChange={onSearchChange}
            />,
        );

        await userEvent.type(screen.getByRole('searchbox'), 'ab');
        await userEvent.clear(screen.getByRole('searchbox'));

        expect(onSearchChange.mock.calls).toEqual([['a'], ['ab'], ['']]);
    });

    describe('loadFailed', () => {
        it('shows the error but neither an empty state, an empty list nor a footer when nothing loaded', async () => {
            const {container} = renderWithContext(
                <BackstageList
                    {...baseProps}
                    error='Things could not be loaded.'
                    loadFailed={true}
                />,
            );

            expect(screen.getByText('Things could not be loaded.')).toBeInTheDocument();
            expect(screen.queryByText('No things yet')).not.toBeInTheDocument();
            expect(container.querySelector('.backstage-list')).not.toBeInTheDocument();
            expect(container.querySelector('.backstage-footer')).not.toBeInTheDocument();

            await userEvent.type(screen.getByRole('searchbox'), 'zzz');
            expect(screen.queryByText('No things match zzz')).not.toBeInTheDocument();
        });

        it('still shows items the page already has', () => {
            renderWithContext(
                <BackstageList
                    {...baseProps}
                    loadFailed={true}
                >
                    {[(
                        <Item
                            key='1'
                            name='Thing 1'
                        />
                    )]}
                </BackstageList>,
            );

            expect(screen.getByText('Thing 1')).toBeInTheDocument();
            expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
        });
    });
});
