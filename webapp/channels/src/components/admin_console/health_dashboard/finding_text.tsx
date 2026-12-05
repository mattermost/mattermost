// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import ExternalLink from 'components/external_link';

export type FindingTextSegment = {
    kind: 'text' | 'code' | 'url';
    text: string;
};

// A code span is text between two backticks on one line. These patterns and the URL trimming match
// splitText in server/platform/shared/healthcheck/report, so every surface splits a text the same way.
const codeSpanPattern = /`[^`\r\n]+`/g;
const bareURLPattern = /https?:\/\/[A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]+/g;

// Punctuation that more likely ends the sentence than the URL.
const urlTrailingPunctuation = /[.,:;!?'"*]$/;

function count(text: string, char: string) {
    return text.split(char).length - 1;
}

// Removes trailing sentence punctuation and closing brackets that have no opening partner in the URL,
// so http://[::1] and https://example.com/a_(b) stay whole.
function trimURL(url: string) {
    let result = url;
    while (result) {
        const last = result[result.length - 1];
        const unmatchedParen = last === ')' && count(result, ')') > count(result, '(');
        const unmatchedBracket = last === ']' && count(result, ']') > count(result, '[');
        if (!urlTrailingPunctuation.test(last) && !unmatchedParen && !unmatchedBracket) {
            break;
        }
        result = result.slice(0, -1);
    }
    return result;
}

function appendText(segments: FindingTextSegment[], text: string) {
    if (!text) {
        return;
    }
    const previous = segments[segments.length - 1];
    if (previous?.kind === 'text') {
        previous.text += text;
    } else {
        segments.push({kind: 'text', text});
    }
}

function appendTextAndURLs(segments: FindingTextSegment[], text: string) {
    let last = 0;
    for (const match of text.matchAll(bareURLPattern)) {
        const url = trimURL(match[0]);
        if (url.endsWith('://')) {
            continue;
        }
        appendText(segments, text.slice(last, match.index));
        segments.push({kind: 'url', text: url});
        last = match.index + url.length;
    }
    appendText(segments, text.slice(last));
}

// splitFindingText splits a finding's message or remediation into plain text, code spans and bare URLs.
// A backtick without a partner on its line stays in the text, and a URL inside a code span is code.
export function splitFindingText(text: string): FindingTextSegment[] {
    const segments: FindingTextSegment[] = [];
    let last = 0;
    for (const match of text.matchAll(codeSpanPattern)) {
        appendTextAndURLs(segments, text.slice(last, match.index));
        segments.push({kind: 'code', text: match[0].slice(1, -1)});
        last = match.index + match[0].length;
    }
    appendTextAndURLs(segments, text.slice(last));
    return segments;
}

type Props = {
    text: string;

    // Set to false where the text sits inside another control, which a link can't be nested in.
    links?: boolean;
};

// FindingText renders a finding's message or remediation as text, code and links only, never any
// other markup. Titles are plain text and don't use it.
const FindingText = ({text, links = true}: Props) => (
    <>
        {splitFindingText(text).map((segment, i) => {
            switch (segment.kind) {
            case 'code':
                return <code key={i}>{segment.text}</code>;
            case 'url':
                if (!links) {
                    return segment.text;
                }
                return (
                    <ExternalLink
                        key={i}
                        href={segment.text}
                        location='health_dashboard_finding_text'
                    >
                        {segment.text}
                    </ExternalLink>
                );
            default:
                return segment.text;
            }
        })}
    </>
);

export default FindingText;
