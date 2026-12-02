#include <stdio.h>

typedef struct {
  char nome[16];
  int idade;
  float nota;
} Aluno;

void aniversario_copia(Aluno a) {
  a.idade++;
}

void aniversario(Aluno *a) {
  a->idade++;
}

int main(void) {
  Aluno aluno = {"Bruno", 20, 8.5f};

  aniversario_copia(aluno);
  aniversario(&aluno);

  Aluno turma[2] = {{"Carla", 19, 9.0f}, {"Davi", 21, 7.0f}};
  turma[1].nota = 7.5f;

  printf("%s %d, %s %.1f\n", aluno.nome, aluno.idade, turma[1].nome, turma[1].nota);
  return 0;
}
