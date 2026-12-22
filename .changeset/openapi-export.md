---
"@morphtools/core": patch
---

Add `morph openapi`, which writes an OpenAPI 3.1 document of your Go routes for API references and tools in other languages. Set `openapi` in `morph.config.json`, for example to `"public/openapi.json"`, and Morph keeps the document up to date with the other generated files. `morph check` then reports an old document. Go comments above route functions, types and fields become the descriptions in the document. Morph never replaces a file at that path that it did not write or that was edited, and reports `MORPH303` instead.
