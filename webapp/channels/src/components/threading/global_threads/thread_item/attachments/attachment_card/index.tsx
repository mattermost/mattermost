// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {stripMarkdown} from 'utils/markdown';

import './attachment_card.scss';

type Props = {
    fallback?: string;
    pretext?: string;
    title?: string;
    text?: string;
    author_name?: string;
};

function AttachmentCard({
    fallback,
    title,
    text,
    author_name: authorName,
    pretext,
}: Props) {
    const heading = [authorName, title].filter(Boolean).join(': ');

    // fallback summarizes the whole attachment, so it usually repeats the heading
    const summary = text || pretext || (heading ? '' : fallback);

    return (
        <div>
            {heading && (
                <div className='attachment__truncated'>
                    {heading}
                </div>
            )}
            {summary && (
                <div className='attachment__truncated'>
                    {stripMarkdown(summary)}
                </div>
            )}
        </div>
    );
}

export default AttachmentCard;
