#include <stdio.h>
#include <stdlib.h>

typedef struct No {
  int valor;
  struct No *prox;
} No;

typedef struct {
  No *inicio;
  No *fim;
} Fila;

void enfileira(Fila *f, int valor) {
  No *no = malloc(sizeof(No));
  no->valor = valor;
  no->prox = NULL;

  if (f->fim == NULL) {
    f->inicio = no;
  } else {
    f->fim->prox = no;
  }
  f->fim = no;
}

int desenfileira(Fila *f) {
  No *no = f->inicio;
  int valor = no->valor;

  f->inicio = no->prox;
  if (f->inicio == NULL) {
    f->fim = NULL;
  }
  free(no);
  return valor;
}

int main(void) {
  Fila fila = {NULL, NULL};

  enfileira(&fila, 1);
  enfileira(&fila, 2);
  enfileira(&fila, 3);

  int primeiro = desenfileira(&fila);
  printf("saiu %d\n", primeiro);

  while (fila.inicio != NULL) {
    desenfileira(&fila);
  }
  return 0;
}
