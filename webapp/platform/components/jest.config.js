// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/** @type {import('jest').Config} */

const config = {
    moduleDirectories: ['node_modules'],
    modulePaths: ['<rootDir>/src'],
    testEnvironment: 'jsdom',
    testPathIgnorePatterns: ['/node_modules/', '/.rollup.cache/', '/dist/'],
    transformIgnorePatterns: ['node_modules/(?!react-intl|intl-messageformat|@formatjs)'],
    clearMocks: true,
    moduleNameMapper: {
        '^@mattermost/(components)$': '<rootDir>/../platform/$1/src',
        '^@mattermost/(client)$': '<rootDir>/../platform/$1/src',
        '^@mattermost/(types)/(.*)$': '<rootDir>/../platform/$1/src/$2',
        '^.+\\.(css|scss)$': 'identity-obj-proxy',
    },
    moduleFileExtensions: ['ts', 'tsx', 'js', 'jsx'],
    setupFilesAfterEnv: ['<rootDir>/setup_jest.ts'],
    collectCoverageFrom: [
        'src/**/*.{js,jsx,ts,tsx}',
    ],
    coveragePathIgnorePatterns: [
        '/node_modules/',
        '/.rollup.cache/',
        '/dist/',
    ],
    coverageReporters: ['json', 'lcov', 'text-summary'],
};

module.exports = config;
