// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type Recap = {
    id: string;
    user_id: string;
    title: string;
    create_at: number;
    update_at: number;
    delete_at: number;
    read_at: number;
    viewed_at: number;
    total_message_count: number;
    status: RecapStatus;
    bot_id: string;
    channels?: RecapChannel[];
};

export type RecapChannel = {
    id: string;
    recap_id: string;
    channel_id: string;
    channel_name: string;
    highlights: string[];
    action_items: string[];
    source_post_ids: string[];
    create_at: number;
};

export type CreateRecapRequest = {
    title: string;
    channel_ids: string[];
    agent_id: string;
};

export enum RecapStatus {
    PENDING = 'pending',
    PROCESSING = 'processing',
    COMPLETED = 'completed',
    FAILED = 'failed',
}

// Day-of-week bitmask constants (matching Go model)
export const DaysOfWeek = {
    Sunday: 1 << 0, // 1
    Monday: 1 << 1, // 2
    Tuesday: 1 << 2, // 4
    Wednesday: 1 << 3, // 8
    Thursday: 1 << 4, // 16
    Friday: 1 << 5, // 32
    Saturday: 1 << 6, // 64
} as const;

export const Weekdays = DaysOfWeek.Monday | DaysOfWeek.Tuesday | DaysOfWeek.Wednesday | DaysOfWeek.Thursday | DaysOfWeek.Friday; // 62
export const Weekend = DaysOfWeek.Saturday | DaysOfWeek.Sunday; // 65
export const EveryDay = Weekdays | Weekend; // 127

// Values must match the server constants in model.ScheduledRecap (server/public/model/scheduled_recap.go).
export const ScheduledRecapTimePeriods = {
    Last24h: 'last_24h',
    LastWeek: 'last_week',
    SinceLastRead: 'since_last_read',
} as const;

export type ScheduledRecapTimePeriod = (typeof ScheduledRecapTimePeriods)[keyof typeof ScheduledRecapTimePeriods];

export const ScheduledRecapChannelModes = {
    Specific: 'specific',
    AllUnreads: 'all_unreads',
} as const;

export type ScheduledRecapChannelMode = (typeof ScheduledRecapChannelModes)[keyof typeof ScheduledRecapChannelModes];

export type ScheduledRecap = {
    id: string;
    user_id: string;
    title: string;

    // Schedule configuration
    days_of_week: number; // Bitmask: Sun=1, Mon=2, Tue=4, Wed=8, Thu=16, Fri=32, Sat=64
    time_of_day: string; // HH:MM format
    timezone: string; // IANA timezone
    time_period: ScheduledRecapTimePeriod;

    // Schedule state
    next_run_at: number; // UTC milliseconds
    last_run_at: number; // UTC milliseconds
    run_count: number;

    // Channel configuration
    channel_mode: ScheduledRecapChannelMode;
    channel_ids?: string[]; // Present when mode = "specific"

    // AI configuration
    custom_instructions?: string;
    agent_id: string;

    // Schedule type and state
    is_recurring: boolean;
    enabled: boolean;

    // Timestamps
    create_at: number;
    update_at: number;
    delete_at: number;
};

export type ScheduledRecapInput = {
    title: string;
    days_of_week: number;
    time_of_day: string;
    timezone: string;
    time_period: ScheduledRecapTimePeriod;
    channel_mode: ScheduledRecapChannelMode;
    channel_ids?: string[];
    custom_instructions?: string;
    agent_id: string;
    is_recurring: boolean;
};

// Recap limit status for UI display
export type RecapLimitStatus = {
    effective_limits: EffectiveRecapLimits;
    daily: DailyUsageStatus;
    cooldown: CooldownStatus;
};

export type EffectiveRecapLimits = {
    max_recaps_per_day: number;
    max_scheduled_recaps: number;
    max_channels_per_recap: number;
    max_posts_per_recap: number;
    max_tokens_per_recap: number;
    max_posts_per_day: number;
    cooldown_minutes: number;
    source: string;
    source_id: string;
};

export type DailyUsageStatus = {
    used: number;
    limit: number;
    reset_at: number; // Unix timestamp ms
};

export type CooldownStatus = {
    is_active: boolean;
    available_at: number; // Unix timestamp ms
    retry_after_seconds: number;
};
