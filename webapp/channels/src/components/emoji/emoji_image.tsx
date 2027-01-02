// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import useEmojiImageUrl from 'components/common/hooks/useEmojiImageUrl';

type Props = React.ImgHTMLAttributes<HTMLImageElement> & {
    src: string;
};

/**
 * An img element for an emoji that follows the "Autoplay GIFs and animated emojis" setting.
 */
export default function EmojiImage({src, ...props}: Props) {
    const displayedSrc = useEmojiImageUrl(src);

    return (
        <img
            {...props}
            src={displayedSrc}
        />
    );
}
