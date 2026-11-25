// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import userEvent from '@testing-library/user-event';
import React from 'react';

import type {EntityCard} from '@mattermost/types/posts';

import {renderWithContext} from 'tests/react_testing_utils';

import EntityCardView from './entity_card';

jest.mock('components/block_renderer', () => {
    const {useContext} = jest.requireActual('react');
    const {MmBlocksFieldOpenContext} = jest.requireActual('components/block_renderer/context');
    return {
        BlockRenderer: () => {
            const onOpen = useContext(MmBlocksFieldOpenContext);
            return (
                <button
                    type='button'
                    data-testid='block-renderer'
                    onClick={() => onOpen?.({typeId: 'com.mattermost.cyberlens:cvss', value: 'CVSS:3.1/AV:N', label: 'Vector'})}
                />
            );
        },
    };
});
jest.mock('components/block_renderer/translation/mm_block', () => ({
    translateMMBlocks: (blocks: unknown[]) => blocks,
}));
jest.mock('components/external_link', () => ({
    __esModule: true,
    default: ({children, href, ...rest}: React.AnchorHTMLAttributes<HTMLAnchorElement>) => (
        <a
            href={href}
            {...rest}
        >{children}</a>
    ),
}));

describe('EntityCardView', () => {
    const baseCard: EntityCard = {
        type_id: 'mm:time',
        value: '2024-06-01T15:04:05Z',
        title: 'Timestamp',
        instant: Date.parse('2024-06-01T15:04:05Z'),
        blocks: [{type: 'text', text: '**UTC:** 15:04 UTC'}],
        url: 'https://example.com/time',
        rows: [{label: 'URL', value: 'https://example.com/time'}],
    };

    it('renders the blocks body and still shows the card url', () => {
        const {getByTestId} = renderWithContext(
            <EntityCardView card={baseCard}/>,
        );

        expect(getByTestId('entity-card')).toBeInTheDocument();
        expect(getByTestId('entity-card-blocks')).toBeInTheDocument();
        expect(getByTestId('entity-card-link')).toHaveAttribute('href', 'https://example.com/time');
    });

    it('lets a typed field in the blocks body open another entity', async () => {
        const onOpen = jest.fn();
        const {getByTestId} = renderWithContext(
            <EntityCardView
                card={baseCard}
                onOpen={onOpen}
            />,
        );
        await userEvent.click(getByTestId('block-renderer'));
        expect(onOpen).toHaveBeenCalledWith({
            typeId: 'com.mattermost.cyberlens:cvss',
            value: 'CVSS:3.1/AV:N',
            label: 'Vector',
        });
    });

    it('renders a related term as its link and opens a typed value that has none', async () => {
        const onOpen = jest.fn();
        const card: EntityCard = {
            ...baseCard,
            related: [
                {label: 'Glossary', text: 'MLT', type_id: 'com.example:acronym', url: '/conflux/team/pages/abcdefghijklmnopqrstuvwxyz'},
                {label: 'When', text: '16:30 CET', type_id: 'mm:time'},
            ],
        };
        const {getByRole} = renderWithContext(
            <EntityCardView
                card={card}
                onOpen={onOpen}
            />,
        );

        const term = getByRole('link', {name: 'MLT'});
        expect(term).toHaveAttribute('href', '/conflux/team/pages/abcdefghijklmnopqrstuvwxyz');
        await userEvent.click(term);
        expect(onOpen).not.toHaveBeenCalled();

        await userEvent.click(getByRole('button', {name: '16:30 CET'}));
        expect(onOpen).toHaveBeenCalledWith({typeId: 'mm:time', value: '16:30 CET', label: 'When'});
    });

    it('hops related entities on value when display text includes a name', async () => {
        const onOpen = jest.fn();
        const card: EntityCard = {
            ...baseCard,
            related: [{
                label: 'CWE',
                text: 'CWE-502 Deserialization of Untrusted Data',
                value: 'CWE-502',
                type_id: 'com.mattermost.cyberlens:cwe',
            }],
        };
        const {getByRole} = renderWithContext(
            <EntityCardView
                card={card}
                onOpen={onOpen}
            />,
        );

        await userEvent.click(getByRole('button', {name: 'CWE-502 Deserialization of Untrusted Data'}));
        expect(onOpen).toHaveBeenCalledWith({
            typeId: 'com.mattermost.cyberlens:cwe',
            value: 'CWE-502',
            label: 'CWE',
        });
    });

    it('renders related below sections', () => {
        const card: EntityCard = {
            type_id: 'com.mattermost.cyberlens:cwe',
            value: 'CWE-502',
            title: 'Deserialization of Untrusted Data',
            sections: [{title: 'Mitigations', count: 1, items: [{head: 'M1', text: 'Validate'}]}],
            related: [{label: 'Parent', text: 'CWE-913', type_id: 'com.mattermost.cyberlens:cwe'}],
        };
        const {container, getByText} = renderWithContext(
            <EntityCardView card={card}/>,
        );
        const html = container.textContent || '';
        expect(html.indexOf('Mitigations')).toBeGreaterThan(-1);
        expect(html.indexOf('Related')).toBeGreaterThan(html.indexOf('Mitigations'));
        expect(getByText('Parent')).toBeInTheDocument();
        expect(getByText('CWE-913')).toBeInTheDocument();
    });

    it('uses FIRST CVSS qualitative colors for the severity chrome', () => {
        const card: EntityCard = {
            type_id: 'com.mattermost.cyberlens:cve',
            value: 'CVE-2021-44228',
            title: 'Log4Shell',
            severity: 'CRITICAL',
            score: '10.0',
        };
        const {getByTestId} = renderWithContext(
            <EntityCardView card={card}/>,
        );
        expect(getByTestId('entity-severity')).toHaveStyle({background: '#cc0500'});
    });
    describe('map parts', () => {
        const mapCard: EntityCard = {
            type_id: 'com.example:geojson',
            value: 'area-1',
            title: 'Area',
            map: {
                kind: 'overlay',
                overlays: [{kind: 'circle', center: {lat: 1, lon: 2}, radius_m: 500}],
            },
        };

        const parts = (...names: string[]) => ({
            plugins: {
                components: {
                    EntityCardPart: names.map((part) => ({
                        id: part,
                        pluginId: 'test',
                        part,
                        component: jest.fn(({overlayParts}: {overlayParts?: Array<{part: string}>}) => (
                            <div data-testid={`part-${part}`}>{(overlayParts ?? []).map((overlay) => overlay.part).join(',')}</div>
                        )),
                    })),
                },
            },
        });

        it('draws a card that has only overlays through the map part and hands it the overlay parts', () => {
            const {getByTestId, queryAllByTestId} = renderWithContext(
                <EntityCardView card={mapCard}/>,
                parts('map', 'mapOverlay') as never,
            );
            expect(getByTestId('part-map')).toHaveTextContent('mapOverlay');
            expect(queryAllByTestId('part-mapOverlay')).toHaveLength(0);
        });

        it('still renders other parts after the card body', () => {
            const {getByTestId} = renderWithContext(
                <EntityCardView card={mapCard}/>,
                parts('map', 'timeline') as never,
            );
            expect(getByTestId('part-timeline')).toBeInTheDocument();
        });

        it('renders no map part for a card without a map payload', () => {
            const {queryByTestId} = renderWithContext(
                <EntityCardView card={{...mapCard, map: undefined}}/>,
                parts('map') as never,
            );
            expect(queryByTestId('part-map')).not.toBeInTheDocument();
        });
    });
});
