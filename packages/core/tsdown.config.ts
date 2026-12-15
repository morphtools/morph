import { defineConfig } from "tsdown";

export default defineConfig({
	entry: ["src/index.ts"],
	format: ["esm"],
	platform: "neutral",
	clean: true,
	sourcemap: true,
	dts: true,
	exports: { devExports: true },
});
