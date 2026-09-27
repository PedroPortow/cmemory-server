from __future__ import annotations

from typing import Literal, NotRequired, TypeAlias, TypedDict

HeapStatus: TypeAlias = Literal["allocated", "freed"]
HeapOrigin: TypeAlias = Literal["malloc", "calloc"]
VariableKind: TypeAlias = Literal["struct", "array", "pointer", "scalar", "other"]


class Variable(TypedDict):
    name: str
    type: str
    kind: VariableKind
    value: str
    address: NotRequired[str]
    size: NotRequired[int]
    fields: NotRequired[list[Variable]]


class Frame(TypedDict):
    function: str
    file: str
    line: int
    args: list[Variable]
    locals: list[Variable]


class HeapEvent(TypedDict):
    kind: int
    ptr: str
    size: int


class HeapBlock(TypedDict):
    id: str
    address: str
    size: int
    status: HeapStatus
    origin: HeapOrigin
    content: NotRequired[Variable]


class SnapshotBody(TypedDict):
    frames: list[Frame]
    globals: list[Variable]
    heap: list[HeapBlock]


class MemorySnapshot(TypedDict):
    frames: list[Frame]
    globals: list[Variable]
    heap: NotRequired[list[HeapBlock]]  # ausente = igual à do passo anterior
    id: str
    createdAt: int
