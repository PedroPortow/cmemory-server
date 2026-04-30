#include <stdio.h>

int sum(int a, int b) { return a + b; }

int main() {
  int n1 = 777;
  int n2 = 666;

  int result = sum(n1, n2);
  printf("result = %d\n", result);

  return 0;
}
