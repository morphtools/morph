---
"@morphtools/core": patch
---

`morph dev` and `morph watch` use less CPU while nothing changes. The watcher now reads and hashes a source file again only when its size, modification time, mode or inode changed, or when the file changed in the last 2 seconds. Before, it read and hashed every Go file on each check, every 300 ms. In a test with 2,000 Go files, one idle check took about 7 ms instead of about 40 ms. A tool that writes a file in place and then sets its old modification time back, with the same size, is not seen, as in the build cache of the go command.
