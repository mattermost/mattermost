// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, render, screen} from 'tests/react_testing_utils';

import AutoHeightSwitcher, {AutoHeightSlots} from './auto_height_switcher';

const first = 'first';
const second = 'second';
const probe = 'probe';

describe('AutoHeightSwitcher', () => {
    test('should render the visible slot and update it when the slot content changes', () => {
        const updated = 'first updated';
        const {rerender} = render(
            <AutoHeightSwitcher
                showSlot={AutoHeightSlots.SLOT1}
                slot1={<div>{first}</div>}
                slot2={<div>{second}</div>}
            />,
        );

        expect(screen.getByText(first)).toBeInTheDocument();
        expect(screen.queryByText(second)).not.toBeInTheDocument();

        rerender(
            <AutoHeightSwitcher
                showSlot={AutoHeightSlots.SLOT1}
                slot1={<div>{updated}</div>}
                slot2={<div>{second}</div>}
            />,
        );

        expect(screen.getByText(updated)).toBeInTheDocument();
    });

    test('should swap content when showSlot changes', () => {
        const slots = {slot1: <div>{first}</div>, slot2: <div>{second}</div>};
        const {rerender} = render(
            <AutoHeightSwitcher
                showSlot={AutoHeightSlots.SLOT1}
                {...slots}
            />,
        );

        rerender(
            <AutoHeightSwitcher
                showSlot={AutoHeightSlots.SLOT2}
                {...slots}
            />,
        );

        expect(screen.getByText(second)).toBeInTheDocument();
    });

    test('should settle on the last slot when showSlot changes during a transition', () => {
        jest.useFakeTimers();

        try {
            const slots = {slot1: <div>{first}</div>, slot2: <div>{second}</div>};
            const {container, rerender} = render(
                <AutoHeightSwitcher
                    showSlot={AutoHeightSlots.SLOT1}
                    {...slots}
                />,
            );

            for (const showSlot of [AutoHeightSlots.SLOT2, AutoHeightSlots.SLOT1]) {
                rerender(
                    <AutoHeightSwitcher
                        showSlot={showSlot}
                        {...slots}
                    />,
                );
            }

            act(() => {
                jest.advanceTimersByTime(250);
            });

            expect(screen.getByText(first)).toBeInTheDocument();
            expect(screen.queryByText(second)).not.toBeInTheDocument();
            expect(container.querySelector('.AutoHeight')).toHaveStyle({height: 'auto', overflow: 'visible'});
        } finally {
            jest.useRealTimers();
        }
    });

    test('should not commit an extra render when the parent passes a new slot element with an unchanged slot', () => {
        const onRender = jest.fn();
        const renderSwitcher = () => (
            <React.Profiler
                id='switcher'
                onRender={onRender}
            >
                <AutoHeightSwitcher
                    showSlot={AutoHeightSlots.SLOT1}
                    slot1={<div>{probe}</div>}
                    slot2={null}
                />
            </React.Profiler>
        );

        const {rerender} = render(renderSwitcher());
        onRender.mockClear();

        // A new element identity on every parent render must not make the switcher
        // copy it into state and commit again (React error #185 on bursts of store updates).
        const parentRenders = 5;
        for (let i = 0; i < parentRenders; i++) {
            rerender(renderSwitcher());
        }

        expect(onRender).toHaveBeenCalledTimes(parentRenders);
    });
});
