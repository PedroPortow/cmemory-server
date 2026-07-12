#include <stddef.h>

#define HEAP_TRACKER_MAX_SIZE 1024 // TODO: avaliar isso,

typedef struct {
  void *ptr;   // endereco que o malloc devolveu
  size_t size; // bytes pedidos no alloc(n)
} heap_record_t;

heap_record_t __heap_records[HEAP_TRACKER_MAX_SIZE]; // tabela de alocs
size_t __heap_count = 0;

// declaracao do malloc verdadeiro. O linker cria esse simbolo quando linka wrap
void *__real_malloc(size_t size);

void *__wrap_malloc(size_t size) {
  void *ptr = __real_malloc(size); // aloca

  // registra so se a alocacao deu certo e ainda tem slot livre por enqunato
  if (ptr != NULL && __heap_count < HEAP_TRACKER_MAX_SIZE) {
    __heap_records[__heap_count].ptr = ptr;   // guarda o endere
    __heap_records[__heap_count].size = size; // guarda o tamanho
    __heap_count++;                           // boom
  }
  return ptr; // usuario recebe o seu ponteiro e é feliz
}
