// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import WebSocketClient from './websocket';

// Define some browser globals that aren't defined in node
if (typeof WebSocket === 'undefined') {
    (global as any).WebSocket = {
        CONNECTING: 0, OPEN: 1, CLOSING: 2, CLOSED: 3,
    };
}

// Mock Event class if it's not defined
if (typeof Event === 'undefined') {
    (global as any).Event = class MockEvent {
        type: string;

        constructor(type: string) {
            this.type = type;
        }
    };
}

// Mock CloseEvent class if it's not defined
if (typeof CloseEvent === 'undefined') {
    (global as any).CloseEvent = class MockCloseEvent extends (global as any).Event {
        code: number;
        reason: string;
        wasClean: boolean;

        constructor(type: string, options?: {code?: number; reason?: string; wasClean?: boolean}) {
            super(type);
            this.code = options?.code || 0;
            this.reason = options?.reason || '';
            this.wasClean = options?.wasClean || false;
        }
    };
}

class MockWebSocket {
    readonly binaryType: BinaryType = 'blob';
    readonly bufferedAmount: number = 0;
    readonly extensions: string = '';

    readonly CONNECTING = WebSocket.CONNECTING;
    readonly OPEN = WebSocket.OPEN;
    readonly CLOSING = WebSocket.CLOSING;
    readonly CLOSED = WebSocket.CLOSED;

    public url: string = '';
    readonly protocol: string = '';
    public readyState: WebSocket['readyState'] = WebSocket.CONNECTING;

    public onopen: (() => void) | null = null;
    public onclose: ((evt?: CloseEvent) => void) | null = null;
    public onerror: (() => void) | null = null;
    public onmessage: ((evt: any) => void) | null = null;

    open() {
        this.readyState = WebSocket.OPEN;
        if (this.onopen) {
            this.onopen();
        }
    }

    close() {
        this.readyState = WebSocket.CLOSED;
        if (this.onclose) {
            this.onclose();
        }
    }

    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    send(msg: any) { }
    addEventListener() { }
    removeEventListener() { }
    dispatchEvent(): boolean {
        return false;
    }
}

describe('websocketclient', () => {
    test('initialize should register connection callbacks', () => {
        const mockWebSocket = new MockWebSocket();

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                return mockWebSocket;
            },
        });

        client.initialize('mock.url');

        expect(mockWebSocket.onopen).toBeTruthy();
        expect(mockWebSocket.onclose).toBeTruthy();

        client.close();
    });

    test('should reconnect on websocket close', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const openSpy = jest.spyOn(mockWebSocket, 'open');

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                mockWebSocket.open();
                return mockWebSocket;
            },
            minWebSocketRetryTime: 10,
            reconnectJitterRange: 10,
        });

        client.initialize('mock.url');
        expect(openSpy).toHaveBeenCalledTimes(1);

        mockWebSocket.close();

        jest.advanceTimersByTime(100);

        client.close();
        expect(openSpy).toHaveBeenCalledTimes(2);

        jest.useRealTimers();
    });

    test('should close during reconnection delay', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const openSpy = jest.spyOn(mockWebSocket, 'open');

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 50,
            reconnectJitterRange: 1,
        });

        const initializeSpy = jest.spyOn(client, 'initialize');
        client.initialize('mock.url');
        mockWebSocket.close();

        jest.advanceTimersByTime(10);

        client.close();

        jest.advanceTimersByTime(80);

        client.close();
        expect(initializeSpy).toHaveBeenCalledTimes(1);
        expect(openSpy).toHaveBeenCalledTimes(1);

        jest.useRealTimers();
    });

    test('should not re-open if initialize called during reconnection delay', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const openSpy = jest.spyOn(mockWebSocket, 'open');

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 50,
            reconnectJitterRange: 1,
        });

        const initializeSpy = jest.spyOn(client, 'initialize');
        client.initialize('mock.url');
        mockWebSocket.close();

        jest.advanceTimersByTime(10);

        client.initialize('mock.url');
        expect(initializeSpy).toHaveBeenCalledTimes(2);
        expect(openSpy).toHaveBeenCalledTimes(1);

        jest.advanceTimersByTime(80);

        client.close();
        expect(initializeSpy).toHaveBeenCalledTimes(3);
        expect(openSpy).toHaveBeenCalledTimes(2);

        jest.useRealTimers();
    });

    test('should not register second reconnection timeout if onclose called twice', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const openSpy = jest.spyOn(mockWebSocket, 'open');

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 50,
            reconnectJitterRange: 1,
        });

        const initializeSpy = jest.spyOn(client, 'initialize');
        client.initialize('mock.url');
        mockWebSocket.close();

        jest.advanceTimersByTime(10);

        mockWebSocket.close();

        jest.advanceTimersByTime(80);

        client.close();
        expect(initializeSpy).toHaveBeenCalledTimes(2);
        expect(openSpy).toHaveBeenCalledTimes(2);

        jest.useRealTimers();
    });

    test('should stay connected after ping response', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 1,
            reconnectJitterRange: 1,
            clientPingInterval: 1,
        });

        let numPings = 0;
        let numPongs = 0;
        mockWebSocket.send = (evt) => {
            const msg = JSON.parse(evt);

            if (msg.action !== 'ping') {
                return;
            }
            numPings++;

            const rsp = {
                text: 'pong',
                seq_reply: msg.seq,
            };

            if (mockWebSocket.onmessage) {
                mockWebSocket.onmessage({data: JSON.stringify(rsp)});
                numPongs++;
            }
        };

        const openSpy = jest.spyOn(mockWebSocket, 'open');
        const closeSpy = jest.spyOn(mockWebSocket, 'close');

        client.initialize('mock.url');

        jest.advanceTimersByTime(30);

        client.close();

        expect(openSpy).toHaveBeenCalledTimes(1);
        expect(closeSpy).toHaveBeenCalledTimes(1);
        expect(numPings).toBeGreaterThan(10);
        expect(numPongs).toBeGreaterThan(10);

        jest.useRealTimers();
    });

    test('should reconnect after no ping response', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 1,
            reconnectJitterRange: 1,
            clientPingInterval: 10,
        });

        let numPings = 0;
        let numPongs = 0;
        mockWebSocket.send = (evt) => {
            const msg = JSON.parse(evt);

            if (msg.action !== 'ping') {
                return;
            }
            numPings++;

            // stop responding after three pings
            if (numPings > 3) {
                return;
            }

            const rsp = {
                text: 'pong',
                seq_reply: msg.seq,
            };

            if (mockWebSocket.onmessage) {
                mockWebSocket.onmessage({data: JSON.stringify(rsp)});
                numPongs++;
            }
        };

        mockWebSocket.open = jest.fn(mockWebSocket.open);
        mockWebSocket.close = jest.fn(() => {
            mockWebSocket.readyState = WebSocket.CLOSED;
            if (mockWebSocket.onclose) {
                mockWebSocket.onclose();
            }
            if (jest.mocked(mockWebSocket.close).mock.calls.length === 3) {
                setTimeout(() => {
                    client.close();
                }, 1);
            }
        });

        client.initialize('mock.url');

        jest.advanceTimersByTime(100);

        client.close();

        expect(mockWebSocket.open).toHaveBeenCalledTimes(3);
        expect(mockWebSocket.close).toHaveBeenCalledTimes(3);
        expect(numPings).toBe(6);
        expect(numPongs).toBe(3);

        jest.useRealTimers();
    });

    test('should reset ping interval state when reconnecting during pending ping', () => {
        jest.useFakeTimers();

        const mockWebSocket = new MockWebSocket();
        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                setTimeout(() => {
                    if (mockWebSocket.onopen) {
                        mockWebSocket.open();
                    }
                }, 1);
                return mockWebSocket;
            },
            minWebSocketRetryTime: 1,
            reconnectJitterRange: 1,
            clientPingInterval: 15,
        });

        let numPings = 0;
        let numPongs = 0;
        mockWebSocket.send = (evt) => {
            const msg = JSON.parse(evt);

            if (msg.action !== 'ping') {
                return;
            }
            numPings++;

            // don't respond to second ping
            if (numPings === 2) {
                return;
            }

            const rsp = {
                text: 'pong',
                seq_reply: msg.seq,
            };

            if (mockWebSocket.onmessage) {
                mockWebSocket.onmessage({data: JSON.stringify(rsp)});
                numPongs++;
            }
        };

        const openSpy = jest.spyOn(mockWebSocket, 'open');
        const closeSpy = jest.spyOn(mockWebSocket, 'close');

        client.initialize('mock.url');

        // Let first ping happen
        jest.advanceTimersByTime(10);
        expect(numPings).toBe(1);
        expect(numPongs).toBe(1);

        // Let second ping happen
        jest.advanceTimersByTime(10);
        expect(numPings).toBe(2);
        expect(numPongs).toBe(1);

        // Ensure we've still only connected once, and haven't disconnected, yet
        expect(openSpy).toHaveBeenCalledTimes(1);
        expect(closeSpy).toHaveBeenCalledTimes(0);

        // Close and reopen connection before ping timeout
        mockWebSocket.close();

        // Let new connection run for a while to ensure no immediate reconnect
        jest.advanceTimersByTime(100);
        client.close();

        expect(numPings).toBe(9);
        expect(numPongs).toBe(numPings - 1); // Ensure we only skipped the first response
        expect(openSpy).toHaveBeenCalledTimes(2); // Initial open and one reconnect
        expect(closeSpy).toHaveBeenCalledTimes(2); // Manual close and final close

        jest.useRealTimers();
    });

    describe('online/offline', () => {
        const originalWindow = globalThis.window;

        // Mock window and navigator if they're not defined
        beforeAll(() => {
            if (typeof window === 'undefined') {
                const eventHandlers: {[key: string]: Array<(event: Event) => void>} = {};

                // Create a mock window object with working event handlers
                (globalThis as any).window = {
                    addEventListener: jest.fn((event: string, handler: (event: Event) => void) => {
                        if (!eventHandlers[event]) {
                            eventHandlers[event] = [];
                        }
                        eventHandlers[event].push(handler);
                    }),
                    removeEventListener: jest.fn((event: string, handler: (event: Event) => void) => {
                        if (eventHandlers[event]) {
                            const index = eventHandlers[event].indexOf(handler);
                            if (index !== -1) {
                                eventHandlers[event].splice(index, 1);
                            }
                        }
                    }),
                    dispatchEvent: jest.fn((event: Event) => {
                        const handlers = eventHandlers[event.type] || [];
                        handlers.forEach((handler) => handler(event));
                        return true;
                    }),
                };
            }
        });

        afterAll(() => {
            globalThis.window = originalWindow;
        });

        test('should add network event listener on initialize', () => {
            // Mock window.addEventListener
            const originalAddEventListener = window.addEventListener;
            const originalRemoveEventListener = window.removeEventListener;

            const addEventListenerMock = jest.fn();
            const removeEventListenerMock = jest.fn();

            window.addEventListener = addEventListenerMock;
            window.removeEventListener = removeEventListenerMock;

            // Create client
            const mockWebSocket = new MockWebSocket();
            const client = new WebSocketClient({
                newWebSocketFn: (url: string) => {
                    mockWebSocket.url = url;
                    return mockWebSocket;
                },
            });

            // No listeners should be added on construction
            expect(addEventListenerMock).not.toHaveBeenCalled();

            // Initialize should add listeners
            client.initialize('mock.url');

            // Verify event listeners are added on initialize
            expect(addEventListenerMock).toHaveBeenCalledWith('online', expect.any(Function));

            // Clean up
            client.close();

            // Verify event listeners are removed
            expect(removeEventListenerMock).toHaveBeenCalledWith('online', expect.any(Function));

            // Restore mocks
            window.addEventListener = originalAddEventListener;
            window.removeEventListener = originalRemoveEventListener;
        });

        test('should reconnect when network comes online', () => {
            jest.useFakeTimers();

            var connected = true;
            const mockWebSocket = new MockWebSocket();
            const newWebSocketFn = jest.fn((url: string) => {
                mockWebSocket.url = url;

                // selectively simulate the network being down
                setTimeout(() => {
                    if (!connected && mockWebSocket.onclose) {
                        mockWebSocket.close();
                    }
                }, 1);

                return mockWebSocket;
            });

            // Use a small minWebSocketRetryTime to speed up the test
            const client = new WebSocketClient({
                newWebSocketFn,
                minWebSocketRetryTime: 100,
                maxWebSocketRetryTime: 1000,
            });

            // Initialize the client
            client.initialize('mock.url');
            mockWebSocket.open();
            expect(newWebSocketFn).toHaveBeenCalledTimes(1);

            // Simulate network going offline
            mockWebSocket.close();
            connected = false;

            // Connection should be closed
            expect(mockWebSocket.readyState).toBe(WebSocket.CLOSED);

            // Wait a very long time to max out retry timeout
            jest.advanceTimersByTime(10000);

            // Reset the mock to track the next retry
            // which should be quicker than the max
            newWebSocketFn.mockClear();

            // Simulate network coming back online
            connected = true;
            const onlineEvent = new Event('online');
            window.dispatchEvent(onlineEvent);

            // Should not reconnect immediately (should wait for the timeout)
            expect(newWebSocketFn).not.toHaveBeenCalled();

            // Advance timers to trigger the reconnect
            jest.advanceTimersByTime(110);

            // Should have reconnected after the timeout
            expect(newWebSocketFn).toHaveBeenCalledTimes(1);

            // Clean up
            client.close();

            // Reset timers
            jest.useRealTimers();
        });

        test('should send ping when network goes offline', () => {
            jest.useFakeTimers();

            const mockWebSocket = new MockWebSocket();
            const client = new WebSocketClient({
                newWebSocketFn: (url: string) => {
                    mockWebSocket.url = url;
                    setTimeout(() => {
                        if (mockWebSocket.onopen) {
                            mockWebSocket.open();
                        }
                    }, 1);
                    return mockWebSocket;
                },
                clientPingInterval: 300,
            });

            let numPings = 0;
            mockWebSocket.send = (evt) => {
                const msg = JSON.parse(evt);
                if (msg.action !== 'ping') {
                    return;
                }
                numPings++;
            };

            const openSpy = jest.spyOn(mockWebSocket, 'open');
            const closeSpy = jest.spyOn(mockWebSocket, 'close');

            client.initialize('mock.url');
            jest.advanceTimersByTime(10);

            expect(mockWebSocket.readyState).toBe(WebSocket.OPEN);
            expect(openSpy).toHaveBeenCalledTimes(1);
            expect(closeSpy).toHaveBeenCalledTimes(0);
            expect(numPings).toBe(1);

            // Simulate network going offline
            const offlineEvent = new Event('offline');
            window.dispatchEvent(offlineEvent);
            jest.advanceTimersByTime(10);

            client.close();

            expect(openSpy).toHaveBeenCalledTimes(1);
            expect(closeSpy).toHaveBeenCalledTimes(1);
            expect(numPings).toBe(2);

            jest.useRealTimers();
        });
    });

    test('should be able to use WebSocketClient in a non-browser environment', () => {
        const mockWebSocket = new MockWebSocket();

        const client = new WebSocketClient({
            newWebSocketFn: (url: string) => {
                mockWebSocket.url = url;
                return mockWebSocket;
            },
        });

        expect(window).not.toBeDefined();

        client.initialize('mock.url');

        expect(mockWebSocket.onopen).toBeTruthy();
        expect(mockWebSocket.onclose).toBeTruthy();

        client.close();
    });

    describe('close code 1001 (Going Away)', () => {
        test('should reconnect in 100-500ms with jitter and not count as failure', () => {
            jest.useFakeTimers();
            const randomSpy = jest.spyOn(Math, 'random').mockReturnValue(0.5);

            const mockWebSocket = new MockWebSocket();
            const newWebSocketFn = jest.fn((url: string) => {
                mockWebSocket.url = url;
                return mockWebSocket;
            });

            const closeListener = jest.fn();
            const firstConnectListener = jest.fn();
            const reconnectListener = jest.fn();

            const client = new WebSocketClient({
                newWebSocketFn,
                minWebSocketRetryTime: 3000,
                reconnectJitterRange: 2000,
            });
            client.addCloseListener(closeListener);
            client.addFirstConnectListener(firstConnectListener);
            client.addReconnectListener(reconnectListener);

            client.initialize('mock.url');
            mockWebSocket.open();
            expect(newWebSocketFn).toHaveBeenCalledTimes(1);
            expect(firstConnectListener).toHaveBeenCalledTimes(1);

            // Simulate graceful shutdown close (1001)
            mockWebSocket.readyState = WebSocket.CLOSED;
            mockWebSocket.onclose?.(new CloseEvent('close', {code: 1001, wasClean: true}) as any);

            // Notifies close listeners so the disconnect timestamp is recorded, without counting a failure
            expect(closeListener).toHaveBeenCalledTimes(1);
            expect(closeListener).toHaveBeenCalledWith(0);

            // With Math.random() = 0.5, retryTime = 100 + 0.5 * 400 = 300ms
            jest.advanceTimersByTime(299);
            expect(newWebSocketFn).toHaveBeenCalledTimes(1);

            jest.advanceTimersByTime(1);
            expect(newWebSocketFn).toHaveBeenCalledTimes(2);

            mockWebSocket.open();
            expect(firstConnectListener).toHaveBeenCalledTimes(1);
            expect(reconnectListener).toHaveBeenCalledTimes(1);

            client.close();
            randomSpy.mockRestore();
            jest.useRealTimers();
        });

        test('should count as failure and use normal backoff if fast retry fails', () => {
            jest.useFakeTimers();
            const randomSpy = jest.spyOn(Math, 'random').mockReturnValue(0);

            const mockWebSocket = new MockWebSocket();
            const newWebSocketFn = jest.fn((url: string) => {
                mockWebSocket.url = url;
                return mockWebSocket;
            });

            const closeListener = jest.fn();
            const reconnectListener = jest.fn();

            const client = new WebSocketClient({
                newWebSocketFn,
                minWebSocketRetryTime: 3000,
                reconnectJitterRange: 2000,
            });
            client.addCloseListener(closeListener);
            client.addReconnectListener(reconnectListener);

            client.initialize('mock.url');
            mockWebSocket.open();

            // 1001 close -> fast retry in 100ms
            mockWebSocket.readyState = WebSocket.CLOSED;
            mockWebSocket.onclose?.(new CloseEvent('close', {code: 1001, wasClean: true}) as any);

            jest.advanceTimersByTime(100);
            expect(newWebSocketFn).toHaveBeenCalledTimes(2);

            // Fast retry itself fails with 1006 -> should count as failure #1 and wait 3000ms
            mockWebSocket.readyState = WebSocket.CLOSED;
            mockWebSocket.onclose?.(new CloseEvent('close', {code: 1006, wasClean: false}) as any);
            expect(closeListener).toHaveBeenLastCalledWith(1);

            jest.advanceTimersByTime(2999);
            expect(newWebSocketFn).toHaveBeenCalledTimes(2);

            jest.advanceTimersByTime(1);
            expect(newWebSocketFn).toHaveBeenCalledTimes(3);

            mockWebSocket.open();
            expect(reconnectListener).toHaveBeenCalledTimes(1);

            client.close();
            randomSpy.mockRestore();
            jest.useRealTimers();
        });

        test('should back off normally when a fast retry is closed with 1001 again', () => {
            jest.useFakeTimers();
            const randomSpy = jest.spyOn(Math, 'random').mockReturnValue(0);

            const mockWebSocket = new MockWebSocket();
            const newWebSocketFn = jest.fn((url: string) => {
                mockWebSocket.url = url;
                return mockWebSocket;
            });

            const closeListener = jest.fn();

            const client = new WebSocketClient({
                newWebSocketFn,
                minWebSocketRetryTime: 3000,
                reconnectJitterRange: 2000,
            });
            client.addCloseListener(closeListener);

            // Transport failures surface as 1001 in some native clients, so the server being unreachable
            // must not turn into a tight retry loop.
            client.initialize('mock.url');
            mockWebSocket.readyState = WebSocket.CLOSED;
            mockWebSocket.onclose?.(new CloseEvent('close', {code: 1001, wasClean: false}) as any);

            jest.advanceTimersByTime(100);
            expect(newWebSocketFn).toHaveBeenCalledTimes(2);

            mockWebSocket.readyState = WebSocket.CLOSED;
            mockWebSocket.onclose?.(new CloseEvent('close', {code: 1001, wasClean: false}) as any);
            expect(closeListener).toHaveBeenLastCalledWith(1);

            jest.advanceTimersByTime(2999);
            expect(newWebSocketFn).toHaveBeenCalledTimes(2);

            jest.advanceTimersByTime(1);
            expect(newWebSocketFn).toHaveBeenCalledTimes(3);

            client.close();
            randomSpy.mockRestore();
            jest.useRealTimers();
        });
    });
});
