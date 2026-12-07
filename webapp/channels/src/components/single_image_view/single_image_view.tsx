// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {injectIntl} from 'react-intl';
import type {WrappedComponentProps} from 'react-intl';

import type {FileInfo} from '@mattermost/types/files';

import {Client4} from 'mattermost-redux/client';
import {getFilePreviewUrl, getFileUrl, getFileThumbnailUrl} from 'mattermost-redux/utils/file_utils';

import FilePreviewModal from 'components/file_preview_modal';
import SizeAwareImage from 'components/size_aware_image';

import {FileTypes, HttpHeaders, ModalIdentifiers} from 'utils/constants';
import {getFailedFileImageStatus, rememberFailedImageLoad} from 'utils/failed_file_images';
import {
    getFileType,
} from 'utils/utils';

import type {PropsFromRedux} from './index';

const PREVIEW_IMAGE_MIN_DIMENSION = 50;
const DISPROPORTIONATE_HEIGHT_RATIO = 20;

export interface Props extends PropsFromRedux {
    postId: string;
    fileInfo: FileInfo;
    enablePublicLink: boolean;
    compactDisplay?: boolean;
    isEmbedVisible?: boolean;
    isInPermalink?: boolean;
    disableActions?: boolean;
}

type State = {
    loaded: boolean;
    imageFailed: boolean;
    fileId?: string;
    hasPreviewImage?: boolean;
    dimensions: {
        width: number;
        height: number;
    };
    thumbnailCheckComplete: boolean;
    thumbnailRejected: boolean;
};

class SingleImageView extends React.PureComponent<Props & WrappedComponentProps, State> {
    private thumbnailCheck?: AbortController;
    static defaultProps = {
        compactDisplay: false,
    };

    constructor(props: Props & WrappedComponentProps) {
        super(props);
        this.state = {
            loaded: false,
            imageFailed: false,
            fileId: props.fileInfo?.id,
            hasPreviewImage: props.fileInfo?.has_preview_image,
            dimensions: {
                width: props.fileInfo?.width || 0,
                height: props.fileInfo?.height || 0,
            },
            thumbnailCheckComplete: !props.fileInfo?.has_preview_image,
            thumbnailRejected: false,
        };
    }

    componentDidMount() {
        this.checkThumbnailAvailability();
    }

    componentDidUpdate(prevProps: Props) {
        if (prevProps.fileInfo?.id !== this.props.fileInfo?.id ||
            prevProps.fileInfo?.has_preview_image !== this.props.fileInfo?.has_preview_image) {
            this.thumbnailCheck?.abort();
            this.checkThumbnailAvailability();
        }
    }

    checkThumbnailAvailability = () => {
        // Probe the thumbnail endpoint to see if it's rejected by a plugin
        // This allows plugins to control inline image display via thumbnail rejection when
        // there's only one file in the post and we try to display it inline as a preview and
        // not as a thumbnail.
        const {fileInfo} = this.props;
        if (!fileInfo?.has_preview_image) {
            return;
        }

        if (getFailedFileImageStatus(this.getPreviewURL()) !== undefined) {
            // The preview failed to load recently, so the fallback is shown and there's no inline image to check.
            this.setState({thumbnailCheckComplete: true, thumbnailRejected: false});
            return;
        }

        const controller = new AbortController();
        this.thumbnailCheck = controller;
        const thumbnailUrl = getFileThumbnailUrl(fileInfo.id);

        // Use Client4.getOptions() to get properly authenticated request options
        // This includes the Bearer token and all required headers
        const options = Client4.getOptions({method: 'HEAD', signal: controller.signal});

        fetch(thumbnailUrl, options).then((response) => {
            if (!controller.signal.aborted) {
                // 403 Forbidden with X-Reject-Reason header = rejected by plugin
                const rejected = response.status === 403 && response.headers.get(HttpHeaders.REJECT_REASON) !== null;
                this.setState({
                    thumbnailCheckComplete: true,
                    thumbnailRejected: rejected,
                });
            }
        }).catch(() => {
            // On error, assume not rejected (fail open for compatibility)
            if (!controller.signal.aborted) {
                this.setState({
                    thumbnailCheckComplete: true,
                    thumbnailRejected: false,
                });
            }
        });
    };

    static getDerivedStateFromProps(props: Props, state: State) {
        const {fileInfo} = props;
        const width = fileInfo?.width ?? 0;
        const height = fileInfo?.height ?? 0;
        const updates: Partial<State> = {};
        if (fileInfo?.id !== state.fileId || fileInfo?.has_preview_image !== state.hasPreviewImage) {
            updates.fileId = fileInfo?.id;
            updates.hasPreviewImage = fileInfo?.has_preview_image;
            updates.loaded = false;
            updates.imageFailed = false;
            updates.thumbnailCheckComplete = !fileInfo?.has_preview_image;
            updates.thumbnailRejected = false;
        }
        if (width !== state.dimensions.width || height !== state.dimensions.height) {
            updates.dimensions = {width, height};
        }
        return Object.keys(updates).length ? updates : null;
    }

    componentWillUnmount() {
        this.thumbnailCheck?.abort();
    }

    imageLoaded = () => {
        this.setState({loaded: true});
    };

    getPreviewURL = () => {
        const {has_preview_image: hasPreviewImage, id} = this.props.fileInfo;
        return hasPreviewImage ? getFilePreviewUrl(id) : getFileUrl(id);
    };

    imageLoadFailed = () => {
        rememberFailedImageLoad(this.getPreviewURL());
        this.setState({imageFailed: true});
    };

    handleImageClick = (e: React.SyntheticEvent) => {
        e.preventDefault();

        this.props.actions.openModal({
            modalId: ModalIdentifiers.FILE_PREVIEW_MODAL,
            dialogType: FilePreviewModal,
            dialogProps: {
                fileInfos: [this.props.fileInfo],
                postId: this.props.postId,
                startIndex: 0,
            },
        });
    };

    toggleEmbedVisibility = (e: React.MouseEvent) => {
        // stopping propagation to avoid accidentally closing edit history
        // section when clicking on image collapse/expand button.
        e.stopPropagation();
        this.props.actions.toggleEmbedVisibility(this.props.postId);
    };

    getFilePublicLink = () => {
        return this.props.actions.getFilePublicLink(this.props.fileInfo.id);
    };

    render() {
        const {fileInfo, compactDisplay, isInPermalink} = this.props;
        const {
            loaded,
            thumbnailCheckComplete,
            thumbnailRejected,
        } = this.state;

        if (fileInfo === undefined) {
            return <></>;
        }

        // If thumbnail was rejected, treat this file as rejected
        // Show it collapsed with file icon instead of inline preview
        const thumbnailRejectedByPlugin = thumbnailCheckComplete && thumbnailRejected;
        const effectivelyRejected = this.props.isFileRejected || thumbnailRejectedByPlugin;
        if (effectivelyRejected) {
            // Don't show inline preview - return minimal view
            // User can still click to attempt opening in modal (which will be controlled by preview rejection)
            return (
                <div className={classNames('file-view--single')}>
                    <div className='file__image'>
                        <div className='image-header'>
                            <div
                                className='image-name'
                                onClick={this.handleImageClick}
                            >
                                {fileInfo.name}
                            </div>
                        </div>
                    </div>
                </div>
            );
        }

        const fileURL = getFileUrl(fileInfo.id);
        const previewURL = this.getPreviewURL();
        const imageFailed = this.state.imageFailed || getFailedFileImageStatus(previewURL) !== undefined;
        const renderPlaceholderOnly = !thumbnailCheckComplete;

        const previewHeight = fileInfo.height;
        const previewWidth = fileInfo.width;

        const hasDisproportionateHeight = previewHeight / previewWidth > DISPROPORTIONATE_HEIGHT_RATIO;
        let minPreviewClass = '';
        if (
            (previewWidth < PREVIEW_IMAGE_MIN_DIMENSION ||
            previewHeight < PREVIEW_IMAGE_MIN_DIMENSION) && !hasDisproportionateHeight
        ) {
            minPreviewClass = 'min-preview ';

            if (previewHeight > previewWidth) {
                minPreviewClass += 'min-preview--portrait ';
            }
        }

        // Add compact display class to image class if in compact mode
        if (compactDisplay) {
            minPreviewClass += ' compact-display';
        }

        const toggle = (
            <button
                key='toggle'
                className='style--none single-image-view__toggle'
                data-expanded={this.props.isEmbedVisible}
                aria-label={this.props.intl.formatMessage({id: 'accessibility.toggle_embed_visibility', defaultMessage: 'Toggle Embed Visibility'})}
                onClick={this.toggleEmbedVisibility}
            >
                <span
                    className={classNames('icon', {
                        'icon-menu-down': this.props.isEmbedVisible,
                        'icon-menu-right': !this.props.isEmbedVisible,
                    })}
                />
            </button>
        );

        const fileHeader = (
            <div
                className={classNames('image-header', {
                    'image-header--expanded': this.props.isEmbedVisible,
                })}
            >
                {toggle}
                {!this.props.isEmbedVisible && (
                    <div
                        data-testid='image-name'
                        className={classNames('image-name', {
                            'compact-display': compactDisplay,
                        })}
                    >
                        <div
                            id='image-name-text'
                            onClick={this.handleImageClick}
                        >
                            {fileInfo.name}
                        </div>
                    </div>
                )}
            </div>
        );

        let fadeInClass = '';
        let permalinkClass = '';

        const fileType = getFileType(fileInfo.extension);
        let styleIfSvgWithDimensions = {};
        let imageContainerStyle = {};
        let svgClass = '';
        if (fileType === FileTypes.SVG) {
            svgClass = 'svg';
            if (this.state.dimensions.height) {
                styleIfSvgWithDimensions = {
                    width: '100%',
                };
            } else {
                // A dimensionless SVG has no intrinsic size, so reserving a fixed 350px height left
                // the browser-default preview floating in a tall, mostly empty box. Let the
                // container shrink to the rendered SVG instead.
                imageContainerStyle = {
                    height: 'auto',
                    width: '100%',
                };
            }
        }

        if (loaded) {
            fadeInClass = 'image-fade-in';
        }

        if (isInPermalink) {
            permalinkClass = 'image-permalink';
        }

        return (
            <div
                className={classNames('file-view--single', permalinkClass)}
            >
                <div
                    className='file__image'
                >
                    {fileHeader}
                    {this.props.isEmbedVisible &&
                    <div
                        className={classNames('image-container', permalinkClass)}
                        style={imageContainerStyle}
                    >
                        <div
                            className={classNames('image-loaded', fadeInClass, svgClass)}
                            style={styleIfSvgWithDimensions}
                        >
                            <div className={classNames(permalinkClass)}>
                                {imageFailed ? (
                                    <button
                                        type='button'
                                        className='single-image-view__fallback post-image file-icon generic'
                                        aria-label={fileInfo.name}
                                        onClick={this.handleImageClick}
                                    />
                                ) : (
                                    <SizeAwareImage
                                        key={previewURL}
                                        onClick={this.handleImageClick}
                                        className={classNames(minPreviewClass, permalinkClass)}
                                        src={previewURL}
                                        dimensions={this.state.dimensions}
                                        fileInfo={this.props.fileInfo}
                                        fileURL={fileURL}
                                        onImageLoaded={this.imageLoaded}
                                        onImageLoadFail={this.imageLoadFailed}
                                        showLoader={this.props.isEmbedVisible}
                                        renderPlaceholderOnly={renderPlaceholderOnly}
                                        handleSmallImageContainer={true}
                                        enablePublicLink={this.props.enablePublicLink}
                                        getFilePublicLink={this.getFilePublicLink}
                                        hideUtilities={this.props.disableActions}
                                        isFileRejected={effectivelyRejected}
                                    />
                                )}
                            </div>
                        </div>
                    </div>
                    }
                </div>
            </div>
        );
    }
}

export default injectIntl(SingleImageView);
