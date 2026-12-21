package flatql

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/AbsintheLab/flatql/internal/wire"
)

const (
	contentFlatQL = "application/vnd.flatql+flatbuffers"
	contentJSON   = "application/json"
)

// ServeHTTP serves net/http and every router built on it, Gin included through
// gin.WrapH. Body limits are the framework's job: wrap the engine with
// http.MaxBytesHandler, since net/http has no default limit.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	}

	status, contentType, out := e.handle(r.Context(), body, r.Header.Get("Accept"))
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.WriteHeader(status)
	if out != nil {
		// A write error means the client is gone. The status is already sent, so the
		// handler can only stop.
		if _, err := w.Write(out); err != nil {
			return
		}
	}
}

// FastHTTP serves fasthttp, and Fiber v3, which accepts fasthttp handlers. The
// RequestCtx is the use case's context, so its user values (Fiber's Locals) reach it.
func (e *Engine) FastHTTP(ctx *fasthttp.RequestCtx) {
	if !ctx.IsPost() {
		ctx.Response.Header.Set("Allow", http.MethodPost)
		ctx.SetStatusCode(http.StatusMethodNotAllowed)
		return
	}
	status, contentType, out := e.handle(ctx, ctx.PostBody(), string(ctx.Request.Header.Peek("Accept")))
	if contentType != "" {
		ctx.SetContentType(contentType)
	}
	ctx.SetStatusCode(status)
	ctx.SetBody(out)
}

// handle runs one request for both servers and returns the status, content type and
// body. The status comes after encoding, because encoding may turn a root field that
// cannot be written into an error.
func (e *Engine) handle(ctx context.Context, body []byte, accept string) (int, string, []byte) {
	x, err := e.executor()
	if err != nil {
		return http.StatusInternalServerError, "", nil
	}
	res, err := x.Run(ctx, body)
	if err != nil {
		return http.StatusServiceUnavailable, "", nil
	}

	contentType := contentFlatQL
	var out []byte
	if e.cfg.DevMode && strings.Contains(accept, contentJSON) {
		contentType = contentJSON
		out, err = wire.JSON(res.Responses, res.Lookup)
	} else {
		out, err = res.Encode()
	}
	if err != nil {
		return http.StatusInternalServerError, "", nil
	}
	return res.Status(), contentType, out
}
