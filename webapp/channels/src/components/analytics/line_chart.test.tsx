// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import LineChart from 'components/analytics/line_chart';

import {renderWithContext} from 'tests/react_testing_utils';

jest.mock('chart.js/auto');

describe('components/analytics/line_chart.tsx', () => {
    test('should pass new data to the chart when the data changes', () => {
        const Chart = jest.requireMock('chart.js/auto');

        const oldData = {
            labels: ['a', 'b'],
            datasets: [{data: [1, 2]}],
        };
        const newData = {
            labels: ['a', 'b', 'c'],
            datasets: [{data: [1, 2, 3]}],
        };

        const {rerender} = renderWithContext(
            <LineChart
                id='test'
                title='Test'
                data={oldData}
            />,
        );

        expect(Chart).toHaveBeenCalledTimes(1);
        const chart = Chart.mock.instances[0];
        expect(chart.update).not.toHaveBeenCalled();

        rerender(
            <LineChart
                id='test'
                title='Test'
                data={newData}
            />,
        );

        expect(Chart).toHaveBeenCalledTimes(1);
        expect(chart.data).toEqual(newData);
        expect(chart.update).toHaveBeenCalledTimes(1);
    });
});
