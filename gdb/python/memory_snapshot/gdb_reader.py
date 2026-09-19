from __future__ import annotations

from typing import Final, TypeAlias

import gdb

from .models import Frame, HeapEvent, Variable, VariableKind

TRACKER_SRC: Final = "/opt/tracker/heap_tracker.c"
SymbolTable: TypeAlias = gdb.Symtab
PointerRoot: TypeAlias = tuple[str, gdb.Value]

MAX_CELLS: Final = 32


def user_frames() -> tuple[list[Frame], gdb.Symtab | None]:
    frames: list[Frame] = []
    current_symtab: gdb.Symtab | None = None
    frame = gdb.newest_frame()

    while frame is not None:
        symtab_line = frame.find_sal()
        symtab = symtab_line.symtab

        if symtab is not None and symtab.fullname() != TRACKER_SRC:
            args, locals_ = _frame_variables(frame)

            if current_symtab is None:
                current_symtab = symtab

            frames.append(
                {
                    "function": frame.name() or "",
                    "file": symtab.filename,
                    "line": symtab_line.line or 0,
                    "args": args,
                    "locals": locals_,
                }
            )
        frame = frame.older()

    return frames, current_symtab


def _frame_variables(frame: gdb.Frame) -> tuple[list[Variable], list[Variable]]:
    # Lê argumentos e variáveis locais até alcançar o bloco da função.
    args: list[Variable] = []
    locals_: list[Variable] = []
    seen: set[str] = set()

    block = frame.block()
    while block is not None:
        for symbol in block:
            if not (symbol.is_variable or symbol.is_argument):
                continue

            if symbol.name in seen:
                continue

            seen.add(symbol.name)
            entry = _symbol_variable(symbol, frame)

            if entry is None:
                continue

            (args if symbol.is_argument else locals_).append(entry)

        if block.function is not None:
            break  # Acima do bloco da função, os símbolos já são globais.

        block = block.superblock

    # Argumentos mantêm a declaração; apenas os locais precisam de ordem estável.
    locals_.sort(key=lambda entry: entry["name"])

    return args, locals_


def _symbol_variable(symbol: gdb.Symbol, frame: gdb.Frame) -> Variable | None:
    try:
        value = symbol.value(frame)
    except gdb.error:
        return None

    return _describe_value(symbol.name, value)


def _describe_value(name: str, value: gdb.Value) -> Variable:
    code = _type_code(value.type)
    entry: Variable = {
        "name": name,
        "type": str(value.type),
        "kind": _variable_kind(code),
        "value": str(value),
    }

    address = _get_address(value)

    if address is not None:
        entry["address"] = hex(address)

    size = _type_size(value.type)

    if size:
        entry["size"] = size

    if code == gdb.TYPE_CODE_STRUCT:
        fields = _struct_fields(name, value)

        if fields:
            entry["fields"] = fields

    elif code == gdb.TYPE_CODE_ARRAY:
        fields = _array_fields(name, value)

        if fields:
            entry["fields"] = fields

    return entry


def _variable_kind(code: int | None) -> VariableKind:
    if code == gdb.TYPE_CODE_STRUCT:
        return "struct"
    if code == gdb.TYPE_CODE_ARRAY:
        return "array"
    if code == gdb.TYPE_CODE_PTR:
        return "pointer"
    if code in (
        gdb.TYPE_CODE_BOOL,
        gdb.TYPE_CODE_CHAR,
        gdb.TYPE_CODE_ENUM,
        gdb.TYPE_CODE_FLT,
        gdb.TYPE_CODE_INT,
    ):
        return "scalar"
    return "other"


def _struct_fields(name: str, value: gdb.Value) -> list[Variable]:
    """
    abre recursivamente structs e arrays aninhados por valor

    itfield não tem endereço e union e ponteiro de função ficam  "opacos"

    struct Node {
        int          valor;
        char         inicial;
        unsigned int flag : 1;    // bitfield, cortado
        int          buffer[4];
        struct Node *next;
    };

    _struct_fields("no", <Value struct Node>)
    [{"name": "no.valor",   "type": "int",  "value": "7", "address": "0x7ffd00", "size": 4},
     {"name": "no.inicial", "type": "char", "value": "65 'A'", "address": "0x7ffd04", "size": 1},
     {"name": "no.buffer",  "type": "int [4]", "value": "{1, 2, 3, 4}",
        "address": "0x7ffd08", "size": 16, "fields": [
            {"name": "no.buffer[0]", "type": "int", "value": "1", ...},
            {"name": "no.buffer[1]", "type": "int", "value": "2", ...},
            {"name": "no.buffer[2]", "type": "int", "value": "3", ...},
            {"name": "no.buffer[3]", "type": "int", "value": "4", ...}
        ]},
     {"name": "no.next",    "type": "struct Node *", "value": "0x0", "address": "0x7ffd18",
        "size": 8}]
    """

    fields: list[Variable] = []
    for field in _named_fields(value.type):
        if _is_bitfield(field):
            continue

        field_name = field.name
        if field_name is None:
            continue

        try:
            child = value[field_name]
        except (gdb.error, KeyError):
            continue

        if not _is_supported_field(child.type):
            continue

        fields.append(_describe_value(field_name, child))

    return fields


def _array_fields(name: str, array: gdb.Value) -> list[Variable]:
    try:
        element_type = array.type.strip_typedefs().target()
    except gdb.error:
        return []

    if not _is_supported_leaf(element_type):
        return []

    fields: list[Variable] = []
    for index in _array_indices(array.type):
        child = array[index]

        fields.append(_describe_value(f"{name}[{index}]", child))

    return fields


def _is_bitfield(field: gdb.Field) -> bool:
    return getattr(field, "bitsize", 0) not in (None, 0)


def _is_data_pointer(value_type: gdb.Type) -> bool:
    try:
        pointee = value_type.strip_typedefs().target().strip_typedefs()

        return pointee.code != gdb.TYPE_CODE_FUNC
    except (gdb.error, TypeError):
        return False


def _type_code(value_type: gdb.Type) -> int | None:
    try:
        return value_type.strip_typedefs().code
    except gdb.error:
        return None


def _array_indices(value_type: gdb.Type) -> range:
    try:
        lower, upper = value_type.strip_typedefs().range()
    except (gdb.error, RuntimeError, TypeError):
        return range(0)
    if upper < lower:
        return range(0)

    return range(lower, min(upper + 1, lower + MAX_CELLS))


def _named_fields(value_type: gdb.Type) -> list[gdb.Field]:
    try:
        fields = value_type.strip_typedefs().fields()
    except (gdb.error, TypeError):
        return []

    return [
        field for field in fields if field.name is not None and not field.is_base_class
    ]


def _get_address(value: gdb.Value) -> int | None:
    try:
        address = value.address  # Bitfields e registradores não têm endereço.
        return int(address) if address is not None else None
    except gdb.error:
        return None


def _type_size(value_type: gdb.Type) -> int:
    try:
        return int(value_type.sizeof)
    except (gdb.error, TypeError):
        return 0


def program_globals(symtab: gdb.Symtab | None) -> list[Variable]:
    if symtab is None:
        return []

    global_vars: list[Variable] = []
    seen: set[str] = set()

    for block in (symtab.global_block(), symtab.static_block()):
        for symbol in block:
            if not symbol.is_variable or symbol.name in seen:
                continue

            seen.add(symbol.name)

            try:
                value = symbol.value()
            except gdb.error:
                continue

            global_vars.append(_describe_value(symbol.name, value))

    global_vars.sort(key=lambda entry: entry["name"])

    return global_vars


def pointer_roots(symtab: gdb.Symtab | None) -> list[PointerRoot]:
    # lê os ponteiros visíveis que podem dar tipo a um bloco do heap.
    roots: list[PointerRoot] = []
    frame = gdb.newest_frame()

    while frame is not None:
        symtab_line = frame.find_sal()
        frame_symtab = symtab_line.symtab

        if frame_symtab is not None and frame_symtab.fullname() != TRACKER_SRC:
            roots.extend(_frame_pointer_roots(frame))

        frame = frame.older()

    if symtab is not None:
        roots.extend(_global_pointer_roots(symtab))

    return roots


def pointer_target(root: PointerRoot) -> tuple[str, int] | None:
    # retorna endereço e tamanho do objeto apontado (TODO MELHORAR ISSO)
    _, pointer = root

    try:
        pointer_type = pointer.type.strip_typedefs()

        if pointer_type.code != gdb.TYPE_CODE_PTR:
            return None

        target_type = pointer_type.target().strip_typedefs()

        if target_type.code not in _HEAP_CONTENT_TYPE_CODES:
            return None

        address = int(pointer)
        size = int(target_type.sizeof)
    except (gdb.error, TypeError):
        return None

    if address == 0 or size <= 0:
        return None

    return hex(address), size


def _read_array(pointer: gdb.Value, count: int) -> gdb.Value:
    element_type = pointer.type.strip_typedefs().target()
    array_type = element_type.array(0, count - 1)
    array_pointer = pointer.cast(array_type.pointer())

    return array_pointer.dereference()


def inspect_heap_content(
    root: PointerRoot, count: int = 1
) -> tuple[Variable, list[PointerRoot]] | None:
    # descreve o objeto apontado e coleta ponteiros para continuar a expansão
    if count <= 0:
        return None

    name, pointer = root

    try:
        if count == 1:
            content_name = f"*{name}"
            value = pointer.dereference()
        else:
            content_name = f"{name}[]"
            value = _read_array(pointer, count)

        content = _describe_value(content_name, value)
        children = _collect_pointers(content_name, value)
        return content, children
    except (gdb.MemoryError, gdb.error):
        return None


def _collect_pointers(name: str, value: gdb.Value) -> list[PointerRoot]:
    # coleta ponteiros em structs e arrays por v
    code = _type_code(value.type)

    if code == gdb.TYPE_CODE_PTR:
        return [(name, value)]

    roots: list[PointerRoot] = []
    if code == gdb.TYPE_CODE_STRUCT:
        for field in _named_fields(value.type):
            if field.name is None or _is_bitfield(field):
                continue

            try:
                child = value[field.name]
            except (gdb.error, KeyError):
                continue

            roots.extend(_collect_pointers(f"{name}.{field.name}", child))

    elif code == gdb.TYPE_CODE_ARRAY:
        try:
            lower, upper = value.type.strip_typedefs().range()
        except (gdb.error, RuntimeError, TypeError):
            return roots

        for index in range(lower, upper + 1):
            try:
                child = value[index]
            except (gdb.error, IndexError):
                continue

            roots.extend(_collect_pointers(f"{name}[{index}]", child))

    return roots


def _frame_pointer_roots(frame: gdb.Frame) -> list[PointerRoot]:
    roots: list[PointerRoot] = []
    seen: set[str] = set()
    block = frame.block()

    while block is not None:
        for symbol in block:
            if not (symbol.is_variable or symbol.is_argument):
                continue
            if symbol.name in seen:
                continue

            seen.add(symbol.name)

            try:
                value = symbol.value(frame)
            except gdb.error:
                continue

            roots.extend(_collect_pointers(symbol.name, value))

        if block.function is not None:
            break

        block = block.superblock

    return roots


def _global_pointer_roots(symtab: gdb.Symtab) -> list[PointerRoot]:
    roots: list[PointerRoot] = []
    seen: set[str] = set()

    for block in (symtab.global_block(), symtab.static_block()):
        for symbol in block:
            if not symbol.is_variable or symbol.name in seen:
                continue

            seen.add(symbol.name)
            try:
                value = symbol.value()
            except gdb.error:
                continue

            roots.extend(_collect_pointers(symbol.name, value))

    roots.sort(key=lambda root: root[0])
    return roots


def tracker_events() -> list[HeapEvent]:
    dropped = _eval_to_int("__heap_events_dropped")
    if dropped:
        raise RuntimeError(
            f"tracker de heap descartou {dropped} evento(s); snapshot incompleto"
        )

    heap_events_count = _eval_to_int("__heap_event_count")
    if heap_events_count == 0:
        return []

    raw_events = gdb.parse_and_eval("__heap_events")
    events: list[HeapEvent] = []
    for index in range(heap_events_count):
        kind = int(raw_events[index]["kind"])
        events.append(
            {
                "kind": kind,
                "ptr": hex(int(raw_events[index]["ptr"])),
                "size": int(raw_events[index]["size"]),
            }
        )
    return events


def _eval_to_int(expression: str) -> int:
    return int(gdb.parse_and_eval(expression))


def _is_supported_leaf(value_type: gdb.Type) -> bool:
    code = _type_code(value_type)

    if code in (
        gdb.TYPE_CODE_ARRAY,
        gdb.TYPE_CODE_FUNC,
        gdb.TYPE_CODE_STRUCT,
        gdb.TYPE_CODE_UNION,
    ):
        return False

    return code != gdb.TYPE_CODE_PTR or _is_data_pointer(value_type)


def _is_supported_field(value_type: gdb.Type) -> bool:
    code = _type_code(value_type)

    if code in (gdb.TYPE_CODE_UNION, gdb.TYPE_CODE_FUNC):
        return False

    return code != gdb.TYPE_CODE_PTR or _is_data_pointer(value_type)


_HEAP_CONTENT_TYPE_CODES: Final = {
    gdb.TYPE_CODE_BOOL,
    gdb.TYPE_CODE_CHAR,
    gdb.TYPE_CODE_ENUM,
    gdb.TYPE_CODE_FLT,
    gdb.TYPE_CODE_INT,
    gdb.TYPE_CODE_STRUCT,
}
