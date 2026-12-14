# Production load results

2026-12-14 · Apple M5 Pro · Linux aarch64 · 18 logical CPUs · Node v26.15.0 · Next.js 16.5.1 · go version go1.27.5 linux/arm64 · postgres (PostgreSQL) 18.7 (Debian 18.7-1.pgdg12+5)

1,692,246 measured requests. [Method and limitations](README.md) · [Round data](results.json)

## Fixed rate of 1,000 requests per second

![Application CPU and memory](resources.svg)

| Workload | Clients | Handler | Req/s | p50 ms | p95 ms | p99 ms | CPU ms/req | RSS MiB | Peak MiB |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|
| PostgreSQL lookup | Paced | Morph Go | 1,000 | 1.67 | 4.31 | 5.17 | 0.314 | 229.4 | 236.5 |
| PostgreSQL lookup | Paced | TypeScript | 1,000 | 1.72 | 4.63 | 6.05 | 0.330 | 268.1 | 291.6 |
| 64 rows + transformation | Paced | Morph Go | 1,000 | 1.68 | 4.37 | 5.58 | 0.344 | 232.7 | 243.8 |
| 64 rows + transformation | Paced | TypeScript | 1,000 | 1.72 | 4.92 | 6.12 | 0.382 | 269.6 | 269.8 |
| Prime count | Paced | Morph Go | 1,000 | 1.86 | 5.08 | 5.98 | 0.530 | 223.5 | 238.9 |
| Prime count | Paced | TypeScript | 1,000 | 1.84 | 5.11 | 5.92 | 0.510 | 263.2 | 269.4 |

## Concurrent clients

![Throughput and p99 by client count](capacity.svg)

| Workload | Clients | Handler | Req/s | p50 ms | p95 ms | p99 ms | CPU ms/req | RSS MiB | Peak MiB |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|
| PostgreSQL lookup | 100 | Morph Go | 19,986 | 4.75 | 8.45 | 11.27 | 0.081 | 298.6 | 299.9 |
| PostgreSQL lookup | 100 | TypeScript | 8,756 | 11.13 | 14.32 | 17.80 | 0.149 | 396.8 | 418.0 |
| PostgreSQL lookup | 500 | Morph Go | 16,036 | 28.81 | 50.08 | 61.09 | 0.105 | 335.0 | 362.6 |
| PostgreSQL lookup | 500 | TypeScript | 7,921 | 61.90 | 77.14 | 86.07 | 0.167 | 459.3 | 459.7 |
| PostgreSQL lookup | 1000 | Morph Go | 12,909 | 77.58 | 114.94 | 127.37 | 0.133 | 452.6 | 495.6 |
| PostgreSQL lookup | 1000 | TypeScript | 8,030 | 121.06 | 144.79 | 215.37 | 0.166 | 560.7 | 561.2 |
| 64 rows + transformation | 100 | Morph Go | 17,814 | 5.21 | 10.31 | 12.80 | 0.117 | 294.0 | 295.2 |
| 64 rows + transformation | 100 | TypeScript | 6,358 | 15.05 | 21.31 | 27.99 | 0.202 | 370.4 | 409.9 |
| 64 rows + transformation | 500 | Morph Go | 14,895 | 29.99 | 55.70 | 75.06 | 0.134 | 364.0 | 367.0 |
| 64 rows + transformation | 500 | TypeScript | 6,166 | 78.25 | 97.20 | 107.11 | 0.215 | 479.5 | 484.4 |
| 64 rows + transformation | 1000 | Morph Go | 10,532 | 89.69 | 141.97 | 165.50 | 0.184 | 486.7 | 495.8 |
| 64 rows + transformation | 1000 | TypeScript | 6,156 | 159.97 | 187.81 | 231.29 | 0.212 | 571.1 | 572.5 |
| Prime count | 100 | Morph Go | 11,429 | 8.12 | 18.16 | 23.51 | 0.318 | 267.2 | 269.4 |
| Prime count | 100 | TypeScript | 2,895 | 33.63 | 39.04 | 64.11 | 0.357 | 301.0 | 305.0 |
| Prime count | 500 | Morph Go | 13,620 | 33.69 | 60.77 | 78.21 | 0.301 | 332.1 | 352.2 |
| Prime count | 500 | TypeScript | 2,940 | 166.53 | 193.42 | 206.23 | 0.344 | 333.5 | 355.8 |
| Prime count | 1000 | Morph Go | 13,108 | 69.76 | 118.15 | 163.30 | 0.322 | 477.6 | 482.0 |
| Prime count | 1000 | TypeScript | 2,931 | 339.93 | 371.13 | 451.05 | 0.350 | 374.9 | 377.4 |

## Sustained mixed workload at 1,000 clients

![Mixed workload p99 by window](stability.svg)

| Window | Go req/s | TypeScript req/s | Go p99 ms | TypeScript p99 ms |
|---|---:|---:|---:|---:|
| 0 to 5 s | 11,184 | 4,721 | 172.31 | 321.91 |
| 5 to 10 s | 11,589 | 4,435 | 158.34 | 357.94 |
| 10 to 15 s | 11,044 | 5,089 | 174.75 | 329.73 |
| 15 to 20 s | 10,723 | 5,821 | 166.17 | 225.97 |
| 20 to 25 s | 11,535 | 5,818 | 157.16 | 276.93 |
| 25 to 30 s | 12,006 | 6,090 | 140.41 | 216.03 |
