// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Parser, ProcessNodeDefinitions} from 'html-to-react';
import type {AllHTMLAttributes} from 'react';
import React from 'react';

import type {PostActionIntegrationFormat} from '@mattermost/types/integration_actions';

import AtMention from 'components/at_mention';
import CodeBlock from 'components/code_block/code_block';
import HiddenCodeBlock from 'components/code_block/hidden_code_block';
import EntityMention from 'components/entity_mention/entity_mention';
import InlineActionButton from 'components/inline_action_button';
import InlineEntityLink from 'components/inline_entity_link';
import LatexBlock from 'components/latex_block';
import LatexInline from 'components/latex_inline';
import MarkdownImage from 'components/markdown_image';
import MarkdownListOrdered from 'components/markdown_list_ordered';
import MarkdownPhoneLink from 'components/markdown_phone_link';
import PluginLinkTooltip from 'components/plugin_link_tooltip';
import PostEmoji from 'components/post_emoji';
import PostEditedIndicator from 'components/post_view/post_edited_indicator';

export type Options = Partial<{
    postId: string;
    editedAt: number;
    hasPluginTooltips: boolean;
    mentions: boolean;
    mentionHighlight: boolean;
    disableGroupHighlight: boolean;
    markdown: boolean;
    latex: boolean;
    inlinelatex: boolean;
    postType: string;
    imageProps: {[key: string]: any};
    imagesMetadata: any;
    emoji: boolean;
    images: boolean;
    channelId: string;
    allowInlineActions: boolean;

    /**
     * Whether or not the AtMention component should attempt to fetch at-mentioned users if none can be found for
     * something that looks like an at-mention. This defaults to false because the web app currently loads at-mentioned
     * users automatically for all posts.
     */
    fetchMissingUsers: boolean;

    /** Encrypted mm_blocks_actions cookie (ephemeral posts). */
    mmBlocksActionCookie: string;

    /** integration_format when using mmBlocksActionCookie. */
    integrationFormat: PostActionIntegrationFormat;

    /** Lowercased fence languages hidden when a rendered map_preview embed replaces the raw payload. */
    hiddenCodeBlockLanguages: string[];
}>;

type ProcessingInstruction = {
    replaceChildren: boolean;
    shouldProcessNode: (node: any) => boolean;
    processNode: (node: any, children?: any, index?: number) => any;
};

/*
 * Converts HTML to React components using html-to-react.
 * The following options can be specified:
 * - mentions - If specified, mentions are replaced with the AtMention component. Defaults to true.
 * - mentionHighlight - If specified, mentions for the current user are highlighted. Defaults to true.
 * - disableGroupHighlight - If specified, group mentions are not displayed as blue links. Defaults to false.
 * - emoji - If specified, emoji text is replaced with the PostEmoji component. Defaults to true.
 * - images - If specified, markdown images are replaced with the image component. Defaults to true.
 * - imageProps - If specified, any extra props that should be passed into the image component.
 * - latex - If specified, latex is replaced with the LatexBlock component. Defaults to true.
 * - imagesMetadata - the dimensions of the image as retrieved from post.metadata.images.
 * - hasPluginTooltips - If specified, the LinkTooltip component is placed inside links. Defaults to false.
 * - channelId = If specified, to be passed along to ProfilePopover via AtMention
 */
export default function messageHtmlToComponent(html: string, options: Options = {}) {
    if (!html) {
        return null;
    }

    const parser = new (Parser as any)();
    const processNodeDefinitions = new (ProcessNodeDefinitions as any)();

    function isValidNode() {
        return true;
    }

    const processingInstructions: ProcessingInstruction[] = [

        // Workaround to fix MM-14931
        {
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.type === 'tag' && node.name === 'input' && node.attribs.type === 'checkbox',
            processNode: (node: any) => {
                const attribs = node.attribs || {};
                node.attribs.checked = Boolean(attribs.checked);

                return React.createElement('input', {...node.attribs});
            },
        },
        {
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.type === 'tag' && node.name === 'span' && node.attribs['data-edited-post-id'] && node.attribs['data-edited-post-id'] === options.postId,
            processNode: () => {
                return options.postId && options.editedAt && options.editedAt > 0 ? (
                    <React.Fragment key={`edited-${options.postId}`}>
                        {' '}
                        <PostEditedIndicator
                            postId={options.postId}
                            editedAt={options.editedAt}
                        />
                    </React.Fragment>
                ) : null;
            },
        },
        {
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.type === 'tag' && node.name === 'ol',
            processNode: (node: any, children: React.ReactNode, index?: number) => {
                return (
                    <MarkdownListOrdered
                        key={index}
                        className={node.attribs.class}
                        start={node.attribs.start ? parseInt(node.attribs.start, 10) : undefined}
                    >
                        {children}
                    </MarkdownListOrdered>
                );
            },
        },
    ];

    processingInstructions.push({
        replaceChildren: false,
        shouldProcessNode: (node: any) => {
            if (node.type !== 'tag' || node.name !== 'a' || !node.attribs.href) {
                return false;
            }
            const url = node.attribs.href;

            try {
                // Use dummy base for relative URLs
                const urlObj = new URL(url, 'http://mattermost.com');
                return urlObj.searchParams.get('view') === 'citation';
            } catch {
                return false;
            }
        },
        processNode: (node: any, children: any, index?: number) => {
            return (
                <InlineEntityLink
                    key={`inline-entity-${index}`}
                    url={node.attribs.href}
                    text={children}
                />
            );
        },
    });

    processingInstructions.push({
        replaceChildren: false,
        shouldProcessNode: (node: any) =>
            node.type === 'tag' && node.name === 'a' &&
            typeof node.attribs?.href === 'string' &&
            node.attribs.href.toLowerCase().startsWith('tel:'),
        processNode: (node: any, children: any, index?: number) => (
            <MarkdownPhoneLink
                key={`phone-link-${index}`}
                href={node.attribs.href}
                className={node.attribs.class}
                title={node.attribs.title}
                target={node.attribs.target}
                rel={node.attribs.rel}
                hasPluginTooltips={options.hasPluginTooltips}
            >
                {children}
            </MarkdownPhoneLink>
        ),
    });

    if (options.allowInlineActions) {
        // replaceChildren: false replaces the entire <a> tag (not just its
        // children) — without it the anchor would remain as a wrapper around
        // the button, leaving the original mmaction:// href clickable.
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node: any) =>
                node.type === 'tag' && node.name === 'a' &&
                typeof node.attribs?.href === 'string' &&
                node.attribs.href.startsWith('mmaction://'),
            processNode: (node: any, children: any, index?: number) => (
                <InlineActionButton
                    key={`inline-action-${index}`}
                    href={node.attribs.href}
                    postId={options.postId || ''}
                    mmBlocksActionCookie={options.mmBlocksActionCookie}
                    integrationFormat={options.integrationFormat}
                >
                    {children}
                </InlineActionButton>
            ),
        });
    }

    if (options.hasPluginTooltips) {
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.type === 'tag' && node.name === 'a' && node.attribs.href,
            processNode: (node: any, children: any) => {
                return (
                    <PluginLinkTooltip nodeAttributes={convertPropsToReactStandard(node.attribs)}>
                        {children}
                    </PluginLinkTooltip>
                );
            },
        });
    }

    processingInstructions.push({
        replaceChildren: true,
        shouldProcessNode: (node) => node.attribs && node.attribs['data-entity'],
        processNode: (node: any, children: any) => {
            return (
                <EntityMention
                    typeId={node.attribs['data-entity-type'] || ''}
                    value={node.attribs['data-entity-value'] || ''}
                    occurrence={node.attribs['data-entity'] || ''}
                    postId={options.postId}
                    url={node.attribs['data-entity-url']}
                    label={node.attribs['data-entity-label']}
                    title={node.attribs['data-entity-title']}
                    hasCard={node.attribs['data-entity-card'] === '1'}
                    badgeText={node.attribs['data-entity-badge-text']}
                    badgeIcon={node.attribs['data-entity-badge-icon']}
                    badgeColor={node.attribs['data-entity-badge-color']}
                >
                    {children}
                </EntityMention>
            );
        },
    });

    if (!('mentions' in options) || options.mentions) {
        const mentionHighlight = 'mentionHighlight' in options ? options.mentionHighlight : true;
        const disableGroupHighlight = 'disableGroupHighlight' in options ? options.disableGroupHighlight === true : false;
        const mentionAttrib = 'data-mention';
        processingInstructions.push({
            replaceChildren: true,
            shouldProcessNode: (node) => node.attribs && node.attribs[mentionAttrib],
            processNode: (node: any, children: any) => {
                const mentionName = node.attribs[mentionAttrib];
                const callAtMention = (
                    <AtMention
                        mentionName={mentionName}
                        disableHighlight={!mentionHighlight}
                        disableGroupHighlight={disableGroupHighlight}
                        channelId={options.channelId}
                        fetchMissingUsers={options.fetchMissingUsers}
                    >
                        {children}
                    </AtMention>
                );
                return callAtMention;
            },
        });
    }

    if (!('emoji' in options) || options.emoji) {
        const emojiAttrib = 'data-emoticon';
        processingInstructions.push({
            replaceChildren: true,
            shouldProcessNode: (node: any) => node.attribs && node.attribs[emojiAttrib],
            processNode: (node: any, children: any) => {
                const emojiName = node.attribs[emojiAttrib];

                return <PostEmoji name={emojiName}>{children}</PostEmoji>;
            },
        });
    }

    if (!('images' in options) || options.images) {
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.type === 'tag' && node.name === 'img',
            processNode: (node: any) => {
                const {
                    class: className,
                    ...attribs
                } = node.attribs;

                const imageIsLink = (parentNode: any) => {
                    if (parentNode &&
                        parentNode.type === 'tag' &&
                        parentNode.name === 'a'
                    ) {
                        return true;
                    }
                    return false;
                };

                return (
                    <MarkdownImage
                        className={className}
                        imageMetadata={options.imagesMetadata && options.imagesMetadata[attribs.src]}
                        {...attribs}
                        {...options.imageProps}
                        postId={options.postId}
                        imageIsLink={imageIsLink(node.parentNode)}
                        postType={options.postType}
                    />
                );
            },
        });
    }

    if (!('latex' in options) || options.latex) {
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node: any) => node.attribs && node.attribs['data-latex'],
            processNode: (node: any) => {
                return (
                    <LatexBlock
                        key={node.attribs['data-latex']}
                        content={node.attribs['data-latex']}
                    />
                );
            },
        });
    }

    if (!('inlinelatex' in options) || options.inlinelatex) {
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node) => node.attribs && node.attribs['data-inline-latex'],
            processNode: (node: any) => {
                return (
                    <LatexInline content={node.attribs['data-inline-latex']}/>
                );
            },
        });
    }

    if (!('markdown' in options) || options.markdown) {
        processingInstructions.push({
            replaceChildren: false,
            shouldProcessNode: (node) => node.attribs && node.attribs['data-codeblock-code'],
            processNode: (node: any) => {
                const language = (node.attribs['data-codeblock-language'] || '').toLowerCase();
                const searchedContent = node.attribs['data-codeblock-searchedcontent'];
                if (!searchedContent && language && options.hiddenCodeBlockLanguages?.includes(language)) {
                    return (
                        <HiddenCodeBlock
                            key={node.attribs['data-codeblock-code']}
                            code={node.attribs['data-codeblock-code']}
                            language={node.attribs['data-codeblock-language']}
                        />
                    );
                }
                return (
                    <CodeBlock
                        key={node.attribs['data-codeblock-code']}
                        code={node.attribs['data-codeblock-code']}
                        language={node.attribs['data-codeblock-language']}
                        searchedContent={searchedContent}
                    />
                );
            },
        });
    }

    processingInstructions.push({
        replaceChildren: false,
        shouldProcessNode: () => true,
        processNode: processNodeDefinitions.processDefaultNode as (node: any, children?: any, index?: number) => any,
    });

    return parser.parseWithInstructions(html, isValidNode, processingInstructions);
}

/**
 * This function converts HTML attributes to React-specific props.
 * For example, it changes 'class' to 'className'. Note that this function
 * is not exhaustive and may not cover all HTML attributes. Add more cases as needed.
 */
export function convertPropsToReactStandard(propsToConvert: AllHTMLAttributes<HTMLElement>): Record<string, unknown> {
    const newProps: Record<string, unknown> = {};

    for (const [key, value] of Object.entries(propsToConvert)) {
        switch (key) {
        case 'class':
            newProps.className = value;
            break;
        case 'for':
            newProps.htmlFor = value;
            break;
        case 'tabindex':
            newProps.tabIndex = value;
            break;
        case 'readonly':
            newProps.readOnly = value;
            break;
        default:
            newProps[key] = value;
        }
    }

    return newProps;
}
