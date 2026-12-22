package api4

import (
	"net/http"

	"github.com/mattermost/mattermost/server/v8/channels/web"
)

type Context = web.Context

func doWork() bool { return true }

func setterInIf(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.SetInvalidParam("token_id") // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInElse(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL != nil {
		doWork()
	} else {
		c.SetPermissionError() // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInElseIf(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL != nil {
		return
	} else if r.Body == nil {
		c.SetInvalidURLParam("body") // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInCase(c *Context, w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		doWork()
	default:
		c.SetJSONEncodingError(nil) // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInTypeSwitch(c *Context, w http.ResponseWriter, r *http.Request, v any) {
	switch v.(type) {
	case string:
		c.SetCommandNotFoundError() // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInNestedBlock(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		if r.Body == nil {
			c.SetInvalidParamWithDetails("body", "missing") // want `c\.Err is set but the handler keeps running; add a return`
		}
	}
	w.WriteHeader(http.StatusOK)
}

func setterInOuterBlockOfNestedIf(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		if r.Body == nil {
			c.SetInvalidParamWithErr("body", nil)
			return
		}
		c.SetError(nil) // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterInLoop(c *Context, w http.ResponseWriter, r *http.Request, ids []string) {
	for _, id := range ids {
		if id == "" {
			c.SetInvalidParam("ids") // want `c\.Err is set but the handler keeps running; add a return`
		}
	}
}

func setterInForLoop(c *Context, w http.ResponseWriter, r *http.Request, ids []string) {
	for i := 0; i < len(ids); i++ {
		if ids[i] == "" {
			c.SetInvalidParam("ids") // want `c\.Err is set but the handler keeps running; add a return`
		}
	}
}

func errAssignment(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.Err = &web.AppError{} // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func setterBeforeReturnWithCall(c *Context, w http.ResponseWriter, r *http.Request) bool {
	if r.URL == nil {
		c.SetInvalidRemoteIdError("id") // want `c\.Err is set but the handler keeps running; add a return`
	}
	return doWork()
}

func helperTakingContext(c *Context, channelID string) {
	if channelID == "" {
		c.SetInvalidParam("channel_id") // want `c\.Err is set but the handler keeps running; add a return`
	}
	doWork()
}

func helperTakingWebContext(name string, c *web.Context) {
	if name == "" {
		c.SetInvalidParam("name") // want `c\.Err is set but the handler keeps running; add a return`
	}
	doWork()
}

func setterFollowedByReturn(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.SetInvalidParam("token_id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		c.SetPermissionError()
		return
	}
	for range 3 {
		c.SetInvalidParam("ids")
		break
	}
	w.WriteHeader(http.StatusOK)
}

func setterLastInFunction(c *Context, w http.ResponseWriter, r *http.Request) {
	doWork()
	c.SetInvalidParam("token_id")
}

func setterLastInFinalIf(c *Context, w http.ResponseWriter, r *http.Request) {
	doWork()
	if r.URL == nil {
		c.SetInvalidParam("token_id")
	}
}

func setterFollowedByInertReturn(c *Context, w http.ResponseWriter, r *http.Request) bool {
	ok := doWork()
	if !ok {
		c.SetPermissionError()
	}
	return ok
}

func setterFollowedByErrGuard(c *Context, w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		doWork()
	default:
		c.SetInvalidParam("method")
	}
	if c.Err != nil {
		return
	}
	w.WriteHeader(http.StatusOK)
}

func setterNotLastInBlock(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.SetInvalidParam("url")
		doWork()
		return
	}
	w.WriteHeader(http.StatusOK)
}

func setterInClosure(c *Context, w http.ResponseWriter, r *http.Request) {
	check := func() bool {
		c.SetInvalidParam("url")
		return false
	}
	if !check() {
		return
	}
	w.WriteHeader(http.StatusOK)
}

func noContext(w http.ResponseWriter, r *http.Request) {
	c := &Context{}
	if r.URL == nil {
		c.SetInvalidParam("url")
	}
	w.WriteHeader(http.StatusOK)
}

func setterInSelect(c *Context, w http.ResponseWriter, r *http.Request, done chan struct{}) {
	select {
	case <-done:
		c.SetServerBusyError() // want `c\.Err is set but the handler keeps running; add a return`
	default:
	}
	w.WriteHeader(http.StatusOK)
}

func errCleared(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.Err = nil
	}
	w.WriteHeader(http.StatusOK)
}
