// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useId, useState, type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import CodeBlock from 'components/code_block/code_block';
import useCopyText from 'components/common/hooks/useCopyText';

import './map_preview_source_controls.scss';

type Props = {
    code: string;
    language: string;
    children: React.ReactNode;
};

const COPY_FEEDBACK_TIMEOUT = 2000;

const MapPreviewSourceControls = ({code, language, children}: Props): JSX.Element => {
    const [expanded, setExpanded] = useState(false);
    const codeId = useId();
    const {copiedRecently, onClick: copyCode} = useCopyText({
        text: code,
        successCopyTimeout: COPY_FEEDBACK_TIMEOUT,
    });

    return (
        <div className='map-preview-source'>
            <div className='map-preview-source__card'>
                {children}
                <div className='map-preview-source__bar'>
                    <button
                        type='button'
                        className='map-preview-source__button'
                        aria-expanded={expanded}
                        aria-controls={codeId}
                        onClick={() => setExpanded((value) => !value)}
                    >
                        <i
                            className={expanded ? 'icon icon-chevron-down' : 'icon icon-chevron-right'}
                            aria-hidden='true'
                        />
                        <FormattedMessage
                            id='code_block.source_label'
                            defaultMessage='Source'
                        />
                    </button>
                    <button
                        type='button'
                        className='map-preview-source__button'
                        onClick={(e) => {
                            e.stopPropagation();
                            copyCode();
                        }}
                    >
                        <i
                            className={copiedRecently ? 'icon icon-check' : 'icon icon-content-copy'}
                            aria-hidden='true'
                        />
                        {copiedRecently ? (
                            <FormattedMessage
                                id='code_block.copied_source'
                                defaultMessage='Copied'
                            />
                        ) : (
                            <FormattedMessage
                                id='code_block.copy_source'
                                defaultMessage='Copy'
                            />
                        )}
                    </button>
                </div>
            </div>
            {expanded && (
                <div
                    id={codeId}
                    className='map-preview-source__code'
                >
                    <CodeBlock
                        code={code}
                        language={language}
                    />
                </div>
            )}
        </div>
    );
};

export default MapPreviewSourceControls;
