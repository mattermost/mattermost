// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {lazyWithRetry} from 'utils/chunk_load';

// See LICENSE.txt for license information.

// Lazy-wrapped so monaco-editor stays out of the main channels bundle; consumers render inside <Suspense>.
export const AccessControlTableEditor = lazyWithRetry(() => import(/* webpackChunkName: 'access-control-editors' */ 'components/admin_console/access_control/editors/table_editor/table_editor'));
export const AccessControlCELEditor = lazyWithRetry(() => import(/* webpackChunkName: 'access-control-editors' */ 'components/admin_console/access_control/editors/cel_editor/editor'));
