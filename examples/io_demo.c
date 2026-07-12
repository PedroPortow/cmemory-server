#include <stdio.h>

int g_counter = 100; // global -> should appear in snapshots

int add(int a, int b) {
    int r = a + b; // step into lands here; step out returns to main
    return r;
}

int main(void) {
    int x = 10;
    printf("enter a number: "); // EventOutput (#1 out)

    int n = 0;
    scanf("%d", &n); // blocks until debug_input (#1 in)

    int sum = add(x, n); // step into / step out (#2)
    g_counter += sum;

    printf("sum=%d counter=%d\n", sum, g_counter); // EventOutput
    return 0; // continue -> EventExited (#2)
}
