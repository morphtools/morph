import { highlight } from "fumadocs-core/highlight";

const languages = {
	go: {
		ink: "var(--go-ink)",
		types: ["storage.type.string.go", "storage.type.numeric.go", "storage.type.error.go", "support.type.builtin.go"],
	},
	tsx: {
		ink: "var(--ts-ink)",
		types: ["support.type", "entity.name.function", "support.function"],
	},
	json: { ink: "var(--ts-ink)", types: ["string.quoted.double", "constant.language"] },
};

function theme(lang: keyof typeof languages) {
	const { ink, types } = languages[lang];
	return {
		name: `morph-${lang}`,
		type: "light" as const,
		fg: "var(--foreground)",
		bg: "transparent",
		settings: [
			{
				scope: ["keyword", "storage.type", "storage.modifier", "comment", "keyword.operator.expression"],
				settings: { foreground: "var(--muted-foreground)" },
			},
			{ scope: ["keyword.operator"], settings: { foreground: "var(--foreground)" } },
			{ scope: ["string"], settings: { foreground: "var(--literal)" } },
			{ scope: types, settings: { foreground: ink } },
		],
	};
}

/** Highlights code at build time, in the colors of its language. */
export function Code({ code, lang }: { code: string; lang: keyof typeof languages }) {
	return highlight(code, {
		lang,
		theme: theme(lang),
		components: {
			pre: ({ children }) => (
				<pre className="landing-code" data-lang={lang} tabIndex={0}>
					{children}
				</pre>
			),
		},
	});
}
