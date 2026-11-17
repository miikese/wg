// Package buildinfo exposes values injected when the gateway binary is built.
package buildinfo

// Version is overridden with -ldflags for release builds.
var Version = "dev"
