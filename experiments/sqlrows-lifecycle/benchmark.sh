#!/usr/bin/env bash
# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
: "${CORE_DIR:?set CORE_DIR to the checked-out core repository}"
: "${BASE_DIR:?set BASE_DIR to the baseline contrib checkout}"
: "${PROTO_DIR:?set PROTO_DIR to the prototype contrib checkout}"
: "${RESULTS_DIR:?set RESULTS_DIR for raw benchmark output}"
mkdir -p "$RESULTS_DIR"
PAIRS="${PAIRS:-20}"
BENCHTIME="${BENCHTIME:-500ms}"

# Prime each implementation's own build cache with the exact instrumented app
# and SQL driver fixture. Keep GOCACHE independent so neither implementation
# benefits from artifacts built by the other.
for variant in baseline prototype; do
  if [[ "$variant" == baseline ]]; then repo="$BASE_DIR"; else repo="$PROTO_DIR"; fi
  app="$repo/test/apps/dbclient"
  tool="$repo/experiments/sqlrows-lifecycle/otelc"
  [[ -x "$tool" ]] || tool="$tool.exe"
  cache="$repo/experiments/sqlrows-lifecycle/gocache"
  test -x "$tool"
  mkdir -p "$cache"
  echo "fixture-check variant=$variant go=$(go version)"
  (cd "$app" && env GOCACHE="$cache" GOMAXPROCS=2 \
    OTEL_TRACES_EXPORTER=none OTEL_METRICS_EXPORTER=none OTEL_LOGS_EXPORTER=none \
    OTEL_TRACES_SAMPLER=always_on OTEL_GO_DISABLED_INSTRUMENTATIONS= \
    "$tool" go test -count=1 -run '^TestVariableSizeSQLDriver$' .) \
    >"$RESULTS_DIR/${variant}-fixture.log" 2>&1
done

for mode in sampled unsampled disabled; do
  case "$mode" in
    sampled) sampler=always_on; disabled="" ;;
    unsampled) sampler=always_off; disabled="" ;;
    disabled) sampler=always_on; disabled=database ;;
  esac
  for count in $(seq 1 "$PAIRS"); do
    # Twenty paired samples with balanced execution order mitigate drift.
    if (( count % 2 )); then variants=(baseline prototype); else variants=(prototype baseline); fi
    for variant in "${variants[@]}"; do
      if [[ "$variant" == baseline ]]; then repo="$BASE_DIR"; else repo="$PROTO_DIR"; fi
      app="$repo/test/apps/dbclient"
      tool="$repo/experiments/sqlrows-lifecycle/otelc"
      [[ -x "$tool" ]] || tool="$tool.exe"
      cache="$repo/experiments/sqlrows-lifecycle/gocache"
      echo "variant=$variant mode=$mode repetition=$count go=$(go version)"
      (cd "$app" && env GOCACHE="$cache" GOMAXPROCS=2 OTEL_TRACES_EXPORTER=none \
        OTEL_METRICS_EXPORTER=none OTEL_LOGS_EXPORTER=none \
        OTEL_TRACES_SAMPLER="$sampler" OTEL_GO_DISABLED_INSTRUMENTATIONS="$disabled" \
        "$tool" go test -run '^$' -bench '^BenchmarkSQLRows$' -benchmem -benchtime="$BENCHTIME" -count=1 .) \
        2>"$RESULTS_DIR/${variant}-${mode}-${count}.stderr.log" \
        | tee "$RESULTS_DIR/${variant}-${mode}-${count}.bench.txt"
    done
  done
done
