#include <stdio.h>

int main(void) {
  int m[3][4];

  for (int i = 0; i < 3; i++) {
    for (int j = 0; j < 4; j++) {
      m[i][j] = i * 4 + j;
    }
  }

  int soma = 0;
  for (int i = 0; i < 3; i++) {
    soma += m[i][i];
  }

  printf("%d %d\n", m[2][3], soma);
  return 0;
}
