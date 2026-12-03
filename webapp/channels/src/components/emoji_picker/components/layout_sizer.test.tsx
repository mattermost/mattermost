// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, render, screen} from 'tests/react_testing_utils';

import LayoutSizer from './layout_sizer';

// The shared jest setup replaces LayoutSizer with a fixed-size mock, so use the real one here
jest.unmock('components/emoji_picker/components/layout_sizer');

describe('LayoutSizer', () => {
    let clientWidth = 200;
    let clientHeight = 100;
    let resizeCallback: () => void = () => {};
    const originalResizeObserver = window.ResizeObserver;

    beforeEach(() => {
        clientWidth = 200;
        clientHeight = 100;

        jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => clientWidth);
        jest.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(() => clientHeight);
        jest.spyOn(window, 'getComputedStyle').mockReturnValue({
            paddingTop: '4px',
            paddingBottom: '4px',
            paddingLeft: '0px',
            paddingRight: '0px',
        } as CSSStyleDeclaration);

        window.ResizeObserver = class {
            constructor(callback: () => void) {
                resizeCallback = callback;
            }
            observe = jest.fn();
            unobserve = jest.fn();
            disconnect = jest.fn();
        } as unknown as typeof ResizeObserver;
    });

    afterEach(() => {
        jest.restoreAllMocks();
        window.ResizeObserver = originalResizeObserver;
    });

    const renderSizer = () => render(
        <div>
            <LayoutSizer>
                {({height, width}) => <span data-testid='size'>{`${width}x${height}`}</span>}
            </LayoutSizer>
        </div>,
    );

    test('should pass the parent size minus its padding to its children', () => {
        renderSizer();

        expect(screen.getByTestId('size')).toHaveTextContent('200x92');
    });

    test('should not render its children while the parent has no size', () => {
        clientWidth = 0;
        clientHeight = 0;

        renderSizer();

        expect(screen.queryByTestId('size')).not.toBeInTheDocument();
    });

    test('should measure again when the parent is resized', () => {
        renderSizer();

        clientWidth = 300;
        clientHeight = 200;
        act(() => resizeCallback());

        expect(screen.getByTestId('size')).toHaveTextContent('300x192');
    });
});
