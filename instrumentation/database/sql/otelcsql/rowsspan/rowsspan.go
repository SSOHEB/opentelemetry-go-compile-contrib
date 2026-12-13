// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rowsspan

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

// Slot publishes a Read before database/sql starts its awaitDone goroutine.
// Access to the slot may race with cancellation-driven closure.
type Slot struct {
	mu   sync.Mutex
	read *Read
}

// Set publishes the rows read state.
func (s *Slot) Set(r *Read) {
	s.mu.Lock()
	s.read = r
	s.mu.Unlock()
}

// Get returns the published rows read state.
func (s *Slot) Get() *Read {
	s.mu.Lock()
	r := s.read
	s.mu.Unlock()
	return r
}

// Read is the state of reading the rows of one traced query. It coordinates
// active Next calls with automatic or explicit closure.
type Read struct {
	ctx    context.Context
	tracer trace.Tracer
	name   string
	start  time.Time

	mu     sync.Mutex
	rows   int64
	active int
	read   bool
	closed bool
	done   bool
	ended  time.Time
	err    error
}

// Start begins a read when the query call that returned the rows returns.
func Start(ctx context.Context, tracer trace.Tracer, name string) *Read {
	return &Read{ctx: ctx, tracer: tracer, name: name, start: time.Now()}
}

// BeginNext marks the beginning of a public Rows.Next call. It returns false
// when closure was already observed.
func (r *Read) BeginNext() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return false
	}
	r.read = true
	r.active++
	return true
}

// FinishNext records a completed Rows.Next call. Closure finalizes only after
// all calls that began before closure have recorded their row-count update.
func (r *Read) FinishNext(ok bool) {
	r.mu.Lock()
	if ok {
		r.rows++
	}
	r.active--
	finish := r.takeFinish()
	r.mu.Unlock()
	if finish != nil {
		finish()
	}
}

// End records closure. It does not wait for active Next calls or export while
// holding the state lock; the final active call performs finalization instead.
func (r *Read) End(err error) {
	ended := time.Now()
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		r.ended = ended
		r.err = err
	}
	finish := r.takeFinish()
	r.mu.Unlock()
	if finish != nil {
		finish()
	}
}

// Next and Row preserve the simple sequential API used by existing package
// tests. Production hooks use BeginNext and FinishNext to account for an
// in-flight call racing closure.
func (r *Read) Next() {
	r.mu.Lock()
	if !r.closed {
		r.read = true
	}
	r.mu.Unlock()
}

// Row records one row for sequential callers.
func (r *Read) Row() {
	r.mu.Lock()
	r.rows++
	finish := r.takeFinish()
	r.mu.Unlock()
	if finish != nil {
		finish()
	}
}

// takeFinish returns the finalizer when closure and all in-flight Next calls
// have completed. The returned function must be called outside the state lock.
func (r *Read) takeFinish() func() {
	if !r.closed || r.active != 0 || r.done {
		return nil
	}
	r.done = true
	if !r.read {
		return nil
	}

	count, ended, err := r.rows, r.ended, r.err
	return func() {
		_, span := r.tracer.Start(
			r.ctx,
			r.name,
			trace.WithSpanKind(trace.SpanKindInternal),
			trace.WithTimestamp(r.start),
			trace.WithAttributes(semconv.DBResponseReturnedRows(int(count))),
		)
		if err != nil {
			span.SetAttributes(semconv.ErrorType(err))
			span.RecordError(err, trace.WithTimestamp(ended))
			span.SetStatus(codes.Error, err.Error())
		}
		span.End(trace.WithTimestamp(ended))
	}
}
