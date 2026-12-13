// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// BenchmarkSQLRows measures QueryContext, Next, Scan, and automatic EOF close
// through database/sql. Run through otelc for instrumented measurements.
func BenchmarkSQLRows(b *testing.B) {
	for _, rowCount := range []int{1, 10, 100, 1000, 10000} {
		b.Run(fmt.Sprintf("rows-%d", rowCount), func(b *testing.B) {
			db, err := sql.Open("testdb", "benchmark")
			if err != nil {
				b.Fatal(err)
			}
			defer db.Close()

			query := fmt.Sprintf("SELECT benchmark_rows=%d", rowCount)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				rows, err := db.QueryContext(context.Background(), query)
				if err != nil {
					b.Fatal(err)
				}
				var id int64
				var name string
				for rows.Next() {
					if err := rows.Scan(&id, &name); err != nil {
						b.Fatal(err)
					}
				}
				if err := rows.Err(); err != nil {
					b.Fatal(err)
				}
				if err := rows.Close(); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(rowCount), "rows/query")
			b.ReportMetric(float64(rowCount)*float64(b.N)/b.Elapsed().Seconds(), "rows/s")
		})
	}
}

func TestVariableSizeSQLDriver(t *testing.T) {
	for _, want := range []int{1, 10, 100, 1000, 10000} {
		t.Run(fmt.Sprintf("rows-%d", want), func(t *testing.T) {
			db, err := sql.Open("testdb", "fixture")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			rows, err := db.QueryContext(context.Background(), fmt.Sprintf("SELECT benchmark_rows=%d", want))
			if err != nil {
				t.Fatal(err)
			}
			var got int
			var id int64
			var name string
			for rows.Next() {
				if err := rows.Scan(&id, &name); err != nil {
					t.Fatal(err)
				}
				got++
				if id != int64(got) || name != "benchmark" {
					t.Fatalf("row %d = (%d, %q)", got, id, name)
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if err := rows.Close(); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("read %d rows, want %d", got, want)
			}
		})
	}
}

// BenchmarkTestMain installs an in-memory exporter. This keeps sampled span
// recording enabled without console or network export dominating the row loop.
func TestMain(m *testing.M) {
	sampler := sdktrace.Sampler(sdktrace.AlwaysSample())
	if os.Getenv("OTEL_TRACES_SAMPLER") == "always_off" {
		sampler = sdktrace.NeverSample()
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sampler),
		sdktrace.WithSyncer(discardExporter{}),
	)
	otel.SetTracerProvider(provider)
	code := m.Run()
	_ = provider.Shutdown(context.Background())
	os.Exit(code)
}

type discardExporter struct{}

func (discardExporter) ExportSpans(context.Context, []sdktrace.ReadOnlySpan) error { return nil }
func (discardExporter) Shutdown(context.Context) error                             { return nil }
