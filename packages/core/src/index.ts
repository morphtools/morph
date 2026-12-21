import { convert, outOfRange, type Descriptor, type Issue } from "./codec.ts";

export type { Descriptor, Issue, JsonValue } from "./codec.ts";

export interface ServerConfig {
	origin: string;
	headers?: HeadersInit;
}

// Bump with internal/generate/typescript.go when the descriptor format changes incompatibly.
// Version 1 is the first published format: 0.1.4 and earlier releases have no contractVersion, so
// the format changes before the first release with it, such as competitors, need no bump.
const contractVersion = 1;

interface Spec<M extends string> {
	contractVersion: typeof contractVersion;
	name: string;
	method: M;
	path: string;
	// The routes that Next.js tries before path and that match some of its URLs, in the order in
	// which Next.js tries them, such as "/api/docs/search" next to "/api/docs/[...slug]".
	competitors?: readonly string[];
	input?: Descriptor;
	output: Descriptor;
}

type ParseResult<I> = { success: true; data: I } | { success: false; issues: Issue[] };
type ValidationError<I> = MorphError & {
	kind: "http";
	status: 422;
	code: "VALIDATION_FAILED";
	field: Extract<keyof I, string>;
};

export interface Schema<T> {
	readonly "~standard": {
		readonly version: 1;
		readonly vendor: "morph";
		readonly types?: { readonly input: T; readonly output: T };
		readonly validate: (value: unknown) => { value: T; issues?: undefined } | { issues: Issue[] };
	};
	"safeParse"(value: unknown): ParseResult<T>;
}

function schema<T>(check: (value: unknown, issues: Issue[]) => unknown): Schema<T> {
	function validate(value: unknown) {
		const issues: Issue[] = [];
		check(value, issues);
		return issues.length ? { issues } : { value: value as T };
	}

	return {
		"~standard": { version: 1, vendor: "morph", validate },
		"safeParse"(value) {
			const result = validate(value);
			return result.issues ? { success: false, issues: result.issues } : { success: true, data: result.value };
		},
	};
}

type ReadKey = readonly ["morph", "read", string, string];
type ReadKeyPrefix = readonly ["morph", "read", string];

export interface Operation<I, O, M extends string> {
	(input: I, options?: { signal?: AbortSignal }): Promise<O>;
	readonly method: M;
	readonly inputSchema: [I] extends [void] ? undefined : Schema<I>;
	readonly outputSchema: Schema<O>;
	readKey(input: I): ReadKey;
	/** The first three items of every read key of this operation, the same for each input. */
	readKeyPrefix(): ReadKeyPrefix;
	writeKey(): readonly ["morph", "write", string];
	isValidationError(error: unknown): error is ValidationError<I>;
}

export type InputOf<T> = T extends (input: infer I, ...args: never[]) => unknown ? I : never;
export type OutputOf<T> = T extends (...args: never[]) => Promise<infer O> ? O : never;

// A registered symbol, so that copies of this module recognize each other's errors.
const brand = Symbol.for("morphtools.error");

export class MorphError extends Error {
	declare readonly kind: "input" | "transport" | "http" | "decode";
	declare readonly status?: number;
	declare readonly code?: string;
	declare readonly field?: string;
	declare readonly issues?: Issue[];

	constructor(
		kind: MorphError["kind"],
		message: string,
		details: { status?: number; code?: string; field?: string; issues?: Issue[]; cause?: unknown } = {}
	) {
		super(message, details);
		this.name = "MorphError";
		this.kind = kind;
		if (details.status !== undefined) this.status = details.status;
		if (details.code !== undefined) this.code = details.code;
		if (details.field !== undefined) this.field = details.field;
		if (details.issues !== undefined) this.issues = details.issues;
		Object.defineProperty(this, brand, { value: true });
	}
}

// The errors that Morph creates. Checking `kind` narrows the other properties.
export type MorphFailure =
	| (MorphError & { readonly kind: "input"; readonly issues: Issue[] })
	| (MorphError & { readonly kind: "transport" })
	| (MorphError & { readonly kind: "http"; readonly status: number })
	| (MorphError & { readonly kind: "decode"; readonly status: number });

export function isMorphError(error: unknown): error is MorphFailure {
	return typeof error === "object" && error !== null && (error as { [brand]?: unknown })[brand] === true;
}

// HTTP errors received by an operation, mapped to its name. Only these can be validation errors.
const received = new WeakMap<MorphError, string>();

function serverOrigin(origin: string): string {
	const url = new URL(origin);
	if (!/^https?:\/\/[^/?#\\]+\/?$/i.test(origin) || url.username || url.password) {
		throw new TypeError("Expected an HTTP(S) origin");
	}
	return url.origin;
}

function httpError(status: number, text: string): MorphError {
	let payload: unknown;
	try {
		payload = JSON.parse(text);
	} catch {
		// A proxy or the platform can answer with a body that is not JSON.
	}
	if (payload && typeof payload === "object" && "error" in payload) {
		const error = payload.error;
		if (
			error &&
			typeof error === "object" &&
			"code" in error &&
			typeof error.code === "string" &&
			"message" in error &&
			typeof error.message === "string"
		) {
			const details = { status, code: error.code };
			if (!("field" in error)) return new MorphError("http", error.message, details);
			if (typeof error.field === "string")
				return new MorphError("http", error.message, { ...details, field: error.field });
		}
	}
	return new MorphError("http", `HTTP ${status}`, { status });
}

async function send(url: string, init: RequestInit) {
	try {
		const response = await fetch(url, init);
		return { status: response.status, ok: response.ok, text: await response.text() };
	} catch (cause) {
		init.signal?.throwIfAborted();
		if (cause instanceof Error && cause.name === "AbortError") throw cause;
		throw new MorphError("transport", "Request failed", { cause });
	}
}

// Next.js matches a URL with the routes of the app in a fixed order, and the first route that
// matches serves it. At the first segment where two route paths differ, it tries a static segment
// before [name], [name] before [...name] and [...name] before [[...name]]. It compares static
// segments with the URL as the client sends it, with encoded items. internal/contract/route.go in
// the Go module has the same rules.
function rank(segment: string): number {
	if (!segment.startsWith("[") || !segment.endsWith("]")) return 0;
	if (segment.startsWith("[[...") && segment.endsWith("]]")) return 3;
	return segment.startsWith("[...") ? 2 : 1;
}

// The interception markers in the order in which Next.js looks for them.
const markers = ["(..)(..)", "(.)", "(..)", "(...)"];

// The marker of an intercepting segment: a marker followed by a dynamic segment, such as (.)[id].
// Next.js matches it with one URL segment that starts with the marker and has more after it.
function intercepting(segment: string): string | undefined {
	const marker = markers.find((prefix) => segment.startsWith(prefix));
	return marker !== undefined && rank(segment.slice(marker.length)) > 0 ? marker : undefined;
}

const segments = (route: string) => route.split("/").filter(Boolean);

// Whether the route matches the segments of a URL path. A static segment matches an equal segment,
// an intercepting segment such as (.)[id] one segment that starts with its marker and has more
// after it, [name] any segment, [...name] one or more and [[...name]] any number.
function matches(route: string[], url: string[]): boolean {
	for (const [index, part] of route.entries()) {
		const kind = rank(part);
		if (kind === 3) return true;
		if (kind === 2) return url.length > index;
		const item = url[index];
		if (item === undefined) return false;
		const marker = intercepting(part);
		if (marker !== undefined ? item.length <= marker.length || !item.startsWith(marker) : kind === 0 && part !== item)
			return false;
	}
	return url.length === route.length;
}

// A stable cache key for input that does not pass validation. It never starts with "/".
function invalidKey(input: unknown): string {
	try {
		return (
			"invalid:" + JSON.stringify(input, (_key, value: unknown) => (typeof value === "bigint" ? `${value}n` : value))
		);
	} catch {
		return "invalid:";
	}
}

export function operation<I, O, M extends string>(spec: Spec<M>, config?: ServerConfig): Operation<I, O, M> {
	if (spec.contractVersion !== contractVersion) {
		throw new Error(
			"The generated Morph client is out of date or @morphtools/core and the Go tool have different versions. Run morph check with your package manager, such as npx morph check. Match the versions, then run morph generate."
		);
	}
	const origin = config ? serverOrigin(config.origin) : "";
	if (!/^\/(?![/\\])/.test(spec.path)) throw new TypeError("Expected an absolute route path");
	const fields = spec.input?.fields ?? [];
	const hasBody = fields.some((field) => field.source === "json");
	const route = segments(spec.path);

	// The segments of the URL path. Each [name], [...name] or [[...name]] segment takes its encoded
	// values. An optional catch-all without values leaves out its segment.
	function url(data: Record<string, unknown>): string[] {
		return route.flatMap((part) => {
			if (rank(part) === 0) return [part];
			const name = part.replace(/[[\].]/g, "");
			// Own properties only: an absent optional catch-all such as [[...toString]] must not read
			// a member of Object.prototype.
			const value = Object.hasOwn(data, name) ? data[name] : [];
			return (Array.isArray(value) ? value : [value]).map((item) => encodeURIComponent(String(item)));
		});
	}

	function encode(value: unknown, issues: Issue[]) {
		if (!spec.input) {
			if (value !== undefined) issues.push({ path: [], code: "unexpected_input", message: "Expected no input" });
			return {};
		}
		const data = convert(spec.input, value, "encode", issues) as Record<string, unknown>;
		if (issues.length || !spec.competitors) return data;
		// Next.js serves the URL with the first competing route that matches it. The issue is at the
		// field of the first segment where that route is more specific. A route that Next.js tries
		// first by the name of an intercepting segment, such as (.)[id] before (.)photo, takes every
		// URL, and the issue is at the input.
		const path = url(data);
		const other = spec.competitors.find((competitor) => matches(segments(competitor), path));
		if (other !== undefined) {
			const parts = segments(other);
			const at = route.findIndex((part, index) => rank(part) !== rank(parts[index] ?? ""));
			const part = route[at];
			const field = part !== undefined && rank(part) > 0 ? [part.replace(/[[\].]/g, "")] : [];
			issues.push({ path: field, code: "invalid_path", message: `Next.js sends this URL to the route ${other}` });
		}
		return data;
	}

	function request(input: I): { issues: Issue[] } | { path: string; body: Record<string, unknown> } {
		const issues: Issue[] = [];
		const data = encode(input, issues);
		if (issues.length) return { issues };
		const query = new URLSearchParams();
		const body: Record<string, unknown> = Object.create(null);
		const parts = url(data);
		let path = "/" + parts.join("/");
		// With trailingSlash: true, Next.js redirects a URL whose last segment, as sent, looks like a
		// file name, such as /api/v1.0/, to the URL without the slash, so the slash stays out.
		const last = parts.at(-1);
		if (last !== undefined && spec.path.endsWith("/") && !/^[^/]+\.\w+$/.test(last)) path += "/";
		for (const { name, source } of fields) {
			if (!Object.hasOwn(data, name)) continue;
			const value = data[name];
			// A query list repeats its key once per item. An empty list sends no key.
			if (source === "query") {
				for (const item of Array.isArray(value) ? value : [value]) query.append(name, String(item));
			}
			if (source === "json") body[name] = value;
		}
		query.sort();
		const search = query.toString();
		if (search) path += "?" + search;
		return { path, body };
	}

	async function call(input: I, options?: { signal?: AbortSignal }): Promise<O> {
		const built = request(input);
		if ("issues" in built) throw new MorphError("input", "Invalid input", { issues: built.issues });
		if (!config && typeof location === "undefined") {
			throw new MorphError(
				"transport",
				"This api uses relative URLs, so it runs only in the browser. In server code, call createServerApi with your origin"
			);
		}
		const headers = new Headers(config?.headers);
		const init: RequestInit = { method: spec.method, headers, redirect: "error" };
		if (config) init.cache = "no-store";
		if (options?.signal) init.signal = options.signal;
		if (hasBody) {
			headers.set("Content-Type", "application/json");
			init.body = JSON.stringify(built.body);
		}
		const { status, ok, text } = await send(origin + built.path, init);
		if (!ok) {
			const error = httpError(status, text);
			received.set(error, spec.name);
			throw error;
		}
		if (status !== 200 && status !== 201) {
			throw new MorphError("decode", "Unexpected response status", { status });
		}
		let payload: unknown;
		try {
			payload = JSON.parse(text);
		} catch (cause) {
			throw new MorphError("decode", "Invalid JSON response", { status, cause });
		}
		const issues: Issue[] = [];
		const output = convert(spec.output, payload, "decode", issues);
		if (issues.length) {
			// A common cause is a client that was generated before a change of the Go route. An integer
			// outside the safe range of a 64-bit field or a very deep value comes from the route itself, and
			// the issues say why.
			const message = issues.every(outOfRange)
				? "Invalid response: a value is outside the limits of the client. See the issues."
				: "Invalid response. If the Go route changed, run morph generate.";
			throw new MorphError("decode", message, { status, issues });
		}
		return output as O;
	}

	return Object.assign(call, {
		method: spec.method,
		inputSchema: (spec.input ? schema<I>(encode) : undefined) as Operation<I, O, M>["inputSchema"],
		outputSchema: schema<O>((value, issues) => convert(spec.output, value, "encode", issues)),
		readKey(input: I): ReadKey {
			const built = request(input);
			return ["morph", "read", spec.name, "path" in built ? built.path : invalidKey(input)];
		},
		readKeyPrefix: (): ReadKeyPrefix => ["morph", "read", spec.name],
		writeKey: () => ["morph", "write", spec.name] as const,
		isValidationError(error: unknown): error is ValidationError<I> {
			return (
				isMorphError(error) &&
				received.get(error) === spec.name &&
				error.kind === "http" &&
				error.status === 422 &&
				error.code === "VALIDATION_FAILED" &&
				fields.some(({ name }) => name === error.field)
			);
		},
	});
}
