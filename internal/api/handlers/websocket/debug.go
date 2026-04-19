//go:build debug

package websocket

import "log"

func debugLog(format string, args ...any) {
	log.Printf("[debug] "+format, args...)
}
