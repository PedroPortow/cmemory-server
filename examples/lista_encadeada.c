#include <stdio.h>
#include <stdlib.h>

typedef struct No {
  int valor;
  struct No *prox;
} No;

No *novo_no(int valor) {
  No *no = malloc(sizeof(No));
  no->valor = valor;
  no->prox = NULL;
  return no;
}

No *insere_inicio(No *lista, int valor) {
  No *no = novo_no(valor);
  no->prox = lista;
  return no;
}

No *insere_fim(No *lista, int valor) {
  No *no = novo_no(valor);
  if (lista == NULL) {
    return no;
  }

  No *atual = lista;
  while (atual->prox != NULL) {
    atual = atual->prox;
  }
  atual->prox = no;
  return lista;
}

No *remove_valor(No *lista, int valor) {
  No *anterior = NULL;
  No *atual = lista;

  while (atual != NULL && atual->valor != valor) {
    anterior = atual;
    atual = atual->prox;
  }

  if (atual == NULL) {
    return lista;
  }

  if (anterior == NULL) {
    lista = atual->prox;
  } else {
    anterior->prox = atual->prox;
  }
  free(atual);
  return lista;
}

void libera(No *lista) {
  while (lista != NULL) {
    No *prox = lista->prox;
    free(lista);
    lista = prox;
  }
}

int main(void) {
  No *lista = NULL;

  lista = insere_inicio(lista, 2);
  lista = insere_inicio(lista, 1);
  lista = insere_fim(lista, 3);
  lista = remove_valor(lista, 2);

  libera(lista);

  lista = NULL;
  return 0;
}
