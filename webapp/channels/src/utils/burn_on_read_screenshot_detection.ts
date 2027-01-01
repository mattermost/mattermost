// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * Singleton that provides screenshot deterrence for revealed Burn-on-Read messages.
 *
 * - Blurs BoR content while Cmd+Shift (Mac) or Win+Shift (Windows) is held. The OS swallows
 *   the third key of its screenshot shortcuts, so the content is already blurred when the
 *   capture happens. A third key that reaches the page means an app or browser shortcut,
 *   so the blur is removed straight away; otherwise it stays until the next pointer event.
 * - Fires a callback on the PrintScreen key (Windows/Linux), the only unambiguous signal.
 * - Blurs BoR content when the window loses focus or the tab is hidden.
 *
 * Uses ref-counting so listeners attach on the first registration
 * and detach when all consumers unregister.
 */

type ScreenshotDetectedCallback = () => void;
type TimeoutHandle = ReturnType<typeof setTimeout>;

const CALLBACK_THROTTLE_MS = 2000;
const BLUR_SETTLE_DELAY_MS = 100;

export const WINDOW_BLUR_CLASS = 'bor-window-blurred';
export const SHORTCUT_BLUR_CLASS = 'bor-shortcut-blurred';

function detectPlatform(): {isMac: boolean; isWindows: boolean; isLinux: boolean} {
    const userAgentData = (navigator as Navigator & {userAgentData?: {platform?: string}}).userAgentData;
    if (userAgentData?.platform) {
        const platform = userAgentData.platform.toUpperCase();
        return {
            isMac: platform.includes('MAC'),
            isWindows: platform.includes('WIN'),
            isLinux: platform.includes('LINUX'),
        };
    }

    const ua = navigator.userAgent.toUpperCase();
    return {
        isMac: ua.includes('MAC'),
        isWindows: ua.includes('WIN'),
        isLinux: ua.includes('LINUX'),
    };
}

function isModifierKey(key: string): boolean {
    return key === 'Meta' || key === 'Shift' || key === 'Control' || key === 'Alt';
}

function isPrintScreen(e: KeyboardEvent): boolean {
    return e.key === 'PrintScreen' || e.code === 'PrintScreen';
}

class ScreenshotDetectionManager {
    private listenerCount = 0;
    private isListenerRegistered = false;
    private callback: ScreenshotDetectedCallback | null = null;

    private keydownHandler: ((e: KeyboardEvent) => void) | null = null;
    private keyupHandler: ((e: KeyboardEvent) => void) | null = null;
    private pointerHandler: ((e: PointerEvent) => void) | null = null;
    private blurHandler: (() => void) | null = null;
    private focusHandler: (() => void) | null = null;
    private visibilityChangeHandler: (() => void) | null = null;

    private isShortcutBlurred = false;
    private lastCallbackTime = 0;
    private blurSettleTimeout: TimeoutHandle | null = null;

    public register(callback: ScreenshotDetectedCallback): void {
        this.listenerCount++;

        // Single callback by design — ref-counting controls listener lifecycle only.
        this.callback = callback;

        if (!this.isListenerRegistered) {
            this.attachListeners();
        }
    }

    public unregister(): void {
        this.listenerCount = Math.max(0, this.listenerCount - 1);

        if (this.listenerCount === 0) {
            this.detachListeners();
        }
    }

    public getRegistrationCount(): number {
        return this.listenerCount;
    }

    private attachListeners(): void {
        if (this.isListenerRegistered) {
            return;
        }

        const {isMac, isWindows, isLinux} = detectPlatform();
        const watchesModifiers = isMac || isWindows;
        const watchesPrintScreen = isWindows || isLinux;

        this.keydownHandler = (e: KeyboardEvent) => {
            this.handleKeyDown(e, watchesModifiers, watchesPrintScreen);
        };

        // Windows usually delivers only keyup for PrintScreen.
        this.keyupHandler = (e: KeyboardEvent) => {
            if (watchesPrintScreen && isPrintScreen(e)) {
                this.triggerCallbackThrottled();
            }
        };

        this.pointerHandler = (e: PointerEvent) => {
            if (!(e.metaKey && e.shiftKey)) {
                this.clearShortcutBlur();
            }
        };

        this.blurHandler = () => {
            this.handleWindowBlur();
        };

        this.focusHandler = () => {
            document.body.classList.remove(WINDOW_BLUR_CLASS);
        };

        this.visibilityChangeHandler = () => {
            this.handleVisibilityChange();
        };

        // Capture phase to intercept before other handlers
        window.addEventListener('keydown', this.keydownHandler, true);
        window.addEventListener('keyup', this.keyupHandler, true);
        window.addEventListener('pointermove', this.pointerHandler, true);
        window.addEventListener('pointerdown', this.pointerHandler, true);
        window.addEventListener('blur', this.blurHandler, true);
        window.addEventListener('focus', this.focusHandler, true);
        document.addEventListener('visibilitychange', this.visibilityChangeHandler, true);

        this.isListenerRegistered = true;
    }

    private detachListeners(): void {
        if (this.keydownHandler) {
            window.removeEventListener('keydown', this.keydownHandler, true);
            this.keydownHandler = null;
        }
        if (this.keyupHandler) {
            window.removeEventListener('keyup', this.keyupHandler, true);
            this.keyupHandler = null;
        }
        if (this.pointerHandler) {
            window.removeEventListener('pointermove', this.pointerHandler, true);
            window.removeEventListener('pointerdown', this.pointerHandler, true);
            this.pointerHandler = null;
        }
        if (this.blurHandler) {
            window.removeEventListener('blur', this.blurHandler, true);
            this.blurHandler = null;
        }
        if (this.focusHandler) {
            window.removeEventListener('focus', this.focusHandler, true);
            this.focusHandler = null;
        }
        if (this.visibilityChangeHandler) {
            document.removeEventListener('visibilitychange', this.visibilityChangeHandler, true);
            this.visibilityChangeHandler = null;
        }

        document.body.classList.remove(WINDOW_BLUR_CLASS);
        this.clearShortcutBlur();
        this.clearBlurSettleTimeout();
        this.resetState();
    }

    private handleKeyDown(e: KeyboardEvent, watchesModifiers: boolean, watchesPrintScreen: boolean): void {
        if (watchesPrintScreen && isPrintScreen(e)) {
            this.triggerCallbackThrottled();
            return;
        }

        if (isModifierKey(e.key)) {
            if (watchesModifiers && e.metaKey && e.shiftKey) {
                this.applyShortcutBlur();
            }
            return;
        }

        this.clearShortcutBlur();
    }

    private applyShortcutBlur(): void {
        if (!this.isShortcutBlurred) {
            this.isShortcutBlurred = true;
            document.body.classList.add(SHORTCUT_BLUR_CLASS);
        }
    }

    private clearShortcutBlur(): void {
        if (this.isShortcutBlurred) {
            this.isShortcutBlurred = false;
            document.body.classList.remove(SHORTCUT_BLUR_CLASS);
        }
    }

    // Delay lets focus settle to avoid false positives from in-page clicks.
    private handleWindowBlur(): void {
        this.clearBlurSettleTimeout();
        this.blurSettleTimeout = setTimeout(() => {
            this.blurSettleTimeout = null;
            if (!document.hasFocus()) {
                document.body.classList.add(WINDOW_BLUR_CLASS);
            }
        }, BLUR_SETTLE_DELAY_MS);
    }

    private handleVisibilityChange(): void {
        if (document.hidden) {
            document.body.classList.add(WINDOW_BLUR_CLASS);
        } else if (document.hasFocus()) {
            document.body.classList.remove(WINDOW_BLUR_CLASS);
        }
    }

    private triggerCallbackThrottled(): void {
        const now = Date.now();
        if (now - this.lastCallbackTime > CALLBACK_THROTTLE_MS) {
            this.lastCallbackTime = now;
            this.callback?.();
        }
    }

    private clearBlurSettleTimeout(): void {
        if (this.blurSettleTimeout) {
            clearTimeout(this.blurSettleTimeout);
            this.blurSettleTimeout = null;
        }
    }

    private resetState(): void {
        this.isListenerRegistered = false;
        this.callback = null;
        this.isShortcutBlurred = false;
        this.lastCallbackTime = 0;
    }
}

export const screenshotDetectionManager = new ScreenshotDetectionManager();
