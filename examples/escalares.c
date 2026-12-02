#include <stdio.h>

int contador_global = 0;

int incrementa(void) {
  static int chamadas = 0;
  chamadas++;
  contador_global++;
  return chamadas;
}

int main(void) {
  int inteiro = 42;
  float real = 3.5f;
  double preciso = 2.718281828;
  char letra = 'A';
  long grande = 1234567890L;

  inteiro = inteiro + 1;
  letra = letra + 2;
  real = real * 2;

  incrementa();
  incrementa();

  printf("%d %.1f %.3f %c %ld %d\n", inteiro, real, preciso, letra, grande, contador_global);
  return 0;
}
