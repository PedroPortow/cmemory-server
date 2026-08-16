#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

#define HEAP_TRACKER_MAX_RECORDS 1024
#define HEAP_TRACKER_MAX_ISSUES 1024

enum heap_status { HEAP_ALLOCATED = 1, HEAP_FREED = 2 };
enum heap_issue_kind { HEAP_DOUBLE_FREE = 1, HEAP_INVALID_FREE = 2 };

typedef struct {
  void *ptr;   // ponteiro para o bloco alocado
  size_t size; // tamanho do bloco alocado
  int status;  // allocated ou freed
} heap_record_t;

typedef struct {
  void *ptr;
  int kind; // double, invalid free...
} heap_issue_t;

heap_record_t __heap_records[HEAP_TRACKER_MAX_RECORDS];
// bloco continua aqui deopis do free mas fica como freed
size_t __heap_count = 0; // qtd blocos
heap_issue_t __heap_issues[HEAP_TRACKER_MAX_ISSUES];
size_t __heap_issue_count = 0;

void *__real_malloc(size_t size);
void *__real_calloc(size_t count, size_t size);
void *__real_realloc(void *ptr, size_t size);
void __real_free(void *ptr);

static void record_allocation(void *ptr, size_t size) {
  if (ptr != NULL && __heap_count < HEAP_TRACKER_MAX_RECORDS) {
    __heap_records[__heap_count++] =
        (heap_record_t){.ptr = ptr, .size = size, .status = HEAP_ALLOCATED};
  }
}

static void record_issue(void *ptr, int kind) {
  if (__heap_issue_count < HEAP_TRACKER_MAX_ISSUES) {
    __heap_issues[__heap_issue_count++] =
        (heap_issue_t){.ptr = ptr, .kind = kind};
  }
}

static ptrdiff_t active_record(void *ptr) {
  for (size_t i = __heap_count; i > 0; i--) {
    if (__heap_records[i - 1].ptr == ptr &&
        __heap_records[i - 1].status == HEAP_ALLOCATED) {
      return (ptrdiff_t)(i - 1);
    }
  }
  return -1;
}

static int was_freed(void *ptr) {
  for (size_t i = __heap_count; i > 0; i--) {
    if (__heap_records[i - 1].ptr == ptr) {
      return __heap_records[i - 1].status == HEAP_FREED;
    }
  }
  return 0;
}

void *__wrap_malloc(size_t size) {
  void *ptr = __real_malloc(size);
  record_allocation(ptr, size);
  return ptr;
}

void *__wrap_calloc(size_t count, size_t size) {
  void *ptr = __real_calloc(count, size);
  record_allocation(ptr,
                    size != 0 && count > SIZE_MAX / size ? 0 : count * size);
  return ptr;
}

void *__wrap_realloc(void *ptr, size_t size) {
  if (ptr == NULL) {
    void *result = __real_realloc(NULL, size);
    record_allocation(result, size);
    return result;
  }

  ptrdiff_t record = active_record(ptr);
  if (record < 0) {
    record_issue(ptr, was_freed(ptr) ? HEAP_DOUBLE_FREE : HEAP_INVALID_FREE);
    return NULL;
  }

  void *result = __real_realloc(ptr, size);
  if (result != NULL || size == 0) {
    __heap_records[record].status = HEAP_FREED;
    record_allocation(result, size);
  }
  return result;
}

void __wrap_free(void *ptr) {
  if (ptr == NULL) {
    return;
  }

  ptrdiff_t record = active_record(ptr);
  if (record < 0) {
    record_issue(ptr, was_freed(ptr) ? HEAP_DOUBLE_FREE : HEAP_INVALID_FREE);
    return;
  }

  __heap_records[record].status = HEAP_FREED;
  __real_free(ptr);
}

// essa funcao roda logo antes do programa terminar e serve de parada pro GDB
// tirar o ultimo snapshot do heap enquanto a memoria ainda existe. noinline
// impede o compilador de sumir com a funcao e o assembly vazio cria um ponto
// real de parada sem fazer nada, so avisando que a memoria pode ser observada.
__attribute__((noinline)) void __heap_tracker_finalize(void) {
  __asm__ volatile("" ::: "memory");
}

// registra a funcao acima no atexit antes da main comecar
__attribute__((constructor)) static void install_heap_tracker_finalizer(void) {
  atexit(__heap_tracker_finalize);
}
