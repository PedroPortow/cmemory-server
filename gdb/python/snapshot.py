import functools
import gdb

KIND_BY_CODE = {
    gdb.TYPE_CODE_STRUCT: "struct",
    gdb.TYPE_CODE_ARRAY: "array",
    gdb.TYPE_CODE_PTR: "pointer",
    gdb.TYPE_CODE_INT: "scalar",
    gdb.TYPE_CODE_CHAR: "scalar",
    gdb.TYPE_CODE_BOOL: "scalar",
    gdb.TYPE_CODE_FLT: "scalar",
    gdb.TYPE_CODE_ENUM: "scalar",
}

MAX_CELLS = 300  # temporário

def build() -> dict:
    pointers: list[gdb.Value] = []  # nova a cada passo, senão acumula ponteiros dos passos anteriores

    stack_frames = read_stack(pointers)
    statics = [to_variable(name, symbol.value(), pointers) for name, symbol in static_symbols()]

    heap = read_heap()
    enrich_heap(heap, pointers)

    return {
        "frames": stack_frames,
        "statics": statics,
        "heap": heap
    }

def enrich_heap(heap, pointers):
    pending_untyped_blocks = {} # endereço -> untyped_heap_block
    for block in heap:
        if block["status"] == "allocated":
            pending_untyped_blocks[block["address"]] = block

    for pointer in pointers:
        untyped_block = pending_untyped_blocks.get(hex(int(pointer)))

        if untyped_block is None:
            print("UNTYPED_BLOCK == NONE, endereco", pointer)
            continue

        target = pointer.type.strip_typedefs().target().strip_typedefs()
        if target.code in (gdb.TYPE_CODE_VOID, gdb.TYPE_CODE_FUNC) or not 0 < target.sizeof <= untyped_block["size"]:
            continue  # void*, ponteiro pra função, struct opaca (sizeof 0) ou bloco menor que o tipo

        # tira o bloco do pending pra ele ser tipado uma vez só, pelo primeiro ponteiro com tipo.
        # o to_variable coloca no fim de pointers os ponteiros de dentro do bloco, e o for
        # continua por eles.
        # Uma lista circular (a->prox = a) ou duplamente ligada um desses
        # ponteiros volta pro mesmo bloco, que sem o "del" seria tipado de novo, colocaria os
        # mesmos ponteiros de novo e o for nunca acabava
        del pending_untyped_blocks[untyped_block["address"]]

        # quantos elementos cabem no tipo do bloco
        # int *v = malloc(5 * sizeof(int)) -> 20 // 4 = 5
        # int *x = malloc(10) = 10 /// 4 = 2
        # sem o MAX_CELLS um bloco grande passa do max-value-size do gdb e fica sem conteúdo
        count = min(untyped_block["size"] // target.sizeof, MAX_CELLS)

        if count == 1:
            value = pointer.dereference()
        else:
            value = pointer.cast(target.array(count - 1).pointer()).dereference()

        try:
            untyped_block["content"] = to_variable(f"*{untyped_block['id']}", value, pointers)
        except gdb.error:
            pass  # ponteiro pra memória inválida

def read_heap():
    heap_blocks = []
    allocated_blocks_by_address = {}  # local: o replay começa do zero a cada passo

    events = gdb.parse_and_eval("__heap_events")
    count = int(gdb.parse_and_eval("__heap_event_count"))

    for i in range(count):
        kind, ptr, size = str(events[i]["kind"]), hex(int(events[i]["ptr"])), int(events[i]["size"])

        if kind == "HEAP_FREE":
            block = allocated_blocks_by_address.pop(ptr, None)  # None no double free

            if block:
                block["status"] = "freed"
                # block.pop("content", None)  # o client não mostra conteúdo de bloco liberado
        elif ptr != "0x0":
            allocated_blocks_by_address[ptr] = {
                "id": f"alloc-{i + 1}",
                "address": ptr,
                "size": size,
                "status": "allocated",
                "origin": kind.removeprefix("HEAP_").lower()
            }
            heap_blocks.append(allocated_blocks_by_address[ptr])

    return heap_blocks


@functools.cache # que mitada
def static_symbols() -> list[tuple[str, gdb.Symbol]]:
    symtab = gdb.lookup_global_symbol("main").symtab
    symbols = []

    for symbol in [*symtab.global_block(), *symtab.static_block()]:
        if symbol.is_variable:  # global ou static do arquivo
            symbols.append((symbol.name, symbol))
        elif symbol.is_function:  # procura as estáticas dentr da função
            block = gdb.block_for_pc(int(symbol.value().address))

            while not block.function:  # no início da função o gdb pode devolver um bloco interno
                block = block.superblock

            symbols += [(f"{symbol.name}::{s.name}", s) for s in block if s.is_variable and s.addr_class == gdb.SYMBOL_LOC_STATIC]

    return sorted(symbols, key=lambda pair: pair[0])



def read_stack(pointers: list[gdb.Value]) -> list[dict]:
    frames = []
    current_gdb_frame = gdb.newest_frame()

    while current_gdb_frame:
        sal = current_gdb_frame.find_sal()
        if sal.symtab:
            frames.append(build_frame(current_gdb_frame, pointers))

        current_gdb_frame = current_gdb_frame.older()

    return frames


def build_frame(frame: gdb.Frame, pointers: list[gdb.Value]) -> dict:
    args, local_variables, seen = [], [], set()

    current_block = frame.block()

    while current_block:
        for symbol in current_block:
            if symbol.name in seen or not (symbol.is_variable or symbol.is_argument):
                continue  # typedef e struct declarados na função também são símbolos do bloco
            if symbol.addr_class == gdb.SYMBOL_LOC_STATIC:
                continue  # não da pra descobrir por aqui as variaveis estaticas

            seen.add(symbol.name)

            try:
                variable = to_variable(symbol.name, symbol.value(frame), pointers)
            except gdb.error:
                continue

            (args if symbol.is_argument else local_variables).append(variable)

        if current_block.function:
            break

        current_block = current_block.superblock

    return {
        "function": frame.name(),
        "line": frame.find_sal().line,
        "args": args,
        "locals": sorted(local_variables, key=lambda v: v["name"]),
    }

def to_variable(name: str, value: gdb.Value, pointers: list[gdb.Value]) -> dict:
    type = value.type.strip_typedefs()

    variable = {
        "name": name,
        "type": str(type),
        "value": str(value),
        "kind": KIND_BY_CODE.get(type.code),
    }

    if value.address is not None:
        variable["address"] = hex(int(value.address))

    if type.code == gdb.TYPE_CODE_PTR:
        variable["pointee"] = str(type.target().unqualified().strip_typedefs())
        pointers.append(value)
    elif type.code == gdb.TYPE_CODE_STRUCT:
        variable["fields"] = [to_variable(field.name, value[field], pointers) for field in type.fields() if field.name]
    elif type.code == gdb.TYPE_CODE_ARRAY:
        low, high = type.range()
        cells = range(low, min(high + 1, low + MAX_CELLS))
        variable["fields"] = [to_variable(f"{name}[{i}]", value[i], pointers) for i in cells]

    return variable
