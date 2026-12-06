// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import SingleImageView from 'components/single_image_view/single_image_view';

import {fireEvent, renderWithContext, screen, userEvent, waitFor, act} from 'tests/react_testing_utils';
import {HttpHeaders} from 'utils/constants';
import {forgetFailedFileImages} from 'utils/failed_file_images';
import {TestHelper} from 'utils/test_helper';

beforeEach(() => {
    forgetFailedFileImages();
});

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

    test('shows the inline preview when only the thumbnail is missing', async () => {
        mockFetch.mockResolvedValueOnce({status: 404, headers: new Headers()} as Response);
        const {container} = renderWithContext(<SingleImageView {...baseProps}/>);

        await waitFor(() => expect(container.querySelector('img[src$="/preview"]')).toBeInTheDocument());
        const preview = container.querySelector('img[src$="/preview"]')!;
        fireEvent.load(preview);

        expect(preview).toBeVisible();
        expect(screen.queryByRole('button', {name: baseProps.fileInfo.name})).not.toBeInTheDocument();
    });

    test('opens the modal from the keyboard after an inline preview fails to load', async () => {
        const openModal = jest.fn();
        const props = {...baseProps, actions: {...baseProps.actions, openModal}};
        const {container} = renderWithContext(<SingleImageView {...props}/>);

        await waitFor(() => expect(container.querySelector('img[src$="/preview"]')).toBeInTheDocument());
        fireEvent.error(container.querySelector('img[src$="/preview"]')!);
        expect(container.querySelector('img[src$="/preview"]')).not.toBeInTheDocument();
        const fallback = screen.getByRole('button', {name: props.fileInfo.name});
        expect(fallback).toHaveClass('generic');
        fallback.focus();
        await userEvent.keyboard('{Enter}');
        expect(openModal).toHaveBeenCalledTimes(1);
    });

    test('shows the fallback without requesting the image again after the preview failed to load', async () => {
        const {container, unmount} = renderWithContext(<SingleImageView {...baseProps}/>);
        await waitFor(() => expect(container.querySelector('img[src$="/preview"]')).toBeInTheDocument());
        fireEvent.error(container.querySelector('img[src$="/preview"]')!);
        unmount();
        mockFetch.mockClear();

        const {container: renderedAgain} = renderWithContext(<SingleImageView {...baseProps}/>);
        expect(screen.getByRole('button', {name: baseProps.fileInfo.name})).toHaveClass('generic');
        expect(renderedAgain.querySelector('img[src$="/preview"]')).not.toBeInTheDocument();
        expect(mockFetch).not.toHaveBeenCalled();
    });

    test('remembers a missing preview for longer than a minute after the inline image fails', async () => {
        const {container, unmount} = renderWithContext(<SingleImageView {...baseProps}/>);
        await waitFor(() => expect(container.querySelector('img[src$="/preview"]')).toBeInTheDocument());

        // The <img> error has no status, so the preview is checked once and the server reports it missing.
        mockFetch.mockResolvedValueOnce({ok: false, status: 404, headers: new Headers()} as Response);
        fireEvent.error(container.querySelector('img[src$="/preview"]')!);
        await waitFor(() => expect(mockFetch).toHaveBeenLastCalledWith(expect.stringMatching(/\/preview$/), expect.objectContaining({method: 'HEAD'})));
        await act(async () => {});
        unmount();

        const twoMinutesLater = Date.now() + (2 * 60 * 1000);
        jest.spyOn(Date, 'now').mockReturnValue(twoMinutesLater);
        mockFetch.mockClear();

        const {container: renderedAgain} = renderWithContext(<SingleImageView {...baseProps}/>);
        expect(screen.getByRole('button', {name: baseProps.fileInfo.name})).toHaveClass('generic');
        expect(renderedAgain.querySelector('img[src$="/preview"]')).not.toBeInTheDocument();
        expect(mockFetch).not.toHaveBeenCalled();
    });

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
