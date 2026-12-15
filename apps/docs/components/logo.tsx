import type { ComponentProps } from "react";

export const markPath =
	"M49.732 30.5L53.514 23.95H91.449V72.05H53.514L36.872 43.225A9.55 9.55 0 1 0 36.872 52.775L37.896 51L45.844 64.766A24.05 24.05 0 1 1 49.429 35.975L61.885 57.55H76.949V38.45H61.885L58.104 45Z";

export function Logo(props: ComponentProps<"svg">) {
	return (
		<svg viewBox="4 22 88 52" fill="currentColor" aria-hidden="true" {...props}>
			<path d={markPath} />
		</svg>
	);
}
