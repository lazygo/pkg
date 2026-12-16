// Package logger provides named slog loggers with independently configurable
// output pipelines.
//
// Each record flows through level routing, optional per-backend suppression,
// slog's text or JSON serialization, an optional asynchronous queue, and a
// Backend. Keeping storage behind a byte-oriented Backend lets file, console,
// and remote implementations share routing, suppression, and lifecycle logic.
//
// Instances represent independent logging pipelines, such as application and
// access logs. Backends within one instance can select different standard slog
// levels and can all receive the same record when their level filters match.
//
// Logger.Write creates an Info record rather than bypassing serialization, so
// raw writes follow the same routing and suppression rules as structured logs.
// Asynchronous delivery acknowledges enqueueing, not durable storage. Call
// Flush or Close when durability and error reporting are required.
package logger
