// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import SingleImageView from 'components/single_image_view/single_image_view';

import {fireEvent, renderWithContext, screen, userEvent, waitFor, act} from 'tests/react_testing_utils';
import {HttpHeaders} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

describe('components/SingleImageView', () => {
    // Mock fetch to simulate successful thumbnail availability check
    const mockFetch = jest.fn(() =>
        Promise.resolve({
            status: 200,
            headers: new Headers(),
        } as Response),
    );

    beforeEach(() => {
        global.fetch = mockFetch;
        mockFetch.mockClear();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });
    const baseProps = {
        postId: 'original_post_id',
        fileInfo: TestHelper.getFileInfoMock({id: 'file_info_id'}),
        isRhsOpen: false,
        isEmbedVisible: true,
        actions: {
            toggleEmbedVisibility: jest.fn(),
            openModal: jest.fn(),
            getFilePublicLink: jest.fn(),
        },
        enablePublicLink: false,
        isFileRejected: false,
    };

    test('should reserve image space without loading preview while thumbnail check is pending', async () => {
        let resolveFetch: (response: Response) => void;
        mockFetch.mockImplementationOnce(() => new Promise<Response>((resolve) => {
            resolveFetch = resolve;
        }));

        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        const placeholder = container.querySelector('.image-loading__container > img.image-loading__placeholder');
        expect(placeholder).toBeInTheDocument();
        expect(placeholder?.getAttribute('src')).toContain(encodeURIComponent('viewBox="0 0 350 200"'));

        // The actual preview image is not rendered/loaded while the thumbnail check is pending
        expect(container.querySelector('img:not(.image-loading__placeholder)')).not.toBeInTheDocument();

        await act(async () => {
            resolveFetch!({
                status: 200,
                headers: new Headers(),
            } as Response);
        });

        await waitFor(() => {
            expect(container.querySelector('img')).toBeInTheDocument();
        });
    });

    test('should collapse placeholder to filename when thumbnail check is rejected by plugin', async () => {
        let resolveFetch: (response: Response) => void;
        mockFetch.mockImplementationOnce(() => new Promise<Response>((resolve) => {
            resolveFetch = resolve;
        }));

        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        expect(container.querySelector('.image-loading__container > img.image-loading__placeholder')).toBeInTheDocument();
        expect(container.querySelector('img:not(.image-loading__placeholder)')).not.toBeInTheDocument();

        await act(async () => {
            resolveFetch!({
                status: 403,
                headers: new Headers({
                    [HttpHeaders.REJECT_REASON]: 'plugin_rejected',
                }),
            } as Response);
        });

        await waitFor(() => {
            expect(container.querySelector('.image-name')?.textContent).toEqual(baseProps.fileInfo.name);
        });
        expect(container.querySelector('.image-loading__container')).not.toBeInTheDocument();
        expect(container.querySelector('img')).not.toBeInTheDocument();
    });

    test('should keep rejected files collapsed without reserving image space', () => {
        mockFetch.mockImplementationOnce(() => new Promise<Response>(() => {}));

        const {container} = renderWithContext(
            <SingleImageView
                {...baseProps}
                isFileRejected={true}
            />,
        );

        expect(container.querySelector('.image-name')?.textContent).toEqual(baseProps.fileInfo.name);
        expect(container.querySelector('.image-loading__container')).not.toBeInTheDocument();
        expect(container.querySelector('img')).not.toBeInTheDocument();
    });

    test('should render', async () => {
        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(container.querySelector('img')).toBeInTheDocument();
        });

        // Simulate loaded state by triggering image load
        const img = screen.getByRole('img', {hidden: true});
        expect(img).toBeInTheDocument();
        Object.defineProperty(img, 'naturalHeight', {value: 100, configurable: true});
        Object.defineProperty(img, 'naturalWidth', {value: 100, configurable: true});

        // Simulate image load event - fireEvent used because userEvent doesn't support image loading events
        fireEvent.load(img!);
    });

    test('should render SVG image', async () => {
        const fileInfo = TestHelper.getFileInfoMock({
            id: 'svg_file_info_id',
            name: 'name_svg',
            extension: 'svg',
        });
        const props = {...baseProps, fileInfo};
        const {container} = renderWithContext(
            <SingleImageView {...props}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(container.querySelector('img')).toBeInTheDocument();
        });

        // Simulate loaded state by triggering image load
        const img = screen.getByRole('img', {hidden: true});
        expect(img).toBeInTheDocument();
        Object.defineProperty(img, 'naturalHeight', {value: 100, configurable: true});
        Object.defineProperty(img, 'naturalWidth', {value: 100, configurable: true});

        fireEvent.load(img!);
    });

    test('should size a dimensionless SVG from the browser default instead of a fixed sliver', async () => {
        const fileInfo = TestHelper.getFileInfoMock({
            id: 'svg_file_info_id',
            name: 'name_svg',
            extension: 'svg',
            width: 0,
            height: 0,
        });
        const props = {...baseProps, fileInfo};
        const {container} = renderWithContext(
            <SingleImageView {...props}/>,
        );

        await waitFor(() => {
            expect(container.querySelector('img:not(.image-loading__placeholder)')).toBeInTheDocument();
        });

        // The container shrinks to the rendered SVG rather than reserving a fixed 350px box.
        const imageContainer = container.querySelector('.image-container') as HTMLElement;
        expect(imageContainer.style.height).toBe('auto');
        expect(imageContainer.style.width).toBe('100%');

        // The SVG is left unsized so the browser renders it at its default, avoiding the tall,
        // empty sliver that a forced MIN_IMAGE_SIZE width previously produced.
        const img = container.querySelector('img:not(.image-loading__placeholder)') as HTMLElement;
        expect(img.style.width).toBe('');
        expect(img.style.height).toBe('');
    });

    test('should call openModal on handleImageClick', async () => {
        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(container.querySelector('img')).toBeInTheDocument();
        });

        const img = screen.getByRole('img', {hidden: true});
        expect(img).toBeInTheDocument();

        // Simulate loaded state
        Object.defineProperty(img, 'naturalHeight', {value: 100, configurable: true});
        Object.defineProperty(img, 'naturalWidth', {value: 100, configurable: true});

        fireEvent.load(img!);

        // Click the image
        await userEvent.click(img!);
        expect(baseProps.actions.openModal).toHaveBeenCalledTimes(1);
    });

    test('should call toggleEmbedVisibility with post id', async () => {
        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                toggleEmbedVisibility: jest.fn(),
            },
        };

        renderWithContext(
            <SingleImageView {...props}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(screen.getByRole('button', {name: 'Toggle Embed Visibility'})).toBeInTheDocument();
        });

        await userEvent.click(screen.getByRole('button', {name: 'Toggle Embed Visibility'}));
        expect(props.actions.toggleEmbedVisibility).toHaveBeenCalledTimes(1);
        expect(props.actions.toggleEmbedVisibility).toHaveBeenCalledWith('original_post_id');
    });

    test('should set loaded state on callback of onImageLoaded on SizeAwareImage component', async () => {
        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(container.querySelector('.image-loaded')).toBeInTheDocument();
        });

        // Initially should not have image-fade-in class (loaded = false)
        const imageLoadedDiv = container.querySelector('.image-loaded');
        expect(imageLoadedDiv).not.toHaveClass('image-fade-in');

        // Simulate image loaded
        const img = screen.getByRole('img', {hidden: true});
        expect(img).toBeInTheDocument();
        Object.defineProperty(img, 'naturalHeight', {value: 100, configurable: true});
        Object.defineProperty(img, 'naturalWidth', {value: 100, configurable: true});

        fireEvent.load(img!);

        // After load, should have image-fade-in class (loaded = true)
        expect(container.querySelector('.image-loaded')).toHaveClass('image-fade-in');
    });

    test('should correctly pass prop down to surround small images with a container', async () => {
        const {container} = renderWithContext(
            <SingleImageView {...baseProps}/>,
        );

        // Wait for thumbnail availability check to complete
        await waitFor(() => {
            expect(container.querySelector('.file-preview__button')).toBeInTheDocument();
        });

        // The SizeAwareImage component should receive handleSmallImageContainer=true
        // This is verified by checking that the component renders correctly
        // The actual prop passing is internal, but we can verify the component structure
        expect(container.querySelector('.file-preview__button')).toBeInTheDocument();
    });

    test('should not show filename when image is displayed', async () => {
        const {container} = renderWithContext(
            <SingleImageView
                {...baseProps}
                isEmbedVisible={true}
            />,
        );

        // Wait for thumbnail availability check to complete (image-header--expanded indicates full render)
        await waitFor(() => {
            expect(container.querySelector('.image-header--expanded')).toBeInTheDocument();
        });

        expect(container.querySelector('.image-header')?.textContent).toHaveLength(0);
    });

    test('should show filename when image is collapsed', async () => {
        const {container} = renderWithContext(
            <SingleImageView
                {...baseProps}
                isEmbedVisible={false}
            />,
        );

        // Wait for thumbnail availability check to complete (toggle button indicates full render)
        await waitFor(() => {
            expect(container.querySelector('.single-image-view__toggle')).toBeInTheDocument();
        });

        expect(container.querySelector('.image-header')?.textContent).toEqual(baseProps.fileInfo.name);
    });

    describe('an image that cannot be displayed', () => {
        const emptyImage = TestHelper.getFileInfoMock({
            id: 'empty_png_id',
            name: 'empty_img.png',
            extension: 'png',
            has_preview_image: false,
            width: 0,
            height: 0,
            size: 0,
            delete_at: 0,
        });

        test.each([
            ['expanded', true],
            ['collapsed', false],
        ])('should show a file card with a download link instead of a broken image when %s', (_, isEmbedVisible) => {
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={emptyImage}
                    isEmbedVisible={isEmbedVisible}
                />,
            );

            expect(container.querySelector('.post-image__name')).toHaveTextContent('empty_img.png');
            expect(screen.getByRole('link', {name: 'download'})).toHaveAttribute('href', expect.stringMatching(/\/api\/v4\/files\/empty_png_id\?download=1$/));
            expect(container.querySelector('img')).not.toBeInTheDocument();
            expect(container.querySelector('[style*="/api/v4/files/"]')).not.toBeInTheDocument();
        });

        test('should keep the filename and preview link visible in compact display when downloads are disabled', () => {
            const state = {entities: {general: {config: {EnableFileAttachments: 'true', EnableMobileFileDownload: 'false'}}}};
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={emptyImage}
                    compactDisplay={true}
                />,
                state,
            );

            expect(container.querySelector('.post-image__name')).toHaveTextContent('empty_img.png');
            expect(screen.getByRole('link', {name: 'file thumbnail empty_img.png'})).toBeInTheDocument();
        });

        test('should open the preview modal when the file card is clicked', async () => {
            const props = {...baseProps, fileInfo: emptyImage, actions: {...baseProps.actions, openModal: jest.fn()}};
            renderWithContext(<SingleImageView {...props}/>);

            await userEvent.click(screen.getByRole('link', {name: 'file thumbnail empty_img.png'}));

            expect(props.actions.openModal).toHaveBeenCalledTimes(1);
            expect(props.actions.openModal).toHaveBeenCalledWith(expect.objectContaining({
                dialogProps: expect.objectContaining({fileInfos: [emptyImage]}),
            }));
        });

        test('should not offer a download where downloads are disabled', () => {
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={emptyImage}
                    disableDownload={true}
                />,
            );

            expect(container.querySelector('.post-image__name')).toHaveTextContent('empty_img.png');
            expect(screen.queryByRole('link', {name: 'download'})).not.toBeInTheDocument();
        });

        test('should download from the URL the caller provides, such as the content reviewer URL', () => {
            renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={emptyImage}
                    overrideGenerateFileDownloadUrl={(fileId) => `/reviewer/files/${fileId}`}
                />,
            );

            expect(screen.getByRole('link', {name: 'download'})).toHaveAttribute('href', '/reviewer/files/empty_png_id');
        });

        test('should not open the preview modal for a deleted file', async () => {
            const props = {...baseProps, fileInfo: {...emptyImage, delete_at: 1000}, actions: {...baseProps.actions, openModal: jest.fn()}};
            renderWithContext(<SingleImageView {...props}/>);

            await userEvent.click(screen.getByRole('link', {name: 'file thumbnail empty_img.png'}));

            expect(props.actions.openModal).not.toHaveBeenCalled();
        });

        test('should still try to show a non-empty image the server stored no dimensions for, such as a 16-bit BMP', () => {
            const bmp = TestHelper.getFileInfoMock({id: 'bmp_id', extension: 'bmp', has_preview_image: false, width: 0, height: 0, size: 1234});
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={bmp}
                />,
            );

            expect(container.querySelector('.post-image__column')).not.toBeInTheDocument();
            expect(container.querySelector('img:not(.image-loading__placeholder)')?.getAttribute('src')).toMatch(/\/api\/v4\/files\/bmp_id$/);
        });

        test('should switch to the file card when the image fails to load', () => {
            const corruptImage = TestHelper.getFileInfoMock({id: 'corrupt_id', name: 'corrupt.png', extension: 'png', has_preview_image: false, width: 0, height: 0, size: 1234, delete_at: 0});
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={corruptImage}
                />,
            );

            fireEvent.error(container.querySelector('img:not(.image-loading__placeholder)')!);

            expect(container.querySelector('.post-image__name')).toHaveTextContent('corrupt.png');
            expect(screen.getByRole('link', {name: 'download'})).toHaveAttribute('href', expect.stringMatching(/\/api\/v4\/files\/corrupt_id\?download=1$/));
            expect(container.querySelector('img')).not.toBeInTheDocument();
        });

        test('should still show a valid image without a generated preview, such as an animated GIF, from the file URL', () => {
            const animatedGif = TestHelper.getFileInfoMock({id: 'animated_gif_id', extension: 'gif', has_preview_image: false, width: 200, height: 150});
            const {container} = renderWithContext(
                <SingleImageView
                    {...baseProps}
                    fileInfo={animatedGif}
                />,
            );

            expect(container.querySelector('.post-image__column')).not.toBeInTheDocument();
            expect(container.querySelector('img:not(.image-loading__placeholder)')?.getAttribute('src')).toMatch(/\/api\/v4\/files\/animated_gif_id$/);
        });
    });

    describe('permalink preview', () => {
        test('should render with permalink styling if in permalink', async () => {
            const props = {
                ...baseProps,
                isInPermalink: true,
            };

            const {container} = renderWithContext(<SingleImageView {...props}/>);

            // Wait for thumbnail availability check to complete
            await waitFor(() => {
                expect(container.querySelector('.image-permalink')).toBeInTheDocument();
            });

            expect(container.querySelector('.image-permalink')).toBeInTheDocument();
        });
    });
});
