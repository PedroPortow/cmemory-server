#include <stdlib.h>

int main(void) {
  int *v = malloc(4 * sizeof(int));
  int *copia = v;

  free(v);
  free(copia);
  return 0;
}
