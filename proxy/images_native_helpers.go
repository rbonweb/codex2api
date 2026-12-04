package proxy

import (
	"fmt"
	"io"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

// requestUpstreamChannel returns the upstream channel restriction of the
// calling API key (empty means unrestricted).
func requestUpstreamChannel(c *gin.Context) string {
	row := apiKeyRowFromContext(c)
	if row == nil {
		return ""
	}
	return row.Limits.ResolveUpstreamChannel()
}

// applyUsageCacheWritesToLog copies the cache-write token split of an upstream
// usage block onto the usage record that is about to be stored. When the
// upstream reports only a total, it is counted in the default short-retention slot.
func applyUsageCacheWritesToLog(log *database.UsageLogInput, usage *UsageInfo) {
	if log == nil || usage == nil {
		return
	}
	write5m, write1h := usage.CacheWrite5mTokens, usage.CacheWrite1hTokens
	if write5m+write1h == 0 && usage.CacheWriteTokens > 0 {
		write5m = usage.CacheWriteTokens
	}
	log.CacheWrite5mTokens, log.CacheWrite1hTokens = write5m, write1h
}

// readAllLimited fails once more than limit bytes are available, so a decoded
// body cannot grow without bound.
func readAllLimited(reader io.Reader, limit int64) ([]byte, error) {
	// Read one extra byte: reaching limit+1 means the content really exceeds the
	// limit rather than exactly matching it.
	out, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > limit {
		return nil, fmt.Errorf("decoded body exceeds %d bytes", limit)
	}
	return out, nil
}
