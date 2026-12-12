package wsrelay

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/codex2api/proxy"
)

func websocketClientIdentity(headers http.Header) string {
	parts := []string{
		headers.Get("User-Agent"),
		headers.Get("Version"),
		headers.Get("Originator"),
		proxy.CodexExcludeHeaderValue(headers),
		proxy.CodexExcludeStreamFieldsHeaderValue(headers),
	}
	// Only a client-sent installation header joins the handshake; empty keeps the hash unchanged.
	if installationID := headers.Get(proxy.CodexInstallationIDHeader); installationID != "" {
		parts = append(parts, installationID)
	}
	hash := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(hash[:])
}

// Handshake headers are pinned to the connection; after the client version, X-Codex-Exclude,
// X-Codex-Exclude-Stream-Fields or x-codex-installation-id changes, the matching pool must be used.
func websocketClientPoolKey(key string, headers http.Header) string {
	if key == "" {
		return key
	}
	return key + "|client:" + websocketClientIdentity(headers)
}

type websocketContinuation struct {
	responseID string
	accountID  int64
	apiKey     string
	identity   string
	model      string
	url        string
	proxyURL   string
}

func (e *Executor) acquireClientContinuation(input websocketContinuation) (*WsConnection, *PendingRequest, string) {
	connection, pending, key := e.manager.AcquirePreferredConnection(input.responseID, input.accountID, input.apiKey)
	if connection == nil || connection.upstreamClientIdentity == input.identity {
		return connection, pending, key
	}
	if !connection.cancelUnsentReadLease(pending.RequestID) {
		e.manager.DiscardConnection(connection)
	}
	connection.session.RemovePendingRequest(pending.RequestID)
	return nil, nil, ""
}
