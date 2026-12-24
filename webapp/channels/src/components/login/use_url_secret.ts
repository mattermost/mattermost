// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';
import {useHistory, useLocation} from 'react-router-dom';

// Reads a secret from the query string once and takes it out of the address
// bar and the browser history.
export function useUrlSecret(param: string): string {
    const history = useHistory();
    const {pathname, search} = useLocation();
    const [secret] = useState(() => new URLSearchParams(search).get(param) ?? '');

    useEffect(() => {
        const query = new URLSearchParams(search);
        if (query.has(param)) {
            query.delete(param);
            history.replace({pathname, search: query.toString()});
        }
    }, [history, param, pathname, search]);

    return secret;
}
