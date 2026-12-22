// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"net"
	"net/rpc"
	"strings"
	"sync"
	"time"

	goplugin "github.com/hashicorp/go-plugin"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const defaultBundleStartTimeout = 15 * time.Second

// LegacyCallFunc transports a single gob-encoded v1 RPC method call across a
// remote boundary (such as plugin-runner <-> Core mTLS Bridge/Gateway).
type LegacyCallFunc func(ctx context.Context, method string, payload []byte) ([]byte, error)

// BundleSupervisorConfig configures an isolated local HashiCorp go-plugin
// supervisor for a single unmodified v1 plugin bundle (used by Mode 2 plugin-runner).
type BundleSupervisorConfig struct {
	BundleInfo   *model.BundleInfo
	API          API
	Driver       AppDriver
	Logger       *mlog.Logger
	Env          []string
	StartTimeout time.Duration
}

// BundleSupervisor wraps Mattermost's HashiCorp go-plugin supervisor for a single
// unmodified v1 plugin process running over a pod-local Unix domain socket.
type BundleSupervisor struct {
	sup         *supervisor
	implemented []string
}

func withCmdEnv(env []string) func(*supervisor, *goplugin.ClientConfig) error {
	return func(_ *supervisor, clientConfig *goplugin.ClientConfig) error {
		if clientConfig.Cmd != nil && env != nil {
			clientConfig.Cmd.Env = env
			clientConfig.SkipHostEnv = true
		}
		return nil
	}
}

func withStartTimeout(timeout time.Duration) func(*supervisor, *goplugin.ClientConfig) error {
	return func(_ *supervisor, clientConfig *goplugin.ClientConfig) error {
		clientConfig.StartTimeout = timeout
		return nil
	}
}

// StartBundleSupervisor spawns an unmodified v1 plugin executable from cfg.BundleInfo
// using Mattermost's standard HashiCorp go-plugin handshake over a local Unix socket.
// Callers must invoke Hooks().OnActivate() to run the child's SetAPI ->
// OnConfigurationChange -> OnActivate sequence, and call Shutdown() to terminate the
// local child cleanly without firing cluster-wide OnDeactivate.
func StartBundleSupervisor(cfg BundleSupervisorConfig) (*BundleSupervisor, error) {
	if cfg.BundleInfo == nil || cfg.BundleInfo.Manifest == nil {
		return nil, errors.New("bundle info with valid manifest is required")
	}
	if cfg.API == nil {
		return nil, errors.New("plugin API implementation is required")
	}
	logger := cfg.Logger
	if logger == nil {
		var err error
		logger, err = mlog.NewLogger()
		if err != nil {
			return nil, fmt.Errorf("create default plugin logger: %w", err)
		}
	}
	timeout := cfg.StartTimeout
	if timeout <= 0 {
		timeout = defaultBundleStartTimeout
	}

	opts := []func(*supervisor, *goplugin.ClientConfig) error{
		WithExecutableFromManifest(cfg.BundleInfo),
		withCmdEnv(cfg.Env),
		withStartTimeout(timeout),
	}

	sup, err := newSupervisor(cfg.BundleInfo, cfg.API, cfg.Driver, logger, nil, opts...)
	if err != nil {
		return nil, err
	}

	impl := make([]string, 0)
	for name, id := range hookNameToId {
		if sup.Implements(id) {
			impl = append(impl, name)
		}
	}

	return &BundleSupervisor{
		sup:         sup,
		implemented: impl,
	}, nil
}

func (b *BundleSupervisor) Hooks() Hooks {
	return b.sup.Hooks()
}

func (b *BundleSupervisor) HooksWithRPCErr() HooksWithRPCErr {
	return b.sup.HooksWithRPCErr()
}

func (b *BundleSupervisor) Implements(hookID int) bool {
	return b.sup.Implements(hookID)
}

func (b *BundleSupervisor) ImplementedHooks() []string {
	out := make([]string, len(b.implemented))
	copy(out, b.implemented)
	return out
}

func (b *BundleSupervisor) Ping() error {
	return b.sup.Ping()
}

func (b *BundleSupervisor) PerformHealthCheck() error {
	return b.sup.PerformHealthCheck()
}

// Shutdown terminates the local v1 child process cleanly without invoking OnDeactivate.
func (b *BundleSupervisor) Shutdown() {
	b.sup.Shutdown()
}

// HookName returns the name of the hook with the given ID, or "" if there is none.
func HookName(hookID int) string {
	for name, id := range hookNameToId {
		if id == hookID {
			return name
		}
	}
	return ""
}

type bridgeRPCResult struct {
	seq     uint64
	method  string
	payload []byte
	err     error
}

type bridgeClientCodec struct {
	call        LegacyCallFunc
	ctx         context.Context
	cancel      context.CancelFunc
	results     chan bridgeRPCResult
	closed      chan struct{}
	closeOnce   sync.Once
	mu          sync.Mutex
	isClosed    bool
	wg          sync.WaitGroup
	pendingBody []byte
}

func newBridgeClientCodec(call LegacyCallFunc) *bridgeClientCodec {
	ctx, cancel := context.WithCancel(context.Background())
	return &bridgeClientCodec{
		call:    call,
		ctx:     ctx,
		cancel:  cancel,
		results: make(chan bridgeRPCResult, 64),
		closed:  make(chan struct{}),
	}
}

func (c *bridgeClientCodec) WriteRequest(req *rpc.Request, body any) error {
	var payload []byte
	if body != nil {
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(body); err != nil {
			return fmt.Errorf("encode rpc request %s: %w", req.ServiceMethod, err)
		}
		payload = buf.Bytes()
	}

	c.mu.Lock()
	if c.isClosed {
		c.mu.Unlock()
		return rpc.ErrShutdown
	}
	c.wg.Add(1)
	c.mu.Unlock()

	seq := req.Seq
	serviceMethod := req.ServiceMethod
	wireMethod := strings.TrimPrefix(serviceMethod, "Plugin.")

	go func() {
		defer c.wg.Done()
		respPayload, err := c.call(c.ctx, wireMethod, payload)
		res := bridgeRPCResult{
			seq:     seq,
			method:  serviceMethod,
			payload: respPayload,
			err:     err,
		}
		select {
		case c.results <- res:
		case <-c.closed:
		}
	}()

	return nil
}

func (c *bridgeClientCodec) ReadResponseHeader(resp *rpc.Response) error {
	select {
	case <-c.closed:
		return io.EOF
	case res := <-c.results:
		resp.ServiceMethod = res.method
		resp.Seq = res.seq
		if res.err != nil {
			resp.Error = res.err.Error()
			c.pendingBody = nil
		} else {
			resp.Error = ""
			c.pendingBody = res.payload
		}
		return nil
	}
}

func (c *bridgeClientCodec) ReadResponseBody(body any) error {
	data := c.pendingBody
	c.pendingBody = nil
	if body == nil || len(data) == 0 {
		return nil
	}
	return gob.NewDecoder(bytes.NewReader(data)).Decode(body)
}

func (c *bridgeClientCodec) Close() error {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.isClosed = true
		c.mu.Unlock()
		c.cancel()
		close(c.closed)
		c.wg.Wait()
	})
	return nil
}

type bridgeServerCodec struct {
	serviceMethod string
	reqPayload    []byte
	respPayload   []byte
	respErr       error
}

func (c *bridgeServerCodec) ReadRequestHeader(req *rpc.Request) error {
	req.ServiceMethod = c.serviceMethod
	req.Seq = 1
	return nil
}

func (c *bridgeServerCodec) ReadRequestBody(body any) error {
	if body == nil || len(c.reqPayload) == 0 {
		return nil
	}
	return gob.NewDecoder(bytes.NewReader(c.reqPayload)).Decode(body)
}

func (c *bridgeServerCodec) WriteResponse(resp *rpc.Response, body any) error {
	if resp.Error != "" {
		c.respErr = errors.New(resp.Error)
		return nil
	}
	if body == nil {
		c.respPayload = nil
		return nil
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(body); err != nil {
		return err
	}
	c.respPayload = buf.Bytes()
	return nil
}

func (c *bridgeServerCodec) Close() error {
	return nil
}

// serveBridgeRequest runs one gob-encoded call against srv without a connection.
// The method may be given with or without the "Plugin." service prefix.
func serveBridgeRequest(srv *rpc.Server, method string, payload []byte) ([]byte, error) {
	sc := &bridgeServerCodec{
		serviceMethod: "Plugin." + strings.TrimPrefix(method, "Plugin."),
		reqPayload:    payload,
	}
	if err := srv.ServeRequest(sc); err != nil {
		return nil, err
	}
	if sc.respErr != nil {
		return nil, sc.respErr
	}
	return sc.respPayload, nil
}

// NewRPCClientAPI returns a full plugin.API implementation that transparently encodes
// every v1 plugin.API method call via gob and forwards it through call.
func NewRPCClientAPI(call LegacyCallFunc) (API, io.Closer) {
	codec := newBridgeClientCodec(call)
	rpcClient := rpc.NewClientWithCodec(codec)
	return &apiRPCClient{client: rpcClient}, rpcClient
}

var errNoStreams = errors.New("this plugin API method streams data and is not available to a remote plugin")

// noStreams makes the API methods that need a go-plugin stream fail with an error. The bridge
// carries single calls only, so there is no stream to open.
type noStreams struct{}

func (noStreams) NextId() uint32                  { return 0 }
func (noStreams) Accept(uint32) (net.Conn, error) { return nil, errNoStreams }
func (noStreams) Dial(uint32) (net.Conn, error)   { return nil, errNoStreams }
func (noStreams) AcceptAndServe(uint32, any)      {}

// NewLegacyAPIDispatcher adapts a Core plugin.API implementation into a LegacyCallFunc
// suitable for gateway.ServerConfig.LegacyHandler. Methods that stream data, such as
// InstallPlugin and PluginHTTP, return an error.
func NewLegacyAPIDispatcher(apiImpl API) LegacyCallFunc {
	srv := rpc.NewServer()
	_ = srv.RegisterName("Plugin", &apiRPCServer{impl: apiImpl, muxBroker: noStreams{}})
	return func(_ context.Context, method string, payload []byte) ([]byte, error) {
		return serveBridgeRequest(srv, method, payload)
	}
}

type noopHooks struct {
	*hooksRPCClient
}

func (noopHooks) Implemented() ([]string, error) { return nil, nil }
func (noopHooks) OnActivate() error              { return nil }

var sharedNoopHooks Hooks = noopHooks{hooksRPCClient: &hooksRPCClient{}}

// NewNoopHooks returns a stateless, zero-goroutine Hooks implementation whose
// methods are all no-ops (empty implemented bitmap, no RPC client or logger).
func NewNoopHooks() Hooks {
	return sharedNoopHooks
}

type rpcClientHooksCloser struct {
	client      *rpc.Client
	ownedLogger *mlog.Logger
}

func (c *rpcClientHooksCloser) Close() error {
	err := c.client.Close()
	_ = c.ownedLogger.Shutdown()
	return err
}

// NewRPCClientHooks returns a Hooks / HooksWithRPCErr client that encodes v1 hook
// invocations via gob and forwards them through call (e.g., transport.BridgeClient.Call).
// If implemented is nil, all hooks are marked enabled so every hook call dispatches.
func NewRPCClientHooks(call LegacyCallFunc, logger *mlog.Logger, implemented []string) (Hooks, HooksWithRPCErr, io.Closer) {
	var ownedLogger *mlog.Logger
	if logger == nil {
		logger, _ = mlog.NewLogger()
		ownedLogger = logger
	}
	codec := newBridgeClientCodec(call)
	rpcClient := rpc.NewClientWithCodec(codec)
	h := &hooksRPCClient{
		client: rpcClient,
		log:    logger,
	}
	if implemented == nil {
		for i := range h.implemented {
			h.implemented[i] = true
		}
	} else {
		for _, name := range implemented {
			if id, ok := hookNameToId[name]; ok {
				h.implemented[id] = true
			}
		}
	}
	var closer io.Closer = rpcClient
	if ownedLogger != nil {
		closer = &rpcClientHooksCloser{client: rpcClient, ownedLogger: ownedLogger}
	}
	return h, h, closer
}

// NewHooksDispatcher adapts a local Hooks implementation (such as a BundleSupervisor's
// Hooks()) into a LegacyCallFunc for plugin-runner's Bridge RPC handler.
func NewHooksDispatcher(hooksImpl Hooks, implemented []string) LegacyCallFunc {
	srv := rpc.NewServer()
	_ = srv.RegisterName("Plugin", &hooksRPCServer{impl: hooksImpl})
	implCopy := make([]string, len(implemented))
	copy(implCopy, implemented)

	return func(_ context.Context, method string, payload []byte) ([]byte, error) {
		trimmed := strings.TrimPrefix(method, "Plugin.")
		if trimmed == "Implemented" {
			var buf bytes.Buffer
			if err := gob.NewEncoder(&buf).Encode(&implCopy); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		}
		return serveBridgeRequest(srv, trimmed, payload)
	}
}

// UploadCallFunc sends the encoded arguments of FileWillBeUploaded and the file to a remote plugin,
// writes the replacement to output while it arrives, and returns the encoded result.
type UploadCallFunc func(arguments []byte, file io.Reader, output io.Writer) (result []byte, err error)

// CallFileWillBeUploaded runs FileWillBeUploaded of a remote v1 plugin. ServeFileWillBeUploaded is the
// other end.
func CallFileWillBeUploaded(call UploadCallFunc, c *Context, info *model.FileInfo, file io.Reader, output io.Writer) (*model.FileInfo, string, error) {
	var arguments bytes.Buffer
	if err := gob.NewEncoder(&arguments).Encode(&Z_FileWillBeUploadedArgs{A: c, B: info}); err != nil {
		return nil, "", err
	}
	result, err := call(arguments.Bytes(), file, output)
	if err != nil {
		return nil, "", err
	}
	// Decoding into the original keeps fields that the plugin did not return.
	replaced := *info
	returns := Z_FileWillBeUploadedReturns{A: &replaced}
	if err := gob.NewDecoder(bytes.NewReader(result)).Decode(&returns); err != nil {
		return nil, "", err
	}
	return returns.A, returns.B, nil
}

func ServeFileWillBeUploaded(hooks Hooks, arguments []byte, file io.Reader, output io.Writer) ([]byte, error) {
	var args Z_FileWillBeUploadedArgs
	if err := gob.NewDecoder(bytes.NewReader(arguments)).Decode(&args); err != nil {
		return nil, err
	}
	var returns Z_FileWillBeUploadedReturns
	returns.A, returns.B = hooks.FileWillBeUploaded(args.A, args.B, file, output)
	var result bytes.Buffer
	if err := gob.NewEncoder(&result).Encode(&returns); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
