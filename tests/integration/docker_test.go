// Package integration runs the real services against real infrastructure
// (PostgreSQL, Kafka) started by testcontainers. These tests exercise whole
// flows — transport, adapters, database — rather than single functions.
//
// Every suite skips quietly when the Docker daemon is not available, so
// `go test ./...` works on machines without Docker and CI (which has
// Docker) runs the full coverage.
package integration

import (
	"os/exec"
	"testing"
)

// dockerAvailable reports whether the Docker daemon is reachable. The
// answer is cached after the first call since it cannot change mid-run.
var dockerAvailable = func() func() bool {
	var cached, checked bool
	return func() bool {
		if !checked {
			cached = exec.Command("docker", "info").Run() == nil
			checked = true
		}
		return cached
	}
}()

// requireDocker skips the test when the daemon is not running.
func requireDocker(t *testing.T) {
	t.Helper()
	if !dockerAvailable() {
		t.Skip("docker daemon not available; skipping integration test")
	}
}
