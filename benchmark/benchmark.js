import { readFileSync } from "fs";
import { gzipSync } from "zlib";

const url = process.argv[2] || "http://localhost:8080/api/execute";

const examples = [
  "ponteiros",
  "recursao",
  "lista_encadeada",
  "arvore_binaria",
  "erro_vazamento",
  "erro_ponteiro_pendente",
  "erro_double_free",
  "erro_segfault",
];

for (const name of examples) {
  const source = readFileSync(new URL(`../examples/${name}.c`, import.meta.url), "utf8");

  const start = performance.now();
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ source }),
  });
  const json = await res.text();
  const seconds = (performance.now() - start) / 1000;

  const trace = JSON.parse(json);
  const kb = gzipSync(json).length / 1024;

  console.log(name, seconds.toFixed(2), kb.toFixed(1), trace.steps.length, trace.status, res.headers.get("x-cache"));
}
