// Mirrors internal/contract.Type. Go omits empty collections and zero lengths.
export interface Descriptor {
	kind: string;
	nullable?: boolean;
	codec?: "bigint" | "date";
	text?: boolean;
	fields?: readonly Field[];
	elem?: Descriptor;
	length?: number;
	values?: readonly string[];
}

interface Field {
	name: string;
	source: "path" | "query" | "json";
	optional?: boolean;
	type: Descriptor;
}

export interface Issue {
	path: (string | number)[];
	code: string;
	message: string;
}

// Issues for an integer outside the safe range of a 64-bit integer field without ,string. Go can
// send such a value to a fresh client, so a decode error with only these does not suggest to
// generate again. Go cannot send a value outside the range of any other type: there the client
// is stale, for example after Go widened int32 to int64.
const rangeIssues = new WeakSet<Issue>();

export function outOfRange(issue: Issue): boolean {
	return rangeIssues.has(issue);
}

// Where a value is: a JSON field, a path or query field, a slice or array item or the whole result.
type Place = "json" | "url" | "item" | "result";

// The Go change that allows a 64-bit integer above 2^53-1 at each place. See the Integers section
// of the type docs. A JSON field gets its own name in the tag, see largeInteger.
const largeIntegers: Record<Place, string> = {
	json: 'For larger values, use a Go struct field tagged json:"id,string". For TypeScript bigint, also add morph:"bigint".',
	url: 'For larger values, add morph:"bigint" to the Go field for TypeScript bigint, or use a Go string field.',
	item: 'For larger items, use []string with decimal text, or a slice of structs with a field tagged json:"value,string".',
	result: 'For larger values, return a struct with a field tagged json:"id,string", or a Go string.',
};

function largeInteger(place: Place, path: Issue["path"]): string {
	const key = path.at(-1);
	if (place !== "json" || typeof key !== "string") return largeIntegers[place];
	return `For larger values, use a Go struct field tagged json:${JSON.stringify(key + ",string")}. For TypeScript bigint, also add morph:"bigint".`;
}

const ranges = {
	int8: [-128, 127],
	uint8: [0, 255],
	int16: [-32768, 32767],
	uint16: [0, 65535],
	int32: [-2147483648, 2147483647],
	uint32: [0, 4294967295],
} as const;

const minInt64 = "-9223372036854775808";
const maxInt64 = "9223372036854775807";
const maxUint64 = "18446744073709551615";

function decimal(text: unknown, signed: boolean): text is string {
	if (typeof text !== "string" || !/^(?:0|-?[1-9]\d{0,19})$/.test(text)) return false;
	const negative = text.startsWith("-");
	if (negative && !signed) return false;
	const digits = negative ? text.slice(1) : text;
	const limit = !signed ? maxUint64 : negative ? minInt64.slice(1) : maxInt64;
	return digits.length < limit.length || (digits.length === limit.length && digits <= limit);
}

function timestamp(text: string): boolean {
	const match =
		/^(\d{4})-(0[1-9]|1[0-2])-(\d{2})T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,9})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/.exec(
			text
		);
	if (!match) return false;
	const year = Number(match[1]);
	const month = Number(match[2]);
	const day = Number(match[3]);
	const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
	const lastDay = month === 2 ? (leap ? 29 : 28) : [4, 6, 9, 11].includes(month) ? 30 : 31;
	return day >= 1 && day <= lastDay;
}

// Go rejects JSON text with a lone UTF-16 surrogate, and URL encoding would replace it.
const loneSurrogate = /[\uD800-\uDFFF]/u;

function segment(value: unknown): boolean {
	return typeof value === "string" && value !== "" && value !== "." && value !== ".." && value.isWellFormed();
}

// Checks a path field after its conversion. A catch-all is a list of segments: the required form
// needs at least one.
function checkPath(field: Field, value: unknown, path: Issue["path"], issues: Issue[]) {
	const fail = (at: Issue["path"], message: string) => issues.push({ path: at, code: "invalid_path", message });
	if (!Array.isArray(value)) {
		// A number from an int field is valid: its text is always a segment.
		if (!Number.isSafeInteger(value) && !segment(value)) fail(path, "Invalid path segment");
		return;
	}
	for (const [index, item] of value.entries()) {
		// An item that is not a string already has an issue.
		if (typeof item === "string" && !segment(item)) fail([...path, index], "Invalid path segment");
	}
	if (!field.optional && value.length === 0) fail(path, "Expected at least one path segment");
}

function validDate(value: unknown): value is Date {
	return value instanceof Date && value.getUTCFullYear() >= 0 && value.getUTCFullYear() <= 9999;
}

export function convert(
	type: Descriptor,
	value: unknown,
	direction: "encode" | "decode",
	issues: Issue[],
	path: Issue["path"] = [],
	place: Place = "result"
): unknown {
	const encode = direction === "encode";
	const fail = (message: string, range = false) => {
		const issue = { path, code: "invalid_type", message };
		if (range) rangeIssues.add(issue);
		issues.push(issue);
	};
	if (value === null && (type.nullable || type.kind === "slice")) return null;
	if (typeof value === "string" && loneSurrogate.test(value)) return fail("Invalid Unicode text");

	switch (type.kind) {
		case "struct": {
			if (!value || typeof value !== "object" || Array.isArray(value)) return fail("Expected an object");
			const fields = type.fields ?? [];
			const result: Record<string, unknown> = Object.create(null);
			if (encode) {
				for (const key of Object.keys(value)) {
					if (!fields.some((field) => field.name === key)) {
						issues.push({ path: [...path, key], code: "unknown_field", message: "Unknown field" });
					}
				}
			}
			for (const field of fields) {
				const key = field.name;
				const item = Object.hasOwn(value, key) ? (value as Record<string, unknown>)[key] : undefined;
				const child = [...path, key];
				if (item === undefined) {
					if (!field.optional) issues.push({ path: child, code: "required", message: "Required field" });
					continue;
				}
				// An optional list is left out when it is nil, so it is never null. An optional pointer
				// has a type that is not nullable.
				if (item === null && field.optional && field.source !== "path" && field.type.kind === "slice") {
					issues.push({ path: child, code: "invalid_type", message: "Expected an array" });
					continue;
				}
				const at = field.source === "json" ? "json" : "url";
				const converted = convert(field.type, item, direction, issues, child, at);
				if (field.source === "path" && converted !== undefined) checkPath(field, converted, child, issues);
				result[key] = converted;
			}
			return { ...result };
		}
		case "array":
		case "slice": {
			if (!Array.isArray(value) || !type.elem) return fail("Expected an array");
			if (type.kind === "array" && value.length !== (type.length ?? 0)) return fail("Incorrect array length");
			const items: unknown[] = [];
			for (let index = 0; index < value.length; index++) {
				items.push(convert(type.elem, value[index], direction, issues, [...path, index], "item"));
			}
			return items;
		}
		case "enum":
			if (typeof value === "string" && type.values?.includes(value)) return value;
			break;
		case "string":
			if (typeof value === "string") return value;
			break;
		case "bool":
			if (typeof value === "boolean") return value;
			break;
		case "float64":
			if (Number.isFinite(value)) return value;
			return fail("Expected a finite number (float64).");
		case "float32":
			if (typeof value === "number") {
				const rounded = Math.fround(value);
				if (Number.isFinite(rounded) && (value === 0 || rounded !== 0)) return value;
			}
			return fail("Expected 0 or a number with a magnitude from about 1.4e-45 to 3.4028235e38 (float32).");
		case "int64":
		case "uint64": {
			const signed = type.kind === "int64";
			if (!type.text) {
				const min = signed ? Number.MIN_SAFE_INTEGER : 0;
				if (typeof value === "number" && Number.isSafeInteger(value) && value >= min) return value;
				const rule = `Expected a safe integer between ${min} and ${Number.MAX_SAFE_INTEGER}`;
				// Only an integer outside the range is a range issue. A fraction or another type is a
				// wrong type, which a stale client can cause, so it gets no hint about larger values.
				// In a response, Go sends only values of the field type, so a safe integer that is out
				// of range, such as -1 for uint64, also means a stale client.
				const range = Number.isInteger(value) && (encode || Math.abs(value as number) > Number.MAX_SAFE_INTEGER);
				// An input form shows the message of a JSON field, so it stays short there. A path or
				// query value comes from the URL, so the Go change helps more than the range alone.
				if (encode && place !== "url") return fail(rule + ".", range);
				return fail(range ? `${rule} (${type.kind}). ${largeInteger(place, path)}` : `${rule} (${type.kind}).`, range);
			}
			const bigint = type.codec === "bigint";
			if (encode && bigint && typeof value !== "bigint") return fail("Expected a bigint");
			const text = encode && bigint ? String(value) : value;
			if (decimal(text, signed)) return !encode && bigint ? BigInt(text) : text;
			const expected = encode && bigint ? "a bigint" : "a decimal string";
			return fail(
				`Expected ${expected} between ${signed ? minInt64 : 0} and ${signed ? maxInt64 : maxUint64} (${type.kind}).`
			);
		}
		case "time": {
			if (encode && type.codec === "date") return validDate(value) ? value.toISOString() : fail("Invalid Date");
			if (typeof value !== "string" || !timestamp(value)) break;
			if (type.codec !== "date") return value;
			const date = new Date(value.replace(/(\.\d{3})\d+/, "$1"));
			if (validDate(date)) return date;
			break;
		}
		default:
			if (Object.hasOwn(ranges, type.kind)) {
				const [min, max] = ranges[type.kind as keyof typeof ranges];
				if (typeof value === "number" && Number.isInteger(value) && value >= min && value <= max) return value;
				return fail(`Expected an integer between ${min} and ${max} (${type.kind}).`);
			}
	}
	return fail(`Invalid ${type.kind} value`);
}
