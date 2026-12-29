// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import typescript from '@rollup/plugin-typescript';
import copy from 'rollup-plugin-copy';

export default {
    input: 'src/index.ts',
    output: [
        {
            dir: 'dist',
            format: 'esm',
            sourcemap: true,
            preserveModules: true, // Keep file structure
            preserveModulesRoot: 'src',
        },
    ],
    plugins: [
        typescript(),
        copy({
            targets: [
                {src: 'src/asset/**/*', dest: 'dist/asset'}, // Copy assets to dist/
                {src: 'src/containers/assets/**/*', dest: 'dist/containers/assets'},
                // The mock server scripts. One target per folder, as the copy flattens the files it matches.
                {src: 'src/mock_servers/package.json', dest: 'dist/mock_servers'}, // Marks the scripts as CommonJS
                {src: 'src/mock_servers/file_server/*.js', dest: 'dist/mock_servers/file_server'},
                {src: 'src/mock_servers/libretranslate/*.js', dest: 'dist/mock_servers/libretranslate'},
                {src: 'src/mock_servers/webhook/*.js', dest: 'dist/mock_servers/webhook'},
                {src: 'src/mock_servers/webhook/routes/*.js', dest: 'dist/mock_servers/webhook/routes'},
                {src: 'src/mock_servers/webhook/utils/*.js', dest: 'dist/mock_servers/webhook/utils'},
            ],
        }),
    ],
    external: [
        '@playwright/test',
        '@mattermost/client',
        '@mattermost/types/config',
        '@axe-core/playwright',
        '@azure/storage-blob',
        '@percy/playwright',
        '@testcontainers/postgresql',
        '@expo/devcert',
        'dotenv',
        'ldapts',
        'luxon',
        'minio',
        'node:child_process',
        'node:crypto',
        'node:path',
        'node:fs',
        'node:fs/promises',
        'node:net',
        'node:os',
        'node:url',
        'node:util',
        'node:zlib',
        'mime-types',
        'testcontainers',
        'uuid',
        'async-wait-until',
        'chalk',
    ],
};
