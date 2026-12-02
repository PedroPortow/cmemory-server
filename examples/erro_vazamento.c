#include <stdio.h>
#include <stdlib.h>

int *cria(int valor) {
  int *p = malloc(sizeof(int));
  *p = valor;
  return p;
}

int main(void) {
  int *p = cria(1);
  p = cria(2);  // o bloco com 1 vazou

  cria(3);  // retorno ignorado, vazou também

  printf("%d\n", *p);
  free(p);
  return 0;
}
