// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package db

import (
	"context"
	"database/sql"

	"go.opentelemetry.io/otelc/pkg/hook"

	"go.opentelemetry.io/otelc-contrib/instrumentation/database/sql/otelcsql/rowsspan"
	"go.opentelemetry.io/otelc-contrib/instrumentation/database/sql/otelcsql/semconv"
)

// initRowsSlot publishes a slot before database/sql starts its awaitDone
// goroutine. The after QueryContext hook fills it before rows reach callers.
func initRowsSlot(_ hook.HookContext, rows *sql.Rows, _, _ context.Context) {
	rows.OtelcRead = &rowsspan.Slot{}
}

func rowsState(rows *sql.Rows) *rowsspan.Read {
	if rows == nil {
		return nil
	}
	slot, ok := rows.OtelcRead.(*rowsspan.Slot)
	if !ok {
		return nil
	}
	return slot.Get()
}

// startRowsRead attaches a read to rows returned by a sampled query.
func startRowsRead(ictx hook.HookContext, rows *sql.Rows, err error) {
	if rows == nil || err != nil {
		return
	}
	state, ok := ictx.GetData().(*queryState)
	if !ok || state.span == nil || !state.span.SpanContext().IsSampled() {
		return
	}
	slot, ok := rows.OtelcRead.(*rowsspan.Slot)
	if !ok {
		return
	}
	slot.Set(rowsspan.Start(state.ctx, tracer, "rows "+semconv.SpanName(state.req)))
}

// beforeRowsNextInstrumentation records an in-flight Next operation so a
// concurrent automatic close waits for its row count update before finalizing.
func beforeRowsNextInstrumentation(ictx hook.HookContext, rows *sql.Rows) {
	if state := rowsState(rows); state != nil && state.BeginNext() {
		ictx.SetData(rows)
	}
}

func afterRowsNextInstrumentation(ictx hook.HookContext, ok bool) {
	rows, found := ictx.GetData().(*sql.Rows)
	if !found {
		return
	}
	state := rowsState(rows)
	state.FinishNext(ok)
}

func beforeRowsCloseInstrumentation(ictx hook.HookContext, rows *sql.Rows) {
	if rowsState(rows) != nil {
		ictx.SetData(rows)
	}
}

func afterRowsCloseInstrumentation(ictx hook.HookContext, err error) {
	rows, ok := ictx.GetData().(*sql.Rows)
	if !ok {
		return
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		err = rowsErr
	}
	rowsState(rows).End(err)
}

// beforeRowsAwaitDone retains Rows in hook data while database/sql waits for
// context cancellation or completion of its internal close path.
func beforeRowsAwaitDone(ictx hook.HookContext, rows *sql.Rows, _, _, _ context.Context) {
	ictx.SetData(rows)
}

// afterRowsAwaitDone observes context-driven closure without requiring the
// application to call Next or Close again.
func afterRowsAwaitDone(ictx hook.HookContext) {
	rows, ok := ictx.GetData().(*sql.Rows)
	if !ok {
		return
	}
	if state := rowsState(rows); state != nil {
		if err := rows.Err(); err != nil {
			state.End(err)
		}
	}
}
