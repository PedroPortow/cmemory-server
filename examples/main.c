#include <stdio.h>

int global_counter = 7;
static int static_score = 13;

int main(void) {
  int x = 10;
  int y = x + global_counter;

  global_counter = y;
  static_score = static_score + 1;

  printf("x=%d y=%d global=%d static=%d\n", x, y, global_counter, static_score);

  return 0;
}
