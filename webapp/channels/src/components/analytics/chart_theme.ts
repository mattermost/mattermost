// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Chart.js draws on a canvas and cannot resolve CSS variables, so read the
// current theme from :root when a chart is created.
export function getChartThemeColors() {
    const style = getComputedStyle(document.documentElement);
    const color = style.getPropertyValue('--center-channel-color-rgb').trim() || '63, 67, 80';
    const bg = style.getPropertyValue('--center-channel-bg-rgb').trim() || '255, 255, 255';

    return {
        text: `rgba(${color}, 0.72)`,
        grid: `rgba(${color}, 0.08)`,
        border: `rgba(${color}, 0.16)`,
        background: `rgb(${bg})`,
    };
}
