// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useRef, useState, useEffect} from 'react';
import {useIntl} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {FileInfo} from '@mattermost/types/files';

import {Client4} from 'mattermost-redux/client';
import {getFileUrl} from 'mattermost-redux/utils/file_utils';

import GetPublicModal from 'components/get_public_link_modal';
import Menu from 'components/widgets/menu/menu';
import MenuWrapper from 'components/widgets/menu/menu_wrapper';

import {Constants, FileTypes, ModalIdentifiers} from 'utils/constants';
import {getFailedFileImageStatus, rememberFailedFileImage} from 'utils/failed_file_images';
import {fileSizeToString, getFileType, loadImage} from 'utils/utils';

import FileThumbnail from './file_thumbnail';
import {getRasterThumbnailSource} from './file_thumbnail/file_thumbnail';
import FilenameOverlay from './filename_overlay';

import type {PropsFromRedux} from './index';

type Props = PropsFromRedux & {

    /*
    * File detailed information
    */
    fileInfo: FileInfo;

    /*
    * The index of this attachment preview in the parent FileAttachmentList
    */
    index: number;

    /*
    * Handler for when the thumbnail is clicked passed the index above
    */
    handleImageClick?: (index: number, missingOriginalGifId?: string) => void;

    /*
    * Display in compact format
    */
    compactDisplay?: boolean;
    disablePreview?: boolean;
    handleFileDropdownOpened?: (open: boolean) => void;
    disableThumbnail?: boolean;
    disableActions?: boolean;
    overrideGenerateFileDownloadUrl?: (fileId: string) => string;
};

export default function FileAttachment(props: Props) {
    const {formatMessage} = useIntl();

    const [thumbnailResult, setThumbnailResult] = useState<{src: string; status: number}>();
    const [keepOpen, setKeepOpen] = useState(false);
    const [openUp, setOpenUp] = useState(false);
    const [showTooltip, setShowTooltip] = useState(true);

    const buttonRef = useRef<HTMLButtonElement | null>(null);

    const {compactDisplay, fileInfo} = props;
    const previewEnabled = Boolean(fileInfo.id && !compactDisplay && !props.disablePreview && !props.disableThumbnail && !props.isFileRejected);
    let thumbnailSrc: string | undefined;
    let isOriginalGif = false;
    if (previewEnabled) {
        if (getFileType(fileInfo.extension) === FileTypes.IMAGE) {
            ({url: thumbnailSrc, isOriginalGif} = getRasterThumbnailSource(fileInfo.id, fileInfo.extension, fileInfo.has_preview_image));
        } else if (fileInfo.extension === FileTypes.SVG && props.enableSVGs) {
            thumbnailSrc = getFileUrl(fileInfo.id);
        }
    }
    const recentFailureStatus = thumbnailSrc ? getFailedFileImageStatus(thumbnailSrc) : undefined;
    const thumbnailStatus = thumbnailResult?.src === thumbnailSrc ? thumbnailResult?.status : recentFailureStatus;
    const thumbnailLoaded = thumbnailStatus === undefined ? undefined : thumbnailStatus >= 200 && thumbnailStatus < 300;

    useEffect(() => {
        const src = thumbnailSrc;

        // Don't request an image that failed to load recently; render already shows the fallback.
        if (!src || getFailedFileImageStatus(src) !== undefined) {
            return undefined;
        }

        const finish = (status: number) => {
            if (status < 200 || status >= 300) {
                rememberFailedFileImage(src, status);
            }
            setThumbnailResult({src, status});
        };

        if (isOriginalGif) {
            const controller = new AbortController();
            const options = Client4.getOptions({method: 'HEAD', signal: controller.signal});
            const finishProbe = (status: number) => {
                if (!controller.signal.aborted) {
                    finish(status);
                }
            };
            fetch(src, options).then((response) => finishProbe(response.status), () => finishProbe(0));
            return () => controller.abort();
        }

        const request = loadImage(src, function onLoad() {
            finish(this.status);
        }, undefined, () => finish(0));
        return () => request.abort();
    }, [thumbnailSrc, isOriginalGif]);

    const onAttachmentClick = (e: React.MouseEvent<HTMLElement, MouseEvent>) => {
        e.preventDefault();
        e.stopPropagation();

        if (props.disablePreview) {
            return;
        }

        if ('blur' in e.target) {
            (e.target as HTMLElement).blur();
        }

        const missingOriginalGifId = isOriginalGif && thumbnailStatus === 404 ? fileInfo.id : undefined;
        props.handleImageClick?.(props.index, missingOriginalGifId);
    };

    const handleDropdownOpened = (open: boolean) => {
        props.handleFileDropdownOpened?.(open);
        setKeepOpen(open);
        setShowTooltip(!open);

        if (open) {
            setMenuPosition();
        }
    };

    const setMenuPosition = () => {
        if (!buttonRef.current) {
            return;
        }

        const anchorRect = buttonRef.current?.getBoundingClientRect();
        let y;
        if (typeof anchorRect?.y === 'undefined') {
            y = typeof anchorRect?.top === 'undefined' ? 0 : anchorRect?.top;
        } else {
            y = anchorRect?.y;
        }
        const windowHeight = window.innerHeight;

        const totalSpace = windowHeight - 80;
        const spaceOnTop = y - Constants.CHANNEL_HEADER_HEIGHT;
        const spaceOnBottom = (totalSpace - (spaceOnTop + Constants.POST_AREA_HEIGHT));

        setOpenUp(spaceOnTop > spaceOnBottom);
    };

    const handleGetPublicLink = () => {
        props.actions.openModal({
            modalId: ModalIdentifiers.GET_PUBLIC_LINK_MODAL,
            dialogType: GetPublicModal,
            dialogProps: {
                fileId: props.fileInfo.id,
            },
        });
    };

    const renderFileMenuItems = () => {
        const {enablePublicLink, fileInfo, pluginMenuItems} = props;

        let divider;
        const defaultItems = [];
        if (enablePublicLink) {
            defaultItems.push(
                <Menu.ItemAction
                    data-title='Public Image'
                    key={fileInfo.id + '_publiclinkmenuitem'}
                    onClick={handleGetPublicLink}
                    ariaLabel={formatMessage({id: 'view_image_popover.publicLink', defaultMessage: 'Get a public link'})}
                    text={formatMessage({id: 'view_image_popover.publicLink', defaultMessage: 'Get a public link'})}
                />,
            );
        }

        const pluginItems = pluginMenuItems?.filter((item) => item?.match(fileInfo)).map((item) => {
            return (
                <Menu.ItemAction
                    id={item.id + '_pluginmenuitem'}
                    key={item.id + '_pluginmenuitem'}
                    onClick={() => item?.action(fileInfo)}
                    text={item.text}
                />
            );
        });

        const isMenuVisible = defaultItems?.length || pluginItems?.length;
        if (!isMenuVisible) {
            return null;
        }

        const isDividerVisible = defaultItems?.length && pluginItems?.length;
        if (isDividerVisible) {
            divider = (
                <li
                    id={`divider_file_${fileInfo.id}_plugins`}
                    className='MenuItem__divider'
                    role='menuitem'
                />
            );
        }

        return (
            <MenuWrapper
                onToggle={handleDropdownOpened}
                stopPropagationOnToggle={true}
            >
                <WithTooltip
                    title={formatMessage({id: 'file_search_result_item.more_actions', defaultMessage: 'More Actions'})}
                    disabled={!showTooltip}
                >
                    <button
                        ref={buttonRef}
                        id={`file_action_button_${props.fileInfo.id}`}
                        aria-label={formatMessage({id: 'file_search_result_item.more_actions', defaultMessage: 'More Actions'}).toLowerCase()}
                        className={classNames(
                            'file-dropdown-icon', 'dots-icon', 'btn', 'btn-icon', 'btn-sm',
                            {'a11y--active': keepOpen},
                        )}
                        aria-expanded={keepOpen}
                    >
                        <i className='icon icon-dots-vertical'/>
                    </button>
                </WithTooltip>
                <Menu
                    id={`file_dropdown_${props.fileInfo.id}`}
                    ariaLabel={'file menu'}
                    openLeft={true}
                    openUp={openUp}
                >
                    {defaultItems}
                    {divider}
                    {pluginItems}
                </Menu>
            </MenuWrapper>
        );
    };

    let fileThumbnail;
    let fileDetail;
    let fileActions;
    const ariaLabelImage = `${formatMessage({id: 'file_attachment.thumbnail', defaultMessage: 'file thumbnail'})} ${fileInfo.name}`.toLowerCase();

    if (!compactDisplay) {
        fileThumbnail = (
            <a
                aria-label={ariaLabelImage}
                className='post-image__thumbnail'
                href='#'
                onClick={onAttachmentClick}
            >
                {thumbnailLoaded === false ? (
                    <div
                        className='file-icon generic'
                        aria-hidden='true'
                    />
                ) : (
                    <FileThumbnail
                        fileInfo={fileInfo}
                        disablePreview={!previewEnabled || (thumbnailSrc !== undefined && !thumbnailLoaded)}
                    />
                )}
            </a>
        );

        fileDetail = (
            <div
                className='post-image__detail_wrapper'
                onClick={onAttachmentClick}
            >
                <div className='post-image__detail'>
                    <span className='post-image__name'>
                        {fileInfo.name}
                    </span>
                    <span className='post-image__type'>{fileInfo.extension.toUpperCase()}</span>
                    <span className='post-image__size'>{fileSizeToString(fileInfo.size)}</span>
                </div>
            </div>
        );

        if (!props.disableActions) {
            fileActions = renderFileMenuItems();
        }
    }

    let filenameOverlay;
    if (props.canDownloadFiles) {
        filenameOverlay = (
            <FilenameOverlay
                fileInfo={fileInfo}
                compactDisplay={compactDisplay}
                canDownload={props.canDownloadFiles}
                handleImageClick={onAttachmentClick}
                iconClass={'post-image__download'}
                overrideGenerateFileDownloadUrl={props.overrideGenerateFileDownloadUrl}
            >
                <i className='icon icon-download-outline'/>
            </FilenameOverlay>
        );
    }

    return (
        <div
            className={classNames([
                'post-image__column',
                {'keep-open': keepOpen},
            ])}
        >
            {fileThumbnail}
            <div className={classNames('post-image__details', {compact: compactDisplay})}>
                {fileDetail}
                {fileActions}
                {filenameOverlay}
            </div>
        </div>
    );
}
