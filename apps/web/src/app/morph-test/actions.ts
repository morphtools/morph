"use server";

import { serverApi } from "./server";

export async function renamePost(title: string) {
	const api = await serverApi();
	if (typeof title !== "string") return { ok: false, message: "Invalid title" } as const;
	try {
		const post = await api.posts.rename({ id: "p1", title });
		return { ok: true, post } as const;
	} catch (error) {
		if (api.posts.rename.isValidationError(error)) {
			return { ok: false, field: error.field, message: error.message } as const;
		}
		return { ok: false, message: "Could not save this post" } as const;
	}
}
