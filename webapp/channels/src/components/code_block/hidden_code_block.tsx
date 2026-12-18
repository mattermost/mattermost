// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import CodeBlock from 'components/code_block/code_block';

type Props = {
    code: string;
    language: string;
};

// Map payloads are drawn by their map_preview embed; the source stays behind a toggle so it can still be copied.
const HiddenCodeBlock = ({code, language}: Props): JSX.Element => {
    const [expanded, setExpanded] = useState(false);

    return (
        <div className='hidden-code-block'>
            <button
                type='button'
                className='btn btn-link btn-sm'
                aria-expanded={expanded}
                onClick={() => setExpanded((value) => !value)}
            >
                {expanded ? (
                    <FormattedMessage
                        id='code_block.hide_source'
                        defaultMessage='Hide {language} source'
                        values={{language}}
                    />
                ) : (
                    <FormattedMessage
                        id='code_block.show_source'
                        defaultMessage='Show {language} source'
                        values={{language}}
                    />
                )}
            </button>
            {expanded && (
                <CodeBlock
                    code={code}
                    language={language}
                />
            )}
        </div>
    );
};

export default HiddenCodeBlock;
