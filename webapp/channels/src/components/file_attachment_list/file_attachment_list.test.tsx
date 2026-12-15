// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import type {PostMetadata} from '@mattermost/types/posts';

import {renderWithContext} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import FileAttachmentList from './index';

describe('FileAttachmentList', () => {
    const post = TestHelper.getPostMock({
        id: 'post_id',
        file_ids: ['file_id_1', 'file_id_2', 'file_id_3'],
    });
    const fileInfos = [
        TestHelper.getFileInfoMock({id: 'file_id_3', name: 'image_3.png', extension: 'png', create_at: 3, delete_at: 0, post_id: post.id}),
        TestHelper.getFileInfoMock({id: 'file_id_2', name: 'image_2.png', extension: 'png', create_at: 2, delete_at: 0, post_id: post.id}),
        TestHelper.getFileInfoMock({id: 'file_id_1', name: 'image_1.png', extension: 'png', create_at: 1, delete_at: 0, post_id: post.id}),
    ];
    const baseProps = {
        post,
        fileCount: 3,
        fileInfos,
        compactDisplay: false,
        enableSVGs: false,
        isEmbedVisible: false,
        locale: 'en',
        handleFileDropdownOpened: jest.fn(),
        actions: {
            openModal: jest.fn(),
        },
    };

    const defaultState = {
        entities: {
            general: {
                config: {
                    EnableSVGs: 'true',
                },
            },
            posts: {
                posts: {
                    post_id: post,
                },
            },
            files: {
                files: {
                    file_id_1: fileInfos[2],
                    file_id_2: fileInfos[1],
                    file_id_3: fileInfos[0],
                },
                fileIdsByPostId: {
                    post_id: ['file_id_1', 'file_id_2', 'file_id_3'],
                },
            },
        },
    } as unknown as GlobalState;

    test('should render a MediaGallery tile per file for multiple images', () => {
        const props = {
            ...baseProps,
        };

        renderWithContext(<FileAttachmentList {...props}/>, defaultState);

        expect(screen.getByTestId('fileAttachmentList').querySelectorAll('[data-testid="media-gallery-tile"]').length).toBe(3);
    });

    test('should render multiple, sorted MediaGallery tiles for multiple files', () => {
        renderWithContext(<FileAttachmentList {...baseProps}/>, defaultState);

        const tiles = Array.from(screen.getByTestId('fileAttachmentList').querySelectorAll('[data-testid="media-gallery-tile"]'));
        expect(tiles.length).toBe(3);
        expect(tiles[0]?.getAttribute('data-file-name')).toBe('image_1.png');
        expect(tiles[1]?.getAttribute('data-file-name')).toBe('image_2.png');
        expect(tiles[2]?.getAttribute('data-file-name')).toBe('image_3.png');
    });

    test('should render a SingleImageView for a single image', () => {
        const props = {
            ...baseProps,
            post: {
                ...baseProps.post,
                file_ids: ['file_id_1'],
            },
        };

        const state = {
            ...defaultState,
            entities: {
                files: {
                    files: {
                        file_id_1: fileInfos[0],
                    },
                    fileIdsByPostId: {
                        post_id: ['file_id_1'],
                    },
                },
            },
        } as unknown as GlobalState;

        const {container} = renderWithContext(<FileAttachmentList {...props}/>, state);

        expect(container.querySelector('.file-view--single')).toBeInTheDocument();
    });

    test('should render a SingleImageView for an SVG with SVG previews enabled', () => {
        const state = {
            ...defaultState,
            entities: {
                general: {
                    config: {
                        EnableSVGs: 'true',
                    },
                },
                files: {
                    files: {
                        file_id_1: TestHelper.getFileInfoMock({id: 'file_id_1', name: 'image.svg', extension: 'svg'}),
                    },
                    fileIdsByPostId: {
                        post_id: ['file_id_1'],
                    },
                },
            },
        } as unknown as GlobalState;

        const props = {
            ...baseProps,
            enableSVGs: true,
        };

        const {container} = renderWithContext(<FileAttachmentList {...props}/>, state);

        expect(container.querySelector('.file-view--single')).toBeInTheDocument();
    });

    test('should render a FileAttachment for an SVG with SVG previews disabled', () => {
        const state = {
            ...defaultState,
            entities: {
                general: {
                    config: {
                        EnableSVGs: 'false',
                    },
                },
                files: {
                    files: {
                        file_id_1: TestHelper.getFileInfoMock({id: 'file_id_1', name: 'image.svg', extension: 'svg'}),
                    },
                    fileIdsByPostId: {
                        post_id: ['file_id_1'],
                    },
                },
            },
        } as unknown as GlobalState;

        const props = {
            ...baseProps,
        };

        renderWithContext(<FileAttachmentList {...props}/>, state);

        expect(screen.getByTestId('fileAttachmentList').querySelector('.file-view--single')).not.toBeInTheDocument();
        expect(screen.getByTestId('fileAttachmentList').querySelector('.post-image__column')).toBeInTheDocument();
    });

    test('should render deleted files', () => {
        const state = {
            ...defaultState,
            entities: {
                files: {
                    files: {
                        file_id_1: TestHelper.getFileInfoMock({id: 'file_id_1', name: 'image_1.png', extension: 'png', create_at: 1, delete_at: 4}),
                        file_id_2: TestHelper.getFileInfoMock({id: 'file_id_2', name: 'image_2.png', extension: 'png', create_at: 2, delete_at: 4}),
                        file_id_3: TestHelper.getFileInfoMock({id: 'file_id_3', name: 'image_3.png', extension: 'png', create_at: 3, delete_at: 4}),
                    },
                    fileIdsByPostId: {
                        post_id: ['file_id_1', 'file_id_2', 'file_id_3'],
                    },
                },
            },
        } as unknown as GlobalState;

        const props = {
            ...baseProps,
        };
        renderWithContext(<FileAttachmentList {...props}/>, state);

        const fileAttachments = screen.getByTestId('fileAttachmentList').querySelectorAll('.post-image__column');
        expect(fileAttachments.length).toBe(3);
        expect(fileAttachments[0]?.textContent?.includes('image_1.png')).toBe(true);
        expect(fileAttachments[1]?.textContent?.includes('image_2.png')).toBe(true);
        expect(fileAttachments[2]?.textContent?.includes('image_3.png')).toBe(true);
    });

    describe('an empty image', () => {
        const emptyImage = TestHelper.getFileInfoMock({id: 'empty_id', name: 'empty.png', extension: 'png', size: 0, has_preview_image: false, width: 0, height: 0, create_at: 1, delete_at: 0, post_id: post.id});
        const photo = TestHelper.getFileInfoMock({id: 'photo_id', name: 'photo.jpg', extension: 'jpg', create_at: 2, delete_at: 0, post_id: post.id});

        const stateWithFiles = (files: typeof fileInfos) => ({
            ...defaultState,
            entities: {
                ...defaultState.entities,
                files: {
                    files: Object.fromEntries(files.map((f) => [f.id, f])),
                    fileIdsByPostId: {post_id: files.map((f) => f.id)},
                },
            },
        } as unknown as GlobalState);

        test('should show file cards instead of a gallery with a broken tile when posted with other images', () => {
            const props = {...baseProps, fileCount: 2, post: {...post, file_ids: [emptyImage.id, photo.id]}};
            const {container} = renderWithContext(<FileAttachmentList {...props}/>, stateWithFiles([emptyImage, photo]));

            expect(container.querySelector('[data-testid="media-gallery-tile"]')).not.toBeInTheDocument();
            const cards = screen.getByTestId('fileAttachmentList').querySelectorAll('.post-image__column');
            expect(cards.length).toBe(2);
            expect(cards[0]).toHaveTextContent('empty.png');
            expect(cards[1]).toHaveTextContent('photo.jpg');
            expect(cards[0].querySelector('[style*="/api/v4/files/"]')).not.toBeInTheDocument();
        });

        test('should not offer a download of a lone empty image where downloads are disabled', () => {
            const props = {...baseProps, fileCount: 1, disableDownload: true, post: {...post, file_ids: [emptyImage.id]}};
            const {container} = renderWithContext(<FileAttachmentList {...props}/>, stateWithFiles([emptyImage]));

            expect(container.querySelector('.post-image__name')).toHaveTextContent('empty.png');
            expect(screen.queryByRole('link', {name: 'download'})).not.toBeInTheDocument();
        });
    });

    test('should render file list in edit history RHS', () => {
        const fileInfo1 = TestHelper.getFileInfoMock({id: 'file_id_1', name: 'image_1.png', extension: 'png', create_at: 1, delete_at: 4});
        const fileInfo2 = TestHelper.getFileInfoMock({id: 'file_id_2', name: 'image_2.png', extension: 'png', create_at: 2, delete_at: 4});
        const fileInfo3 = TestHelper.getFileInfoMock({id: 'file_id_3', name: 'image_3.png', extension: 'png', create_at: 3, delete_at: 4});

        const state = {
            ...defaultState,
            entities: {
                files: {
                    files: {
                        file_id_1: fileInfo1,
                        file_id_2: fileInfo2,
                        file_id_3: fileInfo3,
                    },
                    fileIdsByPostId: {
                        post_id: ['file_id_1', 'file_id_2', 'file_id_3'],
                    },
                },
                posts: {
                    posts: {
                        post_id: {
                            ...post,
                            metadata: {
                                files: [fileInfo1, fileInfo2, fileInfo3],
                            },
                        },
                    },
                },
            },
        } as unknown as GlobalState;

        // in edit history RHS, files are deleted and download and context menus are disabled
        const props = {
            ...baseProps,
            isEditHistory: true,
            disableDownload: true,
            disableActions: true,
            post: {
                ...post,
                metadata: {
                    files: [fileInfo3, fileInfo2, fileInfo1],
                } as PostMetadata,
            },
        };
        renderWithContext(<FileAttachmentList {...props}/>, state);

        const fileAttachments = screen.getByTestId('fileAttachmentList').querySelectorAll('.post-image__column');
        expect(fileAttachments.length).toBe(3);
        expect(fileAttachments[0]?.textContent?.includes('image_1.png')).toBe(true);
        expect(fileAttachments[1]?.textContent?.includes('image_2.png')).toBe(true);
        expect(fileAttachments[2]?.textContent?.includes('image_3.png')).toBe(true);
    });
});
