// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// eslint-plugin-headers ships defaultOptions that fail its own schema; ESLint
// ignores this, but oxlint validates them when loading the plugin.
import headers from 'eslint-plugin-headers';

const rules = Object.fromEntries(
    Object.entries(headers.rules).map(([name, rule]) => {
        const {defaultOptions, ...meta} = rule.meta;
        return [name, {...rule, meta}];
    }),
);

export default {meta: {name: 'headers'}, rules};
