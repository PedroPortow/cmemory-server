#include <stdio.h>
#include <string.h>

int main(void) {
  int notas[5] = {7, 8, 5, 10, 6};
  int soma = 0;

  for (int i = 0; i < 5; i++) {
    soma += notas[i];
  }

  char nome[16] = "Ana";
  strcat(nome, " Maria");

  int matriz[2][3] = {{1, 2, 3}, {4, 5, 6}};
  matriz[1][2] = 60;

  printf("media %d, %s, %zu letras, %d\n", soma / 5, nome, strlen(nome), matriz[1][2]);
  return 0;
}
