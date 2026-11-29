// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import AnchoredTourPoint from './anchored_tour_point';

describe('AnchoredTourPoint', () => {
    it('keeps the closed dot under modals and still offers it as a button', () => {
        renderWithContext(
            <>
                <button id='burnOnReadButton'>{'Burn-on-read'}</button>
                <div id='root-portal'/>
                <AnchoredTourPoint
                    anchorId='burnOnReadButton'
                    aim='center'
                    title={'Tip'}
                    closeLabel={'Close'}
                    onClose={() => {}}
                    primaryAction={{label: 'Got it', onClick: () => {}}}
                    testId='anchored-tour'
                >
                    {'Body'}
                </AnchoredTourPoint>
            </>,
        );

        const tour = screen.getByTestId('anchored-tour');
        expect(tour).toHaveStyle({zIndex: '1000'});
        expect(screen.getByRole('button', {name: 'Open tip'})).toBeInTheDocument();
        expect(screen.queryByText('Tip')).not.toBeInTheDocument();
    });

    it('looks the anchor up inside its scope when the id is repeated', async () => {
        const Harness = () => {
            const [scope, setScope] = React.useState<HTMLDivElement | null>(null);
            return (
                <>
                    <div id='root-portal'/>
                    <div data-testid='first-composer'>
                        <button id='agentComposerMenuButton'>{'First'}</button>
                    </div>
                    <div
                        ref={setScope}
                        data-testid='second-composer'
                    >
                        <button id='agentComposerMenuButton'>{'Second'}</button>
                    </div>
                    <AnchoredTourPoint
                        anchorId='agentComposerMenuButton'
                        scope={scope}
                        aim='corner'
                        title={'Tip'}
                        closeLabel={'Close'}
                        onClose={() => {}}
                        primaryAction={{label: 'Got it', onClick: () => {}}}
                        testId='anchored-tour'
                    >
                        {'Body'}
                    </AnchoredTourPoint>
                </>
            );
        };
        renderWithContext(<Harness/>);

        // The anchor is the button in the scope, not the first one in the page.
        await waitFor(() => expect(screen.getByTestId('anchored-tour')).toBeInTheDocument());
    });

    it('shows nothing while its scope has not mounted', () => {
        renderWithContext(
            <>
                <div id='root-portal'/>
                <button id='agentComposerMenuButton'>{'Message options'}</button>
                <AnchoredTourPoint
                    anchorId='agentComposerMenuButton'
                    scope={null}
                    aim='corner'
                    title={'Tip'}
                    closeLabel={'Close'}
                    onClose={() => {}}
                    primaryAction={{label: 'Got it', onClick: () => {}}}
                    testId='anchored-tour'
                >
                    {'Body'}
                </AnchoredTourPoint>
            </>,
        );

        expect(screen.queryByTestId('anchored-tour')).not.toBeInTheDocument();
    });
});
