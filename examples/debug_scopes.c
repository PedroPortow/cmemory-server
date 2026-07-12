#include <stdio.h>

typedef struct Node {
  int value;
  struct Node *next;
} Node;

int global_counter = 10;
static int static_global = 20;

Node node3 = {3, NULL};
Node node2 = {2, &node3};
Node node1 = {1, &node2};

int main(void) {
  int local_value = 5;
  static int static_local = 30;

  Node local_node = {99, &node1};
  Node *head = &local_node;

  global_counter = global_counter + local_value;
  static_global = static_global + static_local;

  printf("global=%d static_global=%d local=%d static_local=%d head=%d\n",
         global_counter, static_global, local_value, static_local, head->value);

  return 0;

claude --resume 91d92e4d-785e-4cbc-9bfb-22f1b3230ba2
}
