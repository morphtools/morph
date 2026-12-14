import { convert, type Descriptor, type Issue } from "./codec.ts";

export interface ServerConfig {
	origin: string;
	headers?: HeadersInit;
}

interface Spec<M extends string> {
	name: string;
	method: M;
	path: string;
	basePath?: string;
	input?: Descriptor;
	output: Descriptor;
}

type ParseResult<I> = { success: true; data: I } | { success: false; issues: Issue[] };
type ValidationError<I> = MorphError & { status: 422; code: "VALIDATION_FAILED"; field: Extract<keyof I, string> };

export interface Schema<T> {
	readonly "~standard": {
		readonly version: 1;
		readonly vendor: "morph";
		readonly types?: { readonly input: T; readonly output: T };
		readonly validate: (value: unknown) => { value: T; issues?: undefined } | { issues: Issue[] };
	};
	"safeParse"(value: unknown): ParseResult<T>;
}

function schema<T>(descriptor: Descriptor): Schema<T> {
	function validate(value: unknown) {
		const issues: Issue[] = [];
		convert(descriptor, value, "encode", issues);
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

export interface Operation<I, O, M extends string> {
	(input: I, options?: { signal?: AbortSignal }): Promise<O>;
	readonly method: M;
	readonly inputSchema: [I] extends [void] ? undefined : Schema<I>;
	readonly outputSchema: Schema<O>;
	readKey(input: I): readonly ["morph", "read", string, string];
	writeKey(): readonly ["morph", "write", string];
	isValidationError(error: unknown): error is ValidationError<I>;
}

export type InputOf<T> = T extends (input: infer I, ...args: never[]) => unknown ? I : never;
export type OutputOf<T> = T extends (...args: never[]) => Promise<infer O> ? O : never;

export class MorphError extends Error {
	readonly kind: "input" | "transport" | "http" | "decode";
	readonly status?: number;
	readonly code?: string;
	readonly field?: string;
	readonly issues?: Issue[];

	constructor(
		kind: MorphError["kind"],
		message: string,
		details: { status?: number; code?: string; field?: string; issues?: Issue[]; cause?: unknown } = {}
	) {
		super(message, details);
		this.name = "MorphError";
		this.kind = kind;
		Object.assign(this, details);
	}
}

export function isMorphError(error: unknown): error is MorphError {
	return error instanceof MorphError;
}

function serverOrigin(origin: string): string {
	const url = new URL(origin);
	if (!/^https?:\/\/[^/?#\\]+\/?$/i.test(origin) || url.username || url.password) {
		throw new TypeError("Expected an HTTP(S) origin");
	}
	return url.origin;
}

function httpError(status: number, payload: unknown): MorphError {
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
	let response: Response;
	let text: string;
	try {
		response = await fetch(url, init);
		text = await response.text();
	} catch (cause) {
		init.signal?.throwIfAborted();
		if (cause instanceof Error && cause.name === "AbortError") throw cause;
		throw new MorphError("transport", "Request failed", { cause });
	}
	const { status } = response;
	let payload: unknown;
	try {
		payload = JSON.parse(text);
	} catch (cause) {
		if (response.ok) throw new MorphError("decode", "Invalid JSON response", { status, cause });
	}

	return { status, payload, ok: response.ok };
}

export function operation<I, O, M extends string>(spec: Spec<M>, config?: ServerConfig): Operation<I, O, M> {
	const origin = config ? serverOrigin(config.origin) : "";
	const route = (spec.basePath ?? "").replace(/\/+$/, "") + spec.path;
	if (!/^\/(?![/\\])/.test(route)) throw new TypeError("Expected an absolute route path");
	const fields = spec.input?.fields ?? [];
	const hasBody = fields.some((field) => field.source === "json");
	const failures = new WeakSet<MorphError>();

	function encode(value: unknown, issues: Issue[]) {
		if (spec.input) return convert(spec.input, value, "encode", issues) as Record<string, unknown>;
		if (value !== undefined) issues.push({ path: [], code: "unexpected_input", message: "Expected no input" });
		return {};
	}

	function request(input: I) {
		const issues: Issue[] = [];
		const data = encode(input, issues);
		if (issues.length) throw new MorphError("input", "Invalid input", { issues });
		const query = new URLSearchParams();
		const body: Record<string, unknown> = Object.create(null);
		let path = route;
		for (const { name, source } of fields) {
			if (!Object.hasOwn(data, name)) continue;
			const value = data[name];
			if (source === "path") path = path.replace(`[${name}]`, encodeURIComponent(String(value)));
			if (source === "query") query.set(name, String(value));
			if (source === "json") body[name] = value;
		}
		query.sort();
		if (query.size) path += "?" + query.toString();
		return { path, body };
	}

	async function call(input: I, options?: { signal?: AbortSignal }): Promise<O> {
		const { path, body } = request(input);
		const headers = new Headers(config?.headers);
		const init: RequestInit = { method: spec.method, headers, redirect: "error" };
		if (config) init.cache = "no-store";
		if (options?.signal) init.signal = options.signal;
		if (hasBody) {
			headers.set("Content-Type", "application/json");
			init.body = JSON.stringify(body);
		}
		const { payload, status, ok } = await send(origin + path, init);
		if (!ok) {
			const error = httpError(status, payload);
			failures.add(error);
			throw error;
		}
		if (status !== 200 && status !== 201) {
			throw new MorphError("decode", "Unexpected response status", { status });
		}
		const issues: Issue[] = [];
		const output = convert(spec.output, payload, "decode", issues);
		if (issues.length) throw new MorphError("decode", "Invalid response", { status, issues });
		return output as O;
	}

	return Object.assign(call, {
		method: spec.method,
		inputSchema: (spec.input ? schema<I>(spec.input) : undefined) as Operation<I, O, M>["inputSchema"],
		outputSchema: schema<O>(spec.output),
		readKey: (input: I) => ["morph", "read", spec.name, request(input).path] as const,
		writeKey: () => ["morph", "write", spec.name] as const,
		isValidationError(error: unknown): error is ValidationError<I> {
			return (
				isMorphError(error) &&
				failures.has(error) &&
				error.kind === "http" &&
				error.status === 422 &&
				error.code === "VALIDATION_FAILED" &&
				fields.some(({ name }) => name === error.field)
			);
		},
	});
}
