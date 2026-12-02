#include <stdio.h>

int fatorial(int n) {
  if (n <= 1) {
    return 1;
  }
  return n * fatorial(n - 1);
}

int fibonacci(int n) {
  if (n < 2) {
    return n;
  }
  return fibonacci(n - 1) + fibonacci(n - 2);
}

int main(void) {
  int f = fatorial(5);
  int fib = fibonacci(4);

  printf("%d %d\n", f, fib);
  return 0;
}
