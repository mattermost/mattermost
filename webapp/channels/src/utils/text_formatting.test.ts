// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import emojiRegex from 'emoji-regex';

import type {DeepPartial} from '@mattermost/types/utilities';

import {getEmojiMap} from 'selectors/emojis';
import store from 'stores/redux_store';

import EmojiMap from 'utils/emoji_map';
import LinkOnlyRenderer from 'utils/markdown/link_only_renderer';
import {
    formatText,
    autolinkAtMentions,
    highlightSearchTerms,
    handleUnicodeEmoji,
    highlightCurrentMentions,
    highlightWithoutNotificationKeywords,
    parseSearchTerms,
    autolinkChannelMentions,
    Tokens,
    isFormatTokenLimitError,
    doFormatText,
    replaceTokens,
    isChannelNamesMap,
} from 'utils/text_formatting';
import type {ChannelNamesMap} from 'utils/text_formatting';

const emptyEmojiMap = new EmojiMap(new Map());

describe('tokens', () => {
    test('should throw an error when too many elements are added to the map', () => {
        const tokens = new Tokens();
        const testValue = {value: 'test', originalText: 'test'};
        for (let i = 0; i < 999; i++) {
            tokens.set(`${i}`, testValue);
        }
        expect(() => tokens.set('999', testValue)).not.toThrow();
        expect(() => tokens.set('0', testValue)).not.toThrow();
        expect(() => tokens.set('1000', testValue)).toThrow('maximum number of tokens reached');
    });
});

describe('isFormatTokenLimitError', () => {
    const ttcc = [
        {
            name: 'undefined',
            error: undefined,
            expected: false,
        },
        {
            name: 'string',
            error: 'some error',
            expected: false,
        },
        {
            name: 'object',
            error: {someProperty: 'foo'},
            expected: false,
        },
        {
            name: 'other error',
            error: new Error('foo'),
            expected: false,
        },
        {
            name: 'correct error',
            error: new Error('maximum number of tokens reached'),
            expected: true,
        },
    ];

    for (const tc of ttcc) {
        test(`should return ${tc.expected} when the error is ${tc.name}`, () => {
            expect(isFormatTokenLimitError(tc.error)).toEqual(tc.expected);
        });
    }
});

describe('formatText', () => {
    test('jumbo emoji should be able to handle up to 3 spaces before the emoji character', () => {
        const emoji = ':)';
        let spaces = '';

        for (let i = 0; i < 3; i++) {
            spaces += ' ';
            const output = formatText(`${spaces}${emoji}`, {}, emptyEmojiMap);
            expect(output).toBe(`<span class="all-emoji"><p>${spaces}<span data-emoticon="slightly_smiling_face">${emoji}</span></p></span>`);
        }
    });

    test('emoticons should not be rendered as emojis when renderEmoticonsAsEmoji is false', () => {
        const output = formatText(':)', {renderEmoticonsAsEmoji: false}, emptyEmojiMap);
        expect(output).toBe('<p>:)</p>');
    });

    test('code blocks newlines are not converted into <br/> with inline markdown image in the post', () => {
        const output = formatText('```\nsome text\nsecond line\n```\n ![](https://example.com/image.png)', {}, emptyEmojiMap);
        expect(output).not.toContain('<br/>');
    });

    test('newlines in post text are converted into <br/> with inline markdown image in the post', () => {
        const output = formatText('some text\nand some more ![](https://example.com/image.png)', {}, emptyEmojiMap);
        expect(output).toContain('<br/>');
    });

    const longLocalPart = 'a'.repeat(64);
    const overLongLocalPart = 'a'.repeat(65);
    const longLocalPartWithPlus = `${'a'.repeat(30)}+${'b'.repeat(33)}`;
    const overLongLocalPartWithPlus = `${'a'.repeat(30)}+${'b'.repeat(40)}`;
    const overLongLocalPartWithDot = `${'a'.repeat(30)}.${'b'.repeat(40)}`;
    const overLongLocalPartWithHyphen = `${'a'.repeat(30)}-${'b'.repeat(40)}`;
    const overLongLocalPartWithUnderscore = `${'a'.repeat(30)}_${'b'.repeat(40)}`;
    const overLongLocalPartWithUnicodeDigit = `${'a'.repeat(30)}٠${'b'.repeat(40)}`;
    const longQuotedLocalPart = 'a'.repeat(62);
    const overLongQuotedLocalPart = 'a'.repeat(63);
    const longDomain = `${'a'.repeat(249)}.com`;
    const overLongDomain = `${'a'.repeat(250)}.com`;
    const longShortTldDomain = `${'a'.repeat(250)}.uk`;
    const overLongShortTldDomain = `${'a'.repeat(251)}.uk`;
    const overLongMultiLabelDomain = `${'a'.repeat(240)}.com.${'b'.repeat(20)}.com`;
    const overLongHyphenatedDomain = `${'a'.repeat(240)}.com-${'b'.repeat(20)}.com`;
    const longChannelName = 'a'.repeat(64);
    const overLongChannelName = 'a'.repeat(65);
    const sampleTeam = {id: 'team1', name: 'myteam', display_name: 'My Team'};

    test.each([
        {
            name: '64-character local part email',
            run: () => formatText(`${longLocalPart}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p><a class="theme" href="mailto:${longLocalPart}@domain.com" rel="noreferrer" target="_blank">${longLocalPart}@domain.com</a></p>`,
        },
        {
            name: '65-character local part is not linked as email',
            run: () => formatText(`${overLongLocalPart}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPart}@domain.com</p>`,
        },
        {
            name: '64-character local part with plus sign email',
            run: () => formatText(`${longLocalPartWithPlus}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p><a class="theme" href="mailto:${longLocalPartWithPlus}@domain.com" rel="noreferrer" target="_blank">${longLocalPartWithPlus}@domain.com</a></p>`,
        },
        {
            name: 'overlong local part with plus sign is not linked as email',
            run: () => formatText(`${overLongLocalPartWithPlus}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPartWithPlus}@domain.com</p>`,
        },
        {
            name: 'overlong local part with dot is not linked as email',
            run: () => formatText(`${overLongLocalPartWithDot}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPartWithDot}@domain.com</p>`,
        },
        {
            name: 'overlong local part with hyphen is not linked as email',
            run: () => formatText(`${overLongLocalPartWithHyphen}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPartWithHyphen}@domain.com</p>`,
        },
        {
            name: 'overlong local part with underscore is not linked as email',
            run: () => formatText(`${overLongLocalPartWithUnderscore}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPartWithUnderscore}@domain.com</p>`,
        },
        {
            name: 'overlong local part with Unicode digit is not linked as email',
            run: () => formatText(`${overLongLocalPartWithUnicodeDigit}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>${overLongLocalPartWithUnicodeDigit}@domain.com</p>`,
        },
        {
            name: '65-character local part starting with plus sign is not linked as email',
            run: () => formatText(`+${longLocalPart}@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>+${longLocalPart}@domain.com</p>`,
        },
        {
            name: 'quoted local part email',
            run: () => doFormatText('"email"@domain.com', {}, emptyEmojiMap),
            expected: '<a class="theme" href="mailto:"email"@domain.com" rel="noreferrer" target="_blank">"email"@domain.com</a>',
        },
        {
            name: 'quoted local part email after equals sign',
            run: () => doFormatText('contact="email"@example.org', {}, emptyEmojiMap),
            expected: 'contact=<a class="theme" href="mailto:"email"@example.org" rel="noreferrer" target="_blank">"email"@example.org</a>',
        },
        {
            name: 'quoted local part containing an email links the outer quoted address',
            run: () => doFormatText('"a@b.com"@example.org', {}, emptyEmojiMap),
            expected: '<a class="theme" href="mailto:"a@b.com"@example.org" rel="noreferrer" target="_blank">"a@b.com"@example.org</a>',
        },
        {
            name: '64-character quoted local part email',
            run: () => doFormatText(`"${longQuotedLocalPart}"@domain.com`, {}, emptyEmojiMap),
            expected: `<a class="theme" href="mailto:"${longQuotedLocalPart}"@domain.com" rel="noreferrer" target="_blank">"${longQuotedLocalPart}"@domain.com</a>`,
        },
        {
            name: '65-character quoted local part is not linked as email',
            run: () => doFormatText(`"${overLongQuotedLocalPart}"@domain.com`, {}, emptyEmojiMap),
            expected: `"${overLongQuotedLocalPart}"@domain.com`,
        },
        {
            name: 'overlong quoted local part containing an email is not linked',
            run: () => doFormatText(`"${overLongQuotedLocalPart} user@example.com"@example.org`, {}, emptyEmojiMap),
            expected: `"${overLongQuotedLocalPart} user@example.com"@example.org`,
        },
        {
            name: 'overlong quoted local part containing an email after equals sign is not linked',
            run: () => doFormatText(`contact="${overLongQuotedLocalPart} user@example.com"@example.org`, {}, emptyEmojiMap),
            expected: `contact="${overLongQuotedLocalPart} user@example.com"@example.org`,
        },
        {
            name: 'overlong quoted address with overlong domain containing an email is not linked',
            run: () => doFormatText(`"${overLongQuotedLocalPart} user@example.com"@${'b'.repeat(260)}.org`, {}, emptyEmojiMap),
            expected: `"${overLongQuotedLocalPart} user@example.com"@${'b'.repeat(260)}.org`,
        },
        {
            name: 'overlong quoted address followed by valid email links only the valid email',
            run: () => doFormatText(`"${overLongQuotedLocalPart} user@example.com"@example.org other@example.net`, {}, emptyEmojiMap),
            expected: `"${overLongQuotedLocalPart} user@example.com"@example.org <a class="theme" href="mailto:other@example.net" rel="noreferrer" target="_blank">other@example.net</a>`,
        },
        {
            name: 'plain quoted text containing an email without trailing domain still links the email',
            run: () => doFormatText(`He said "${'a'.repeat(70)} user@example.com" today`, {}, emptyEmojiMap),
            expected: `He said "${'a'.repeat(70)} <a class="theme" href="mailto:user@example.com" rel="noreferrer" target="_blank">user@example.com</a>" today`,
        },
        {
            name: '253-character domain email',
            run: () => formatText(`a@${longDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p><a class="theme" href="mailto:a@${longDomain}" rel="noreferrer" target="_blank">a@${longDomain}</a></p>`,
        },
        {
            name: '254-character domain is not linked as email',
            run: () => formatText(`a@${overLongDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p>a@${overLongDomain}</p>`,
        },
        {
            name: '253-character short-TLD domain email',
            run: () => formatText(`a@${longShortTldDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p><a class="theme" href="mailto:a@${longShortTldDomain}" rel="noreferrer" target="_blank">a@${longShortTldDomain}</a></p>`,
        },
        {
            name: '254-character short-TLD domain is not linked as email',
            run: () => formatText(`a@${overLongShortTldDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p>a@${overLongShortTldDomain}</p>`,
        },
        {
            name: 'overlong multi-label domain is not partially linked',
            run: () => formatText(`a@${overLongMultiLabelDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p>a@${overLongMultiLabelDomain}</p>`,
        },
        {
            name: 'overlong hyphen-continued domain is not partially linked',
            run: () => formatText(`a@${overLongHyphenatedDomain}`, {}, emptyEmojiMap).trim(),
            expected: `<p>a@${overLongHyphenatedDomain}</p>`,
        },
        {
            name: 'valid email followed by sentence punctuation',
            run: () => formatText('user@domain.com.', {}, emptyEmojiMap).trim(),
            expected: '<p><a class="theme" href="mailto:user@domain.com" rel="noreferrer" target="_blank">user@domain.com</a>.</p>',
        },
        {
            name: 'valid email followed by ellipsis and closing parenthesis',
            run: () => formatText('(user@domain.com...)', {}, emptyEmojiMap).trim(),
            expected: '<p>(<a class="theme" href="mailto:user@domain.com" rel="noreferrer" target="_blank">user@domain.com</a>...)</p>',
        },
        {
            name: 'overlong domain followed by valid email links only the valid email',
            run: () => formatText(`a@${overLongMultiLabelDomain} user@domain.com`, {}, emptyEmojiMap).trim(),
            expected: `<p>a@${overLongMultiLabelDomain} <a class="theme" href="mailto:user@domain.com" rel="noreferrer" target="_blank">user@domain.com</a></p>`,
        },
        {
            name: '64-character channel mention with trailing punctuation',
            run: () => formatText(
                `~${longChannelName}...`,
                {
                    channelNamesMap: {[longChannelName]: 'Long Channel'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ).trim(),
            expected: `<p><a class="mention-link" href="/myteam/channels/${longChannelName}" data-channel-mention="${longChannelName}">~Long Channel</a>...</p>`,
        },
        {
            name: '65-character channel name is not linked',
            run: () => formatText(
                `~${overLongChannelName}`,
                {
                    channelNamesMap: {[overLongChannelName]: 'Over Long Channel'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ).trim(),
            expected: `<p>~${overLongChannelName}</p>`,
        },
        {
            name: 'uppercase channel mention with extended trailing punctuation',
            run: () => formatText(
                `~TOWN-SQUARE${'.'.repeat(100)}`,
                {
                    channelNamesMap: {'town-square': 'Town Square'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ).trim(),
            expected: `<p><a class="mention-link" href="/myteam/channels/town-square" data-channel-mention="town-square">~Town Square</a>${'.'.repeat(100)}</p>`,
        },
    ])('formats boundary-length emails and channel mentions: $name', ({run, expected}) => {
        expect(run()).toBe(expected);
    });

    test.each([
        {
            name: 'percent sign runs',
            buildInput: (n: number) => '%'.repeat(n),
            run: (input: string) => formatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'backtick runs',
            buildInput: (n: number) => '`'.repeat(n),
            run: (input: string) => formatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'Unicode decimal digit runs',
            buildInput: (n: number) => '٠'.repeat(n),
            run: (input: string) => formatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'unclosed quoted text via doFormatText',
            buildInput: (n: number) => '"' + 'a'.repeat(n),
            run: (input: string) => doFormatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'repeated overlong quoted email candidates via doFormatText',
            buildInput: (n: number) => (`"${'a'.repeat(63)} user@example.com"@example.org `).repeat(Math.ceil(n / 100)),
            run: (input: string) => doFormatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'repeated quote-at pairs via doFormatText',
            buildInput: (n: number) => '"@'.repeat(n / 2),
            run: (input: string) => doFormatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'repeated domain-like sequences after @',
            buildInput: (n: number) => ('%'.repeat(64) + '@' + '.'.repeat(253) + '!').repeat(Math.ceil(n / 320)),
            run: (input: string) => formatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'email followed by trailing periods and domain continuation',
            buildInput: (n: number) => 'a@b.com' + '.'.repeat(n) + 'a',
            run: (input: string) => formatText(input, {}, emptyEmojiMap),
        },
        {
            name: 'percent sign runs with markdown disabled',
            buildInput: (n: number) => '%'.repeat(n),
            run: (input: string) => formatText(input, {markdown: false}, emptyEmojiMap),
        },
        {
            name: 'percent sign runs with LinkOnlyRenderer',
            buildInput: (n: number) => '%'.repeat(n),
            run: (input: string) => formatText(input, {markdown: false, renderer: new LinkOnlyRenderer()}, emptyEmojiMap),
        },
        {
            name: 'channel mention prefixes with trailing periods',
            buildInput: (n: number) => ' ~' + '.'.repeat(n),
            run: (input: string) => formatText(
                input,
                {
                    channelNamesMap: {'town-square': 'Town Square'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ),
        },
        {
            name: 'channel mention prefixes with trailing hyphens and underscores via doFormatText',
            buildInput: (n: number) => ' ~' + '-_'.repeat(n / 2),
            run: (input: string) => doFormatText(
                input,
                {
                    channelNamesMap: {'town-square': 'Town Square'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ),
        },
        {
            name: 'valid channel mention with long trailing periods',
            buildInput: (n: number) => ' ~town-square' + '.'.repeat(n),
            run: (input: string) => formatText(
                input,
                {
                    channelNamesMap: {'town-square': 'Town Square'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ),
        },
        {
            name: 'over-length channel prefix with trailing periods',
            buildInput: (n: number) => ' ~' + 'a'.repeat(65) + '.'.repeat(n),
            run: (input: string) => formatText(
                input,
                {
                    channelNamesMap: {'town-square': 'Town Square'},
                    team: sampleTeam,
                },
                emptyEmojiMap,
            ),
        },
    ])('formatting time grows proportionally for long $name', ({buildInput, run}) => {
        const baseLength = 4000;
        const scaledLength = baseLength * 4;
        const maxGrowthRatio = 6;
        const minDenominatorMs = 5;
        const measurementRuns = 3;

        const measureBest = (input: string): number => {
            let bestMs = Number.POSITIVE_INFINITY;
            for (let i = 0; i < measurementRuns; i++) {
                const start = performance.now();
                run(input);
                bestMs = Math.min(bestMs, performance.now() - start);
            }
            return bestMs;
        };

        // Warm up before measuring.
        run(buildInput(200));

        const baseMs = measureBest(buildInput(baseLength));
        const scaledMs = measureBest(buildInput(scaledLength));
        const ratio = scaledMs / Math.max(baseMs, minDenominatorMs);
        const round = (value: number) => Math.round(value * 10) / 10;

        let report = 'within budget';
        if (ratio > maxGrowthRatio) {
            report = `over budget: ${baseLength} chars took ${round(baseMs)} ms and ${scaledLength} chars took ${round(scaledMs)} ms, a ratio of ${round(ratio)}x where at most ${maxGrowthRatio}x is allowed`;
        }

        expect(report).toBe('within budget');
    });

    test.each([
        ['inline text', 'before\uFFFCafter', {}, '<p>beforeafter</p>'],
        ['its own paragraph', 'first\n\n\uFFFC\n\nlast', {}, '<p>first</p>\n<p>last</p>'],
        ['inline code', '**bold**\uFFFC `co\uFFFCde`', {}, '<p><strong>bold</strong> <span class="codespan__pre-wrap"><code>code</code></span></p>'],
        ['plain text without markdown', 'before\uFFFCafter', {markdown: false}, 'beforeafter'],
    ])('should hide object replacement characters in %s', (_, text, options, expected) => {
        expect(formatText(text, options, emptyEmojiMap)).toBe(expected);
    });

    test('should keep entities after an object replacement character', () => {
        const entities = [{id: '1:7', start: 1, end: 7, type_ids: ['ticket'], matcher_id: 'ticket', value: 'ticket'}];
        expect(formatText('\uFFFCticket', {entities}, emptyEmojiMap)).toBe('<p><span data-entity="1:7" data-entity-type="ticket" data-entity-value="ticket">ticket</span></p>');
    });
});

describe('autolinkAtMentions', () => {
    // testing to make sure @channel, @all & @here are setup properly to get highlighted correctly
    const mentionTestCases = [
        'channel',
        'all',
        'here',
    ];
    function runSuccessfulAtMentionTests(leadingText = '', trailingText = '') {
        mentionTestCases.forEach((testCase) => {
            const mention = `@${testCase}`;
            const text = `${leadingText}${mention}${trailingText}`;
            const tokens = new Map();

            const output = autolinkAtMentions(text, tokens);
            let expected = `${leadingText}$MM_ATMENTION0$${trailingText}`;

            // Deliberately remove all leading underscores since regex replaces underscore by treating it as non word boundary
            while (expected[0] === '_') {
                expected = expected.substring(1);
            }

            expect(output).toBe(expected);
            expect(tokens.get('$MM_ATMENTION0$').value).toBe(`<span data-mention="${testCase}">${mention}</span>`);
        });
    }
    function runUnsuccessfulAtMentionTests(leadingText = '', trailingText = '') {
        mentionTestCases.forEach((testCase) => {
            const mention = `@${testCase}`;
            const text = `${leadingText}${mention}${trailingText}`;
            const tokens = new Map();

            const output = autolinkAtMentions(text, tokens);
            expect(output).toBe(text);
            expect(tokens.get('$MM_ATMENTION0$')).toBeUndefined();
        });
    }
    function runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions(leadingText = '', trailingText = '') {
        mentionTestCases.forEach((testCase) => {
            const mention = `@${testCase}`;
            const text = `${leadingText}${mention}${trailingText}`;
            const tokens = new Map();

            const output = autolinkAtMentions(text, tokens);
            expect(output).toBe(`${leadingText}$MM_ATMENTION0$`);
            expect(tokens.get('$MM_ATMENTION0$').value).toBe(`<span data-mention="${testCase}${trailingText}">${mention}${trailingText}</span>`);
        });
    }

    // cases where highlights should be successful
    test('@channel, @all, @here should highlight properly with no leading or trailing content', () => {
        runSuccessfulAtMentionTests();
    });
    test('@channel, @all, @here should highlight properly with a leading space', () => {
        runSuccessfulAtMentionTests(' ', '');
    });
    test('@channel, @all, @here should highlight properly with a trailing space', () => {
        runSuccessfulAtMentionTests('', ' ');
    });
    test('@channel, @all, @here should highlight properly with a leading period', () => {
        runSuccessfulAtMentionTests('.', '');
    });
    test('@channel, @all, @here should highlight properly with a trailing period', () => {
        runSuccessfulAtMentionTests('', '.');
    });
    test('@channel, @all, @here should highlight properly with multiple leading and trailing periods', () => {
        runSuccessfulAtMentionTests('...', '...');
    });
    test('@channel, @all, @here should highlight properly with a leading dash', () => {
        runSuccessfulAtMentionTests('-', '');
    });
    test('@channel, @all, @here should highlight properly with a trailing dash', () => {
        runSuccessfulAtMentionTests('', '-');
    });
    test('@channel, @all, @here should highlight properly with multiple leading and trailing dashes', () => {
        runSuccessfulAtMentionTests('---', '---');
    });
    test('@channel, @all, @here should highlight properly with a trailing underscore', () => {
        runSuccessfulAtMentionTests('', '____');
    });
    test('@channel, @all, @here should highlight properly with multiple trailing underscores', () => {
        runSuccessfulAtMentionTests('', '____');
    });
    test('@channel, @all, @here should highlight properly within a typical sentance', () => {
        runSuccessfulAtMentionTests('This is a typical sentance, ', ' check out this sentance!');
    });
    test('@channel, @all, @here should highlight with a leading underscore', () => {
        runSuccessfulAtMentionTests('_');
    });

    // cases where highlights should be unsuccessful
    test('@channel, @all, @here should not highlight when the last part of a word', () => {
        runUnsuccessfulAtMentionTests('testing');
    });
    test('@channel, @all, @here should not highlight when in the middle of a word', () => {
        runUnsuccessfulAtMentionTests('test', 'ing');
    });

    // cases where highlights should be unsucessful but a non special mention should be created
    test('@channel, @all, @here should be treated as non special mentions with trailing period followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '.developers');
    });
    test('@channel, @all, @here should be treated as non special mentions with multiple trailing periods followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '...developers');
    });
    test('@channel, @all, @here should be treated as non special mentions with trailing dash followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '-developers');
    });
    test('@channel, @all, @here should be treated as non special mentions with multiple trailing dashes followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '---developers');
    });
    test('@channel, @all, @here should be treated as non special mentions with trailing underscore followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '_developers');
    });
    test('@channel, @all, @here should be treated as non special mentions with multiple trailing underscores followed by a word', () => {
        runUnsuccessfulAtMentionTestsMatchingNonSpecialMentions('Hello ', '___developers');
    });
});

describe('highlightSearchTerms', () => {
    test('hashtags should highlight case-insensitively', () => {
        const text = '$MM_HASHTAG0$';
        const tokens = new Map(
            [['$MM_HASHTAG0$', {
                hashtag: 'Test',
                originalText: '#Test',
                value: '<a class="mention-link" href="#" data-hashtag="#Test">#Test</a>',
            }]],
        );
        const searchPatterns = [
            {
                pattern: /(\W|^)(#test)\b/gi,
                term: '#test',
            },
        ];

        const output = highlightSearchTerms(text, tokens, searchPatterns);
        expect(output).toBe('$MM_SEARCHTERM1$');
        expect(tokens.get('$MM_SEARCHTERM1$')!.value).toBe('<span class="search-highlight" data-testid="search-highlight">$MM_HASHTAG0$</span>');
    });
});

describe('autolink channel mentions', () => {
    test('link a channel mention', () => {
        const mention = '~test-channel';
        const leadingText = 'pre blah blah ';
        const trailingText = ' post blah blah';
        const text = `${leadingText}${mention}${trailingText}`;
        const tokens = new Map();
        const channelNamesMap: ChannelNamesMap = {
            'test-channel': {
                team_name: 'ad-1',
                display_name: 'Test Channel',
            },
        };

        const output = autolinkChannelMentions(text, tokens, channelNamesMap);
        expect(output).toBe(`${leadingText}$MM_CHANNELMENTION0$${trailingText}`);
        expect(tokens.get('$MM_CHANNELMENTION0$').value).toBe('<a class="mention-link" href="/ad-1/channels/test-channel" data-channel-mention-team="ad-1" data-channel-mention="test-channel">~Test Channel</a>');
    });
});

describe('handleUnicodeEmoji', () => {
    const emojiMap = getEmojiMap(store.getState());
    const UNICODE_EMOJI_REGEX = emojiRegex();

    const tests = [
        {
            description: 'should replace supported emojis with an image',
            text: '👍',
            output: '<span data-emoticon="+1">👍</span>',
        },
        {
            description: 'should not replace unsupported emojis with an image',
            text: '😮‍💨', // Note, this test will fail as soon as this emoji gets a corresponding image
            output: '<span class="emoticon emoticon--unicode" data-testid="channel-banner-unicode-emoji">😮‍💨</span>',
        },
        {
            description: 'should correctly match gendered emojis',
            text: '🙅‍♀️🙅‍♂️',
            output: '<span data-emoticon="woman-gesturing-no">🙅‍♀️</span><span data-emoticon="man-gesturing-no">🙅‍♂️</span>',
        },
        {
            description: 'should correctly match flags',
            text: '🏳️🇨🇦🇫🇮',
            output: '<span data-emoticon="waving_white_flag">🏳️</span><span data-emoticon="flag-ca">🇨🇦</span><span data-emoticon="flag-fi">🇫🇮</span>',
        },
        {
            description: 'should correctly match emojis with skin tones',
            text: '👍🏿👍🏻',
            output: '<span data-emoticon="+1_dark_skin_tone">👍🏿</span><span data-emoticon="+1_light_skin_tone">👍🏻</span>',
        },
        {
            description: 'should correctly match more emojis with skin tones',
            text: '✊🏻✊🏿',
            output: '<span data-emoticon="fist_light_skin_tone">✊🏻</span><span data-emoticon="fist_dark_skin_tone">✊🏿</span>',
        },
        {
            description: 'should correctly match combined emojis',
            text: '👨‍👩‍👧‍👦👨‍❤️‍👨',
            output: '<span data-emoticon="man-woman-girl-boy">👨‍👩‍👧‍👦</span><span data-emoticon="man-heart-man">👨‍❤️‍👨</span>',
        },
    ];

    for (const t of tests) {
        test(t.description, () => {
            const output = handleUnicodeEmoji(t.text, emojiMap, UNICODE_EMOJI_REGEX);
            expect(output).toBe(t.output);
        });
    }

    test('without emojiMap, should work as unsupported emoji', () => {
        const output = handleUnicodeEmoji('👍', undefined as unknown as EmojiMap, UNICODE_EMOJI_REGEX);
        expect(output).toBe('<span class="emoticon emoticon--unicode" data-testid="channel-banner-unicode-emoji">👍</span>');
    });
});

describe('linkOnlyMarkdown', () => {
    const options = {markdown: false, renderer: new LinkOnlyRenderer()};
    test('link without a title', () => {
        const text = 'Do you like https://www.mattermost.com?';
        const output = formatText(text, options, emptyEmojiMap);
        expect(output).toBe(
            'Do you like <a class="theme markdown__link" href="https://www.mattermost.com" target="_blank">' +
            'https://www.mattermost.com</a>?');
    });
    test('link with a title', () => {
        const text = 'Do you like [Mattermost](https://www.mattermost.com)?';
        const output = formatText(text, options, emptyEmojiMap);
        expect(output).toBe(
            'Do you like <a class="theme markdown__link" href="https://www.mattermost.com" target="_blank">' +
            'Mattermost</a>?');
    });
    test('link with header signs to skip', () => {
        const text = '#### Do you like [Mattermost](https://www.mattermost.com)?';
        const output = formatText(text, options, emptyEmojiMap);
        expect(output).toBe(
            'Do you like <a class="theme markdown__link" href="https://www.mattermost.com" target="_blank">' +
            'Mattermost</a>?');
    });
});

describe('highlightCurrentMentions', () => {
    const tokens = new Map();
    const mentionKeys = [
        {key: '메터모스트'}, // Korean word
        {key: 'マッターモスト'}, // Japanese word
        {key: 'маттермост'}, // Russian word
        {key: 'Mattermost'}, // Latin word
    ];

    it('should find and match Korean, Japanese, latin and Russian words', () => {
        const text = '메터모스트, notinkeys, マッターモスト, маттермост!, Mattermost, notinkeys';
        const highlightedText = highlightCurrentMentions(text, tokens, mentionKeys);

        const expectedOutput = '$MM_SELFMENTION0$, notinkeys, $MM_SELFMENTION1$, $MM_SELFMENTION2$!, $MM_SELFMENTION3$, notinkeys';

        // note that the string output $MM_SELFMENTION{idx} will be used by doFormatText to add the highlight later in the format process
        expect(highlightedText).toContain(expectedOutput);
    });
});

describe('highlightWithoutNotificationKeywords', () => {
    test('should replace highlight keywords with tokens', () => {
        const text = 'This is a test message with some keywords';
        const tokens = new Map();
        const highlightKeys = [
            {key: 'test message'},
            {key: 'keywords'},
        ];

        const expectedOutput = 'This is a $MM_HIGHLIGHTKEYWORD0$ with some $MM_HIGHLIGHTKEYWORD1$';
        const expectedTokens = new Map([
            ['$MM_HIGHLIGHTKEYWORD0$', {
                value: '<span class="non-notification-highlight">test message</span>',
                originalText: 'test message',
            }],
            ['$MM_HIGHLIGHTKEYWORD1$', {
                value: '<span class="non-notification-highlight">keywords</span>',
                originalText: 'keywords',
            }],
        ]);

        const output = highlightWithoutNotificationKeywords(text, tokens, highlightKeys);

        expect(output).toBe(expectedOutput);
        expect(tokens).toEqual(expectedTokens);
    });

    test('should handle empty highlightKeys array', () => {
        const text = 'This is a test message';
        const tokens = new Map();
        const highlightKeys = [] as Array<{key: string}>;

        const expectedOutput = 'This is a test message';
        const expectedTokens = new Map();

        const output = highlightWithoutNotificationKeywords(text, tokens, highlightKeys);

        expect(output).toBe(expectedOutput);
        expect(tokens).toEqual(expectedTokens);
    });

    test('should handle empty text', () => {
        const text = '';
        const tokens = new Map();
        const highlightKeys = [
            {key: 'test'},
            {key: 'keywords'},
        ];

        const expectedOutput = '';
        const expectedTokens = new Map();

        const output = highlightWithoutNotificationKeywords(text, tokens, highlightKeys);

        expect(output).toBe(expectedOutput);
        expect(tokens).toEqual(expectedTokens);
    });

    test('should handle Chinese, Korean, Russian, and Japanese words', () => {
        const text = 'This is a test message with some keywords: привет, こんにちは, 안녕하세요, 你好';
        const tokens = new Map();
        const highlightKeys = [
            {key: 'こんにちは'}, // Japanese hello
            {key: '안녕하세요'}, // Korean hello
            {key: 'привет'}, // Russian hello
            {key: '你好'}, // Chinese hello
        ];

        const expectedOutput = 'This is a test message with some keywords: $MM_HIGHLIGHTKEYWORD0$, $MM_HIGHLIGHTKEYWORD1$, $MM_HIGHLIGHTKEYWORD2$, $MM_HIGHLIGHTKEYWORD3$';
        const expectedTokens = new Map([
            ['$MM_HIGHLIGHTKEYWORD0$', {
                value: '<span class="non-notification-highlight">привет</span>',
                originalText: 'привет',
            }],
            ['$MM_HIGHLIGHTKEYWORD1$', {
                value: '<span class="non-notification-highlight">こんにちは</span>',
                originalText: 'こんにちは',
            }],
            ['$MM_HIGHLIGHTKEYWORD2$', {
                value: '<span class="non-notification-highlight">안녕하세요</span>',
                originalText: '안녕하세요',
            }],
            ['$MM_HIGHLIGHTKEYWORD3$', {
                value: '<span class="non-notification-highlight">你好</span>',
                originalText: '你好',
            }],
        ]);

        const output = highlightWithoutNotificationKeywords(text, tokens, highlightKeys);

        expect(output).toBe(expectedOutput);
        expect(tokens).toEqual(expectedTokens);
    });
});

describe('parseSearchTerms', () => {
    const tests = [
        {
            description: 'no input',
            input: undefined as unknown as string,
            expected: [],
        },
        {
            description: 'empty input',
            input: '',
            expected: [],
        },
        {
            description: 'simple word',
            input: 'someword',
            expected: ['someword'],
        },
        {
            description: 'simple phrase',
            input: '"some phrase"',
            expected: ['some phrase'],
        },
        {
            description: 'empty phrase',
            input: '""',
            expected: [],
        },
        {
            description: 'phrase before word',
            input: '"some phrase" someword',
            expected: ['some phrase', 'someword'],
        },
        {
            description: 'word before phrase',
            input: 'someword "some phrase"',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'words and phrases',
            input: 'someword "some phrase" otherword "other phrase"',
            expected: ['someword', 'some phrase', 'otherword', 'other phrase'],
        },
        {
            description: 'with search flags after',
            input: 'someword "some phrase" from:someone in:somechannel',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with search flags before',
            input: 'from:someone in: channel someword "some phrase"',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with search flags before and after',
            input: 'from:someone someword "some phrase" in:somechannel',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with date search flags before and after',
            input: 'on:1970-01-01 someword "some phrase" after:1970-01-01 before: 1970-01-01',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with negative search flags after',
            input: 'someword "some phrase" -from:someone -in:somechannel',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with negative search flags before',
            input: '-from:someone -in: channel someword "some phrase"',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with negative search flags before and after',
            input: '-from:someone someword "some phrase" -in:somechannel',
            expected: ['someword', 'some phrase'],
        },
        {
            description: 'with negative date search flags before and after',
            input: '-on:1970-01-01 someword "some phrase" -after:1970-01-01 -before: 1970-01-01',
            expected: ['someword', 'some phrase'],
        },
    ];

    for (const t of tests) {
        test(t.description, () => {
            const output = parseSearchTerms(t.input);
            expect(output).toStrictEqual(t.expected);
        });
    }
});

describe('doFormatText', () => {
    test('too many tokens results in returning the same input string', () => {
        let originalText = '@sysadmin '.repeat(501);
        let result = doFormatText(originalText, {atMentions: true}, emptyEmojiMap);
        expect(result).not.toEqual(originalText);

        originalText = originalText.repeat(2);
        result = doFormatText(originalText, {atMentions: true}, emptyEmojiMap);
        expect(result).toEqual(originalText);
    });
});

describe('replaceTokens', () => {
    describe('properly escape especial replace patterns', () => {
        const ttcc = [
            'foo$&foo',
            'foo$`foo',
            'foo$\'foo',
        ];

        for (const tc of ttcc) {
            test(tc, () => {
                const tokens = new Tokens([['$alias$', {originalText: 'foo', value: tc}]]);

                const result = replaceTokens('$alias$', tokens);
                expect(result).toEqual(tc);
            });
        }
    });
});

describe('isChannelsNameMap', () => {
    it('happy path', () => {
        const prop: ChannelNamesMap = {
            'some id': {
                display_name: 'some name',
                team_name: 'some team name',
            },
            'some other id': 'simple string',
            'without team name': {display_name: 'some other name'},
        };
        expect(isChannelNamesMap(prop)).toBe(true);
    });

    it('common false cases', () => {
        expect(isChannelNamesMap('')).toBe(false);
        expect(isChannelNamesMap(undefined)).toBe(false);
        expect(isChannelNamesMap(true)).toBe(false);
        expect(isChannelNamesMap(1)).toBe(false);
    });

    it('display names are required', () => {
        const prop: DeepPartial<ChannelNamesMap> = {
            'some id': {
                display_name: 'some name',
                team_name: 'some team name',
            },
        };
        expect(isChannelNamesMap(prop)).toBe(true);

        delete (prop['some id'] as any).display_name;
        expect(isChannelNamesMap(prop)).toBe(false);
    });
});
