import { readFileSync } from "fs";

const url = process.argv[2] || "http://localhost:8080/api/execute";
const mode = process.argv[3] || "distinct";

const source = readFileSync(new URL("../examples/arvore_binaria.c", import.meta.url), "utf8");
const counts = [1, 4, 8, 16, 24, 32, 48, 64];

async function run(tag) {
  const start = performance.now();

  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ source: `${source}// ${tag}\n` }),
  });

  await res.text();

  return { ok: res.ok, cache: res.headers.get("x-cache"), seconds: (performance.now() - start) / 1000 };
}

for (const count of counts) {
  const tag = Date.now();

  if (mode === "cached") await run(tag);

  const start = performance.now();
  const results = await Promise.all(
    Array.from({ length: count }, (_, i) => run(mode === "distinct" ? `${tag} ${i}` : tag)),
  );
  const total = (performance.now() - start) / 1000;

  const slowest = Math.max(...results.map((r) => r.seconds));
  const refused = results.filter((r) => !r.ok).length;
  const countCacheByType = (status) => results.filter((r) => r.cache === status).length;

  console.log(count, total.toFixed(2), slowest.toFixed(2), refused, countCacheByType("MISS"), countCacheByType("SHARED"), countCacheByType("HIT"));
}
