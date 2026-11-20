#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define HEAP_TRACKER_MAX_BLOCKS 4096

enum heap_origin { HEAP_MALLOC, HEAP_CALLOC };

typedef struct {
  enum heap_origin origin;
  int freed;
  void *ptr;
  size_t size;
} heap_block_t;

// um bloco por alocação, na ordem em que aconteceram. O gdb lê essa tabela a
// cada passo.
heap_block_t __heap_blocks[HEAP_TRACKER_MAX_BLOCKS];
size_t __heap_block_count = 0;
size_t __heap_blocks_dropped = 0;

void *__real_malloc(size_t size);
void *__real_calloc(size_t count, size_t size);
void __real_free(void *ptr);

static void record_block(enum heap_origin origin, void *ptr, size_t size) {
  if (ptr == NULL) {
    return;
  }
  if (__heap_block_count == HEAP_TRACKER_MAX_BLOCKS) {
    __heap_blocks_dropped++;
    return;
  }
  __heap_blocks[__heap_block_count++] =
      (heap_block_t){.origin = origin, .ptr = ptr, .size = size};
}

void *__wrap_malloc(size_t size) {
  void *ptr = __real_malloc(size);
  record_block(HEAP_MALLOC, ptr, size);
  return ptr;
}

void *__wrap_calloc(size_t count, size_t size) {
  void *ptr = __real_calloc(count, size);
  size_t total = size != 0 && count > SIZE_MAX / size ? 0 : count * size;
  record_block(HEAP_CALLOC, ptr, total);
  return ptr;
}

void __wrap_free(void *ptr) {
  // de trás pra frente: o endereço pode ter sido reusado e só o bloco mais
  // novo está vivo. No double free nenhum bloco vivo bate e nada muda.
  for (size_t i = __heap_block_count; i-- > 0;) {
    if (__heap_blocks[i].ptr == ptr && !__heap_blocks[i].freed) {
      __heap_blocks[i].freed = 1;
      break;
    }
  }

  __real_free(ptr);
}

// roda antes da main e tira o buffer do stdout. A saída vai para um arquivo e
// precisa estar visível em cada passo.
__attribute__((constructor)) static void install_heap_tracker(void) {
  setvbuf(stdout, NULL, _IONBF, 0);
}
