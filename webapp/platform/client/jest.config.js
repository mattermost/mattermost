// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/** @type {import('jest').Config} */

module.exports = {
    moduleNameMapper: {
        '^@mattermost/types/(.*)$': '<rootDir>/../types/src/$1',
    },
    testPathIgnorePatterns: ['/node_modules/', '/lib/'],
    transformIgnorePatterns: [
        'node_modules/(?!nock|@mswjs/interceptors|rettime|@open-draft/until)',
    ],
    transform: {
        '^.+\\.(js|ts|mjs)$': 'babel-jest',
    },
    collectCoverageFrom: [
        'src/**/*.{js,jsx,ts,tsx}',
    ],
    coveragePathIgnorePatterns: [
        '/node_modules/',
    ],
    coverageReporters: ['json', 'lcov', 'text-summary'],
};
