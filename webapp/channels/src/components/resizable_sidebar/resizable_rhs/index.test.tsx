// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React, {useRef} from 'react';

import {renderWithContext} from 'tests/react_testing_utils';

import {CssVarKeyForResizable, SidebarSize} from '../constants';

import ResizableRhs from './index';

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
});
