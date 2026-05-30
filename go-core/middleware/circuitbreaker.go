package middleware

import (
	"sync"
	"sync/atomic"
	"time"
)

type State int32

const (
	StateClosed State = iota
	StateHalfOpen
	StateOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "CLOSED"
	case StateHalfOpen:
		return "HALF_OPEN"
	case StateOpen:
		return "OPEN"
	default:
		return "UNKNOWN"
	}
}

type CircuitBreaker struct {
	name                  string
	maxFailures           int32
	resetTimeout          time.Duration
	halfOpenMaxRequests   int32

	state                 int32
	failureCount          int32
	successCount          int32
	lastFailureTime       int64

	mu                    sync.Mutex
}

func NewCircuitBreaker(name string, maxFailures int32, resetTimeout time.Duration, halfOpenMaxRequests int32) *CircuitBreaker {
	return &CircuitBreaker{
		name:                name,
		maxFailures:         maxFailures,
		resetTimeout:        resetTimeout,
		halfOpenMaxRequests: halfOpenMaxRequests,
		state:               int32(StateClosed),
	}
}

func (cb *CircuitBreaker) State() State {
	return State(atomic.LoadInt32(&cb.state))
}

func (cb *CircuitBreaker) Allow() bool {
	currentState := cb.State()

	switch currentState {
	case StateClosed:
		return true
	case StateOpen:
		lastFailure := atomic.LoadInt64(&cb.lastFailureTime)
		if time.Now().UnixNano()-lastFailure > int64(cb.resetTimeout) {
			cb.mu.Lock()
			if cb.State() == StateOpen {
				atomic.StoreInt32(&cb.state, int32(StateHalfOpen))
				atomic.StoreInt32(&cb.successCount, 0)
			}
			cb.mu.Unlock()
			return true
		}
		return false
	case StateHalfOpen:
		successCount := atomic.LoadInt32(&cb.successCount)
		if successCount >= cb.halfOpenMaxRequests {
			return false
		}
		return true
	}
	return false
}

func (cb *CircuitBreaker) Success() {
	currentState := cb.State()

	switch currentState {
	case StateClosed:
		atomic.StoreInt32(&cb.failureCount, 0)
	case StateHalfOpen:
		newSuccess := atomic.AddInt32(&cb.successCount, 1)
		if newSuccess >= cb.halfOpenMaxRequests {
			cb.mu.Lock()
			if cb.State() == StateHalfOpen {
				atomic.StoreInt32(&cb.state, int32(StateClosed))
				atomic.StoreInt32(&cb.failureCount, 0)
				atomic.StoreInt32(&cb.successCount, 0)
			}
			cb.mu.Unlock()
		}
	}
}

func (cb *CircuitBreaker) Failure() {
	currentState := cb.State()

	switch currentState {
	case StateClosed:
		newFailures := atomic.AddInt32(&cb.failureCount, 1)
		if newFailures >= cb.maxFailures {
			cb.mu.Lock()
			if cb.State() == StateClosed && atomic.LoadInt32(&cb.failureCount) >= cb.maxFailures {
				atomic.StoreInt32(&cb.state, int32(StateOpen))
				atomic.StoreInt64(&cb.lastFailureTime, time.Now().UnixNano())
			}
			cb.mu.Unlock()
		}
	case StateHalfOpen:
		cb.mu.Lock()
		if cb.State() == StateHalfOpen {
			atomic.StoreInt32(&cb.state, int32(StateOpen))
			atomic.StoreInt64(&cb.lastFailureTime, time.Now().UnixNano())
			atomic.StoreInt32(&cb.successCount, 0)
		}
		cb.mu.Unlock()
	}
}

func (cb *CircuitBreaker) Execute(fn func() error) error {
	if !cb.Allow() {
		return ErrCircuitOpen
	}

	err := fn()
	if err != nil {
		cb.Failure()
		return err
	}

	cb.Success()
	return nil
}

var ErrCircuitOpen = &CircuitOpenError{}

type CircuitOpenError struct{}

func (e *CircuitOpenError) Error() string {
	return "circuit breaker is open"
}
