# Next acceptance fixture

Run from the web app with generated bindings and installed dependencies. Build with no server listening, then start a single local instance.

```sh
export MORPH_FIXTURE=1 MORPH_ORIGIN=http://127.0.0.1:3100
pnpm build
pnpm start --hostname 127.0.0.1 --port 3100
```

In a second terminal, run the tests in order. The browser test requires the Playwright package and its Chromium binary. Stop Next after the run.

```sh
export MORPH_ORIGIN=http://127.0.0.1:3100
node --test tests/http.mjs
node --test tests/browser.mjs
node tests/latency.mjs
```

Use a dedicated instance. The tests count requests and update in-memory titles. Restarting the Go process resets both. The fixture accepts the cookie `morph_session=alice` (owner of p1) or `morph_session=bob` (owner of p2). Both can read either post. Open `/morph-test` with that cookie to test the editor manually. Never enable fixture mode on a public server.
