// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import FilePreviewModal, {computeZoomAtCursor} from 'components/file_preview_modal/file_preview_modal';

import {mockXHR} from 'tests/mock_xhr';
import {act, fireEvent, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import Constants from 'utils/constants';
import {forgetFailedFileImages, rememberFailedFileImage} from 'utils/failed_file_images';
import {TestHelper} from 'utils/test_helper';

jest.mock('react-bootstrap', () => {
    const Modal = ({children, show}: {children: React.ReactNode; show: boolean}) => (show ? <div>{children}</div> : null);
    Modal.Header = ({children}: {children: React.ReactNode}) => <div>{children}</div>;
    Modal.Body = ({children}: {children: React.ReactNode}) => <div>{children}</div>;
    Modal.Title = ({children}: {children: React.ReactNode}) => <div>{children}</div>;
    return {Modal};
});

jest.mock('components/audio_video_preview', () => () => <div>{'Audio Video Preview'}</div>);
const mockCodePreview = jest.fn();
jest.mock('components/code_preview', () => ({
    __esModule: true,
    default: (props: unknown) => {
        mockCodePreview(props);
        return <div>{'Code Preview'}</div>;
    },
    hasSupportedLanguage: () => true,
    canToggleMarkdownPreview: jest.requireActual('components/code_preview').canToggleMarkdownPreview,
}));
jest.mock('components/pdf_preview', () => ({
    __esModule: true,
    default: () => <div>{'PDF Preview'}</div>,
}));
jest.mock('components/file_preview_modal/file_preview_modal_footer/file_preview_modal_footer', () => () => (
    <div>{'File Preview Modal Footer'}</div>
));
const mockHeader = jest.fn();
const lastHeaderContent = () => mockHeader.mock.calls[mockHeader.mock.calls.length - 1][0].content;
jest.mock('components/file_preview_modal/file_preview_modal_header/file_preview_modal_header', () => (props: unknown) => {
    mockHeader(props);
    return <div>{'File Preview Modal Header'}</div>;
});
jest.mock('components/file_preview_modal/popover_bar', () => () => <div>{'Popover Bar'}</div>);

let network: ReturnType<typeof mockXHR>;

beforeEach(() => {
    forgetFailedFileImages();
    network = mockXHR();
});

afterEach(() => {
    network.restore();
});

describe('components/FilePreviewModal', () => {
    const baseProps = {
        fileInfos: [TestHelper.getFileInfoMock({id: 'file_id', extension: 'jpg'})],
        startIndex: 0,
        canDownloadFiles: true,
        enablePublicLink: true,
        isMobileView: false,
        post: TestHelper.getPostMock(),
        onExited: jest.fn(),
    };

    const renderModal = (props = baseProps) => {
        const ref = React.createRef<FilePreviewModal>();
        const utils = renderWithContext(
            <FilePreviewModal
                ref={ref}
                {...props}
            />,
        );
        return {ref, ...utils};
    };

    test('should go to next or previous upon key press of right or left, respectively', () => {
        const fileInfos = [
            TestHelper.getFileInfoMock({id: 'file_id_1', extension: 'gif'}),
            TestHelper.getFileInfoMock({id: 'file_id_2', extension: 'wma'}),
            TestHelper.getFileInfoMock({id: 'file_id_3', extension: 'mp4'}),
        ];
        const props = {...baseProps, fileInfos};
        const {ref} = renderModal(props);
        act(() => {
            ref.current?.setState({loaded: [true, true, true] as any});
        });

        let evt = {key: Constants.KeyCodes.RIGHT[0]} as KeyboardEvent;
        act(() => {
            ref.current?.handleKeyPress(evt);
        });
        expect(ref.current?.state.imageIndex).toBe(1);
        act(() => {
            ref.current?.handleKeyPress(evt);
        });
        expect(ref.current?.state.imageIndex).toBe(2);

        evt = {key: Constants.KeyCodes.LEFT[0]} as KeyboardEvent;
        act(() => {
            ref.current?.handleKeyPress(evt);
        });
        expect(ref.current?.state.imageIndex).toBe(1);
        act(() => {
            ref.current?.handleKeyPress(evt);
        });
        expect(ref.current?.state.imageIndex).toBe(0);
    });

    test('should handle onMouseEnter and onMouseLeave', () => {
        const {ref} = renderModal();
        act(() => {
            ref.current?.setState({loaded: [true] as any});
        });

        act(() => {
            ref.current?.onMouseEnterImage();
        });
        expect(ref.current?.state.showCloseBtn).toBe(true);

        act(() => {
            ref.current?.onMouseLeaveImage();
        });
        expect(ref.current?.state.showCloseBtn).toBe(false);
    });

    test('should handle on modal close', () => {
        const {ref} = renderModal();
        act(() => {
            ref.current?.setState({loaded: [true] as any});
        });

        act(() => {
            ref.current?.handleModalClose();
        });
        expect(ref.current?.state.show).toBe(false);
    });

    test('displays an external image using its supplied URL', () => {
        const externalImageUrl = 'http://localhost:8065/api/v4/image?url=https%3A%2F%2Fexample.com%2Fimage.jpg';
        const fileInfos = [
            TestHelper.getFileInfoMock({
                id: '',
                has_preview_image: false,
                link: externalImageUrl,
                extension: '',
                name: 'External Image',
            }),
        ];

        renderModal({...baseProps, fileInfos});
        act(() => network.respond('/api/v4/image', 200));

        expect(screen.getByRole('img', {name: 'preview url image'})).toHaveAttribute('src', externalImageUrl);
    });

    describe('GIFs that display the original', () => {
        const gif = TestHelper.getFileInfoMock({id: 'animation', name: 'animation.gif', extension: 'gif', has_preview_image: false});
        const originalPath = '/api/v4/files/animation';

        function expectFileDetails() {
            expect(screen.getByText(gif.name)).toBeVisible();
            expect(screen.getByRole('img', {name: 'file preview'})).toBeVisible();
            expect(screen.queryByRole('img', {name: 'preview url image'})).not.toBeInTheDocument();
        }

        test('reuses the card’s missing-original result and still loads the next attachment', async () => {
            const png = TestHelper.getFileInfoMock({id: 'photo', name: 'photo.png', extension: 'png', has_preview_image: true});
            const props = {...baseProps, fileInfos: [gif, png], missingOriginalGifId: gif.id};
            renderWithContext(<FilePreviewModal {...props}/>);

            expectFileDetails();
            expect(network.requests).toHaveLength(0);

            await userEvent.keyboard('{ArrowRight}');
            expect(network.requests.map(({path}) => path)).toEqual(['/api/v4/files/photo/preview']);
        });

        test('shows file details when the modal learns the original is missing', () => {
            renderModal({...baseProps, fileInfos: [gif]});
            act(() => network.respond(originalPath, 404));

            expectFileDetails();
            expect(network.requests.map(({path}) => path)).toEqual([originalPath]);
        });

        test('displays an available original GIF and falls back if it fails to render', () => {
            renderModal({...baseProps, fileInfos: [gif]});
            act(() => network.respond(originalPath, 200));

            const image = screen.getByRole('img', {name: 'preview url image'});
            expect(image).toHaveAttribute('src', originalPath);
            fireEvent.error(image);

            expectFileDetails();
        });
    });

    describe('generated image previews', () => {
        const first = TestHelper.getFileInfoMock({id: 'photo', name: 'photo.jpg', extension: 'jpg'});
        const second = TestHelper.getFileInfoMock({id: 'other', name: 'other.jpg', extension: 'jpg'});
        const photoPath = '/api/v4/files/photo';
        const previewPath = '/api/v4/files/photo/preview';
        const otherPreviewPath = '/api/v4/files/other/preview';
        const previewModal = (fileInfos = [first]) => (
            <FilePreviewModal
                {...baseProps}
                fileInfos={fileInfos}
            />
        );
        const displayedImage = () => screen.getByRole<HTMLImageElement>('img', {name: 'preview url image'});

        function expectFileIconAndDetails() {
            expect(screen.getByText(first.name)).toBeVisible();
            expect(screen.getByRole('img', {name: 'file preview'})).toBeVisible();
            expect(screen.queryByRole('img', {name: 'preview url image'})).not.toBeInTheDocument();
        }

        test('displays a successful preview', () => {
            renderWithContext(previewModal());
            act(() => network.respond(previewPath, 200));

            expect(displayedImage()).toHaveAttribute('src', expect.stringContaining(previewPath));
        });

        test('displays the original after a preview 404 and keeps it when revisiting the attachment', async () => {
            renderWithContext(previewModal([first, second]));
            act(() => network.respond(previewPath, 404));

            const image = displayedImage();
            expect(image.src).toBe(new URL(photoPath, window.location.href).href);
            fireEvent.load(image);
            expect(image).toBeVisible();

            await userEvent.keyboard('{ArrowRight}');
            act(() => network.respond(otherPreviewPath, 200));
            expect(displayedImage()).toHaveAttribute('src', expect.stringContaining(otherPreviewPath));

            await userEvent.keyboard('{ArrowLeft}');
            expect(displayedImage().src).toBe(new URL(photoPath, window.location.href).href);
            expect(network.requests.map(({path}) => path)).toEqual([previewPath, otherPreviewPath]);
        });

        test('shows the file icon and filename when the original also fails to load', () => {
            renderWithContext(previewModal());
            act(() => network.respond(previewPath, 404));
            const image = displayedImage();
            expect(image.src).toBe(new URL(photoPath, window.location.href).href);
            fireEvent.error(image);

            expectFileIconAndDetails();
            expect(network.requests.map(({path}) => path)).toEqual([previewPath]);
        });

        test('uses the original without requesting the preview again after a 404 in an earlier modal', () => {
            const {unmount} = renderWithContext(previewModal());
            act(() => network.respond(previewPath, 404));
            unmount();

            renderWithContext(previewModal());
            expect(displayedImage().src).toBe(new URL(photoPath, window.location.href).href);
            expect(network.requests.map(({path}) => path)).toEqual([previewPath]);
        });

        test('uses the original without a request when the preview failed in another view without a status', () => {
            rememberFailedFileImage(previewPath);

            renderWithContext(previewModal());
            expect(displayedImage().src).toBe(new URL(photoPath, window.location.href).href);
            expect(network.requests).toHaveLength(0);
        });

        test('shows the file icon without any request when the preview and original both failed earlier', () => {
            const {unmount} = renderWithContext(previewModal());
            act(() => network.respond(previewPath, 404));
            fireEvent.error(displayedImage());
            unmount();

            renderWithContext(previewModal());
            expectFileIconAndDetails();
            expect(network.requests.map(({path}) => path)).toEqual([previewPath]);
        });

        test('keeps a single pending preview request when navigating away and back', async () => {
            renderWithContext(previewModal([first, second]));

            await userEvent.keyboard('{ArrowRight}{ArrowLeft}');
            expect(network.requests.map(({path}) => path)).toEqual([previewPath, otherPreviewPath]);
            act(() => network.respond(previewPath, 200));

            expect(displayedImage()).toHaveAttribute('src', expect.stringContaining(previewPath));
        });

        test.each([403, 500])('shows the file icon without trying the original on HTTP %s', (status) => {
            renderWithContext(previewModal());
            act(() => network.respond(previewPath, status));

            expectFileIconAndDetails();
            expect(network.requests.map(({path}) => path)).toEqual([previewPath]);
        });

        test('clears the progress indicator after a network error', () => {
            renderWithContext(previewModal());
            expect(screen.getByTestId('loadingSpinner')).toBeVisible();
            expect(network.requests.map(({path}) => path)).toEqual([previewPath]);
            act(() => network.requests[0].xhr.dispatchEvent(new ProgressEvent('error')));

            expectFileIconAndDetails();
            expect(screen.queryByTestId('loadingSpinner')).not.toBeInTheDocument();
        });

        test('ignores a late failure for an attachment that has been replaced', () => {
            const {rerender} = renderWithContext(previewModal());
            const abortFirst = jest.spyOn(network.requests[0].xhr, 'abort');
            rerender(previewModal([second]));
            expect(abortFirst).toHaveBeenCalledTimes(1);
            act(() => network.respond(otherPreviewPath, 200));
            act(() => network.respond(previewPath, 404));

            expect(displayedImage()).toHaveAttribute('src', expect.stringContaining(otherPreviewPath));
        });

        test('cancels a pending request on unmount', () => {
            const {unmount} = renderWithContext(previewModal());
            const abort = jest.spyOn(network.requests[0].xhr, 'abort');
            unmount();
            expect(abort).toHaveBeenCalledTimes(1);
        });
    });

    test('should have called loadImage', () => {
        const fileInfos = [
            TestHelper.getFileInfoMock({id: 'file_id_1', extension: 'gif'}),
            TestHelper.getFileInfoMock({id: 'file_id_2', extension: 'wma'}),
            TestHelper.getFileInfoMock({id: 'file_id_3', extension: 'mp4'}),
        ];
        const props = {...baseProps, fileInfos};
        const {ref} = renderModal(props);

        let index = 1;
        act(() => {
            ref.current?.setState({loaded: [true, false, false] as any});
            ref.current?.loadImage(index);
        });

        expect(ref.current?.state.loaded[index]).toBe(true);

        index = 2;
        act(() => {
            ref.current?.loadImage(index);
        });
        expect(ref.current?.state.loaded[index]).toBe(true);
    });

    test('should handle handleImageLoaded', () => {
        const fileInfos = [
            TestHelper.getFileInfoMock({id: 'file_id_1', extension: 'gif'}),
            TestHelper.getFileInfoMock({id: 'file_id_2', extension: 'wma'}),
            TestHelper.getFileInfoMock({id: 'file_id_3', extension: 'mp4'}),
        ];
        const props = {...baseProps, fileInfos};
        const {ref} = renderModal(props);

        let index = 1;
        act(() => {
            ref.current?.setState({loaded: [true, false, false] as any});
            ref.current?.handleImageLoaded(index);
        });

        expect(ref.current?.state.loaded[index]).toBe(true);

        index = 2;
        act(() => {
            ref.current?.handleImageLoaded(index);
        });
        expect(ref.current?.state.loaded[index]).toBe(true);
    });

    test('should handle handleImageProgress', () => {
        const fileInfos = [
            TestHelper.getFileInfoMock({id: 'file_id_1', extension: 'gif'}),
            TestHelper.getFileInfoMock({id: 'file_id_2', extension: 'wma'}),
            TestHelper.getFileInfoMock({id: 'file_id_3', extension: 'mp4'}),
        ];
        const props = {...baseProps, fileInfos};
        const {ref} = renderModal(props);

        const index = 1;
        let completedPercentage = 30;
        act(() => {
            ref.current?.setState({loaded: [true, false, false] as any});
            ref.current?.handleImageProgress(index, completedPercentage);
        });

        expect(ref.current?.state.progress[index]).toBe(completedPercentage);

        completedPercentage = 70;
        act(() => {
            ref.current?.handleImageProgress(index, completedPercentage);
        });

        expect(ref.current?.state.progress[index]).toBe(completedPercentage);
    });

    test('should pass componentWillReceiveProps', () => {
        const {ref, rerender} = renderModal();

        expect(Object.keys(ref.current?.state.loaded || {})).toHaveLength(1);
        expect(Object.keys(ref.current?.state.progress || {})).toHaveLength(1);

        act(() => {
            rerender(
                <FilePreviewModal
                    {...baseProps}
                    ref={ref}
                    fileInfos={[
                        TestHelper.getFileInfoMock({id: 'file_id_1', extension: 'gif'}),
                        TestHelper.getFileInfoMock({id: 'file_id_2', extension: 'wma'}),
                        TestHelper.getFileInfoMock({id: 'file_id_3', extension: 'mp4'}),
                    ]}
                />,
            );
        });
        expect(Object.keys(ref.current?.state.loaded || {})).toHaveLength(3);
        expect(Object.keys(ref.current?.state.progress || {})).toHaveLength(3);
    });
});

describe('computeZoomAtCursor', () => {
    test('cursor at center yields zero translate when starting from zero', () => {
        const result = computeZoomAtCursor(1, {x: 0, y: 0}, 0, 0, 2);
        expect(result).toEqual({x: 0, y: 0});
    });

    test('zooming in at an off-center cursor shifts translate opposite to the cursor', () => {
        // Cursor 100px right of center, zooming 1 -> 2. The pixel under the cursor
        // must remain under the cursor, so translate must move by -100px on x.
        const result = computeZoomAtCursor(1, {x: 0, y: 0}, 100, 50, 2);
        expect(result).toEqual({x: -100, y: -50});
    });

    test('zooming back to the same scale is a no-op on translate', () => {
        const start = {x: 30, y: -40};
        const result = computeZoomAtCursor(2, start, 75, 25, 2);
        expect(result).toEqual(start);
    });

    test('preserves the pixel under the cursor across a zoom step', () => {
        // The image pixel under the cursor (in local image-center coords) is
        //   p = (cursor - translate) / scale
        // After the new scale + new translate, applying the same transform to p
        // should land back at the cursor position.
        const oldScale = 1.5;
        const oldT = {x: 20, y: -10};
        const cursor = {x: 60, y: 80};
        const newScale = 2.25;
        const px = (cursor.x - oldT.x) / oldScale;
        const py = (cursor.y - oldT.y) / oldScale;

        const newT = computeZoomAtCursor(oldScale, oldT, cursor.x, cursor.y, newScale);

        expect(newT.x + (newScale * px)).toBeCloseTo(cursor.x);
        expect(newT.y + (newScale * py)).toBeCloseTo(cursor.y);
    });

    test('returns the input translate when oldScale is zero (guard)', () => {
        const t = {x: 5, y: 7};
        expect(computeZoomAtCursor(0, t, 10, 10, 2)).toBe(t);
    });
});

describe('FilePreviewModal static helpers', () => {
    test('getDefaultScaleForFile returns the image default for image extensions', () => {
        const png = TestHelper.getFileInfoMock({extension: 'png'});
        expect(FilePreviewModal.getDefaultScaleForFile(png)).toBe(1.0);
    });

    test('getDefaultScaleForFile returns the image default for SVG', () => {
        const svg = TestHelper.getFileInfoMock({extension: 'svg'});
        expect(FilePreviewModal.getDefaultScaleForFile(svg)).toBe(1.0);
    });

    test('getDefaultScaleForFile returns the (PDF) default for other file types', () => {
        const pdf = TestHelper.getFileInfoMock({extension: 'pdf'});
        expect(FilePreviewModal.getDefaultScaleForFile(pdf)).toBe(1.75);
    });

    test('getMaxScaleForFile caps images at 2.0 and other files at 3.0', () => {
        expect(FilePreviewModal.getMaxScaleForFile(TestHelper.getFileInfoMock({extension: 'png'}))).toBe(2.0);
        expect(FilePreviewModal.getMaxScaleForFile(TestHelper.getFileInfoMock({extension: 'svg'}))).toBe(2.0);
        expect(FilePreviewModal.getMaxScaleForFile(TestHelper.getFileInfoMock({extension: 'pdf'}))).toBe(3.0);
    });

    test('getFileIdentity distinguishes FileInfo by id and LinkInfo by link', () => {
        const fileInfo = TestHelper.getFileInfoMock({id: 'abc-123', extension: 'png'});
        const linkInfo = {link: 'https://example.com/x.png', extension: 'png', name: 'x.png'};
        expect(FilePreviewModal.getFileIdentity(fileInfo)).toBe('f:abc-123');
        expect(FilePreviewModal.getFileIdentity(linkInfo as any)).toBe('l:https://example.com/x.png');
    });

    test('getFileIdentity namespaces file ids vs links so a literal collision never compares equal', () => {
        const fileInfo = TestHelper.getFileInfoMock({id: 'shared-value', extension: 'png'});
        const linkInfo = {link: 'shared-value', extension: 'png', name: 'x.png'};
        expect(FilePreviewModal.getFileIdentity(fileInfo)).not.toBe(FilePreviewModal.getFileIdentity(linkInfo as any));
    });
});

describe('FilePreviewModal instance behavior', () => {
    const imageProps = {
        fileInfos: [TestHelper.getFileInfoMock({id: 'img_1', extension: 'png'})],
        startIndex: 0,
        canDownloadFiles: true,
        enablePublicLink: true,
        isMobileView: false,
        post: TestHelper.getPostMock(),
        onExited: jest.fn(),
    };

    const mountModal = (props = imageProps) => {
        const ref = React.createRef<FilePreviewModal>();
        const utils = renderWithContext(
            <FilePreviewModal
                ref={ref}
                {...props}
            />,
        );
        return {ref, ...utils};
    };

    describe('handleKeyDown', () => {
        test('"+" zooms in and "-" zooms back out for an image', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}});
            });

            act(() => {
                document.dispatchEvent(new KeyboardEvent('keydown', {key: '+'}));
            });
            expect(ref.current?.state.scale[0]).toBeCloseTo(1.25);

            act(() => {
                document.dispatchEvent(new KeyboardEvent('keydown', {key: '-'}));
            });
            expect(ref.current?.state.scale[0]).toBeCloseTo(1.0);
        });

        test('"0" resets a previously zoomed image to default scale', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 1.5}});
            });

            act(() => {
                document.dispatchEvent(new KeyboardEvent('keydown', {key: '0'}));
            });
            expect(ref.current?.state.scale[0]).toBe(1.0);
        });

        test('ignores zoom keys when a Ctrl/Cmd modifier is held', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}});
            });

            act(() => {
                document.dispatchEvent(new KeyboardEvent('keydown', {key: '+', ctrlKey: true}));
                document.dispatchEvent(new KeyboardEvent('keydown', {key: '+', metaKey: true}));
            });
            expect(ref.current?.state.scale[0]).toBe(1.0);
        });

        test('ignores zoom keys when an input element has focus', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}});
            });

            const input = document.createElement('input');
            document.body.appendChild(input);
            input.focus();

            act(() => {
                input.dispatchEvent(new KeyboardEvent('keydown', {key: '+', bubbles: true}));
            });
            expect(ref.current?.state.scale[0]).toBe(1.0);

            document.body.removeChild(input);
        });
    });

    describe('handleImageMouseDown drag gate', () => {
        // The drag handler requires DOM-level event listeners to set up; we
        // assert behavior via the resulting React state rather than the
        // private dragState field.
        test('does not start a drag when the image is at default scale', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}});
            });

            const mockEvent = {button: 0, clientX: 0, clientY: 0, preventDefault: jest.fn()} as any;
            act(() => {
                ref.current?.handleImageMouseDown(mockEvent);
            });
            expect(ref.current?.state.isDragging).toBe(false);
        });

        test('starts a drag when the image is zoomed past default scale', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 1.5}});
            });

            const mockEvent = {button: 0, clientX: 0, clientY: 0, preventDefault: jest.fn()} as any;
            act(() => {
                ref.current?.handleImageMouseDown(mockEvent);
            });
            expect(ref.current?.state.isDragging).toBe(true);

            // Cleanup: simulate mouseup so the document listeners don't leak
            // between tests.
            act(() => {
                document.dispatchEvent(new MouseEvent('mouseup'));
            });
        });

        test('ignores non-left-button mousedowns', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 1.5}});
            });

            const mockEvent = {button: 2, clientX: 0, clientY: 0, preventDefault: jest.fn()} as any;
            act(() => {
                ref.current?.handleImageMouseDown(mockEvent);
            });
            expect(ref.current?.state.isDragging).toBe(false);
        });
    });

    describe('handleImageWheel scale clamping', () => {
        // Use a stable rect for getBoundingClientRect across these tests so the
        // cursor-offset math is predictable.
        const wheelEventOn = (target: HTMLElement, deltaY: number) => {
            const evt = new WheelEvent('wheel', {deltaY, clientX: 100, clientY: 100, cancelable: true});
            Object.defineProperty(evt, 'currentTarget', {value: target, configurable: true});
            return evt;
        };

        test('clamps zoom-in at MAX_SCALE_IMAGE (2.0)', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 1.9}});
            });
            const dummy = document.createElement('div');
            jest.spyOn(dummy, 'getBoundingClientRect').mockReturnValue({left: 0, top: 0, width: 200, height: 200, right: 200, bottom: 200, x: 0, y: 0, toJSON: () => ({})});

            act(() => {
                ref.current?.handleImageWheel(wheelEventOn(dummy, -100));

                // A second zoom-in should not push past the cap.
                ref.current?.handleImageWheel(wheelEventOn(dummy, -100));
            });
            expect(ref.current?.state.scale[0]).toBeLessThanOrEqual(2.0);
            expect(ref.current?.state.scale[0]).toBeCloseTo(2.0);
        });

        test('clamps zoom-out at MIN_SCALE (0.25)', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 0.3}});
            });
            const dummy = document.createElement('div');
            jest.spyOn(dummy, 'getBoundingClientRect').mockReturnValue({left: 0, top: 0, width: 200, height: 200, right: 200, bottom: 200, x: 0, y: 0, toJSON: () => ({})});

            act(() => {
                ref.current?.handleImageWheel(wheelEventOn(dummy, 100));
                ref.current?.handleImageWheel(wheelEventOn(dummy, 100));
            });
            expect(ref.current?.state.scale[0]).toBeGreaterThanOrEqual(0.25);
            expect(ref.current?.state.scale[0]).toBeCloseTo(0.25);
        });

        test('no-op when deltaY is exactly zero', () => {
            const {ref} = mountModal();
            act(() => {
                ref.current?.setState({showZoomControls: true, loaded: {0: true}, scale: {0: 1.0}});
            });
            const dummy = document.createElement('div');
            jest.spyOn(dummy, 'getBoundingClientRect').mockReturnValue({left: 0, top: 0, width: 200, height: 200, right: 200, bottom: 200, x: 0, y: 0, toJSON: () => ({})});

            act(() => {
                ref.current?.handleImageWheel(wheelEventOn(dummy, 0));
            });
            expect(ref.current?.state.scale[0]).toBe(1.0);
        });
    });

    describe('getDerivedStateFromProps identity reconciliation', () => {
        test('resets scale/translate at an index where the file identity changed (same length)', () => {
            const initial = {
                ...imageProps,
                fileInfos: [
                    TestHelper.getFileInfoMock({id: 'a', extension: 'png'}),
                    TestHelper.getFileInfoMock({id: 'b', extension: 'png'}),
                ],
            };
            const {ref, rerender} = mountModal(initial);

            // Simulate the user zooming both images.
            act(() => {
                ref.current?.setState({
                    scale: {0: 1.5, 1: 1.75},
                    translate: {0: {x: 10, y: 10}, 1: {x: 20, y: 20}},
                });
            });

            // Swap the file at index 1 for a different one; index 0 keeps its identity.
            const swapped = {
                ...initial,
                fileInfos: [
                    initial.fileInfos[0],
                    TestHelper.getFileInfoMock({id: 'c', extension: 'png'}),
                ],
            };
            rerender(
                <FilePreviewModal
                    ref={ref}
                    {...swapped}
                />,
            );

            // Index 0 (unchanged identity) keeps its zoom; index 1 (new identity) resets.
            expect(ref.current?.state.scale[0]).toBe(1.5);
            expect(ref.current?.state.translate[0]).toEqual({x: 10, y: 10});
            expect(ref.current?.state.scale[1]).toBe(1.0);
            expect(ref.current?.state.translate[1]).toEqual({x: 0, y: 0});
        });

        test('drops the loaded content when the shown file is swapped for another, but not when another index is', () => {
            const initial = {
                ...imageProps,
                fileInfos: [
                    TestHelper.getFileInfoMock({id: 'a', extension: 'png'}),
                    TestHelper.getFileInfoMock({id: 'b', extension: 'png'}),
                ],
            };
            const {ref, rerender} = mountModal(initial);
            act(() => {
                ref.current?.setState({content: {fileId: 'f:a', text: 'loaded'}});
            });

            rerender(
                <FilePreviewModal
                    ref={ref}
                    {...initial}
                    fileInfos={[initial.fileInfos[0], TestHelper.getFileInfoMock({id: 'c', extension: 'png'})]}
                />,
            );
            expect(lastHeaderContent()).toBe('loaded');

            rerender(
                <FilePreviewModal
                    ref={ref}
                    {...initial}
                    fileInfos={[TestHelper.getFileInfoMock({id: 'd', extension: 'png'}), initial.fileInfos[1]]}
                />,
            );
            expect(lastHeaderContent()).toBe('');
        });

        test('seeds default scale/translate for brand-new indexes when the list grows', () => {
            const {ref, rerender} = mountModal();
            act(() => {
                ref.current?.setState({scale: {0: 1.5}, translate: {0: {x: 5, y: 5}}});
            });

            const grown = {
                ...imageProps,
                fileInfos: [
                    imageProps.fileInfos[0],
                    TestHelper.getFileInfoMock({id: 'new', extension: 'pdf'}),
                ],
            };
            rerender(
                <FilePreviewModal
                    ref={ref}
                    {...grown}
                />,
            );

            expect(ref.current?.state.scale[0]).toBe(1.5);
            expect(ref.current?.state.scale[1]).toBe(1.75); // pdf default
            expect(ref.current?.state.translate[1]).toEqual({x: 0, y: 0});
        });
    });
});

describe('FilePreviewModal markdown view', () => {
    const mdProps = {
        fileInfos: [TestHelper.getFileInfoMock({id: 'md_1', extension: 'md'})],
        startIndex: 0,
        canDownloadFiles: true,
        enablePublicLink: true,
        isMobileView: false,
        post: TestHelper.getPostMock(),
        onExited: jest.fn(),
    };

    const lastCodePreviewProps = () => mockCodePreview.mock.calls[mockCodePreview.mock.calls.length - 1][0];
    const lastHeaderProps = () => mockHeader.mock.calls[mockHeader.mock.calls.length - 1][0];

    const mountMarkdownModal = (props = mdProps) => {
        const ref = React.createRef<FilePreviewModal>();
        const utils = renderWithContext(
            <FilePreviewModal
                ref={ref}
                {...props}
            />,
        );
        act(() => {
            ref.current?.setState({loaded: {0: true}});
        });
        return {ref, ...utils};
    };

    beforeEach(() => {
        localStorage.clear();
        mockCodePreview.mockClear();
        mockHeader.mockClear();
    });

    test('should only offer the toggle once the file content has loaded', () => {
        const {ref} = mountMarkdownModal();
        expect(lastHeaderProps().showMarkdownToggle).toBe(false);

        act(() => {
            ref.current?.getContent('# Title');
        });

        expect(lastHeaderProps().showMarkdownToggle).toBe(true);
    });

    test('should keep the source for copying', () => {
        const {ref} = mountMarkdownModal();
        act(() => {
            ref.current?.getContent('# Title');
        });

        expect(lastHeaderProps().content).toBe('# Title');
    });

    test('should neither offer the toggle nor render markdown in the mobile view', () => {
        const {ref} = mountMarkdownModal({...mdProps, isMobileView: true});
        act(() => {
            ref.current?.getContent('# Title');
        });

        expect(lastCodePreviewProps().isMobileView).toBe(true);
        expect(lastHeaderProps().showMarkdownToggle).toBe(false);
    });

    test('should not offer the toggle for non-markdown code files', () => {
        const {ref} = mountMarkdownModal({...mdProps, fileInfos: [TestHelper.getFileInfoMock({id: 'js_1', extension: 'js'})]});
        act(() => {
            ref.current?.getContent('const a = 1;');
        });

        expect(lastHeaderProps().showMarkdownToggle).toBe(false);
    });

    test('should drop the previous file content when navigating', () => {
        const files = [
            TestHelper.getFileInfoMock({id: 'md_1', extension: 'md'}),
            TestHelper.getFileInfoMock({id: 'md_2', extension: 'md'}),
        ];
        const {ref} = mountMarkdownModal({...mdProps, fileInfos: files});
        act(() => {
            ref.current?.getContent('# First');
        });

        act(() => {
            ref.current?.handleNext();
        });

        expect(lastHeaderProps().content).toBe('');
    });

    test('should keep the file content when the same file is shown again', () => {
        const {ref} = mountMarkdownModal();
        act(() => {
            ref.current?.getContent('# Title');
        });

        act(() => {
            ref.current?.handleNext();
        });

        expect(ref.current?.state.imageIndex).toBe(0);
        expect(lastHeaderProps().content).toBe('# Title');
    });
});
