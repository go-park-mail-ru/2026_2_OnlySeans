| Run | Requests | RPS | Duration, s* | p50, ms | p95, ms | p99, ms | HTTP errors, % | Checks, % | Created | Thresholds |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|
| create | 100000 | 440.30 | 227.12 | 33.69 | 115.95 | 158.57 | 0.00 | 100.00 | 100000 | OK |
| baseline-offset-0 | 7791 | 129.53 | 60.15 | 136.43 | 306.03 | 413.88 | 0.00 | 100.00 | — | OK |
| baseline-offset-90000 | 346 | 5.42 | 63.87 | 3021.58 | 6850.98 | 9225.34 | 0.00 | 100.00 | — | OK |
| indexes-restored-offset-0 | 7148 | 118.83 | 60.15 | 143.58 | 352.01 | 479.24 | 0.00 | 100.00 | — | OK |
| indexes-restored-offset-90000 | 385 | 6.04 | 63.78 | 2811.77 | 6107.26 | 9944.19 | 0.00 | 100.00 | — | OK |
| optimized-offset-0 | 7657 | 127.30 | 60.15 | 135.87 | 319.53 | 446.72 | 0.00 | 100.00 | — | OK |
| optimized-offset-90000 | 5121 | 84.97 | 60.27 | 205.03 | 474.66 | 673.06 | 0.00 | 100.00 | — | OK |

* k6 testRunDurationMs includes setup/teardown; tagged RPS is the k6 counter rate.
Verify creation using create-verification.json. A failed run is not a valid performance comparison.
