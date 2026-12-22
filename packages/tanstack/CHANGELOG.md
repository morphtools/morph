# @morphtools/tanstack

## 0.2.0

### Patch Changes

- Updated dependencies [[`088a5d0`](https://github.com/morphtools/morph/commit/088a5d0ac9afd2175926914daff063d5e200f0d2), [`6aa075a`](https://github.com/morphtools/morph/commit/6aa075af0f8201994a255bbd6bc66609326402f5)]:
  - @morphtools/core@0.2.0

## 0.1.16

### Patch Changes

- Updated dependencies [[`90ff6ff`](https://github.com/morphtools/morph/commit/90ff6ff0be949cbab9d515e33f4695f2c6c76e67)]:
  - @morphtools/core@0.1.16

## 0.1.15

### Patch Changes

- Updated dependencies [[`73bdae1`](https://github.com/morphtools/morph/commit/73bdae1a19c8a4687cedf9e3ef615b4ee6ad21b0)]:
  - @morphtools/core@0.1.15

## 0.1.14

### Patch Changes

- Updated dependencies [[`a6053f5`](https://github.com/morphtools/morph/commit/a6053f59d1ce0150a945ceced3c1c28c1e6887ae)]:
  - @morphtools/core@0.1.14

## 0.1.13

### Patch Changes

- Updated dependencies [[`7ab4fda`](https://github.com/morphtools/morph/commit/7ab4fda87859f0e360bae2088fc9f128bb0c7ee6)]:
  - @morphtools/core@0.1.13

## 0.1.12

### Patch Changes

- [#46](https://github.com/morphtools/morph/pull/46) [`b69a656`](https://github.com/morphtools/morph/commit/b69a6564041632eea7c06225c8120311bb0c770d) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - Add `morph adapter` to list, enable and disable the TanStack Query and SWR adapters. `morph adapter add tanstack` installs `@morphtools/tanstack` at the version of the Go tool and `@tanstack/react-query` when the app cannot resolve it, adds the adapter to `morph.config.json` and generates its files. `morph adapter remove` undoes it. The Morph section of `AGENTS.md` tells coding agents to use it.

- [#49](https://github.com/morphtools/morph/pull/49) [`bb9ddf8`](https://github.com/morphtools/morph/commit/bb9ddf8073ab0e216365deb8b1ba474f9552a41a) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - `GET` operations have new methods to refresh the cache of every input of a route after a write, without the internal shape of the read key.
  
  - `@morphtools/tanstack`: `queryFilter()` gives a query filter for `invalidateQueries`, `refetchQueries`, `removeQueries`, `setQueriesData` and the other filter methods, for example `client.invalidateQueries(api.posts.list.queryFilter())`.
  - `@morphtools/swr`: `swrFilter()` gives a key filter for the `mutate` function of `useSWRConfig`, for example `mutate(api.posts.list.swrFilter())`.
  - `@morphtools/core`: `readKeyPrefix()` gives the first three items of every read key of the operation, for example `["morph", "read", "posts.list"]`.
- Updated dependencies [[`b69a656`](https://github.com/morphtools/morph/commit/b69a6564041632eea7c06225c8120311bb0c770d), [`576abf8`](https://github.com/morphtools/morph/commit/576abf801abf2b0995db25acf47a2362dc46c663), [`bb9ddf8`](https://github.com/morphtools/morph/commit/bb9ddf8073ab0e216365deb8b1ba474f9552a41a), [`8ee40aa`](https://github.com/morphtools/morph/commit/8ee40aa6dae320779aa7cf9adaa53c97766de8ef)]:
  - @morphtools/core@0.1.12

## 0.1.11

### Patch Changes

- Updated dependencies [[`755676a`](https://github.com/morphtools/morph/commit/755676a46dcb7427d425b9607e534d8b6e40fe99)]:
  - @morphtools/core@0.1.11

## 0.1.10

### Patch Changes

- Updated dependencies [[`94ee15a`](https://github.com/morphtools/morph/commit/94ee15a7a620fd7a9a448aba3446adf3049c8df7)]:
  - @morphtools/core@0.1.10

## 0.1.9

### Patch Changes

- Updated dependencies [[`dca02de`](https://github.com/morphtools/morph/commit/dca02dec623e3f68b3e4d291735f9b4998d9b379)]:
  - @morphtools/core@0.1.9

## 0.1.8

### Patch Changes

- Updated dependencies [[`0270ab2`](https://github.com/morphtools/morph/commit/0270ab25f74d437ea0c6943d2456cf401f4789c5)]:
  - @morphtools/core@0.1.8

## 0.1.7

### Patch Changes

- Updated dependencies [[`d5f323f`](https://github.com/morphtools/morph/commit/d5f323f8c803ede85533d6d5151a75b5c6451f7d), [`56756ec`](https://github.com/morphtools/morph/commit/56756ec0d4d537fe4c6902bf404c8140a21f01bc), [`02b5b9c`](https://github.com/morphtools/morph/commit/02b5b9c6a26e21dca05830f64b4a1bd47cb4e89a), [`c3dddb4`](https://github.com/morphtools/morph/commit/c3dddb4fc51d5ee93731d36798af986ba4878502), [`181b2e9`](https://github.com/morphtools/morph/commit/181b2e943bef2c01ec277084aad39129c63cfbd5)]:
  - @morphtools/core@0.1.7

## 0.1.6

### Patch Changes

- Updated dependencies [[`49e132e`](https://github.com/morphtools/morph/commit/49e132e28d3467476bc2e0ad01ba8897cb752903), [`69772db`](https://github.com/morphtools/morph/commit/69772dbd8e6dc4e12c3122c9b05ef5e9dc193817), [`2236207`](https://github.com/morphtools/morph/commit/22362079c6fe94b651ade5bb6726766cf965b283)]:
  - @morphtools/core@0.1.6

## 0.1.5

### Patch Changes

- Updated dependencies [[`fb0ae9b`](https://github.com/morphtools/morph/commit/fb0ae9b1903d611c4f74a89228c88781b50a2950)]:
  - @morphtools/core@0.1.5

## 0.1.4

### Patch Changes

- Updated dependencies [[`dce8c7a`](https://github.com/morphtools/morph/commit/dce8c7a25c923f18deb01bec0cd66a24b9edd922), [`dce8c7a`](https://github.com/morphtools/morph/commit/dce8c7a25c923f18deb01bec0cd66a24b9edd922)]:
  - @morphtools/core@0.1.4

## 0.1.3

### Patch Changes

- Updated dependencies [[`3024dd1`](https://github.com/morphtools/morph/commit/3024dd10b07a1fd59bce16f61cf603c6200b106e), [`b27d546`](https://github.com/morphtools/morph/commit/b27d546f12907d7185f2f7faba09ebfb26ee9bac), [`f1ccb23`](https://github.com/morphtools/morph/commit/f1ccb231062a77231c1511174edb2acd0dbb9747), [`91285a2`](https://github.com/morphtools/morph/commit/91285a2774a4b724aff375bdc278a919b56f5408)]:
  - @morphtools/core@0.1.3

## 0.1.2

### Patch Changes

- Updated dependencies [[`f363781`](https://github.com/morphtools/morph/commit/f36378161b7922dfe68cfd6ae74cf4d37c5d5ed4), [`e451ac2`](https://github.com/morphtools/morph/commit/e451ac2208e6aebc60816c5f7bbdc94a4db2953e), [`c4996f3`](https://github.com/morphtools/morph/commit/c4996f39f54444a1e5d1d625dc3b8f5f5a8bdc6b), [`0f93f45`](https://github.com/morphtools/morph/commit/0f93f45e37d91abb7055bb5e1cca77b835ea1f46), [`e909abf`](https://github.com/morphtools/morph/commit/e909abfcc73e4bfdcc67d3e41df10ac210efdced)]:
  - @morphtools/core@0.1.2

## 0.1.1

### Patch Changes

- Updated dependencies [[`d8e4121`](https://github.com/morphtools/morph/commit/d8e41213b0f55f4947ed4a66b2aa5cefdce5522d), [`0922525`](https://github.com/morphtools/morph/commit/09225257bdbd350481ed91b88fb8ff0954242751), [`edce5dc`](https://github.com/morphtools/morph/commit/edce5dc5e46b551148694d00e2e469acefbe4cbf), [`faeee22`](https://github.com/morphtools/morph/commit/faeee227cbb69f2f497c89e222638414b8968c00), [`f1abbf1`](https://github.com/morphtools/morph/commit/f1abbf110cf54b1cee29b70d616907a0ea584eb4), [`0583820`](https://github.com/morphtools/morph/commit/05838203f2cd5229a5d06f1b3e66e8c9ded9c76b)]:
  - @morphtools/core@0.1.1

## 0.1.0

### Minor Changes

- [#4](https://github.com/morphtools/morph/pull/4) [`3baf670`](https://github.com/morphtools/morph/commit/3baf670d07d8b6777fa342071eed485d6cc05103) Thanks [@TheEdoRan](https://github.com/TheEdoRan)! - First public release of Morph: the typed client runtime, the SWR adapter and the TanStack Query adapter. The packages ship compiled ESM with type declarations and work in a Next.js app without extra configuration. The adapters declare `@morphtools/core` as a peer dependency, so an app has one copy of it. `@morphtools/swr` needs `swr` 2.3 or later, and `@morphtools/tanstack` needs `@tanstack/react-query` 5.62 or later.

### Patch Changes

- Updated dependencies [[`3baf670`](https://github.com/morphtools/morph/commit/3baf670d07d8b6777fa342071eed485d6cc05103), [`bf53fe0`](https://github.com/morphtools/morph/commit/bf53fe0ec3fc8d8bb954925267bed5ab72a4f220), [`7b29ba8`](https://github.com/morphtools/morph/commit/7b29ba881231d1ef309801f6d24ca9c48c6d903c), [`1891efb`](https://github.com/morphtools/morph/commit/1891efb21416e21ad3196ea8e9c0b44d1e9f987e)]:
  - @morphtools/core@0.1.0
