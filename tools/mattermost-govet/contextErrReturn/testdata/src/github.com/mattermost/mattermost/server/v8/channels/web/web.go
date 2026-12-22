package web

import (
	"errors"
	"net/http"
)

type AppError struct{}

type Context struct {
	Err *AppError
}

func (c *Context) SetError(err error)                                   { c.Err = &AppError{} }
func (c *Context) SetInvalidParam(parameter string)                     { c.Err = &AppError{} }
func (c *Context) SetInvalidParamWithDetails(parameter, details string) { c.Err = &AppError{} }
func (c *Context) SetInvalidParamWithErr(parameter string, err error)   { c.Err = &AppError{} }
func (c *Context) SetInvalidURLParam(parameter string)                  { c.Err = &AppError{} }
func (c *Context) SetServerBusyError()                                  { c.Err = &AppError{} }
func (c *Context) SetInvalidRemoteIdError(id string)                    { c.Err = &AppError{} }
func (c *Context) SetInvalidRemoteClusterTokenError()                   { c.Err = &AppError{} }
func (c *Context) SetJSONEncodingError(err error)                       { c.Err = &AppError{} }
func (c *Context) SetCommandNotFoundError()                             { c.Err = &AppError{} }
func (c *Context) SetPermissionError(permissions ...string)             { c.Err = &AppError{} }

// Methods on Context are not handlers and are not checked.
func (c *Context) RequireUserId() *Context {
	if c.Err == nil {
		c.SetInvalidURLParam("user_id")
	}
	return c
}

type Handler struct{}

func (h Handler) handleContextError(c *Context, w http.ResponseWriter, r *http.Request) {
	if errors.Is(nil, nil) {
		c.Err = &AppError{}
	}
	w.WriteHeader(http.StatusBadRequest)
}

func (h Handler) otherHelper(c *Context) {
	if c.Err != nil {
		c.Err = &AppError{} // want `c\.Err is set but the handler keeps running; add a return`
	}
	c.SetServerBusyError()
}

func webHandler(c *Context, w http.ResponseWriter, r *http.Request) {
	if r.URL == nil {
		c.SetInvalidRemoteClusterTokenError() // want `c\.Err is set but the handler keeps running; add a return`
	}
	w.WriteHeader(http.StatusOK)
}

func notAHandler(w http.ResponseWriter) {
	c := &Context{}
	if w == nil {
		c.SetServerBusyError()
	}
	w.WriteHeader(http.StatusOK)
}
