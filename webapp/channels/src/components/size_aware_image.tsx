// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable @mattermost/use-external-link */

import classNames from 'classnames';
import React from 'react';
import type {CSSProperties, KeyboardEvent, MouseEvent, SyntheticEvent} from 'react';
import {FormattedMessage} from 'react-intl';

import {DownloadOutlineIcon, LinkVariantIcon, CheckIcon} from '@mattermost/compass-icons/components';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import {captureStillFrame} from '@mattermost/shared/utils/capture_still_frame';
import type {FileInfo} from '@mattermost/types/files';
import type {PostImage} from '@mattermost/types/posts';

import type {ActionResult} from 'mattermost-redux/types/actions';
import {getFileMiniPreviewUrl} from 'mattermost-redux/utils/file_utils';

import LoadingImagePreview from 'components/loading_image_preview';

import {FileTypes} from 'utils/constants';
import {injectIntl} from 'utils/inject_intl';
import type {WrappedComponentProps} from 'utils/inject_intl';
import {copyToClipboard, getFileType} from 'utils/utils';

const MIN_IMAGE_SIZE = 48;
const MIN_IMAGE_SIZE_FOR_INTERNAL_BUTTONS = 100;

export type Props = WrappedComponentProps & {

    /*
    * The source URL of the image
    */
    src: string;

    /*
    * dimensions object to create empty space required to prevent scroll pop
    */
    dimensions?: Partial<PostImage>;
    fileInfo?: FileInfo;

    /**
    * fileURL of the original image
    */
    fileURL?: string;

    alt?: string;
    height?: string;
    width?: string;
    title?: string;
    style?: CSSProperties;

    /*
    * Boolean value to pass for showing a loader when image is being loaded
    */
    showLoader?: boolean;

    /*
    * Keeps the dimension placeholder mounted without rendering image content
    */
    renderPlaceholderOnly?: boolean;

    /*
    * A callback that is called as soon as the image component has a height value
    */
    onImageLoaded?: ({height, width}: {height: number; width: number}) => void;

    /*
    * A callback that is called when image load fails
    */
    onImageLoadFail?: () => void;

    /*
    * Fetch the onClick function
    */
    onClick?: (e: (KeyboardEvent<HTMLImageElement> | MouseEvent<HTMLImageElement | HTMLDivElement>), link?: string) => void;

    /*
    * css classes that can added to the img as well as parent div on svg for placeholder
    */
    className?: string;

    /*
    * Enables the logic of surrounding small images with a bigger container div for better click/tap targeting
    */
    handleSmallImageContainer?: boolean;

    /**
    * Enables copy URL functionality through a button on image hover.
    */
    enablePublicLink?: boolean;

    /**
    * Action to fetch public link of an image from server.
    */
    getFilePublicLink?: () => Promise<ActionResult<{link: string}>>;

    /*
    * Prevents display of utility buttons when image in a location that makes them inappropriate
    */
    hideUtilities?: boolean;

    /*
    * Indicates whether the file has been rejected and should not show preview
    */
    isFileRejected?: boolean;
};

type State = {
    loaded: boolean;
    isSmallImage: boolean;
    linkCopiedRecently: boolean;
    linkCopyInProgress: boolean;
    error: boolean;
    imageWidth: number;
    isWindowActive: boolean;
    stillFrameSrc: string | null;
};

function isWindowActiveNow(): boolean {
    return document.hasFocus() && document.visibilityState === 'visible';
}

// Animated GIFs/WebPs can't be paused by the browser, so we detect them heuristically (by file
// extension) to decide whether it's worth freezing them to a static frame while the window is
// inactive. False negatives just mean the image keeps animating in the background; false
// positives just mean the image is needlessly copied onto a canvas.
function isLikelyAnimatedImage(src: string, fileInfo?: FileInfo): boolean {
    const extension = fileInfo?.extension?.toLowerCase();
    if (extension === 'gif' || extension === 'webp') {
        return true;
    }
    return (/\.(gif|webp)(\?|#|$)/i).test(src);
}

// SizeAwareImage is a component used for rendering images where the dimensions of the image are important for
// ensuring that the page is laid out correctly.
export class SizeAwareImage extends React.PureComponent<Props, State> {
    public heightTimeout = 0;
    public mounted = false;
    public timeout: NodeJS.Timeout | null = null;
    private capturedStillFrameForSrc: string | null = null;

    constructor(props: Props) {
        super(props);
        const {dimensions} = props;

        this.state = {
            loaded: false,
            isSmallImage: this.dimensionsAvailable(dimensions) ? this.isSmallImage(
                dimensions?.width ?? 0, dimensions?.height ?? 0) : false,
            linkCopiedRecently: false,
            linkCopyInProgress: false,
            error: false,
            imageWidth: dimensions?.width ?? 0,
            isWindowActive: isWindowActiveNow(),
            stillFrameSrc: null,
        };

        this.heightTimeout = 0;
    }

    componentDidMount() {
        this.mounted = true;
        window.addEventListener('focus', this.updateWindowActive);
        window.addEventListener('blur', this.updateWindowActive);
        document.addEventListener('visibilitychange', this.updateWindowActive);
    }

    componentDidUpdate(prevProps: Props) {
        if (prevProps.src !== this.props.src) {
            this.capturedStillFrameForSrc = null;
            if (this.state.stillFrameSrc !== null) {
                this.setState({stillFrameSrc: null});
            }
        }
    }

    componentWillUnmount() {
        this.mounted = false;
        window.removeEventListener('focus', this.updateWindowActive);
        window.removeEventListener('blur', this.updateWindowActive);
        document.removeEventListener('visibilitychange', this.updateWindowActive);
    }

    // Animated GIFs/WebPs can't be paused by the browser, so once the window goes inactive we
    // capture a static frame and swap the <img> to it, then swap back on the way to active again.
    updateWindowActive = () => {
        const isWindowActive = isWindowActiveNow();
        if (isWindowActive === this.state.isWindowActive) {
            return;
        }
        this.setState({isWindowActive});

        if (!isWindowActive) {
            this.maybeCaptureStillFrame();
        }
    };

    // Captures a still frame for the current image if it's loaded, likely animated, and hasn't
    // already been captured. Safe to call speculatively (e.g. on mount or on load) since it's a
    // no-op when those conditions aren't met.
    maybeCaptureStillFrame = () => {
        if (!this.state.loaded || !isLikelyAnimatedImage(this.props.src, this.props.fileInfo) ||
            this.capturedStillFrameForSrc === this.props.src) {
            return;
        }

        this.capturedStillFrameForSrc = this.props.src;
        captureStillFrame(this.props.src).then((dataUrl) => {
            if (dataUrl && this.mounted && this.capturedStillFrameForSrc === this.props.src) {
                this.setState({stillFrameSrc: dataUrl});
            }
        });
    };

    dimensionsAvailable = (dimensions?: Partial<PostImage>) => {
        return dimensions && dimensions.width && dimensions.height;
    };

    isSmallImage = (width: number, height: number) => {
        return width < MIN_IMAGE_SIZE || height < MIN_IMAGE_SIZE;
    };

    handleLoad = (event: SyntheticEvent<HTMLImageElement, Event>) => {
        if (this.mounted) {
            const image = event.target as HTMLImageElement;
            const isSmallImage = this.isSmallImage(image.naturalWidth, image.naturalHeight);
            this.setState({
                loaded: true,
                error: false,
                isSmallImage,
                imageWidth: image.naturalWidth,
            }, () => { // Call onImageLoaded prop only after state has already been set
                if (this.props.onImageLoaded && image.naturalHeight) {
                    this.props.onImageLoaded({height: image.naturalHeight, width: image.naturalWidth});
                }
                if (!this.state.isWindowActive) {
                    this.maybeCaptureStillFrame();
                }
            });
        }
    };

    handleError = () => {
        if (this.mounted) {
            if (this.props.onImageLoadFail) {
                this.props.onImageLoadFail();
            }
            this.setState({error: true});
        }
    };

    handleImageClick = (e: MouseEvent<HTMLImageElement>) => {
        if (!this.state.loaded) {
            return;
        }

        e.stopPropagation();
        this.props.onClick?.(e, this.props.src);
    };

    onEnterKeyDown = (e: KeyboardEvent<HTMLImageElement>) => {
        if (e.key === 'Enter') {
            e.stopPropagation();
            this.props.onClick?.(e, this.props.src);
        }
    };

    renderImageLoaderIfNeeded = () => {
        const renderPlaceholderOnly = this.props.renderPlaceholderOnly ?? false;

        if (!renderPlaceholderOnly && !this.state.loaded && this.props.showLoader && !this.state.error) {
            return (
                <div style={{position: 'absolute', top: '50%', transform: 'translate(-50%, -50%)', left: '50%'}}>
                    <LoadingImagePreview
                        containerClass={'file__image-loading'}
                    />
                </div>
            );
        }
        return null;
    };

    renderImageWithContainerIfNeeded = () => {
        const {
            fileInfo,
            dimensions,
            src,
            fileURL,
            enablePublicLink,
            intl,
            renderPlaceholderOnly,
            ...props
        } = this.props;
        Reflect.deleteProperty(props, 'showLoader');
        Reflect.deleteProperty(props, 'onImageLoaded');
        Reflect.deleteProperty(props, 'onImageLoadFail');
        Reflect.deleteProperty(props, 'dimensions');
        Reflect.deleteProperty(props, 'handleSmallImageContainer');
        Reflect.deleteProperty(props, 'enablePublicLink');
        Reflect.deleteProperty(props, 'onClick');
        Reflect.deleteProperty(props, 'hideUtilities');
        Reflect.deleteProperty(props, 'getFilePublicLink');
        Reflect.deleteProperty(props, 'isFileRejected');
        Reflect.deleteProperty(props, 'intl');
        Reflect.deleteProperty(props, 'style');

        let ariaLabelImage = intl.formatMessage({id: 'file_attachment.thumbnail', defaultMessage: 'file thumbnail'});
        if (fileInfo) {
            ariaLabelImage += ` ${fileInfo.name}`.toLowerCase();
        }

        const fileType = getFileType(fileInfo?.extension ?? '');

        // Size an SVG only when the server derived a real width. A dimensionless SVG (no width,
        // height, or viewBox) has no intrinsic size, and forcing MIN_IMAGE_SIZE with an auto height
        // left the browser to fall back to its 150px default, rendering the file as a tall, empty
        // sliver. Leaving it unstyled lets the browser size it at its default instead.
        let conditionalSVGStyleAttribute: CSSProperties | undefined;
        if (fileType === FileTypes.SVG && dimensions?.width) {
            conditionalSVGStyleAttribute = {
                width: dimensions.width,
                height: 'auto',
            };
        }

        let mergedImgStyle: CSSProperties | undefined = this.props.style;
        if (conditionalSVGStyleAttribute) {
            mergedImgStyle = {...conditionalSVGStyleAttribute, ...this.props.style};
        }

        const displaySrc = (!this.state.isWindowActive && this.state.stillFrameSrc) ? this.state.stillFrameSrc : src;

        const image = (
            <img
                {...props}
                aria-label={ariaLabelImage}
                tabIndex={0}
                onClick={this.handleImageClick}
                onKeyDown={this.onEnterKeyDown}
                className={
                    this.props.className +
                    (this.props.handleSmallImageContainer &&
                        this.state.isSmallImage ? ' small-image--inside-container' : '')}
                src={displaySrc}
                onError={this.handleError}
                onLoad={this.handleLoad}
                style={mergedImgStyle}
            />
        );

        // copyLink, download are two buttons overlayed on image preview
        // copyLinkTooltip, downloadTooltip are tooltips for the buttons respectively.
        // if linkCopiedRecently is true, defaultMessage would be 'Copy Link', else 'Copied!'

        const copyLinkTooltipText = this.state.linkCopiedRecently ? (
            <FormattedMessage
                id={'single_image_view.copied_link_tooltip'}
                defaultMessage={'Copied'}
            />
        ) : (
            <FormattedMessage
                id={'single_image_view.copy_link_tooltip'}
                defaultMessage={'Copy link'}
            />
        );
        const copyLink = (
            <WithTooltip
                title={copyLinkTooltipText}
            >
                <button
                    className={classNames('style--none', 'size-aware-image__copy_link', {
                        'size-aware-image__copy_link--recently_copied': this.state.linkCopiedRecently,
                    })}
                    aria-label={intl.formatMessage({id: 'single_image_view.copy_link_tooltip', defaultMessage: 'Copy link'})}
                    onClick={this.copyLinkToAsset}
                >
                    {this.state.linkCopiedRecently ? (
                        <CheckIcon
                            className={'svg-check style--none'}
                            size={20}
                        />
                    ) : (
                        <LinkVariantIcon
                            className={'style--none'}
                            size={20}
                        />
                    )}
                </button>
            </WithTooltip>
        );

        const downloadTooltipText = (
            <FormattedMessage
                id='single_image_view.download_tooltip'
                defaultMessage='Download'
            />
        );
        const download = (
            <WithTooltip
                title={downloadTooltipText}
            >
                <a
                    target='_blank'
                    rel='noopener noreferrer'
                    href={this.isInternalImage ? fileURL : src}
                    className='style--none size-aware-image__download'
                    download={true}
                    role={this.isInternalImage ? 'button' : undefined}
                    aria-label={intl.formatMessage({id: 'single_image_view.download_tooltip', defaultMessage: 'Download'})}
                >
                    <DownloadOutlineIcon
                        className={'style--none'}
                        size={20}
                    />
                </a>
            </WithTooltip>
        );

        let utilityButtons;
        if (this.props.handleSmallImageContainer && this.state.isSmallImage) {
            // 24 is the offset on a 48px wide image, for every pixel added to the width of the image, it's added to the left offset to buttons
            const wideImageButtonsOffset = (24 + this.state.imageWidth) - MIN_IMAGE_SIZE;

            /**
             * creation of left offset for 2 nested cases
             *  - if a small image with larger width
             *  - if copy link button is enabled
             */
            const modifierCopyButton = enablePublicLink ? 0 : 8;

            // decrease modifier if imageWidth > 100
            const modifierLargerWidth = this.state.imageWidth > MIN_IMAGE_SIZE_FOR_INTERNAL_BUTTONS ? 40 : 0;

            // since there is a max-width constraint on images, a max-left clause follows.
            const leftStyle = this.state.imageWidth > MIN_IMAGE_SIZE ? {
                left: `min(${wideImageButtonsOffset + (modifierCopyButton - modifierLargerWidth)}px, calc(100% - ${31 - (modifierCopyButton - modifierLargerWidth)}px))`,
            } : {};

            utilityButtons = (
                <span
                    className={classNames('image-preview-utility-buttons-container', 'image-preview-utility-buttons-container--small-image', {
                        'image-preview-utility-buttons-container--small-image-no-copy-button': !enablePublicLink,
                    })}
                    style={leftStyle}
                >
                    {enablePublicLink && copyLink}
                    {download}
                </span>
            );
        } else if (!this.props.hideUtilities && (!this.state.isSmallImage || this.isInternalImage)) {
            // handling external small images (OR) handling all large internal / large external images
            utilityButtons = (
                <span
                    className={classNames('image-preview-utility-buttons-container', {

                        // cases for when image isn't a small image but width is < 100px
                        'image-preview-utility-buttons-container--small-image': this.state.imageWidth < MIN_IMAGE_SIZE_FOR_INTERNAL_BUTTONS,
                        'image-preview-utility-buttons-container--small-image-no-copy-button': (!enablePublicLink || !this.isInternalImage) && this.state.imageWidth < MIN_IMAGE_SIZE_FOR_INTERNAL_BUTTONS,
                    })}
                >
                    {(enablePublicLink || !this.isInternalImage) && copyLink}
                    {download}
                </span>
            );
        }

        const shouldShowImg = !renderPlaceholderOnly && (!this.dimensionsAvailable(dimensions) || this.state.loaded);

        return this.renderImageContainer(
            <>
                {image}
                {utilityButtons}
            </>,
            !shouldShowImg,
        );
    };

    renderImageOrFallback = () => {
        const {
            dimensions,
            fileInfo,
        } = this.props;
        const renderPlaceholderOnly = this.props.renderPlaceholderOnly ?? false;

        let fallback;

        if (this.dimensionsAvailable(dimensions) && (!this.state.loaded || renderPlaceholderOnly)) {
            // Placeholder-only mode reserves layout without rendering image-derived content;
            // rejected files should also avoid preview content.
            const shouldShowMiniPreview = !renderPlaceholderOnly && !this.props.isFileRejected;
            const miniPreview = shouldShowMiniPreview ? getFileMiniPreviewUrl(fileInfo) : null;

            const width = dimensions?.width ?? 0;
            const height = dimensions?.height ?? 0;

            // The placeholder has the image's natural size so that each surface's max-width and max-height scale
            // it exactly like the real image. Size containment applies that size before the src is decoded. The
            // mini preview has a fixed size, so it's drawn as a background to keep it from affecting sizing.
            // An explicit width or height is set on the real image as attributes, so the placeholder gets the
            // same ones to keep the same box. The caller's style is applied too since it can cap the image's size.
            fallback = this.renderImageContainer(
                <div className={'image-loading__container'}>
                    {this.renderImageLoaderIfNeeded()}
                    <img
                        role='presentation'
                        className={classNames('image-loading__placeholder', this.props.className, {
                            'small-image--inside-container': this.props.handleSmallImageContainer && this.state.isSmallImage,
                        })}
                        width={this.props.width}
                        height={this.props.height}
                        src={emptyImageForDimensions(width, height)}
                        style={{
                            containIntrinsicSize: `${width}px ${height}px`,
                            aspectRatio: `auto ${width} / ${height}`,
                            backgroundImage: miniPreview ? `url("${miniPreview}")` : undefined,
                            ...this.props.style,
                        }}
                    />
                </div>,
            );
        }

        return (
            <>
                {fallback}
                {!renderPlaceholderOnly && this.renderImageWithContainerIfNeeded()}
            </>
        );
    };

    // The container only ever sets `display` inline to hide itself. The visible display mode is
    // left to CSS so that each surface can keep images inline (Markdown, channel header) or make
    // them block-level (attachments, blocks) instead of being forced to block-level here.
    renderImageContainer = (children: React.ReactNode, hidden = false) => {
        let containerClass;
        let containerStyle;
        if (this.props.handleSmallImageContainer && this.state.isSmallImage) {
            containerClass = 'small-image__container cursor--pointer a11y--active';
            if (this.state.imageWidth < MIN_IMAGE_SIZE) {
                containerClass += ' small-image__container--min-width';
            }

            containerStyle = this.state.imageWidth > MIN_IMAGE_SIZE ? {
                width: this.state.imageWidth + 2, // 2px to account for the border
            } : {};
        } else {
            containerClass = 'image-loaded-container';
        }

        return (
            <div
                className='file-preview__button'
                style={hidden ? {display: 'none'} : undefined}
            >
                <figure
                    className={containerClass}
                    style={containerStyle}
                >
                    {children}
                </figure>
            </div>
        );
    };

    isInternalImage = (this.props.fileInfo !== undefined) && (this.props.fileInfo !== null);

    startCopyTimer = () => {
        // set linkCopiedRecently to true, and reset to false after 1.5 seconds
        this.setState({linkCopiedRecently: true});
        if (this.timeout) {
            clearTimeout(this.timeout);
        }
        this.timeout = setTimeout(() => {
            this.setState({linkCopiedRecently: false, linkCopyInProgress: false});
        }, 1500);
    };

    copyLinkToAsset = async () => {
        // if linkCopyInProgress is true return
        if (this.state.linkCopyInProgress !== true) {
            // set linkCopyInProgress to true to prevent multiple api calls
            this.setState({linkCopyInProgress: true});

            // check if image is external, if not copy this.props.src
            if (!this.isInternalImage) {
                copyToClipboard(this.props.src ?? '').catch(() => {});
                this.startCopyTimer();
                return;
            }

            // copying public link to clipboard
            if (this.props.getFilePublicLink) {
                const data: any = await this.props.getFilePublicLink();
                const fileURL = data.data?.link;
                copyToClipboard(fileURL ?? '').catch(() => {});
                this.startCopyTimer();
            }
        }
    };

    render() {
        return (
            this.renderImageOrFallback()
        );
    }
}

// Returns a transparent SVG data URI with the given intrinsic dimensions. Used as the src of the
// placeholder image so it reserves exactly the same space (once clamped by CSS) as the real image.
// The viewBox is required in addition to width/height: without it Firefox doesn't give the SVG an
// intrinsic aspect ratio when used as an <img>, so the placeholder collapses instead of reserving the
// image's box (Chrome infers the ratio from width/height alone, but Firefox does not).
function emptyImageForDimensions(width: number, height: number): string {
    const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}"/>`;
    return `data:image/svg+xml,${encodeURIComponent(svg)}`;
}

export default injectIntl(SizeAwareImage);
