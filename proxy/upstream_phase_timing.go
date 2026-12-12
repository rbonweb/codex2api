package proxy

import (
	"net/http"
	"net/http/httptrace"
	"time"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

// upstreamPhaseTiming splits one upstream HTTP request's pre-first-token time into marks
// (issue #969). A single first_token_ms cannot tell proxy-path time (re-uploading a multi-MB
// context through a degraded node) from upstream queueing.
//
// All four fields are cumulative milliseconds relative to client.Do, 0 = not observed:
//   - connectMs: connection obtained (dial + proxy CONNECT + TLS when new; near 0 when reused).
//     The uTLS transport calls http2.ClientConn directly and never fires GotConn, so it stays 0;
//   - sentMs: request body fully written. Through a local proxy the bytes may sit in the proxy
//     buffer first, so real upload time then shows in the next segment instead;
//   - headerMs: first upstream response byte (headers), i.e. the upstream accepted the request;
//   - firstTokenMs: when the gateway noted the first token (noteUpstreamFirstToken), same origin
//     and same round as the three marks above. Do not subtract headerMs from the downstream
//     first_token_ms: it starts when the handler begins the attempt, before body preparation,
//     and continuation rounds replace the current record while it stays at the first round's value.
//
// firstTokenMs - headerMs = time from upstream accept to the first substantive event (queue + prefill).
type upstreamPhaseTiming struct {
	started      time.Time
	connectMs    int
	sentMs       int
	headerMs     int
	firstTokenMs int
}

func (p upstreamPhaseTiming) apply(input *database.UsageLogInput) {
	input.UpstreamConnectMs = p.connectMs
	input.UpstreamSentMs = p.sentMs
	input.UpstreamHeaderMs = p.headerMs
	input.UpstreamFirstTokenMs = p.firstTokenMs
}

// phaseMs clamps an observed mark to at least 1ms so it cannot be confused with unobserved 0.
func phaseMs(started time.Time) int {
	return max(int(time.Since(started).Milliseconds()), 1)
}

// withUpstreamPhaseTrace attaches an httptrace to the request and writes the phase marks onto
// the current attempt's trace record. Call after beginUpstreamTrace. Callbacks may fire after
// client.Do returns (WroteRequest can lag the headers on HTTP/1), so only the still-current
// attempt's record is written.
func withUpstreamPhaseTrace(req *http.Request) *http.Request {
	if req == nil {
		return req
	}
	a := upstreamTraceFromContext(req.Context())
	if a == nil {
		return req
	}
	a.mu.Lock()
	attempt := a.current
	a.mu.Unlock()
	if attempt == nil {
		return req
	}
	started := time.Now()
	a.mu.Lock()
	if a.current == attempt {
		attempt.phases.started = started
	}
	a.mu.Unlock()
	update := func(fn func(*upstreamPhaseTiming)) {
		a.mu.Lock()
		if a.current == attempt {
			fn(&attempt.phases)
		}
		a.mu.Unlock()
	}
	trace := &httptrace.ClientTrace{
		// A dead-connection retry fires GotConn/WroteRequest again; keep the last (the carrying connection).
		GotConn: func(httptrace.GotConnInfo) {
			ms := phaseMs(started)
			update(func(p *upstreamPhaseTiming) { p.connectMs = ms })
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err != nil {
				return
			}
			ms := phaseMs(started)
			update(func(p *upstreamPhaseTiming) { p.sentMs = ms })
		},
		GotFirstResponseByte: func() {
			ms := phaseMs(started)
			update(func(p *upstreamPhaseTiming) {
				if p.headerMs == 0 {
					p.headerMs = ms
				}
			})
		},
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
}

// noteUpstreamFirstToken runs on every first-token event and records the mark, relative to
// client.Do, on the current round only once per round. It does not follow the downstream
// ttftRecorded flag: continuation rounds need their own mark so the final row's phases (taken
// from the last round) stay consistent. Without an HTTP phase origin (WS, or no
// doTracedUpstreamRequest) nothing is recorded and the UI shows no accept-to-first-token segment.
func noteUpstreamFirstToken(c *gin.Context) {
	if c == nil || c.Request == nil {
		return
	}
	a := upstreamTraceFromContext(c.Request.Context())
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if current := a.current; current != nil && !current.phases.started.IsZero() && current.phases.firstTokenMs == 0 {
		current.phases.firstTokenMs = phaseMs(current.phases.started)
	}
}
