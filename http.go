package flatql

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/valyala/fasthttp"

	"github.com/AbsintheLab/flatql/internal/wire"
)

const (
	contentFlatQL = "application/vnd.flatql+flatbuffers"
	contentJSON   = "application/json"
)

// bodies holds read buffers. Like fasthttp's, they are reused after the request, which
// is safe because decoding copies every string and []byte.
var bodies = sync.Pool{New: func() any { return new(bytes.Buffer) }}

const maxPooledBody = 64 << 10 // larger buffers, such as uploads, are not kept

// ServeHTTP serves net/http and every router built on it, Gin included through
// gin.WrapH. Body limits are the framework's job: wrap the engine with
// http.MaxBytesHandler, since net/http has no default limit.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body := bodies.Get().(*bytes.Buffer)
	defer func() {
		if body.Cap() <= maxPooledBody {
			body.Reset()
			bodies.Put(body)
		}
	}()
	if _, err := body.ReadFrom(r.Body); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		} else {
			w.WriteHeader(http.StatusBadRequest)
		}
		return
	}

	accept := ""
	if e.cfg.DevMode {
		accept = r.Header.Get("Accept")
	}
	e.handle(r.Context(), body.Bytes(), accept, func(status int, contentType string, out []byte) {
		if contentType != "" {
			w.Header()["Content-Type"] = []string{contentType}
		}
		w.WriteHeader(status)
		if out != nil {
			// A write error means the client is gone. The status is already sent, so the
			// handler can only stop.
			if _, err := w.Write(out); err != nil {
				return
			}
		}
	})
}

// FastHTTP serves fasthttp, and Fiber v3, which accepts fasthttp handlers. The
// RequestCtx is the use case's context, so its user values (Fiber's Locals) reach it.
func (e *Engine) FastHTTP(ctx *fasthttp.RequestCtx) {
	if !ctx.IsPost() {
		ctx.Response.Header.Set("Allow", http.MethodPost)
		ctx.SetStatusCode(http.StatusMethodNotAllowed)
		return
	}
	accept := ""
	if e.cfg.DevMode {
		accept = string(ctx.Request.Header.Peek("Accept"))
	}
	e.handle(ctx, ctx.PostBody(), accept, func(status int, contentType string, out []byte) {
		if contentType != "" {
			ctx.SetContentType(contentType)
		}
		ctx.SetStatusCode(status)
		ctx.SetBody(out) // copies
	})
}

// handle runs one request for both servers and calls send once with the status, content
// type and body, which send must not keep. accept is only read in dev mode. The status comes after encoding, because
// encoding may turn a root field that cannot be written into an error.
func (e *Engine) handle(ctx context.Context, body []byte, accept string, send func(status int, contentType string, out []byte)) {
	x, err := e.executor()
	if err != nil {
		send(http.StatusInternalServerError, "", nil)
		return
	}
	res, err := x.Run(ctx, body)
	if err != nil {
		send(http.StatusServiceUnavailable, "", nil)
		return
	}

	if e.cfg.DevMode && strings.Contains(accept, contentJSON) {
		var out []byte
		if out, err = wire.JSON(res.Responses, res.Lookup); err == nil {
			send(res.Status(), contentJSON, out)
		}
	} else {
		err = res.Encode(func(out []byte) { send(res.Status(), contentFlatQL, out) })
	}
	if err != nil {
		send(http.StatusInternalServerError, "", nil)
	}
	res.Release()
}
