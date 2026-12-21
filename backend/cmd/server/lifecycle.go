package main

// Background schedulers stop during drain. Request dependencies and durable
// settlement stay live until the last HTTP and WebSocket handlers return.
type appLifecycle struct {
	StopBackground func()
	Cleanup        func()
}
