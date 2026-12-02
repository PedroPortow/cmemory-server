# CMemory

Servidor do **CMemory: Visualizador Didático de Execução e Memória para Programas em Linguagem C**, Trabalho de Conclusão de Curso em Ciência da Computação (UFPel).

## Como funciona

```
cliente ── POST /api/execute ──▶ API Go ──▶ cache (Redis)
                                   │
                                   ▼
                          pool de contêineres Docker
                          gcc ─▶ gdb + Python ─▶ programa + rastreador de heap
```

1. **API (Go).** Valida e deduplica a requisição, consulta o cache e reserva um contêiner livre do pool.
2. **Compilação.** `gcc -g -Wall -Wextra` liga o programa ao rastreador de heap com `-Wl,--wrap=malloc,calloc,free`.
3. **Rastreador de heap (C).** Intercepta `malloc`, `calloc` e `free` e mantém uma tabela com endereço, tamanho, origem e estado de cada bloco.
4. **Captura (Python no GDB).** Executa `step` até o fim do programa e, a cada passo, lê frames, variáveis locais e argumentos, variáveis estáticas e a tabela de blocos. Os blocos recebem tipo a partir dos ponteiros que apontam para eles.
5. **Resposta.** O rastro completo é devolvido em JSON compactado com gzip, rastros sem erro ficam cacheados no redis.

## Isolamento e limites

Cada contêiner do pool roda com:

- rede desativada (`--network none`), sistema de arquivos somente leitura e usuário sem privilégios;
- todas as *capabilities* removidas e `no-new-privileges`;
- 512 MB de memória, 1 CPU e no máximo 64 processos.

## Rodando localmente

Requisitos: Go 1.26+, Docker e, opcionalmente, Redis.

```bash
make sandbox-image   # imagem tcc-sandbox:dev com gcc, gdb e o rastreador
make run             # sobe a API em :8080 com um contêiner
```

Variáveis de ambiente:

| Variável          | Uso                                                              |
| ----------------- | ---------------------------------------------------------------- |
| `REDIS_ADDR`      | Endereço do Redis. Vazio desativa o cache.                       |
| `ALLOWED_ORIGINS` | Origens CORS extras, separadas por vírgula (localhost:5173 já é permitido). |
| `POOL_SIZE`       | Número de contêineres no pool (`make run` usa 1).                |

## Estrutura

```
cmd/server/          ponto de entrada da API
internal/api/        rotas, CORS e deduplicação de requisições com singleflight
internal/execution/  pool de contêineres, execução e cache
gdb/python/          script de captura executado dentro do GDB
tracker/             rastreador de heap (wrappers de malloc/calloc/free)
examples/            programas C usados na validação
benchmark/           scripts de medição de tempo, tamanho e concorrência
deploy/              Caddy, systemd e scripts de deploy da VPS
```

## Limitações

- Apenas um arquivo-fonte, sem `scanf` ou *threads*.
- `realloc`, `aligned_alloc` e alocações internas da libc (como `strdup`) não são rastreadas.
- Variáveis `static` declaradas dentro de blocos internos (laços, condicionais) não aparecem.
- Uniões não são expandidas e blocos apontados só por `void *` ficam sem conteúdo.

A discussão completa está no texto do TCC.

## Licença

[MIT](LICENSE)
