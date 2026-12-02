#include <stdio.h>
#include <stdlib.h>

typedef struct No {
  int valor;
  struct No *prox;
} No;

int main(void) {
  No *lista = malloc(sizeof(No));
  lista->valor = 1;
  lista->prox = NULL;

  printf("%d\n", lista->prox->valor);

  free(lista);
  return 0;
}
