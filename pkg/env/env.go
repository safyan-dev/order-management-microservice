// Package env provides the tiny environment-variable helpers every service
// uses for configuration. Values come from the process environment only —
// no config files, no defaults hidden in libraries.
package env

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// String returns the environment variable named key, or def when unset.
func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

// Int returns the environment variable named key parsed as int, or def.
func Int(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// Strings returns the environment variable named key split on commas —
// the convention for list values like broker addresses — or def when unset.
func Strings(key string, def []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Duration returns the environment variable named key parsed as a Go
// duration (e.g. "24h", "5m"), or def.
func Duration(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

// MustString returns the environment variable named key or panics when it is
// unset and no default is allowed. Use for values the service cannot start
// without, like a database URL.
func MustString(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok {
		panic(fmt.Sprintf("environment variable %s is required", key))
	}
	return v
}
