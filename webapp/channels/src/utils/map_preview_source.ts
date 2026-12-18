// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Post, PostEmbed, PostEmbedMapPreview} from '@mattermost/types/posts';

import {getMapPreviewEmbedsFromMetadata} from 'mattermost-redux/utils/post_utils';

import type {PostWillRenderEmbedComponent} from 'types/store/plugins';

const FENCED_BLOCK_RE = /```([a-zA-Z0-9_-]+)[ \t]*\r?\n([\s\S]*?)```/g;

const mapPreviewLanguageAliases: Record<string, string[]> = {
    cot: ['cursorontarget'],
};

export type MatchedMapPreviewSource = {
    code: string;
    language: string;
};

type FencedBlock = {
    language: string;
    lowerLang: string;
    code: string;
    trimmedCode: string;
};

function extractFencedBlocks(message: string): FencedBlock[] {
    const blocks: FencedBlock[] = [];
    FENCED_BLOCK_RE.lastIndex = 0;
    let match = FENCED_BLOCK_RE.exec(message);
    while (match !== null) {
        blocks.push({
            language: match[1],
            lowerLang: match[1].toLowerCase(),
            code: match[2],
            trimmedCode: match[2].trim(),
        });
        match = FENCED_BLOCK_RE.exec(message);
    }
    return blocks;
}

function isLikelyValidForKind(kind: string, trimmedCode: string): boolean {
    if (kind === 'geojson') {
        try {
            const parsed = JSON.parse(trimmedCode);
            return Boolean(parsed && typeof parsed === 'object');
        } catch {
            return false;
        }
    }
    if (kind === 'cot') {
        return (/<event\b/i).test(trimmedCode);
    }
    return true;
}

export function matchMapPreviewSources(
    post?: Post,
    embedComponents?: PostWillRenderEmbedComponent[],
): {byEmbed: Map<PostEmbed, MatchedMapPreviewSource>; hiddenCodes: string[]} {
    const byEmbed = new Map<PostEmbed, MatchedMapPreviewSource>();
    const hiddenCodes: string[] = [];

    if (!post?.message || !embedComponents?.length) {
        return {byEmbed, hiddenCodes};
    }

    const renderedEmbeds = getMapPreviewEmbedsFromMetadata(post.metadata).filter((embed) =>
        embedComponents.some((c) => c.match(embed)),
    );
    if (!renderedEmbeds.length) {
        return {byEmbed, hiddenCodes};
    }

    const blocks = extractFencedBlocks(post.message);
    if (!blocks.length) {
        return {byEmbed, hiddenCodes};
    }

    const usedIndices = new Set<number>();
    const embedsByKind = new Map<string, PostEmbed[]>();
    for (const embed of renderedEmbeds) {
        const data = embed.data as Partial<PostEmbedMapPreview> | undefined;
        const explicitIdx = data?.source_block_index;
        if (typeof explicitIdx === 'number' && Number.isInteger(explicitIdx) && explicitIdx >= 0 && explicitIdx < blocks.length && !usedIndices.has(explicitIdx)) {
            const block = blocks[explicitIdx];
            usedIndices.add(explicitIdx);
            byEmbed.set(embed, {
                code: block.trimmedCode,
                language: block.language,
            });
            hiddenCodes.push(block.trimmedCode);
            continue;
        }
        const kind = data?.kind?.toLowerCase();
        if (!kind) {
            continue;
        }
        const list = embedsByKind.get(kind) ?? [];
        list.push(embed);
        embedsByKind.set(kind, list);
    }

    for (const [kind, kindEmbeds] of embedsByKind.entries()) {
        const acceptedLangs = new Set([kind, ...(mapPreviewLanguageAliases[kind] ?? [])]);
        const matchingBlocks = blocks.filter((b, idx) => !usedIndices.has(idx) && acceptedLangs.has(b.lowerLang));
        if (!matchingBlocks.length) {
            continue;
        }

        const candidates = matchingBlocks.length > kindEmbeds.length ?
            matchingBlocks.filter((b) => isLikelyValidForKind(kind, b.trimmedCode)) :
            matchingBlocks;

        const pairCount = Math.min(kindEmbeds.length, candidates.length);
        for (let i = 0; i < pairCount; i++) {
            const block = candidates[i];
            byEmbed.set(kindEmbeds[i], {
                code: block.trimmedCode,
                language: block.language,
            });
            hiddenCodes.push(block.trimmedCode);
        }
    }

    return {byEmbed, hiddenCodes};
}
