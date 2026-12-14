# Simulated I/O · Median results

| Clients | Route | Handler | Req/s | p50 ms | p95 ms | p99 ms |
|---:|---|---|---:|---:|---:|---:|
| 1 | DB query · 5 ms | Morph Go | 155 | 6.450 | 6.966 | 7.242 |
| 1 | DB query · 5 ms | TypeScript | 149 | 6.786 | 7.280 | 7.670 |
| 1 | Sequential queries · 3 × 5 ms | Morph Go | 56 | 17.980 | 18.488 | 19.167 |
| 1 | Sequential queries · 3 × 5 ms | TypeScript | 55 | 18.295 | 19.119 | 19.636 |
| 1 | Parallel queries · 3 × 5 ms | Morph Go | 154 | 6.460 | 7.014 | 7.409 |
| 1 | Parallel queries · 3 × 5 ms | TypeScript | 151 | 6.662 | 7.252 | 7.756 |
| 1 | External API · 40 ms | Morph Go | 24 | 42.240 | 42.957 | 43.035 |
| 1 | External API · 40 ms | TypeScript | 23 | 42.837 | 43.840 | 44.007 |
| 16 | DB query · 5 ms | Morph Go | 2,619 | 6.072 | 6.680 | 7.056 |
| 16 | DB query · 5 ms | TypeScript | 2,672 | 5.912 | 7.176 | 7.810 |
| 16 | Sequential queries · 3 × 5 ms | Morph Go | 901 | 17.756 | 18.742 | 19.099 |
| 16 | Sequential queries · 3 × 5 ms | TypeScript | 929 | 17.110 | 18.945 | 19.759 |
| 16 | Parallel queries · 3 × 5 ms | Morph Go | 2,660 | 5.999 | 6.520 | 6.917 |
| 16 | Parallel queries · 3 × 5 ms | TypeScript | 2,679 | 5.925 | 7.220 | 7.888 |
| 16 | External API · 40 ms | Morph Go | 377 | 42.340 | 43.688 | 43.982 |
| 16 | External API · 40 ms | TypeScript | 376 | 42.427 | 44.462 | 45.786 |
