// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import type {PostMetadata} from '@mattermost/types/posts';

import {renderWithContext, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import UnconnectedFileAttachmentList from './file_attachment_list';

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

    test('opens the modal for the clicked GIF with its confirmed missing original', async () => {
        const gif = TestHelper.getFileInfoMock({id: 'gif', name: 'animation.gif', extension: 'gif', has_preview_image: false, create_at: 1, delete_at: 0});
        const pdf = TestHelper.getFileInfoMock({id: 'pdf', name: 'sample.pdf', extension: 'pdf', create_at: 2, delete_at: 0});
        const openModal = jest.fn();
        const fetchSpy = jest.spyOn(global, 'fetch').mockResolvedValue({status: 404} as Response);
        const props = {
            ...baseProps,
            fileCount: 2,
            fileInfos: [pdf, gif],
            firstFileRejected: false,
            actions: {openModal, toggleEmbedVisibility: jest.fn()},
        };
        try {
            renderWithContext(<UnconnectedFileAttachmentList {...props}/>, defaultState);

            const link = screen.getByRole('link', {name: 'file thumbnail animation.gif'});
            await waitFor(() => expect(link.querySelector('.file-icon.generic')).toBeInTheDocument());
            await userEvent.click(link);

            expect(fetchSpy).toHaveBeenCalledWith('/api/v4/files/gif', expect.objectContaining({method: 'HEAD'}));
            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                dialogProps: expect.objectContaining({
                    fileInfos: [gif, pdf],
                    startIndex: 0,
                    missingOriginalGifId: 'gif',
                }),
            }));
        } finally {
            fetchSpy.mockRestore();
        }
    });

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
