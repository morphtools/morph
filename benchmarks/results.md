# Median results

| Clients | Route | Handler | Req/s | p50 ms | p95 ms | p99 ms |
|---:|---|---|---:|---:|---:|---:|
| 1 | Small JSON | Morph Go | 11,011 | 0.086 | 0.119 | 0.175 |
| 1 | Small JSON | TypeScript | 10,482 | 0.089 | 0.114 | 0.232 |
| 1 | Sum 256 integers | Morph Go | 8,938 | 0.107 | 0.139 | 0.204 |
| 1 | Sum 256 integers | TypeScript | 9,184 | 0.100 | 0.131 | 0.226 |
| 1 | List 256 items | Morph Go | 7,504 | 0.125 | 0.182 | 0.270 |
| 1 | List 256 items | TypeScript | 8,344 | 0.108 | 0.159 | 0.319 |
| 1 | Count primes | Morph Go | 3,509 | 0.274 | 0.342 | 0.413 |
| 1 | Count primes | TypeScript | 2,813 | 0.347 | 0.395 | 0.477 |
| 16 | Small JSON | Morph Go | 27,237 | 0.554 | 0.824 | 0.961 |
| 16 | Small JSON | TypeScript | 13,979 | 1.005 | 1.925 | 2.393 |
| 16 | Sum 256 integers | Morph Go | 22,727 | 0.657 | 1.082 | 1.342 |
| 16 | Sum 256 integers | TypeScript | 12,084 | 1.165 | 2.216 | 2.923 |
| 16 | List 256 items | Morph Go | 18,800 | 0.821 | 1.326 | 1.619 |
| 16 | List 256 items | TypeScript | 11,126 | 1.286 | 2.388 | 3.096 |
| 16 | Count primes | Morph Go | 19,151 | 0.808 | 1.132 | 1.349 |
| 16 | Count primes | TypeScript | 3,186 | 4.632 | 8.938 | 9.679 |
