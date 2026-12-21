// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChartData} from 'chart.js';
import React from 'react';

import DoughnutChart from 'components/analytics/doughnut_chart';

import {renderWithContext} from 'tests/react_testing_utils';

jest.mock('chart.js/auto');

describe('components/analytics/doughnut_chart.tsx', () => {
    test('should render loaded without data', () => {
        const Chart = jest.requireMock('chart.js/auto');
        const data: ChartData | undefined = undefined;

        renderWithContext(
            <DoughnutChart
                title='Test'
                height={400}
                width={600}
                data={data}
            />,
        );

        expect(Chart).not.toHaveBeenCalled();
    });

    test('should render loaded with data', () => {
        const Chart = jest.requireMock('chart.js/auto');
        const data: ChartData = {
            datasets: [
                {data: [1, 2, 3]},
            ],
        };

        renderWithContext(
            <DoughnutChart
                title='Test'
                height={400}
                width={600}
                data={data}
            />,
        );

        expect(Chart).toHaveBeenCalledWith(expect.anything(), {
            data,
            options: {
                plugins: {legend: {labels: {color: 'rgba(63, 67, 80, 0.72)'}}},
                elements: {arc: {borderColor: 'rgb(255, 255, 255)'}},
            },
            type: 'doughnut',
        });
    });

    test('should use the theme colours from CSS variables', () => {
        const Chart = jest.requireMock('chart.js/auto');
        const data: ChartData = {
            datasets: [
                {data: [1, 2, 3]},
            ],
        };

        document.documentElement.style.setProperty('--center-channel-color-rgb', '221, 223, 228');
        document.documentElement.style.setProperty('--center-channel-bg-rgb', '25, 27, 31');

        try {
            renderWithContext(
                <DoughnutChart
                    title='Test'
                    height={400}
                    width={600}
                    data={data}
                />,
            );
        } finally {
            document.documentElement.style.removeProperty('--center-channel-color-rgb');
            document.documentElement.style.removeProperty('--center-channel-bg-rgb');
        }

        expect(Chart).toHaveBeenLastCalledWith(expect.anything(), expect.objectContaining({
            options: {
                plugins: {legend: {labels: {color: 'rgba(221, 223, 228, 0.72)'}}},
                elements: {arc: {borderColor: 'rgb(25, 27, 31)'}},
            },
        }));
    });

    test('should create and destroy the chart on mount and unmount with data', () => {
        const Chart = jest.requireMock('chart.js/auto');

        const data: ChartData = {
            datasets: [
                {data: [1, 2, 3]},
            ],
            labels: ['test1', 'test2', 'test3'],
        };

        const {unmount} = renderWithContext(
            <DoughnutChart
                title='Test'
                height={400}
                width={600}
                data={data}
            />,
        );

        expect(Chart).toHaveBeenCalled();
        unmount();
    });

    test('should update the chart on data change', () => {
        const Chart = jest.requireMock('chart.js/auto');

        const oldData: ChartData = {
            datasets: [
                {data: [1, 2, 3]},
            ],
            labels: ['test1', 'test2', 'test3'],
        };

        const newData: ChartData = {
            datasets: [
                {data: [1, 2, 3, 4]},
            ],
            labels: ['test1', 'test2', 'test3', 'test4'],
        };

        const {rerender} = renderWithContext(
            <DoughnutChart
                title='Test'
                height={400}
                width={600}
                data={oldData}
            />,
        );

        expect(Chart).toHaveBeenCalled();
        expect(Chart.mock.instances[0].update).not.toHaveBeenCalled();

        rerender(
            <DoughnutChart
                title='new title'
                height={400}
                width={600}
                data={oldData}
            />,
        );
        expect(Chart.mock.instances[0].update).not.toHaveBeenCalled();

        rerender(
            <DoughnutChart
                title='new title'
                height={400}
                width={600}
                data={newData}
            />,
        );
        expect(Chart.mock.instances[0].update).toHaveBeenCalled();
    });
});
