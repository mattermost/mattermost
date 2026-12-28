// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback} from 'react';
import type {CSSProperties} from 'react';
import {useIntl} from 'react-intl';

import type {FileInfo} from '@mattermost/types/files';

import {getFilePreviewUrl, getFileThumbnailUrl, getFileUrl} from 'mattermost-redux/utils/file_utils';

import PausableGifImage from 'components/pausable_gif';

import {isGIFImage} from 'utils/utils';

import TileUtilityButtons from './tile_utility_buttons';

import {tileSizeVars} from '../tile_size';

type Props = {
    fileInfo: FileInfo;
    index: number;
    total: number;
    enablePublicLink: boolean;
    onClick: (index: number) => void;
};

const ImageTile = ({fileInfo, index, total, enablePublicLink, onClick}: Props) => {
    const {formatMessage} = useIntl();

    const handleActivate = useCallback(() => {
        onClick(index);
    }, [onClick, index]);

    // Only fire on the image itself so the transparent tile padding around
    // smaller-than-tile images falls through to the post (clicks there
    // should not open the preview modal).
    const handleImageClick = useCallback((e: React.MouseEvent) => {
        e.stopPropagation();
        handleActivate();
    }, [handleActivate]);

    const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
        if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            handleActivate();
        }
    }, [handleActivate]);

    const isGif = isGIFImage(fileInfo.extension);
    const src = isGif ? getFileUrl(fileInfo.id) : getFilePreviewUrl(fileInfo.id) || getFileThumbnailUrl(fileInfo.id);

    // The server only makes a preview image for a GIF with a single frame.
    const isAnimatedGif = isGif && !fileInfo.has_preview_image;

    const label = formatMessage(
        {id: 'media_gallery.image_label', defaultMessage: 'Image {current} of {total}: {name}'},
        {current: index + 1, total, name: fileInfo.name || ''},
    );

    const ImageComponent = isAnimatedGif ? PausableGifImage : 'img';

    const imgStyle: CSSProperties = {};
    if (fileInfo.width && fileInfo.height) {
        imgStyle.maxWidth = `${fileInfo.width}px`;
        imgStyle.maxHeight = `${fileInfo.height}px`;
    }

    return (
        <div
            className={classNames('MediaGallery__tile', {GifPlayPauseButton__container: isAnimatedGif})}
            role='button'
            tabIndex={0}
            aria-label={label}
            data-testid='media-gallery-tile'
            data-file-name={fileInfo.name || ''}
            style={tileSizeVars(fileInfo)}
            onKeyDown={handleKeyDown}
        >
            <ImageComponent
                src={src}
                alt={fileInfo.name || ''}
                loading='lazy'
                style={imgStyle}
                onClick={handleImageClick}
            />
            <TileUtilityButtons
                fileInfo={fileInfo}
                enablePublicLink={enablePublicLink}
            />
        </div>
    );
};

export default ImageTile;
