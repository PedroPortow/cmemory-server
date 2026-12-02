#include <stdio.h>

void troca(int *a, int *b) {
  int aux = *a;
  *a = *b;
  *b = aux;
}

int main(void) {
  int x = 1;
  int y = 2;
  int *p = &x;

  *p = 10;
  p = &y;
  *p = 20;

  troca(&x, &y);

  int v[3] = {1, 2, 3};
  int *q = v;
  q++;
  *q = 99;

  printf("%d %d %d\n", x, y, v[1]);
  return 0;
}
