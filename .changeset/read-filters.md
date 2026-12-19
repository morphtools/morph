---
"@morphtools/core": patch
"@morphtools/tanstack": patch
"@morphtools/swr": patch
---

`GET` operations have new methods to refresh the cache of every input of a route after a write, without the internal shape of the read key.

- `@morphtools/tanstack`: `queryFilter()` gives a query filter for `invalidateQueries`, `refetchQueries`, `removeQueries`, `setQueriesData` and the other filter methods, for example `client.invalidateQueries(api.posts.list.queryFilter())`.
- `@morphtools/swr`: `swrFilter()` gives a key filter for the `mutate` function of `useSWRConfig`, for example `mutate(api.posts.list.swrFilter())`.
- `@morphtools/core`: `readKeyPrefix()` gives the first three items of every read key of the operation, for example `["morph", "read", "posts.list"]`.
