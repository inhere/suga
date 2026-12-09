package config

import "embed"

// Files contains the onboarding templates embedded into the suga binary.
// Keeping the source files beside the full reference configuration makes the
// generated first-run files reviewable without reading the Go implementation.
//
//go:embed onboarding.yaml onboarding.env
var Files embed.FS

// Agents holds the built-in agent definitions (agents/<name>.md). They are
// released into <SUGA_HOME>/agents on start-up (see
// internal/wiring/builtin_agents.go) and loaded from there like any user
// definition.
//
//go:embed agents
var Agents embed.FS
