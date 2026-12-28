// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChartOptions} from 'chart.js';
import Chart from 'chart.js/auto';
import deepEqual from 'fast-deep-equal';
import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import {getChartThemeColors} from './chart_theme';

type Props = {
    title: React.ReactNode;
    width?: number;
    height?: number;
    data?: any;
    id: string;
    options?: ChartOptions;
};

export default class LineChart extends React.PureComponent<Props> {
    private canvasRef = React.createRef<HTMLCanvasElement>();

    public chart: Chart | null = null;
    public chartOptions: ChartOptions = {
        plugins: {
            legend: {
                display: false,
            },
        },
    };

    public componentDidMount(): void {
        this.initChart();
        window.addEventListener('resize', this.resizeChart);
    }

    public componentDidUpdate(prevProps: Props): void {
        const currentData = this.props.data && this.props.data.labels.length > 0;

        if (!currentData && this.chart) {
            // Clean up the rendered chart before we render and destroy its context
            this.chart.destroy();
            this.chart = null;
        }

        if (deepEqual(prevProps.data, this.props.data)) {
            return;
        }

        const hasData = this.props.data && this.props.data.labels.length > 0;
        const hasChart = Boolean(this.chart);

        if (hasData) {
            // Update the rendered chart or initialize it as necessary
            this.initChart(hasChart);
        }
    }

    public componentWillUnmount(): void {
        if (this.chart) {
            this.chart.destroy();
        }
        window.removeEventListener('resize', this.resizeChart);
    }

    private resizeChart = () => {
        if (this.chart && this.canvasRef.current && this.chart.options.responsive) {
            this.canvasRef.current.style.width = '100%';
        }
    };

    public initChart = (update?: boolean): void => {
        if (!this.canvasRef.current) {
            return;
        }

        const ctx = this.canvasRef.current.getContext('2d') as CanvasRenderingContext2D;
        const dataCopy: any = JSON.parse(JSON.stringify(this.props.data));
        const colors = getChartThemeColors();
        const scale = {
            ticks: {color: colors.text},
            grid: {color: colors.grid},
            border: {color: colors.border},
        };
        const options: ChartOptions = {
            ...this.chartOptions,
            scales: {x: scale, y: scale},
            elements: {
                point: {
                    borderColor: colors.background,
                    hoverBackgroundColor: colors.background,
                },
            },
            ...this.props.options,
        };

        if (update && this.chart) {
            this.chart.data = dataCopy;
            this.chart.options = options;
            this.chart.update();
        } else {
            this.chart = new Chart(ctx, {type: 'line', data: dataCopy, options});
        }
    };

    public render(): JSX.Element {
        let content;
        if (this.props.data == null) {
            content = (
                <FormattedMessage
                    id='analytics.chart.loading'
                    defaultMessage='Loading...'
                />
            );
        } else if (this.props.data.labels.length === 0) {
            content = (
                <h5>
                    <FormattedMessage
                        id='analytics.chart.meaningful'
                        defaultMessage='Not enough data for a meaningful representation.'
                    />
                </h5>
            );
        } else {
            content = (
                <canvas
                    data-testid={this.props.id}
                    ref={this.canvasRef}
                    width={this.props.width}
                    height={this.props.height}
                    data-labels={this.props.data.labels}
                />
            );
        }

        return (
            <div className='col-sm-12'>
                <div
                    data-testid={this.props.id + 'Chart'}
                    className='total-count by-day'
                >
                    <div
                        data-testid={this.props.id + 'Title'}
                        className='title'
                    >
                        {this.props.title}
                    </div>
                    <div
                        data-testid={this.props.id + 'Content'}
                        className='content'
                    >
                        {content}
                    </div>
                </div>
            </div>
        );
    }
}
