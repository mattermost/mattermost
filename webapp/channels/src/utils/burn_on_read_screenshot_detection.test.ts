// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screenshotDetectionManager} from './burn_on_read_screenshot_detection';

describe('ScreenshotDetectionManager', () => {
    let callback: jest.Mock;

    beforeEach(() => {
        jest.useFakeTimers();
        callback = jest.fn();

        // Ensure clean state between tests
        while (screenshotDetectionManager.getRegistrationCount() > 0) {
            screenshotDetectionManager.unregister();
        }
    });

    afterEach(() => {
        while (screenshotDetectionManager.getRegistrationCount() > 0) {
            screenshotDetectionManager.unregister();
        }
        jest.useRealTimers();
    });

    describe('registration lifecycle', () => {
        it('should attach listeners on first registration', () => {
            const addSpy = jest.spyOn(window, 'addEventListener');

            screenshotDetectionManager.register(callback);

            expect(screenshotDetectionManager.getRegistrationCount()).toBe(1);
            expect(addSpy).toHaveBeenCalledWith('keydown', expect.any(Function), true);
            expect(addSpy).toHaveBeenCalledWith('keyup', expect.any(Function), true);
            expect(addSpy).toHaveBeenCalledWith('pointermove', expect.any(Function), true);
            expect(addSpy).toHaveBeenCalledWith('blur', expect.any(Function), true);
            expect(addSpy).toHaveBeenCalledWith('focus', expect.any(Function), true);

            addSpy.mockRestore();
        });

        it('should not attach listeners on subsequent registrations', () => {
            screenshotDetectionManager.register(callback);

            const addSpy = jest.spyOn(window, 'addEventListener');

            screenshotDetectionManager.register(callback);

            expect(screenshotDetectionManager.getRegistrationCount()).toBe(2);
            expect(addSpy).not.toHaveBeenCalled();

            addSpy.mockRestore();
        });

        it('should detach listeners when last consumer unregisters', () => {
            const removeSpy = jest.spyOn(window, 'removeEventListener');

            screenshotDetectionManager.register(callback);
            screenshotDetectionManager.register(callback);

            screenshotDetectionManager.unregister();
            expect(screenshotDetectionManager.getRegistrationCount()).toBe(1);
            expect(removeSpy).not.toHaveBeenCalled();

            screenshotDetectionManager.unregister();
            expect(screenshotDetectionManager.getRegistrationCount()).toBe(0);
            expect(removeSpy).toHaveBeenCalledWith('keydown', expect.any(Function), true);
            expect(removeSpy).toHaveBeenCalledWith('keyup', expect.any(Function), true);
            expect(removeSpy).toHaveBeenCalledWith('pointermove', expect.any(Function), true);

            removeSpy.mockRestore();
        });

        it('should not go below zero registrations', () => {
            screenshotDetectionManager.unregister();
            screenshotDetectionManager.unregister();

            expect(screenshotDetectionManager.getRegistrationCount()).toBe(0);
        });

        it('should re-attach listeners after full unregister and re-register', () => {
            screenshotDetectionManager.register(callback);
            screenshotDetectionManager.unregister();

            const addSpy = jest.spyOn(window, 'addEventListener');

            screenshotDetectionManager.register(callback);

            expect(addSpy).toHaveBeenCalledWith('keydown', expect.any(Function), true);

            addSpy.mockRestore();
        });
    });

    describe('shortcut blur', () => {
        const SHORTCUT_BLUR_CLASS = 'bor-shortcut-blurred';
        const holdCmdShift = () => {
            window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Meta', metaKey: true, bubbles: true}));
            window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Shift', metaKey: true, shiftKey: true, bubbles: true}));
        };

        describe.each([
            ['Mac', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)'],
            ['Windows', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)'],
        ])('on %s', (_, userAgent) => {
            beforeEach(() => {
                jest.spyOn(navigator, 'userAgent', 'get').mockReturnValue(userAgent);
                screenshotDetectionManager.register(callback);
            });

            it('should blur while Cmd/Win+Shift is held, without opening the warning', () => {
                holdCmdShift();

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(true);
                jest.advanceTimersByTime(5000);
                expect(callback).not.toHaveBeenCalled();
            });

            it('should not blur on Cmd/Win or Shift alone', () => {
                window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Meta', metaKey: true, bubbles: true}));
                window.dispatchEvent(new KeyboardEvent('keydown', {key: 'Shift', shiftKey: true, bubbles: true}));

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(false);
            });

            it('should unblur when a third key reaches the page', () => {
                holdCmdShift();
                window.dispatchEvent(new KeyboardEvent('keydown', {key: 'm', metaKey: true, shiftKey: true, bubbles: true}));

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(false);
            });

            it('should stay blurred after the modifiers are released until the next pointer event', () => {
                holdCmdShift();
                window.dispatchEvent(new KeyboardEvent('keyup', {key: 'Shift', metaKey: true, bubbles: true}));
                window.dispatchEvent(new KeyboardEvent('keyup', {key: 'Meta', bubbles: true}));

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(true);

                window.dispatchEvent(new MouseEvent('pointermove', {bubbles: true}));

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(false);
            });

            it('should stay blurred on pointer events while the modifiers are still held', () => {
                holdCmdShift();
                window.dispatchEvent(new MouseEvent('pointermove', {metaKey: true, shiftKey: true, bubbles: true}));

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(true);
            });

            it('should remove the blur on detach', () => {
                holdCmdShift();
                screenshotDetectionManager.unregister();

                expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(false);
            });
        });

        it('should not blur on Linux', () => {
            jest.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (X11; Linux x86_64)');
            screenshotDetectionManager.register(callback);

            holdCmdShift();

            expect(document.body.classList.contains(SHORTCUT_BLUR_CLASS)).toBe(false);
        });
    });

    describe('PrintScreen detection', () => {
        it.each([
            ['Windows', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)', 'keyup'],
            ['Windows', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)', 'keydown'],
            ['Linux', 'Mozilla/5.0 (X11; Linux x86_64)', 'keydown'],
        ])('should warn on %s PrintScreen %s', (_, userAgent, eventType) => {
            jest.spyOn(navigator, 'userAgent', 'get').mockReturnValue(userAgent);
            screenshotDetectionManager.register(callback);

            window.dispatchEvent(new KeyboardEvent(eventType, {key: 'PrintScreen', code: 'PrintScreen', bubbles: true}));

            expect(callback).toHaveBeenCalledTimes(1);
        });

        it('should warn once for the keydown and keyup of one press', () => {
            jest.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (Windows NT 10.0; Win64; x64)');
            screenshotDetectionManager.register(callback);

            window.dispatchEvent(new KeyboardEvent('keydown', {key: 'PrintScreen', code: 'PrintScreen', bubbles: true}));
            window.dispatchEvent(new KeyboardEvent('keyup', {key: 'PrintScreen', code: 'PrintScreen', bubbles: true}));

            expect(callback).toHaveBeenCalledTimes(1);
        });

        it('should warn again after the throttle window', () => {
            jest.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (Windows NT 10.0; Win64; x64)');
            screenshotDetectionManager.register(callback);

            window.dispatchEvent(new KeyboardEvent('keyup', {key: 'PrintScreen', code: 'PrintScreen', bubbles: true}));
            jest.advanceTimersByTime(2100);
            window.dispatchEvent(new KeyboardEvent('keyup', {key: 'PrintScreen', code: 'PrintScreen', bubbles: true}));

            expect(callback).toHaveBeenCalledTimes(2);
        });
    });

    it('should not block right-click anywhere in the app', () => {
        screenshotDetectionManager.register(callback);

        const event = new MouseEvent('contextmenu', {bubbles: true, cancelable: true});
        window.dispatchEvent(event);

        expect(event.defaultPrevented).toBe(false);
    });

    describe('window blur protection', () => {
        it('should add blur class when window loses focus', () => {
            screenshotDetectionManager.register(callback);

            jest.spyOn(document, 'hasFocus').mockReturnValue(false);
            window.dispatchEvent(new Event('blur'));

            jest.advanceTimersByTime(150);

            expect(document.body.classList.contains('bor-window-blurred')).toBe(true);
        });

        it('should remove blur class when window regains focus', () => {
            screenshotDetectionManager.register(callback);

            document.body.classList.add('bor-window-blurred');
            window.dispatchEvent(new Event('focus'));

            expect(document.body.classList.contains('bor-window-blurred')).toBe(false);
        });

        it('should not add blur class if document still has focus', () => {
            screenshotDetectionManager.register(callback);

            jest.spyOn(document, 'hasFocus').mockReturnValue(true);
            window.dispatchEvent(new Event('blur'));

            jest.advanceTimersByTime(150);

            expect(document.body.classList.contains('bor-window-blurred')).toBe(false);
        });

        it('should add blur class on visibility hidden', () => {
            screenshotDetectionManager.register(callback);

            Object.defineProperty(document, 'hidden', {value: true, writable: true});
            document.dispatchEvent(new Event('visibilitychange'));

            expect(document.body.classList.contains('bor-window-blurred')).toBe(true);

            Object.defineProperty(document, 'hidden', {value: false, writable: true});
        });

        it('should clean up blur class on detach', () => {
            screenshotDetectionManager.register(callback);

            document.body.classList.add('bor-window-blurred');

            screenshotDetectionManager.unregister();

            expect(document.body.classList.contains('bor-window-blurred')).toBe(false);
        });
    });
});
