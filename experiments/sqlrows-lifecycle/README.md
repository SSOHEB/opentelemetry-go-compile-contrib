# SQL rows lifecycle experiment

This branch preserves the existing `awaitDone` hook and mutex reference prototype. It is intentionally isolated from the contrib production branch.

Current contents include the hook/state prototype, deterministic lifecycle tests, a variable-size SQL driver fixture, and the paired baseline/prototype SQL benchmark runner. The runner covers 1, 10, 100, 1,000, and 10,000 rows with sampled, unsampled, and disabled instrumentation. It warms each implementation's independent Go build cache and saves raw outputs in the workflow artifact directory.

The earlier raw exporter outputs, state microbenchmark logs, and mutex CPU profile are retained as historical experimental evidence. They are not substituted for the new SQL workload measurements.

Core revision previously investigated: `e70af549fb338d55cb3795e79203fb045abf6adc`.
Contrib revision previously investigated: `e20bbd4102e3f60a5e8e5f1034b3eee2f69422b7`.
