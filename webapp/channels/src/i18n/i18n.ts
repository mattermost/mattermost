// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @typedef {} Language
 */

import {getConfig} from 'mattermost-redux/selectors/entities/general';

import type {GlobalState} from 'types/store';

import {langFiles} from './imports';

export interface Language {
    value: string;
    name: string;
    order: number;
    url: string;
}

// should match the values in server/public/shared/i18n/i18n.go
export const languages = {
    de: {
        value: 'de',
        name: 'Deutsch',
        order: 0,
        url: langFiles.de,
    },
    en: {
        value: 'en',
        name: 'English (US)',
        order: 1,
        url: '',
    },
    'en-AU': {
        value: 'en-AU',
        name: 'English (Australia)',
        order: 2,
        url: langFiles['en-AU'],
    },
    es: {
        value: 'es',
        name: 'Español (Alpha)',
        order: 3,
        url: langFiles.es,
    },
    fr: {
        value: 'fr',
        name: 'Français (Alpha)',
        order: 4,
        url: langFiles.fr,
    },
    it: {
        value: 'it',
        name: 'Italiano (Alpha)',
        order: 5,
        url: langFiles.it,
    },
    hu: {
        value: 'hu',
        name: 'Magyar (Alpha)',
        order: 6,
        url: langFiles.hu,
    },
    nl: {
        value: 'nl',
        name: 'Nederlands',
        order: 7,
        url: langFiles.nl,
    },
    pl: {
        value: 'pl',
        name: 'Polski',
        order: 8,
        url: langFiles.pl,
    },
    'pt-BR': {
        value: 'pt-BR',
        name: 'Português (Brasil) (Alpha)',
        order: 9,
        url: langFiles['pt-BR'],
    },
    ro: {
        value: 'ro',
        name: 'Română (Alpha)',
        order: 10,
        url: langFiles.ro,
    },
    sv: {
        value: 'sv',
        name: 'Svenska',
        order: 11,
        url: langFiles.sv,
    },
    vi: {
        value: 'vi',
        name: 'Tiếng Việt (Beta)',
        order: 12,
        url: langFiles.vi,
    },
    tr: {
        value: 'tr',
        name: 'Türkçe',
        order: 13,
        url: langFiles.tr,
    },
    bg: {
        value: 'bg',
        name: 'Български (Alpha)',
        order: 14,
        url: langFiles.bg,
    },
    ru: {
        value: 'ru',
        name: 'Pусский',
        order: 15,
        url: langFiles.ru,
    },
    uk: {
        value: 'uk',
        name: 'Yкраїнська',
        order: 16,
        url: langFiles.uk,
    },
    fa: {
        value: 'fa',
        name: 'فارسی (Alpha)',
        order: 17,
        url: langFiles.fa,
    },
    ko: {
        value: 'ko',
        name: '한국어',
        order: 18,
        url: langFiles.ko,
    },
    'zh-CN': {
        value: 'zh-CN',
        name: '中文 (简体) (Beta)',
        order: 19,
        url: langFiles['zh-CN'],
    },
    'zh-TW': {
        value: 'zh-TW',
        name: '中文 (繁體) (Beta)',
        order: 20,
        url: langFiles['zh-TW'],
    },
    ja: {
        value: 'ja',
        name: '日本語',
        order: 21,
        url: langFiles.ja,
    },
    da: {
        value: 'da',
        name: 'Dansk',
        order: 22,
        url: langFiles.da,
    },
    cs: {
        value: 'cs',
        name: 'Čeština (Experimental)',
        order: 23,
        url: langFiles.cs,
    },
    hr: {
        value: 'hr',
        name: 'Hrvatski (Experimental)',
        order: 24,
        url: langFiles.hr,
    },
    lt: {
        value: 'lt',
        name: 'Lietuvių (Experimental)',
        order: 25,
        url: langFiles.lt,
    },
    'nb-NO': {
        value: 'nb-NO',
        name: 'Norsk bokmål (Experimental)',
        order: 26,
        url: langFiles['nb-NO'],
    },
    pt: {
        value: 'pt',
        name: 'Português (Portugal) (Experimental)',
        order: 27,
        url: langFiles.pt,
    },
    fi: {
        value: 'fi',
        name: 'Suomi (Experimental)',
        order: 28,
        url: langFiles.fi,
    },
};

// CLDR's `pt` is Brazilian Portuguese, so European Portuguese needs `pt-PT`
// for its plural rules and date and number formats.
const intlLocales: Record<string, string> = {
    pt: 'pt-PT',
};

// The tag that selects a language's locale data in react-intl and Intl.
export function toIntlLocale(locale: string): string {
    return intlLocales[locale] ?? locale;
}

export function getAllLanguages(): Record<string, Language> {
    return languages;
}

export function getLanguages(state: GlobalState) {
    const config = getConfig(state);
    if (!config.AvailableLocales) {
        return getAllLanguages();
    }
    return config.AvailableLocales.split(',').reduce<Record<string, Language>>((result, l) => {
        if (Object.hasOwn(languages, l)) {
            result[l] = languages[l as keyof typeof languages];
        }
        return result;
    }, {});
}

export function getLanguageInfo(locale: string) {
    return languages[locale as keyof typeof languages];
}

export function isLanguageAvailable(state: GlobalState, locale: string) {
    return Boolean(getLanguages(state)[locale]);
}
