// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {History} from 'history';
import React from 'react';
import type {match} from 'react-router-dom';

import ChannelView from 'components/channel_view/index';

import {getHistory} from 'utils/browser_history';
import Constants from 'utils/constants';

export type Match = match<{
    identifier: string;
    team: string;
    postid?: string;
    subpath?: string;
    path: string;
}>;

export type MatchAndHistory = Pick<Props, 'match' | 'history'>;

type Props = {
    match: Match;
    actions: {
        onChannelByIdentifierEnter: (props: MatchAndHistory) => void;
    };
    history: History;
};

export default class ChannelIdentifierRouter extends React.PureComponent<Props> {
    constructor(props: Props) {
        super(props);

        this.state = {
            prevProps: props,
        };
    }

    private replaceUrlTimeout!: NodeJS.Timeout;

    componentDidUpdate(prevProps: Props) {
        if (this.props.match.params.team !== prevProps.match.params.team ||
            this.props.match.params.identifier !== prevProps.match.params.identifier) {
            clearTimeout(this.replaceUrlTimeout);
            this.props.actions.onChannelByIdentifierEnter(this.props);
            this.replaceUrlIfPermalink();
        }
    }
    componentDidMount() {
        this.props.actions.onChannelByIdentifierEnter(this.props);
        this.replaceUrlIfPermalink();
    }

    componentWillUnmount() {
        clearTimeout(this.replaceUrlTimeout);
    }

    replaceUrlIfPermalink = () => {
        const {postid} = this.props.match.params;
        if (postid) {
            this.replaceUrlTimeout = setTimeout(() => {
                // Plugins such as Agents keep their own id in this segment, and a sub-path may have replaced it.
                if (this.props.match.params.postid !== postid) {
                    return;
                }
                const channelUrl = this.props.match.url.split('/').slice(0, -1).join('/');
                getHistory().replace(channelUrl);
            }, Constants.PERMALINK_FADEOUT);
        }
    };

    render() {
        return <ChannelView/>;
    }
}
