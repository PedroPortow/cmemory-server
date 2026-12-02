#include <stdio.h>
#include <stdlib.h>

typedef struct {
  int x;
  int y;
} Ponto;

int main(void) {
  Ponto *a = malloc(sizeof(Ponto));
  a->x = 1;
  a->y = 2;

  Ponto *b = a;
  free(a);
  a = NULL;

  // b ainda guarda o endereço do bloco liberado
  printf("%d\n", b->y);
  return 0;
}
