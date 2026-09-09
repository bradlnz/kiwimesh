# Development guidelines

- Implement KiwiMesh in Go.
- Require no external service providers at runtime. Keep coordination, identity,
  discovery, and relay services self-hosted. Support private networks without
  internet access; do not introduce mandatory third-party accounts or telemetry.
- Read the affected flow and callers before changing behavior.
- Prefer straightforward code, small cohesive packages, and the standard library.
- Apply YAGNI: no speculative features, abstractions, configuration, or dependencies.
- Add interfaces at the consuming code only when a concrete need exists.
- Handle errors explicitly and validate input at trust boundaries. Never invent
  cryptography or trade authentication and correctness for speed.
- Bound concurrency, queues, and resource use. Use benchmarks and profiles to guide
  performance changes; avoid unmeasured performance claims.
- Keep diffs focused. Add a small regression check for meaningful behavior changes.
- Format changed Go code with gofmt. Once Go code exists, run go test ./... and
  go vet ./...; use race checks for concurrency changes and benchmarks for hot paths.
- Document implemented behavior accurately; distinguish planned features from
  working functionality.
