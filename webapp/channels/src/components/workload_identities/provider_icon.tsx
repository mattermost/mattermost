// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

export const ProviderIcon: React.FC<{template: string}> = ({template}) => (
    <span
        className='wi-provider-icon'
        aria-hidden='true'
    >
        {iconSvg(template)}
    </span>
);

function iconSvg(template: string): React.ReactNode {
    switch (template) {
    case 'github_actions':
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='currentColor'
            >
                <path d='M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.58.1.79-.25.79-.56v-2.02c-3.2.7-3.87-1.54-3.87-1.54-.52-1.33-1.28-1.68-1.28-1.68-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.18 1.76 1.18 1.03 1.76 2.69 1.25 3.35.96.1-.74.4-1.25.73-1.54-2.55-.29-5.24-1.28-5.24-5.68 0-1.25.45-2.28 1.18-3.08-.12-.29-.51-1.46.11-3.04 0 0 .96-.31 3.15 1.18a10.9 10.9 0 0 1 5.74 0c2.19-1.49 3.15-1.18 3.15-1.18.62 1.58.23 2.75.11 3.04.73.8 1.18 1.83 1.18 3.08 0 4.41-2.69 5.39-5.26 5.67.41.36.78 1.06.78 2.13v3.16c0 .31.21.67.8.56A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5Z'/>
            </svg>
        );
    case 'gitlab_ci':
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='none'
            >
                <path
                    d='M12 21.5 16.4 8H7.6L12 21.5Z'
                    fill='#E24329'
                />
                <path
                    d='M12 21.5 7.6 8H1.8L12 21.5Z'
                    fill='#FC6D26'
                />
                <path
                    d='M1.8 8 .5 12a.9.9 0 0 0 .33 1L12 21.5 1.8 8Z'
                    fill='#FCA326'
                />
                <path
                    d='M1.8 8h5.8L5.1 1.7a.45.45 0 0 0-.86 0L1.8 8Z'
                    fill='#E24329'
                />
                <path
                    d='M12 21.5 16.4 8h5.8L12 21.5Z'
                    fill='#FC6D26'
                />
                <path
                    d='M22.2 8 23.5 12a.9.9 0 0 1-.33 1L12 21.5 22.2 8Z'
                    fill='#FCA326'
                />
                <path
                    d='M22.2 8h-5.8l2.5-6.3a.45.45 0 0 1 .86 0L22.2 8Z'
                    fill='#E24329'
                />
            </svg>
        );
    case 'entra_id':
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='none'
            >
                <path
                    d='M12 2 2 14.5l10 7.5 10-7.5L12 2Z'
                    fill='#0078D4'
                />
                <path
                    d='M12 2v20l10-7.5L12 2Z'
                    fill='#50E6FF'
                    fillOpacity='0.7'
                />
            </svg>
        );
    case 'kubernetes':
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='none'
            >
                <path
                    d='M12 2 3.5 6.8v10.4L12 22l8.5-4.8V6.8L12 2Z'
                    fill='#326CE5'
                />
                <circle
                    cx='12'
                    cy='12'
                    r='3'
                    stroke='#fff'
                    strokeWidth='1.8'
                />
                <path
                    d='M12 5v4M12 15v4M6 8.5l3.4 2M14.6 13.5 18 15.5M18 8.5l-3.4 2M9.4 13.5 6 15.5'
                    stroke='#fff'
                    strokeWidth='1.5'
                    strokeLinecap='round'
                />
            </svg>
        );
    case 'spiffe':
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='none'
            >
                <path
                    d='M12 2 4 5.5v6.2c0 5 3.4 9.3 8 10.8 4.6-1.5 8-5.8 8-10.8V5.5L12 2Z'
                    stroke='#00A699'
                    strokeWidth='2'
                    fill='#00A699'
                    fillOpacity='0.16'
                />
                <path
                    d='m9 12 2 2 4-4.5'
                    stroke='#00A699'
                    strokeWidth='2'
                    strokeLinecap='round'
                    strokeLinejoin='round'
                />
            </svg>
        );
    default:
        return (
            <svg
                width='18'
                height='18'
                viewBox='0 0 24 24'
                fill='none'
            >
                <circle
                    cx='9'
                    cy='12'
                    r='4.5'
                    stroke='currentColor'
                    strokeWidth='1.8'
                />
                <path
                    d='M13.5 12H22m-3 0v3m-3-3v2'
                    stroke='currentColor'
                    strokeWidth='1.8'
                    strokeLinecap='round'
                />
            </svg>
        );
    }
}
