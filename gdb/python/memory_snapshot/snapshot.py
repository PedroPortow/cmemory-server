from __future__ import annotations

import logging
from collections import deque
from collections.abc import Iterable
from typing import Final

from . import gdb_reader
from .models import (
    Frame,
    HeapBlock,
    HeapEvent,
    HeapOrigin,
    SnapshotBody,
)

logger = logging.getLogger(__name__)

# ler array no heap

MALLOC: Final = 1
CALLOC: Final = 2
FREE: Final = 4

ORIGIN_BY_KIND: Final[dict[int, HeapOrigin]] = {
    MALLOC: "malloc",
    CALLOC: "calloc",
}


class SnapshotBuilder:
    def __init__(self) -> None:
        self._last_frames: list[Frame] = []
        self._symtab: gdb_reader.SymbolTable | None = None

    def build(self, is_final: bool) -> SnapshotBody:
        frames, current_symtab = gdb_reader.user_frames()

        if frames:
            self._last_frames = frames
            self._symtab = current_symtab
        elif is_final:
            frames = self._last_frames

        file_globals = gdb_reader.program_globals(self._symtab)
        events = gdb_reader.tracker_events()

        heap = initialize_heap(events)
        roots = gdb_reader.pointer_roots(self._symtab)
        _attach_heap_contents(heap, roots)

        logger.debug(
            "%d frame(s), %d global(s), %d heap event(s)",
            len(frames),
            len(file_globals),
            len(events),
        )

        logger.debug("%d heap block(s)", len(heap))

        return {
            "frames": frames,
            "globals": file_globals,
            "heap": heap,
        }


def initialize_heap(events: Iterable[HeapEvent]) -> list[HeapBlock]:
    blocks: list[HeapBlock] = []

    for event_index, event in enumerate(events):
        kind = event["kind"]
        if kind == FREE:
            _free(blocks, event["ptr"])
            continue

        origin = ORIGIN_BY_KIND.get(kind)
        if origin is None:
            raise ValueError(f"evento {event_index} tem código desconhecido {kind!r}")

        address = event["ptr"]
        if _is_null(address):
            continue

        blocks.append(
            {
                "id": f"alloc-{event_index + 1}",
                "address": address,
                "size": event["size"],
                "status": "allocated",
                "origin": origin,
            }
        )

    return blocks


def _attach_heap_contents(  # zimmerman e keller
    blocks: list[HeapBlock], roots: Iterable[gdb_reader.PointerRoot]
) -> None:
    allocated_blocks_by_adress = {
        block["address"]: block for block in blocks if block["status"] == "allocated"
    }

    pending = deque(roots)
    visited_block_ids: set[str] = set()

    while pending:
        root = pending.popleft()
        target = gdb_reader.pointer_target(root)

        if target is None:
            print(f"target is None: {root}")
            continue

        address, pointee_size = target
        block = allocated_blocks_by_adress.get(address)

        if block is None:
            continue

        if block["id"] in visited_block_ids:
            continue

        count = block["size"] // pointee_size
        if count <= 0:  # ? nunca deve acontecer
            print(f"count <= 0: {count}")
            continue

        result = gdb_reader.inspect_heap_content(root, count)
        if result is None:
            continue

        content, children = result
        logger.debug(content)

        block["content"] = content

        visited_block_ids.add(block["id"])
        pending.extend(children)


def _is_null(pointer: object) -> bool:
    return pointer is None or pointer == 0 or pointer == "0x0"


def _free(blocks: list[HeapBlock], address: str) -> None:
    # O allocator pode reutilizar um endereço. O free deve afetar a alocação
    # ativa mais recente, não o primeiro bloco que já ocupou o endereço.
    for block in reversed(blocks):
        if block["address"] == address and block["status"] == "allocated":
            block["status"] = "freed"
            return
