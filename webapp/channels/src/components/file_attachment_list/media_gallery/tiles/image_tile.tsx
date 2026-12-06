// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import type {CSSProperties} from 'react';
import {useIntl} from 'react-intl';

import type {FileInfo} from '@mattermost/types/files';

import {getFilePreviewUrl, getFileUrl} from 'mattermost-redux/utils/file_utils';

import {getFailedFileImageStatus, rememberFailedImageLoad} from 'utils/failed_file_images';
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
    const [failedSrc, setFailedSrc] = useState<string>();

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

    const src = isGIFImage(fileInfo.extension) ? getFileUrl(fileInfo.id) : getFilePreviewUrl(fileInfo.id);
    const imageFailed = failedSrc === src || getFailedFileImageStatus(src) !== undefined;

    const handleImageError = useCallback(() => {
        rememberFailedImageLoad(src);
        setFailedSrc(src);
    }, [src]);

    const label = formatMessage(
        {id: 'media_gallery.image_label', defaultMessage: 'Image {current} of {total}: {name}'},
        {current: index + 1, total, name: fileInfo.name || ''},
    );

    const imgStyle: CSSProperties = {};
    if (fileInfo.width && fileInfo.height) {
        imgStyle.maxWidth = `${fileInfo.width}px`;
        imgStyle.maxHeight = `${fileInfo.height}px`;
    }

    return (
        <div
            className='MediaGallery__tile'
            role='button'
            tabIndex={0}
            aria-label={label}
            data-testid='media-gallery-tile'
            data-file-name={fileInfo.name || ''}
            style={tileSizeVars(fileInfo)}
            onKeyDown={handleKeyDown}
            onClick={imageFailed ? handleImageClick : undefined}
        >
            {imageFailed ? (
                <div
                    className='file-icon generic cursor--pointer'
                    aria-hidden='true'
                />
            ) : (
                <img
                    src={src}
                    alt={fileInfo.name || ''}
                    loading='lazy'
                    style={imgStyle}
                    onClick={handleImageClick}
                    onError={handleImageError}
                />
            )}
            <TileUtilityButtons
                fileInfo={fileInfo}
                enablePublicLink={enablePublicLink}
            />
        </div>
    );
};

export default ImageTile;
