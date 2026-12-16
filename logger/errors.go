package logger

import "errors"

var (
	ErrUninitialized = errors.New("logger: uninitialized")
	ErrInitialized   = errors.New("logger: already initialized")
	ErrClosed        = errors.New("logger: closed")
	ErrQueueFull     = errors.New("logger: asynchronous queue full")
)
