// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React, {useRef} from 'react';

import {renderWithContext} from 'tests/react_testing_utils';
import {isChannelPopoutWindow} from 'utils/popouts/popout_windows';

import {CssVarKeyForResizable, SidebarSize} from '../constants';

import ResizableRhs from './index';

jest.mock('utils/popouts/popout_windows', () => ({
    ...jest.requireActual('utils/popouts/popout_windows'),
    isChannelPopoutWindow: jest.fn(() => false),
}));

describe('components/resizable_sidebar/ResizableRhs', () => {
    const cssVar = `--${CssVarKeyForResizable.RHS}`;

    function TestWrapper() {
        const rightWidthHolderRef = useRef<HTMLDivElement>(null);

        return (
            <>
                <div
                    id='width-holder'
                    ref={rightWidthHolderRef}
                />
                <ResizableRhs
                    id='rhs'
                    rightWidthHolderRef={rightWidthHolderRef}
                >
                    <div/>
                </ResizableRhs>
            </>
        );
    }

    test.each([
        ['the window shrinks into the medium size', {size: SidebarSize.MEDIUM}],
        ['the RHS is expanded', {isSidebarExpanded: true}],
    ])('should clear the width holder when %s during a drag', (_, rhsStateDiff) => {
        const {container, updateStoreState} = renderWithContext(
            <TestWrapper/>,
            {views: {rhs: {size: SidebarSize.LARGE, isSidebarExpanded: false}}},
        );

        const holder = container.querySelector<HTMLElement>('#width-holder')!;
        const divider = container.querySelector('#rhs')!.lastElementChild!;

        fireEvent.mouseDown(divider, {button: 0});
        expect(holder.style.getPropertyValue(cssVar)).not.toBe('');

        updateStoreState({views: {rhs: rhsStateDiff}});

        expect(holder.style.getPropertyValue(cssVar)).toBe('');
    });

    test.each([
        ['hide the resize handle at the medium size', false, 1],
        ['show the resize handle at the medium size in a channel popout', true, 2],
    ])('should %s', (_, isChannelPopout, childCount) => {
        jest.mocked(isChannelPopoutWindow).mockReturnValue(isChannelPopout);

        const {container} = renderWithContext(
            <TestWrapper/>,
            {views: {rhs: {size: SidebarSize.MEDIUM, isSidebarExpanded: false}}},
        );

        expect(container.querySelector('#rhs')!.childElementCount).toBe(childCount);
    });

    describe('when there may not be room beside the center channel', () => {
        function MainWrapper() {
            const rightWidthHolderRef = useRef<HTMLDivElement>(null);

            return (
                <div className='main-wrapper'>
                    <div id='SidebarContainer'/>
                    <div
                        id='width-holder'
                        ref={rightWidthHolderRef}
                    />
                    <ResizableRhs
                        id='rhs'
                        rightWidthHolderRef={rightWidthHolderRef}
                    >
                        <div/>
                    </ResizableRhs>
                </div>
            );
        }

        const overlapsCenterClass = 'sidebar--right--overlaps-center';

        beforeEach(() => {
            jest.mocked(isChannelPopoutWindow).mockReturnValue(false);
            jest.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(264);
        });

        afterEach(() => {
            jest.restoreAllMocks();
        });

        test.each([
            ['cover the center channel when it would be narrower than its minimum', 900, true],
            ['sit beside the center channel when there is room', 1000, false],
        ])('should %s', (_, mainWrapperWidth, overlaps) => {
            jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(mainWrapperWidth);

            const {container} = renderWithContext(
                <MainWrapper/>,
                {views: {rhs: {size: SidebarSize.MEDIUM, isSidebarExpanded: false}}},
            );

            expect(container.querySelector('#rhs')).toHaveProperty('className', overlaps ? overlapsCenterClass : '');
            expect(container.querySelector('#width-holder')!.classList.contains(overlapsCenterClass)).toBe(overlaps);
        });

        test.each([
            ['the RHS is expanded', {size: SidebarSize.MEDIUM, isSidebarExpanded: true}],
            ['the RHS is resizable', {size: SidebarSize.LARGE, isSidebarExpanded: false}],
        ])('should not cover the center channel when %s', (_, rhsState) => {
            jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(900);

            const {container} = renderWithContext(
                <MainWrapper/>,
                {views: {rhs: rhsState}},
            );

            expect(container.querySelector('#width-holder')!.classList.contains(overlapsCenterClass)).toBe(false);
            expect(container.querySelector('#rhs')!.classList.contains(overlapsCenterClass)).toBe(false);
        });
    });
});
