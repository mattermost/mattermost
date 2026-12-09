// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useMemo} from 'react';
import {useIntl} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';

import type {ResolvedChannelAttribute} from 'mattermost-redux/selectors/entities/properties';
import {getContrastingSimpleColor} from 'mattermost-redux/utils/theme_utils';

import Markdown from 'components/markdown';

import {hasAttributeTokens, renderBannerTemplate} from './banner_template';

import './banner_preview.scss';

// Mirrors channel_banner.tsx: the preview is only honest if it renders the same
// markdown subset the banner itself does.
const markdownRenderingOptions = {
    singleline: true,
    mentionHighlight: false,
    atMentions: false,
};

type Props = {
    template: string;
    attributes: ResolvedChannelAttribute[];
    backgroundColor?: string;
};

/**
 * The banner as this channel's members will see it, colour included.
 */
const BannerPreview = ({template, attributes, backgroundColor}: Props) => {
    const {formatMessage} = useIntl();

    // Trimmed as channel_banner.tsx does: unresolved tokens can leave only the
    // whitespace between them, which renders as an empty strip, not a banner.
    const rendered = useMemo(() => renderBannerTemplate(template, attributes).trim(), [template, attributes]);

    const style = useMemo(() => {
        if (!backgroundColor) {
            return undefined;
        }
        return {backgroundColor, color: getContrastingSimpleColor(backgroundColor)};
    }, [backgroundColor]);

    // One live region for both states, so switching between them is announced; a
    // region mounted with its content is often not.
    return (
        <div
            className='BannerPreviewSection'
            aria-live='polite'
        >
            {rendered ? (
                <div
                    className='BannerPreview'
                    style={style}
                    data-testid='bannerAttributePreview'
                >
                    <Markdown
                        message={rendered}
                        options={markdownRenderingOptions}
                    />
                </div>
            ) : (
                <div data-testid='bannerPreviewEmptyNotice'>
                    <SectionNotice
                        type='warning'
                        title={formatMessage({
                            id: 'channel_attributes.banner.empty_notice.title',
                            defaultMessage: 'The banner will not be displayed',
                        })}
                        description={
                            hasAttributeTokens(template)
                                ? formatMessage({
                                      id: 'channel_attributes.banner.empty_notice',
                                      defaultMessage: "There's nothing to display until the attributes in the banner text have values.",
                                  })
                                : formatMessage({
                                      id: 'channel_attributes.banner.empty_notice.no_text',
                                      defaultMessage: 'Add banner text to display a banner.',
                                  })
                        }
                    />
                </div>
            )}
        </div>
    );
};

export default BannerPreview;
