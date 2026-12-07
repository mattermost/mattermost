// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {forgetFailedFileImages} from 'utils/failed_file_images';
import {TestHelper} from 'utils/test_helper';

import FileAttachment from './file_attachment';

beforeEach(() => {
    forgetFailedFileImages();
});

describe('FileAttachment', () => {
    const baseFileInfo = {
        id: 'thumbnail_id',
        extension: 'pdf',
        name: 'test.pdf',
        size: 100,
        width: 100,
        height: 80,
        has_preview_image: true,
        user_id: '',
        channel_id: 'channel_id',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        mime_type: '',
        clientId: '',
    };

    const baseProps = {
        fileInfo: baseFileInfo,
        handleImageClick: jest.fn(),
        index: 3,
        canDownloadFiles: true,
        enableSVGs: false,
        enablePublicLink: false,
        pluginMenuItems: [],
        currentChannel: TestHelper.getChannelMock(),
        isFileRejected: false,
        handleFileDropdownOpened: jest.fn(() => null),
        actions: {
            openModal: jest.fn(),
        },
    };

    const pngFileInfo = {...baseFileInfo, extension: 'png', name: 'picture.png'};
    const pngProps = {...baseProps, fileInfo: pngFileInfo};
    const thumbnailPath = '/api/v4/files/thumbnail_id/thumbnail';
    const gifFileInfo = {...baseFileInfo, extension: 'gif', name: 'animation.gif', has_preview_image: false};
    const gifProps = {...baseProps, fileInfo: gifFileInfo};
    const originalPath = '/api/v4/files/thumbnail_id';
    const missingResponse = {status: 404, ok: false} as Response;

    let fetchSpy: jest.SpiedFunction<typeof fetch>;
    let openSpy: jest.SpiedFunction<typeof XMLHttpRequest.prototype.open>;
    let sendSpy: jest.SpiedFunction<typeof XMLHttpRequest.prototype.send>;

    beforeEach(() => {
        fetchSpy = jest.spyOn(global, 'fetch').mockResolvedValue({status: 200, ok: true} as Response);
        openSpy = jest.spyOn(XMLHttpRequest.prototype, 'open');
        sendSpy = jest.spyOn(XMLHttpRequest.prototype, 'send').mockImplementation(() => {});
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('should blur file attachment link after click', async () => {
        const props = {...baseProps, compactDisplay: true};
        renderWithContext(<FileAttachment {...props}/>);

        const link = screen.getByText(baseProps.fileInfo.name);
        const blur = jest.spyOn(link, 'blur');
        await userEvent.click(link);
        expect(blur).toHaveBeenCalled();
    });

    function respondToThumbnail(status: number) {
        const request = sendSpy.mock.contexts[0] as XMLHttpRequest;
        Object.defineProperty(request, 'status', {value: status});
        act(() => {
            request.dispatchEvent(new ProgressEvent('load'));
        });
    }

    test.each([pngFileInfo, {...gifFileInfo, has_preview_image: true}])('preloads and displays the generated thumbnail for $name', (fileInfo) => {
        const props = {...baseProps, fileInfo};
        renderWithContext(<FileAttachment {...props}/>);

        expect(openSpy).toHaveBeenCalledWith('GET', thumbnailPath, true);
        expect(sendSpy).toHaveBeenCalledTimes(1);
        expect(fetchSpy).not.toHaveBeenCalled();
        respondToThumbnail(200);

        const link = screen.getByRole('link', {name: `file thumbnail ${fileInfo.name}`});
        expect(link.querySelector<HTMLElement>('.post-image')?.style.backgroundImage).toBe(`url("${thumbnailPath}")`);
    });

    test('keeps the generic icon clickable when the generated thumbnail is missing', async () => {
        const handleImageClick = jest.fn();
        const props = {...pngProps, handleImageClick};
        renderWithContext(<FileAttachment {...props}/>);

        expect(openSpy).toHaveBeenCalledWith('GET', thumbnailPath, true);
        respondToThumbnail(404);
        const link = screen.getByRole('link', {name: 'file thumbnail picture.png'});
        expect(link.querySelector('.file-icon.generic')).toBeInTheDocument();
        await userEvent.click(link);
        expect(handleImageClick).toHaveBeenCalledWith(props.index, undefined);
        expect(fetchSpy).not.toHaveBeenCalled();
        expect(sendSpy).toHaveBeenCalledTimes(1);
    });

    test('renders an animated GIF from the original without preloading its body', async () => {
        renderWithContext(<FileAttachment {...gifProps}/>);

        expect(fetchSpy).toHaveBeenCalledWith(originalPath, expect.objectContaining({method: 'HEAD'}));
        const link = screen.getByRole('link', {name: 'file thumbnail animation.gif'});
        await waitFor(() => expect(link.querySelector<HTMLElement>('.post-image')?.style.backgroundImage).toBe(`url("${originalPath}")`));
        expect(fetchSpy).toHaveBeenCalledTimes(1);
        expect(sendSpy).not.toHaveBeenCalled();
    });

    test.each([404, 'network error'])('shows a clickable generic icon when the original GIF check fails with %s', async (failure) => {
        if (failure === 404) {
            fetchSpy.mockResolvedValueOnce(missingResponse);
        } else {
            fetchSpy.mockRejectedValueOnce(new TypeError('Network error'));
        }
        const handleImageClick = jest.fn();
        const props = {...gifProps, handleImageClick};
        renderWithContext(<FileAttachment {...props}/>);

        const link = screen.getByRole('link', {name: 'file thumbnail animation.gif'});
        await waitFor(() => expect(link.querySelector('.file-icon.generic')).toBeInTheDocument());
        await userEvent.click(link);
        expect(handleImageClick).toHaveBeenCalledWith(props.index, failure === 404 ? gifFileInfo.id : undefined);
        expect(fetchSpy).toHaveBeenCalledTimes(1);
        expect(sendSpy).not.toHaveBeenCalled();
    });

    test('shows the generic icon without requesting the thumbnail again after a 404', () => {
        const {unmount} = renderWithContext(<FileAttachment {...pngProps}/>);
        respondToThumbnail(404);
        unmount();

        renderWithContext(<FileAttachment {...pngProps}/>);
        const link = screen.getByRole('link', {name: 'file thumbnail picture.png'});
        expect(link.querySelector('.file-icon.generic')).toBeInTheDocument();
        expect(sendSpy).toHaveBeenCalledTimes(1);
    });

    test('remembers a missing original GIF without checking it again', async () => {
        fetchSpy.mockResolvedValueOnce(missingResponse);
        const handleImageClick = jest.fn();
        const props = {...gifProps, handleImageClick};
        const {unmount} = renderWithContext(<FileAttachment {...props}/>);
        await waitFor(() => expect(screen.getByRole('link', {name: 'file thumbnail animation.gif'}).querySelector('.file-icon.generic')).toBeInTheDocument());
        unmount();

        renderWithContext(<FileAttachment {...props}/>);
        const link = screen.getByRole('link', {name: 'file thumbnail animation.gif'});
        expect(link.querySelector('.file-icon.generic')).toBeInTheDocument();
        await userEvent.click(link);
        expect(handleImageClick).toHaveBeenCalledWith(props.index, gifFileInfo.id);
        expect(fetchSpy).toHaveBeenCalledTimes(1);
    });

    test('skips the thumbnail check when the preview is disabled', () => {
        const props = {...pngProps, disablePreview: true};
        renderWithContext(<FileAttachment {...props}/>);

        expect(fetchSpy).not.toHaveBeenCalled();
        expect(sendSpy).not.toHaveBeenCalled();
    });

    test('ignores a late HEAD response after the GIF is replaced by a PNG', async () => {
        let resolveFirstRequest!: (response: Response) => void;
        fetchSpy.mockImplementationOnce(() => new Promise<Response>((resolve) => {
            resolveFirstRequest = resolve;
        }));
        const {rerender} = renderWithContext(<FileAttachment {...gifProps}/>);
        const firstSignal = fetchSpy.mock.calls[0]?.[1]?.signal;
        const replacementFileInfo = {...pngFileInfo, id: 'replacement_id', name: 'replacement.png'};
        const replacementProps = {...baseProps, fileInfo: replacementFileInfo};
        rerender(<FileAttachment {...replacementProps}/>);

        expect(firstSignal?.aborted).toBe(true);
        const link = screen.getByRole('link', {name: 'file thumbnail replacement.png'});
        const replacementImage = () => link.querySelector<HTMLElement>('.post-image');
        const replacementImageUrl = 'url("/api/v4/files/replacement_id/thumbnail")';
        respondToThumbnail(200);
        expect(replacementImage()?.style.backgroundImage).toBe(replacementImageUrl);

        await act(async () => resolveFirstRequest(missingResponse));

        expect(replacementImage()?.style.backgroundImage).toBe(replacementImageUrl);
    });
});
