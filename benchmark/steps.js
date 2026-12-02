import { gzipSync } from "zlib";

const url = process.argv[2] || "http://localhost:8080/api/execute";

const loops = ["i < 100", "i < 1000", "i < 5000", "i < 10000"];

for (const loop of loops) {
  const source = `#include <stdio.h>

int main(void) {
  int soma = 0;
  for (int i = 0; ${loop}; i++) {
    soma += i;
  }
  printf("%d\\n", soma);
  return 0;
}
// ${Date.now()}
`;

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

  console.log(loop, trace.steps.length, seconds.toFixed(2), kb.toFixed(1), trace.status, trace.diagnostics ?? "");
}
