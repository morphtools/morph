import { Code, type LineMarks } from "./code";
import { Pane, Terminal } from "./pane";
import { Scenarios } from "./scenarios";

type Scenario = {
	title: string;
	summary: string;
	go: { title: string; file: string; code: string; marks: LineMarks };
	ts: { title: string; file: string; status: string; code: string; marks?: LineMarks };
	terminal: string;
};

// Transcripts come from a real session of `npm run dev`, which runs `go tool morph dev`.
const scenarios: Scenario[] = [
	{
		title: "Add a field",
		summary: "The TypeScript type gets it too.",
		go: {
			title: "You edit",
			file: "api/posts/[id]/byId.go",
			code: `type Post struct {
	ID    string \`json:"id"\`
	Title string \`json:"title"\`
	Likes int32  \`json:"likes"\`
}`,
			marks: { 4: "add" },
		},
		ts: {
			title: "Morph updates",
			file: "src/morph/operations.ts",
			status: "0.6 seconds later",
			code: `export type Post = { "id": string; "title": string; };
export type Post = { "id": string; "title": string; "likes": number; };`,
			marks: { 1: "del", 2: "add" },
		},
		terminal: "$ npm run dev\nsrc/morph/operations.ts",
	},
	{
		title: "Rename the file",
		summary: "The Go function follows, and TypeScript flags calls to the old name.",
		go: {
			title: "You rename",
			file: "byId.go to getPost.go",
			code: `// morph:GET
func byId(r *http.Request, in ByIdInput) (Post, error) {
func getPost(r *http.Request, in GetPostInput) (Post, error) {
	return findPost(r.Context(), in.ID)
}`,
			marks: { 2: "del", 3: "add" },
		},
		ts: {
			title: "You call",
			file: "app/posts/post-title.tsx",
			status: "0.6 seconds later",
			code: `await api.posts.byId({ id: "p1" });
await api.posts.getPost({ id: "p1" });`,
			marks: { 1: "del", 2: "add" },
		},
		terminal:
			"$ npm run dev\nsrc/app/api/posts/[id]/getPost.go\nsrc/app/api/posts/[id]/route.go\nsrc/morph/operations.ts",
	},
	{
		title: "Add an endpoint",
		summary: "Create a file and the route is live.",
		go: {
			title: "You create",
			file: "api/ping/read.go",
			code: `package route

import "net/http"

// morph:GET
func read(r *http.Request) (string, error) {
	return "pong", nil
}`,
			marks: { 5: "add" },
		},
		ts: {
			title: "You call",
			file: "app/status.tsx",
			status: "0.6 seconds later",
			code: "await api.ping.read();",
			marks: { 1: "add" },
		},
		terminal: "$ npm run dev\nsrc/app/api/ping/route.go\nsrc/morph/operations.ts",
	},
	{
		title: "Make a mistake",
		summary: "You see the line and the fix. The last good version stays.",
		go: {
			title: "You edit",
			file: "api/posts/[id]/byId.go",
			code: `type Post struct {
	ID    string \`json:"id"\`
	Count int64  \`json:"count"\`
	Title string \`json:"title"\`
}`,
			marks: { 3: "add" },
		},
		ts: {
			title: "Morph keeps",
			file: "src/morph/operations.ts",
			status: "Not changed",
			code: `export type Post = { "id": string; "title": string; };`,
		},
		terminal: `$ npm run dev
src/app/api/posts/[id]/byId.go:11:2 MORPH201 Post.Count: int64 requires a lossless JSON representation.
Use a JSON field with the string option, such as json:"id,string".
Bindings may be stale. Fix errors and run morph generate.`,
	},
];

export function Watcher() {
	return (
		<section id="watch" className="landing-container landing-section scroll-mt-0">
			<h2 className="display text-4xl sm:text-[3.25rem]">
				Save a file and <br />
				the rest keeps up
			</h2>
			<p className="lede">
				<code>morph dev</code> starts Next.js and watches your Go files. When you save, the route, the types and the
				client match your code again in about a second. There is nothing to register and no second terminal.
			</p>
			<Scenarios
				items={scenarios.map(({ title, summary, go, ts, terminal }) => ({
					title,
					summary,
					content: (
						<>
							<Pane kind="go" title={go.title} file={go.file}>
								<Code lang="go" code={go.code} marks={go.marks} />
							</Pane>
							<Pane kind="ts" title={ts.title} file={ts.file} status={ts.status} className="after-save">
								<Code lang="tsx" code={ts.code} marks={ts.marks} />
							</Pane>
							<Terminal text={terminal} className="after-save" />
						</>
					),
				}))}
			/>
		</section>
	);
}
