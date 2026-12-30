// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {ActionResult} from 'mattermost-redux/types/actions';

import type {updateNewMessagesAtInChannel} from 'actions/global_actions';
import {mark} from 'actions/telemetry_actions';
import type {LoadPostsParameters, LoadPostsReturnValue, CanLoadMorePosts} from 'actions/views/channel';

import LoadingScreen from 'components/loading_screen';
import VirtPostList from 'components/post_view/post_list_virtualized/post_list_virtualized';

import {PostRequestTypes, Constants} from 'utils/constants';
import {clearChannelSwitchMarks, Mark, Measure, measureAndReport} from 'utils/performance_telemetry';
import {getOldestPostId, getLatestPostId} from 'utils/post_utils';

const MAX_NUMBER_OF_AUTO_RETRIES = 3;
export const MAX_EXTRA_PAGES_LOADED = 30;

// Post loading page sizes
const USER_SCROLL_POSTS_PER_PAGE = Constants.POST_CHUNK_SIZE / 2; // 30 posts for user scroll
const AUTO_LOAD_POSTS_PER_PAGE = 200; // Maximum server limit for auto-loading

// How long to keep posts hidden while waiting for the total user count before showing them anyway
const TOTAL_USERS_STATS_TIMEOUT = 2000;

// Measures the time between channel or team switch started and the post list component rendering posts.
// Set "fresh" to true when the posts have not been loaded before.
function markAndMeasureChannelSwitchEnd(fresh = false) {
    mark(Mark.PostListLoaded);

    // Send new performance metrics to server
    measureAndReport({
        name: Measure.ChannelSwitch,
        startMark: Mark.ChannelLinkClicked,
        endMark: Mark.PostListLoaded,
        labels: {
            fresh: fresh.toString(),
        },
        canFail: true,
    });
    measureAndReport({
        name: Measure.TeamSwitch,
        startMark: Mark.TeamLinkClicked,
        endMark: Mark.PostListLoaded,
        labels: {
            fresh: fresh.toString(),
        },
        canFail: true,
    });

    clearChannelSwitchMarks();
}

export interface Props {

    /**
     *  Array of formatted post ids in the channel
     *  This will be different from postListIds because of grouping and filtering of posts
     *  This array should be used for making Before and After API calls
     */
    formattedPostIds?: string[];

    /**
     *  Array of post ids in the channel, ordered from newest to oldest
     */
    postListIds?: string[];

    /**
     * The channel the posts are in
     */
    channelId: string;

    /*
     * To get posts for perma view
     */
    focusedPostId?: string;

    /*
     * Used for determining if we are not at the recent most chunk in channel
     */
    atLatestPost: boolean;

    /*
     * Used for determining if we are at the channels oldest post
     */
    atOldestPost?: boolean;

    /*
     * Used for loading posts using unread API
     */
    isFirstLoad: boolean;

    /*
     * Used for syncing posts and is also passed down to virt list for newMessages indicator
     */
    latestPostTimeStamp?: number;

    /*
     * Used for passing down to virt list so it can change the chunk of posts selected
     */
    changeUnreadChunkTimeStamp: (lastViewedAt: number) => void;

    /*
     * Used for skipping the call on load
     */
    isPrefetchingInProcess: boolean;

    isMobileView: boolean;

    lastViewedAt: number;

    toggleShouldStartFromBottomWhenUnread: () => void;
    shouldStartFromBottomWhenUnread: boolean;
    hasInaccessiblePosts: boolean;

    isChannelAutotranslated: boolean;

    isTotalUsersCountUnknown?: boolean;

    /*
     * Whether the channel intro will be shown before the total user count it depends on is known
     */
    needsTotalUsersStats?: boolean;

    actions: {

        /*
         * Used for getting permalink view posts
         */
        loadPostsAround: (channelId: string, focusedPostId: string) => Promise<ActionResult>;

        /*
         * Used for geting unreads posts
         */
        loadUnreads: (channelId: string) => Promise<ActionResult>;

        /*
         * Used for getting posts using BEFORE_ID and AFTER_ID
         */
        loadPosts: (parameters: LoadPostsParameters) => Promise<LoadPostsReturnValue>;

        /*
         * Used to loading posts since a timestamp to sync the posts
         */
        syncPostsInChannel: (channelId: string, since: number, prefetch: boolean) => Promise<ActionResult>;

        /*
         * Used to loading posts if it not first visit, permalink or there exists any postListIds
         * This happens when previous channel visit has a chunk which is not the latest set of posts
         */
        loadLatestPosts: (channelId: string) => Promise<ActionResult>;

        markChannelAsRead: (channelId: string) => void;
        updateNewMessagesAtInChannel: typeof updateNewMessagesAtInChannel;
        getTotalUsersStats: () => Promise<ActionResult>;
    };
}

interface State {
    loadingNewerPosts: boolean;
    loadingOlderPosts: boolean;
    autoRetryEnable: boolean;
    channelId: string;
    postListShown: boolean;
    stoppedWaitingForTotalUsersStats: boolean;
}

// The channel intro changes height once the total user count loads, so hold the loading screen until then
// to avoid shifting the post list. This only applies before the list is first shown for a channel.
function isWaitingForTotalUsersStats(needsTotalUsersStats: boolean | undefined, state: State) {
    return Boolean(needsTotalUsersStats) && !state.postListShown && !state.stoppedWaitingForTotalUsersStats;
}

export default class PostList extends React.PureComponent<Props, State> {
    private autoRetriesCount: number;
    private actionsForPostList: {
        loadOlderPosts: () => Promise<void>;
        loadNewerPosts: () => Promise<void>;
        canLoadMorePosts: (type: CanLoadMorePosts) => Promise<void>;
        changeUnreadChunkTimeStamp: (lastViewedAt: number) => void;
        updateNewMessagesAtInChannel: typeof updateNewMessagesAtInChannel;
        toggleShouldStartFromBottomWhenUnread: () => void;
    };
    private mounted: boolean | undefined;
    private totalUsersStatsTimeout: NodeJS.Timeout | undefined;

    // public for testing purposes only
    public extraPagesLoaded: number;

    constructor(props: Props) {
        super(props);
        this.state = {
            loadingNewerPosts: false,
            loadingOlderPosts: false,
            autoRetryEnable: true,
            channelId: props.channelId,
            postListShown: false,
            stoppedWaitingForTotalUsersStats: false,
        };

        this.extraPagesLoaded = 0;

        this.autoRetriesCount = 0;
        this.actionsForPostList = {
            loadOlderPosts: this.getPostsBefore,
            loadNewerPosts: this.getPostsAfter,
            canLoadMorePosts: this.canLoadMorePosts,
            changeUnreadChunkTimeStamp: props.changeUnreadChunkTimeStamp,
            toggleShouldStartFromBottomWhenUnread: props.toggleShouldStartFromBottomWhenUnread,
            updateNewMessagesAtInChannel: this.props.actions.updateNewMessagesAtInChannel,
        };
    }

    static getDerivedStateFromProps(props: Props, state: State): Partial<State> {
        const postListShown = (props.channelId === state.channelId && state.postListShown) ||
            (Boolean(props.postListIds) && !isWaitingForTotalUsersStats(props.needsTotalUsersStats, {...state, postListShown: false}));

        return {channelId: props.channelId, postListShown};
    }

    componentDidMount() {
        this.mounted = true;
        if (this.props.channelId) {
            this.postsOnLoad(this.props.channelId);
            if (this.props.postListIds) {
                markAndMeasureChannelSwitchEnd();
            }
        }

        // Fetched alongside the posts since the intro may need it as soon as they arrive
        if (this.props.isTotalUsersCountUnknown) {
            this.loadTotalUsersStats();
        }
    }

    componentDidUpdate(prevProps: Props) {
        if (this.props.channelId !== prevProps.channelId || this.props.focusedPostId !== prevProps.focusedPostId) {
            this.postsOnLoad(this.props.channelId);
        } else if (this.props.focusedPostId && this.props.isFirstLoad && !prevProps.isFirstLoad) {
            // The channel's posts were dropped from under a permalink view, as a policy change
            // does. Whoever dropped them reloads at most the unread range, which need not hold the
            // focused post, and without that range the list stays on its loading screen.
            this.postsOnLoad(this.props.channelId);
        }

        if (this.props.postListIds != null && prevProps.postListIds == null) {
            markAndMeasureChannelSwitchEnd(true);
        }
    }

    componentWillUnmount() {
        this.mounted = false;
        clearTimeout(this.totalUsersStatsTimeout);
    }

    loadTotalUsersStats = async () => {
        this.totalUsersStatsTimeout = setTimeout(this.stopWaitingForTotalUsersStats, TOTAL_USERS_STATS_TIMEOUT);

        const {error} = await this.props.actions.getTotalUsersStats();

        clearTimeout(this.totalUsersStatsTimeout);

        if (error) {
            this.stopWaitingForTotalUsersStats();
        }
    };

    stopWaitingForTotalUsersStats = () => {
        if (this.mounted) {
            this.setState({stoppedWaitingForTotalUsersStats: true});
        }
    };

    postsOnLoad = async (channelId: string) => {
        const {focusedPostId, isFirstLoad, latestPostTimeStamp, isPrefetchingInProcess, actions} = this.props;
        if (focusedPostId) {
            await actions.loadPostsAround(channelId, focusedPostId);
        } else if (isFirstLoad) {
            if (!isPrefetchingInProcess) {
                await actions.loadUnreads(channelId);
            }
        } else if (latestPostTimeStamp) {
            await actions.syncPostsInChannel(channelId, latestPostTimeStamp, false);
        } else {
            await actions.loadLatestPosts(channelId);
        }

        if (!focusedPostId) {
            // Posts are marked as read from here to not cause a race when loading posts
            // marking channel as read and viewed after calling for posts in channel
            this.props.actions.markChannelAsRead(channelId);
        }

        if (this.mounted) {
            this.setState({
                loadingOlderPosts: false,
                loadingNewerPosts: false,
            });
        }
    };

    callLoadPosts = async (channelId: string, postId: string, type: CanLoadMorePosts, perPage: number) => {
        const {error} = await this.props.actions.loadPosts({
            channelId,
            postId,
            type,
            perPage,
        });

        if (type === PostRequestTypes.BEFORE_ID) {
            this.setState({loadingOlderPosts: false});
        } else {
            this.setState({loadingNewerPosts: false});
        }

        if (error) {
            if (this.autoRetriesCount < MAX_NUMBER_OF_AUTO_RETRIES) {
                this.autoRetriesCount++;
                await this.callLoadPosts(channelId, postId, type, perPage);
            } else if (this.mounted) {
                this.setState({autoRetryEnable: false});
            }
        } else {
            if (this.mounted) {
                this.setState({autoRetryEnable: true});
            }

            if (!this.state.autoRetryEnable) {
                this.autoRetriesCount = 0;
            }
        }

        return {error};
    };

    getOldestVisiblePostId = () => {
        return getOldestPostId(this.props.postListIds || []);
    };

    getLatestVisiblePostId = () => {
        return getLatestPostId(this.props.postListIds || []);
    };

    canLoadMorePosts = async (type: CanLoadMorePosts = PostRequestTypes.BEFORE_ID) => {
        if (this.props.hasInaccessiblePosts) {
            return;
        }

        if (!this.props.postListIds) {
            return;
        }

        if (this.state.loadingOlderPosts || this.state.loadingNewerPosts) {
            return;
        }

        if (this.extraPagesLoaded > MAX_EXTRA_PAGES_LOADED) {
            // Prevent this from loading a lot of pages in a channel with only hidden messages
            // Enable load more messages manual link
            if (this.state.autoRetryEnable) {
                this.setState({autoRetryEnable: false});
            }
            return;
        }

        if (!this.props.atOldestPost && type === PostRequestTypes.BEFORE_ID) {
            await this.getPostsBeforeAutoLoad();
        } else if (!this.props.atLatestPost) {
            // if all olderPosts are loaded load new ones
            await this.getPostsAfter();
        }

        this.extraPagesLoaded += 1;
    };

    getPostsBefore = async () => {
        if (this.state.loadingOlderPosts) {
            return;
        }

        // Reset counter after "Load more" button click
        if (!this.state.autoRetryEnable) {
            this.extraPagesLoaded = 0;
        }

        const oldestPostId = this.getOldestVisiblePostId();
        this.setState({loadingOlderPosts: true});
        await this.callLoadPosts(this.props.channelId, oldestPostId, PostRequestTypes.BEFORE_ID, USER_SCROLL_POSTS_PER_PAGE);
    };

    getPostsAfter = async () => {
        if (this.state.loadingNewerPosts) {
            return;
        }

        // Reset counter after "Load more" button click
        if (!this.state.autoRetryEnable) {
            this.extraPagesLoaded = 0;
        }

        const latestPostId = this.getLatestVisiblePostId();
        this.setState({loadingNewerPosts: true});
        await this.callLoadPosts(this.props.channelId, latestPostId, PostRequestTypes.AFTER_ID, USER_SCROLL_POSTS_PER_PAGE);
    };

    getPostsBeforeAutoLoad = async () => {
        if (this.state.loadingOlderPosts) {
            return;
        }

        const oldestPostId = this.getOldestVisiblePostId();
        this.setState({loadingOlderPosts: true});
        await this.callLoadPosts(this.props.channelId, oldestPostId, PostRequestTypes.BEFORE_ID, AUTO_LOAD_POSTS_PER_PAGE);
    };

    render() {
        if (!this.props.postListIds || isWaitingForTotalUsersStats(this.props.needsTotalUsersStats, this.state)) {
            return (
                <LoadingScreen centered={true}/>
            );
        }

        return (
            <div className='post-list-holder-by-time'>
                <div className='post-list__table'>
                    <div
                        id='virtualizedPostListContent'
                        className='post-list__content'
                    >
                        <VirtPostList
                            loadingNewerPosts={this.state.loadingNewerPosts}
                            loadingOlderPosts={this.state.loadingOlderPosts}
                            atOldestPost={this.props.atOldestPost}
                            atLatestPost={this.props.atLatestPost}
                            focusedPostId={this.props.focusedPostId}
                            channelId={this.props.channelId}
                            autoRetryEnable={this.state.autoRetryEnable}
                            shouldStartFromBottomWhenUnread={this.props.shouldStartFromBottomWhenUnread}
                            actions={this.actionsForPostList}
                            postListIds={this.props.formattedPostIds}
                            latestPostTimeStamp={this.props.latestPostTimeStamp}
                            isMobileView={this.props.isMobileView}
                            lastViewedAt={this.props.lastViewedAt}
                            isChannelAutotranslated={this.props.isChannelAutotranslated}
                        />
                    </div>
                </div>
            </div>
        );
    }
}
