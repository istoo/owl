// node --test site/: the Docker image's tags the docs name are tags a
// workflow writes. owl releases many times a day, and a Renovate user
// had a PR for each one (YaoFur on X). The Daily channel's docker-daily.yml
// was never added to this fork (it reads usemagpie.ai's daily feed, which
// owl does not deploy), so the docs name no daily tag.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";

const read = (p) => readFileSync(new URL(p, import.meta.url), "utf8");
const workflows = readdirSync(new URL("../.github/workflows/", import.meta.url))
  .filter((f) => /\.ya?ml$/.test(f))
  .map((f) => [f, read("../.github/workflows/" + f)]);

// the floating tags in the Tags row of the docs' table (a version's tags,
// 0.1.1150 and 0.1, are left out)
function tagsIn(page) {
  const row = read(page).split("\n").find((l) => /<tr><td><b>(Tags|标签|タグ)<\/b>/.test(l));
  assert.ok(row, page + ": no Tags row");
  return [...row.matchAll(/<code>([^<]+)<\/code>/g)].map((m) => m[1]).filter((c) => !/^\d/.test(c) && c !== "main").sort();
}

const pages = ["./public/docs/docker.html", "./public/docs/zh/docker.html", "./public/docs/ja/docker.html"];

test("every language's docs name the same tags", () => {
  const en = tagsIn(pages[0]);
  assert.ok(en.includes("stable"), "stable isn't in the Tags row: " + en);
  for (const p of pages.slice(1)) assert.deepEqual(tagsIn(p), en, p);
});

test("every tag the docs name is one a workflow writes", () => {
  for (const tag of tagsIn(pages[0])) {
    const by = workflows.filter(([, y]) => y.includes(`"$IMAGE:${tag}"`)).map(([f]) => f);
    assert.ok(by.length, `no workflow writes $IMAGE:${tag}`);
  }
});

