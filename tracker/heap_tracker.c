#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define HEAP_TRACKER_MAX_EVENTS 4096

enum heap_event_kind {
  HEAP_MALLOC = 1,
  HEAP_CALLOC = 2,
  HEAP_FREE = 4
};

typedef struct {
  int kind;
  void *ptr;
  size_t size;
} heap_event_t;

heap_event_t __heap_events[HEAP_TRACKER_MAX_EVENTS];
size_t __heap_event_count = 0;
size_t __heap_events_dropped = 0;

void *__real_malloc(size_t size);
void *__real_calloc(size_t count, size_t size);
void __real_free(void *ptr);

static void record_event(int kind, void *ptr, size_t size) {
  if (__heap_event_count == HEAP_TRACKER_MAX_EVENTS) {
    __heap_events_dropped++;
    return;
  }
  __heap_events[__heap_event_count++] =
      (heap_event_t){.kind = kind, .ptr = ptr, .size = size};
}

void *__wrap_malloc(size_t size) {
  void *ptr = __real_malloc(size);
  record_event(HEAP_MALLOC, ptr, size);
  return ptr;
}

void *__wrap_calloc(size_t count, size_t size) {
  void *ptr = __real_calloc(count, size);
  size_t total = size != 0 && count > SIZE_MAX / size ? 0 : count * size;
  record_event(HEAP_CALLOC, ptr, total);
  return ptr;
}

void __wrap_free(void *ptr) {
  if (ptr != NULL) {
    record_event(HEAP_FREE, ptr, 0);
  }

  __real_free(ptr);
}

// essa funcao roda logo antes do programa terminar e serve de parada pro GDB
// tirar o ultimo snapshot do heap enquanto a memoria ainda existe. noinline
// impede o compilador de sumir com a funcao e o assembly vazio cria um ponto
// real de parada sem fazer nada, so avisando que a memoria pode ser observada.
__attribute__((noinline)) void __heap_tracker_finalize(void) {
  __asm__ volatile("" ::: "memory");
}

// roda antes da main: registra o finalizador no atexit e tira o buffer do
// stdout. o programa roda num pty, entao a libc usaria buffer de linha e um
// printf sem \n so apareceria no fim. sem buffer o console acompanha cada passo.
__attribute__((constructor)) static void install_heap_tracker(void) {
  setvbuf(stdout, NULL, _IONBF, 0);
  atexit(__heap_tracker_finalize);
}
