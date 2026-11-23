package main

import "time"

const (
	// shutdownMargin is the drain time added on top of the AI timeout so a request that started just before
	// SIGTERM can finish its provider call and write the response.
	shutdownMargin = 10 * time.Second
	// minShutdown is the drain floor for a very small AI_TIMEOUT_SECONDS. The drain does not depend on whether
	// the AI layer is on: with the default AI_TIMEOUT_SECONDS=90 it is 100 s even while AI_API_KEY is empty.
	minShutdown = 10 * time.Second
	// maxShutdown is the drain ceiling. It must stay below compose `stop_grace_period: 120s`, otherwise
	// Docker SIGKILLs the container while the server is still draining.
	maxShutdown = 115 * time.Second
)

// shutdownTimeout is how long srv.Shutdown waits for in-flight requests: the AI timeout plus a margin,
// never below minShutdown and never above maxShutdown.
func shutdownTimeout(aiTimeout time.Duration) time.Duration {
	d := aiTimeout + shutdownMargin
	if d < minShutdown {
		return minShutdown
	}
	if d > maxShutdown {
		return maxShutdown
	}
	return d
}
