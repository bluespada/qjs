# QJS documentation

This directory holds longer guides that sit behind the examples in the main [README](../README.md).

- [Architecture](architecture.md) explains runtime sharing, memory ownership, concurrency, cancellation, traps, and modules.
- [Conversions and ownership](conversions.md) lists the Go and JavaScript conversion rules and the lifetime rules for values and handles.
- [Sandbox and resource limits](sandbox.md) covers filesystem mounts, clock and randomness controls, timeouts, memory limits, and custom wasm.
- [Examples](examples.md) has runnable and focused examples that go beyond the README quick start.

Start with the [README quick start](../README.md#example-usage) if you only need to run a script. Read the architecture and sandbox guides before exposing QJS to untrusted scripts or sharing runtimes across goroutines.
