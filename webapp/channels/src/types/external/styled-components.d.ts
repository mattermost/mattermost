// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {CSSProp} from 'styled-components';

declare module 'react' {
    interface Attributes {
        css?: CSSProp;
    }
}
