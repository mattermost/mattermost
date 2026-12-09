// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useEffect, useRef, useState} from 'react';
import {defineMessages} from 'react-intl';

import {copyToClipboard} from 'utils/utils';

type CopyOptions = {
    successCopyTimeout?: number;

    // Copied by onClick; callers that only know the text at click time use copy instead
    text?: string;
};

type CopyResponse = {
    copiedRecently: boolean;
    copyError: boolean;
    onClick: () => void;
    copy: (text: string) => void;
};

const DEFAULT_COPY_TIMEOUT = 4000;

export default function useCopyText({text = '', successCopyTimeout = DEFAULT_COPY_TIMEOUT}: CopyOptions = {}): CopyResponse {
    const [copiedRecently, setCopiedRecently] = useState(false);
    const [copyError, setCopyError] = useState(false);
    const timerRef = useRef<NodeJS.Timeout>(undefined);

    useEffect(() => () => clearTimeout(timerRef.current), []);

    const copy = useCallback(
        (value: string) => {
            copyToClipboard(value)
                .then(
                    () => {
                        setCopiedRecently(true);
                        setCopyError(false);
                    },
                    () => {
                        setCopiedRecently(false);
                        setCopyError(true);
                    },
                )
                .then(() => {
                    clearTimeout(timerRef.current);
                    timerRef.current = setTimeout(() => {
                        setCopiedRecently(false);
                        setCopyError(false);
                    }, successCopyTimeout);
                });
        },
        [successCopyTimeout],
    );

    const onClick = useCallback(() => copy(text), [copy, text]);

    return {
        copiedRecently,
        copyError,
        onClick,
        copy,
    };
}

export const messages = defineMessages({
    copy: {id: 'copy_text.copy', defaultMessage: 'Copy'},
    copied: {id: 'copy_text.copied', defaultMessage: 'Copied'},
});
