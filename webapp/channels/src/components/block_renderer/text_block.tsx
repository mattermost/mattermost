// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useContext, useMemo, useState} from 'react';

import type {MmTextBlock} from '@mattermost/types/mm_blocks';

import Markdown from 'components/markdown';
import ShowMore from 'components/post_view/show_more';

import {MmBlocksInlineMarkdownActionsContext, MmBlocksInteractionsDisabledContext} from './context';

type TextBlockProps = {block: MmTextBlock; postId: string};

function mmTextBlockClassNames(block: MmTextBlock): string {
    return classNames('mm-blocks-text', {
        'mm-blocks-text--subtle': block.is_subtle,
        'mm-blocks-text--small': block.size === 'small',
    });
}

export const TextBlock = ({block, postId}: TextBlockProps) => {
    const {mmBlocksActionCookie, integrationFormat} = useContext(MmBlocksInlineMarkdownActionsContext);
    const interactionsDisabled = useContext(MmBlocksInteractionsDisabledContext);
    const [checkOverflow, setCheckOverflow] = useState(0);
    const imageProps = useMemo(() => {
        const recheckOverflow = () => setCheckOverflow((count) => count + 1);
        return {onImageLoaded: recheckOverflow, onImageHeightChanged: recheckOverflow};
    }, []);
    if (!block.text) {
        return null;
    }
    const markdown = (
        <Markdown
            message={block.text}
            postId={postId}
            allowInlineActions={!interactionsDisabled}
            mmBlocksActionCookie={mmBlocksActionCookie}
            integrationFormat={integrationFormat}
            imageProps={block.collapse_height ? imageProps : undefined}
        />
    );
    return (
        <div className={mmTextBlockClassNames(block)}>
            {block.collapse_height ? (
                <ShowMore
                    isAttachmentText={true}
                    text={block.text}
                    maxHeight={block.collapse_height}
                    checkOverflow={checkOverflow}
                >
                    {markdown}
                </ShowMore>
            ) : markdown}
        </div>
    );
};
