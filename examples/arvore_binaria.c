#include <stdio.h>
#include <stdlib.h>

typedef struct No {
  int chave;
  struct No *esq;
  struct No *dir;
} No;

No *insere(No *raiz, int chave) {
  if (raiz == NULL) {
    No *no = malloc(sizeof(No));
    no->chave = chave;
    no->esq = NULL;
    no->dir = NULL;
    return no;
  }

  if (chave < raiz->chave) {
    raiz->esq = insere(raiz->esq, chave);
  } else {
    raiz->dir = insere(raiz->dir, chave);
  }
  return raiz;
}

void em_ordem(No *raiz) {
  if (raiz == NULL) {
    return;
  }
  em_ordem(raiz->esq);
  printf("%d ", raiz->chave);
  em_ordem(raiz->dir);
}

void libera(No *raiz) {
  if (raiz == NULL) {
    return;
  }
  libera(raiz->esq);
  libera(raiz->dir);
  free(raiz);
}

int main(void) {
  No *raiz = NULL;
  int chaves[5] = {50, 30, 70, 20, 40};

  for (int i = 0; i < 5; i++) {
    raiz = insere(raiz, chaves[i]);
  }

  em_ordem(raiz);
  printf("\n");

  libera(raiz);
  raiz = NULL;
  return 0;
}
