// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

type Props = {
    className?: string;
};

const WorkloadIdentitiesSvg = ({className}: Props) => (
    <svg
        className={className}
        width='119'
        height='90'
        viewBox='0 0 119 90'
        fill='none'
        xmlns='http://www.w3.org/2000/svg'
        aria-hidden={true}
    >
        {/* Background horizontal pill bars matching Compass Integrations illustrations */}
        <rect
            x='20'
            y='2'
            width='79'
            height='22'
            rx='3.75'
            fill='var(--center-channel-color)'
            fillOpacity='0.06'
        />
        <rect
            x='8'
            y='28'
            width='103'
            height='24'
            rx='3.75'
            fill='var(--center-channel-color)'
            fillOpacity='0.06'
        />
        <rect
            x='15'
            y='56'
            width='90'
            height='22'
            rx='3.75'
            fill='var(--center-channel-color)'
            fillOpacity='0.06'
        />

        {/* Subtle federated circuit traces */}
        <g opacity='0.65'>
            <path
                d='M14 40H26L32 34'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.32'
                strokeWidth='1.5'
                strokeLinecap='round'
                strokeLinejoin='round'
            />
            <circle
                cx='12'
                cy='40'
                r='2.5'
                fill='var(--center-channel-bg)'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.4'
                strokeWidth='1.5'
            />
            <path
                d='M105 40H93L87 46'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.32'
                strokeWidth='1.5'
                strokeLinecap='round'
                strokeLinejoin='round'
            />
            <circle
                cx='107'
                cy='40'
                r='2.5'
                fill='var(--center-channel-bg)'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.4'
                strokeWidth='1.5'
            />
            <path
                d='M96 20H104V28'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.28'
                strokeWidth='1.5'
                strokeLinecap='round'
                strokeLinejoin='round'
            />
            <path
                d='M24 68H18V60'
                stroke='var(--center-channel-color)'
                strokeOpacity='0.28'
                strokeWidth='1.5'
                strokeLinecap='round'
                strokeLinejoin='round'
            />
        </g>

        {/* Central shield representing federated workload identity */}
        <path
            d='M59.5 13L83 22V43.5C83 58.5 72.8 71.2 59.5 76C46.2 71.2 36 58.5 36 43.5V22L59.5 13Z'
            fill='var(--center-channel-bg)'
            stroke='var(--center-channel-color)'
            strokeOpacity='0.72'
            strokeWidth='2'
            strokeLinejoin='round'
        />
        <path
            d='M59.5 18.5L78 25.6V43.2C78 55.3 69.8 65.7 59.5 69.9C49.2 65.7 41 55.3 41 43.2V25.6L59.5 18.5Z'
            fill='var(--button-bg)'
            fillOpacity='0.14'
        />

        {/* Federated token / key badge inside shield */}
        <circle
            cx='59.5'
            cy='37'
            r='7.5'
            fill='var(--center-channel-bg)'
            stroke='var(--button-bg)'
            strokeWidth='2.2'
        />
        <circle
            cx='59.5'
            cy='37'
            r='2.5'
            fill='var(--button-bg)'
        />
        <path
            d='M59.5 44.5V58.5M59.5 52H65M59.5 56.5H63.5'
            stroke='var(--button-bg)'
            strokeWidth='2.2'
            strokeLinecap='round'
            strokeLinejoin='round'
        />

        {/* Small verified badge dot in top-right of shield */}
        <circle
            cx='80'
            cy='24'
            r='7'
            fill='var(--button-bg)'
            stroke='var(--center-channel-bg)'
            strokeWidth='2'
        />
        <path
            d='M77 24L79.1 26.1L83.2 22'
            stroke='var(--button-color)'
            strokeWidth='1.8'
            strokeLinecap='round'
            strokeLinejoin='round'
        />
    </svg>
);

export default WorkloadIdentitiesSvg;
