#include <stdio.h>
#include <stdlib.h>

int main(void) {
  int n = 5;
  int *vetor = malloc(n * sizeof(int));

  for (int i = 0; i < n; i++) {
    vetor[i] = i * i;
  }

  double *vetor_zerados = calloc(3, sizeof(double));
  vetor_zerados[1] = 1.5;

  free(vetor);
  free(vetor_zerados);
  return 0;
}
