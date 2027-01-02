// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GifsResult} from '@giphy/js-fetch-api';
import type {EmojiVariationsListProps, GifOverlayProps} from '@giphy/react-components';
import {Grid} from '@giphy/react-components';
import classNames from 'classnames';
import React, {memo, useCallback} from 'react';
import {useSelector} from 'react-redux';

import {isAutoplayGifsAndEmojisEnabled} from 'selectors/preferences';
import {
    getGiphyFetchInstance,
    getGiphyLanguageCode,
} from 'selectors/views/gif_picker';

import NoResultsIndicator from 'components/no_results_indicator';
import {NoResultsVariant} from 'components/no_results_indicator/types';

const GUTTER_BETWEEN_GIFS = 8;
const NUM_OF_GIFS_COLUMNS = 2;
const RATING_GENERAL = 'g';
const NUM_OF_RESULTS_PER_PAGE = 10;
const RESULTS_TYPE = 'gifs';
const SORT_BY = 'relevant';

interface Props {
    width: number;
    filter: string;
    onClick: EmojiVariationsListProps['onGifClick'];
}

// Shows the still image of a GIF when the user turned off autoplay. CSS hides the animated image until the user
// hovers over the GIF, so it doesn't show while the still image loads or when it fails.
function StillGifOverlay({gif, isHovered}: GifOverlayProps) {
    const stillImageUrl = gif.images.fixed_width_still?.url;
    if (isHovered || !stillImageUrl) {
        return null;
    }

    return (
        <img
            className='gif-picker__still-image'
            src={stillImageUrl}
            alt=''
            aria-hidden={true}
        />
    );
}

function GifPickerItems(props: Props) {
    const giphyFetch = useSelector(getGiphyFetchInstance);
    const giphyLanguageCode = useSelector(getGiphyLanguageCode);
    const autoplay = useSelector(isAutoplayGifsAndEmojisEnabled);

    const fetchGifs = useCallback(
        async (offset: number) => {
            if (!giphyFetch) {
                return {} as GifsResult;
            }

            // We dont have to throttled the fetching as the library does it for us
            if (props.filter.length > 0) {
                const filteredResult = await giphyFetch.search(props.filter, {
                    offset,
                    lang: giphyLanguageCode,
                    sort: SORT_BY,
                    limit: NUM_OF_RESULTS_PER_PAGE,
                    rating: RATING_GENERAL,
                    type: RESULTS_TYPE,
                });
                return filteredResult;
            }

            const trendingResult = await giphyFetch.trending({
                offset,
                limit: NUM_OF_RESULTS_PER_PAGE,
                rating: RATING_GENERAL,
                type: RESULTS_TYPE,
            });
            return trendingResult;
        },
        [props.filter, giphyLanguageCode, giphyFetch],
    );

    return (
        <div
            className={classNames('emoji-picker__items', 'gif-picker__items', {'gif-picker__items--paused': !autoplay})}
            data-testid='gif-picker-items'
        >
            <Grid
                key={props.filter.length === 0 ? 'trending' : props.filter}
                columns={NUM_OF_GIFS_COLUMNS}
                gutter={GUTTER_BETWEEN_GIFS}
                hideAttribution={true}
                width={props.width}
                noResultsMessage={
                    <NoResultsIndicator
                        variant={NoResultsVariant.ChannelSearch}
                        titleValues={{channelName: `${props.filter}`}}
                    />
                }
                fetchGifs={fetchGifs}
                onGifClick={props.onClick}
                overlay={autoplay ? undefined : StillGifOverlay}
            />
        </div>
    );
}

export default memo(GifPickerItems);
