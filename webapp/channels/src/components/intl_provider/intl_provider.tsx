// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect} from 'react';
import type {ReactNode} from 'react';
import {IntlProvider as BaseIntlProvider, useIntl} from 'react-intl';
import type {IntlConfig} from 'react-intl';

import {Client4} from 'mattermost-redux/client';
import {setLocalizeFunction} from 'mattermost-redux/utils/i18n_utils';

import * as I18n from 'i18n/i18n';
import {setIntl} from 'utils/i18n';
import {localizeMessage} from 'utils/utils';

type Props = {
    children: ReactNode;
    locale: IntlConfig['locale'];
    translations?: IntlConfig['messages'];
    actions: {
        loadTranslations: (locale: string, url: string) => void;
    };
};

/**
 * Captures the intl instance from BaseIntlProvider and stores it
 * so that getIntl() can return the same instance.
 */
function IntlCapture() {
    const intl = useIntl();

    useEffect(() => {
        setIntl(intl);
    }, [intl]);

    return null;
}

export default class IntlProvider extends React.PureComponent<Props> {
    componentDidMount() {
        // Pass localization function back to mattermost-redux
        setLocalizeFunction(localizeMessage);

        this.handleLocaleChange(this.props.locale);
    }

    componentDidUpdate(prevProps: Props) {
        if (prevProps.locale !== this.props.locale) {
            this.handleLocaleChange(this.props.locale);
        }
    }

    handleLocaleChange = (locale: string) => {
        Client4.setAcceptLanguage(locale);
        document.documentElement.lang = I18n.toIntlLocale(locale);

        this.loadTranslationsIfNecessary(locale);
    };

    loadTranslationsIfNecessary = (locale: string) => {
        if (this.props.translations) {
            // Already loaded
            return;
        }
        const localeInfo = I18n.getLanguageInfo(locale);

        if (!localeInfo) {
            return;
        }

        this.props.actions.loadTranslations(locale, localeInfo.url);
    };

    render() {
        if (!this.props.translations) {
            return null;
        }

        const locale = I18n.toIntlLocale(this.props.locale);

        return (
            <BaseIntlProvider
                key={this.props.locale}
                locale={locale}
                defaultLocale={locale}
                messages={this.props.translations}
                textComponent='span'
                wrapRichTextChunksInFragment={false}
            >
                <IntlCapture/>
                {this.props.children}
            </BaseIntlProvider>
        );
    }
}
