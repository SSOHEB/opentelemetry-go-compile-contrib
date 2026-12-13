// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rowsspan

import (
	"context"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"sync"
	"testing"
	"time"
)

func TestCloseBeforeNextCompletes(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	defer tp.Shutdown(context.Background())
	r := Start(context.Background(), tp.Tracer("test"), "rows")
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		if !r.BeginNext() {
			t.Error("next rejected")
		}
		close(entered)
		<-release
		r.FinishNext(true)
		close(done)
	}()
	<-entered
	at := time.Now()
	r.End(context.Canceled)
	if len(sr.Ended()) != 0 {
		t.Fatal("finalized while Next in flight")
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	<-done
	spans := sr.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans=%d", len(spans))
	}
	s := spans[0]
	if s.EndTime().Before(at) || s.EndTime().After(at.Add(15*time.Millisecond)) {
		t.Fatalf("wrong end timestamp: %v", s.EndTime().Sub(at))
	}
	if s.Status().Code != codes.Error {
		t.Fatal("missing error")
	}
	if s.Attributes()[0].Value.AsInt64() != 1 {
		t.Fatal("missing row")
	}
	r.End(nil)
	if len(sr.Ended()) != 1 {
		t.Fatal("duplicate")
	}
}
func TestUnreadAndNestedClose(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	defer tp.Shutdown(context.Background())
	r := Start(context.Background(), tp.Tracer("test"), "rows")
	r.End(nil)
	if r.BeginNext() {
		t.Fatal("read after close")
	}
	if len(sr.Ended()) != 0 {
		t.Fatal("unread span")
	}
	r = Start(context.Background(), tp.Tracer("test"), "rows")
	r.BeginNext()
	r.End(nil)
	r.FinishNext(false)
	if len(sr.Ended()) != 1 {
		t.Fatal("nested EOF close not finalized")
	}
}
func TestSlotConcurrent(t *testing.T) {
	s := new(Slot)
	r := Start(context.Background(), sdktrace.NewTracerProvider().Tracer("test"), "rows")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 10000 {
			s.Get()
		}
	}()
	go func() { defer wg.Done(); s.Set(r) }()
	wg.Wait()
	if s.Get() != r {
		t.Fatal("missing read")
	}
}
func BenchmarkNextRow(b *testing.B) {
	r := Start(context.Background(), sdktrace.NewTracerProvider().Tracer("bench"), "rows")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.BeginNext()
		r.FinishNext(true)
	}
}
