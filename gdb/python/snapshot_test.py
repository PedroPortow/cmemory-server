import sys
import unittest
from types import SimpleNamespace
from unittest.mock import MagicMock, Mock, patch

gdb = MagicMock()
gdb.error = type("GdbError", (Exception,), {})
sys.modules["gdb"] = gdb

import snapshot


class ReadHeapTests(unittest.TestCase):
    def setUp(self):
        patcher = patch.object(snapshot.gdb, "parse_and_eval")
        self.parse_and_eval = patcher.start()
        self.addCleanup(patcher.stop)

    def mock_events(self, events):
        variables = {"__heap_events": events, "__heap_event_count": len(events)}
        self.parse_and_eval.side_effect = variables.__getitem__

    def test_malloc_creates_allocated_block(self):
        self.mock_events(
            [
                {"kind": "HEAP_MALLOC", "ptr": 4096, "size": 16},
            ]
        )

        result = snapshot.read_heap()

        self.assertEqual(
            result,
            [
                {
                    "id": "alloc-1",
                    "address": "0x1000",
                    "size": 16,
                    "status": "allocated",
                    "origin": "malloc",
                }
            ],
        )

    def test_null_pointer_allocation_does_not_create_block(self):
        self.mock_events(
            [
                {"kind": "HEAP_MALLOC", "ptr": 0, "size": 16},
            ]
        )

        result = snapshot.read_heap()

        self.assertEqual(result, [])

    def test_reusing_address_preserves_allocation_history(self):
        self.mock_events(
            [
                {"kind": "HEAP_MALLOC", "ptr": 4096, "size": 16},
                {"kind": "HEAP_FREE", "ptr": 4096, "size": 0},
                {"kind": "HEAP_CALLOC", "ptr": 4096, "size": 32},
            ]
        )

        result = snapshot.read_heap()

        self.assertEqual(len(result), 2)
        self.assertEqual(result[0]["status"], "freed")
        self.assertEqual(
            result[1],
            {
                "id": "alloc-3",
                "address": "0x1000",
                "size": 32,
                "status": "allocated",
                "origin": "calloc",
            },
        )

    def test_free_of_unknown_address_does_not_create_block(self):
        self.mock_events(
            [
                {"kind": "HEAP_FREE", "ptr": 4096, "size": 0},
            ]
        )

        result = snapshot.read_heap()

        self.assertEqual(result, [])

    def test_double_free_preserves_single_freed_block(self):
        self.mock_events(
            [
                {"kind": "HEAP_MALLOC", "ptr": 4096, "size": 16},
                {"kind": "HEAP_FREE", "ptr": 4096, "size": 0},
                {"kind": "HEAP_FREE", "ptr": 4096, "size": 0},
            ]
        )

        result = snapshot.read_heap()

        self.assertEqual(len(result), 1)
        self.assertEqual(result[0]["status"], "freed")


def create_value(type_name, type_code, text, address, pointee=None):
    value_type = MagicMock()
    value_type.code = type_code
    value_type.__str__.return_value = type_name
    value_type.strip_typedefs.return_value = value_type
    value_type.unqualified.return_value = value_type
    if pointee:
        value_type.target.return_value = pointee.type

    value = MagicMock()
    value.type = value_type
    value.address = address
    value.__str__.return_value = text
    return value


class ToVariableTests(unittest.TestCase):
    def test_integer_becomes_scalar_variable(self):
        value = create_value("int", gdb.TYPE_CODE_INT, "42", 4096)
        pointers = []

        result = snapshot.to_variable("age", value, pointers)

        self.assertEqual(
            result,
            {
                "name": "age",
                "type": "int",
                "value": "42",
                "kind": "scalar",
                "address": "0x1000",
            },
        )
        self.assertEqual(pointers, [])

    def test_value_without_address_omits_address_field(self):
        value = create_value("int", gdb.TYPE_CODE_INT, "42", None)

        result = snapshot.to_variable("age", value, [])

        self.assertNotIn("address", result)

    def test_pointer_includes_pointee_type_and_is_added_to_list(self):
        pointee = create_value("int", gdb.TYPE_CODE_INT, "42", 8192)
        value = create_value("int *", gdb.TYPE_CODE_PTR, "0x2000", 4096, pointee)
        pointers = []

        result = snapshot.to_variable("p", value, pointers)

        self.assertEqual(
            result,
            {
                "name": "p",
                "type": "int *",
                "value": "0x2000",
                "kind": "pointer",
                "address": "0x1000",
                "pointee": "int",
            },
        )
        self.assertEqual(len(pointers), 1)
        self.assertIs(pointers[0], value)

    def test_struct_converts_named_fields_and_collects_nested_pointers(self):
        number = create_value("int", gdb.TYPE_CODE_INT, "42", 4096)
        pointer = create_value("int *", gdb.TYPE_CODE_PTR, "0x2000", 4104, number)
        fields = {"number": number, "next": pointer}

        value = create_value("struct Node", gdb.TYPE_CODE_STRUCT, "{...}", 4096)
        value.type.fields.return_value = [
            SimpleNamespace(name=name) for name in ["number", None, "next"]
        ]
        value.__getitem__.side_effect = lambda field: fields[field.name]
        pointers = []

        result = snapshot.to_variable("node", value, pointers)

        self.assertEqual(result["kind"], "struct")
        self.assertEqual(
            result["fields"],
            [
                {
                    "name": "number",
                    "type": "int",
                    "value": "42",
                    "kind": "scalar",
                    "address": "0x1000",
                },
                {
                    "name": "next",
                    "type": "int *",
                    "value": "0x2000",
                    "kind": "pointer",
                    "address": "0x1008",
                    "pointee": "int",
                },
            ],
        )
        self.assertEqual(pointers, [pointer])

    def test_char_shows_only_the_character(self):
        value = create_value("char", gdb.TYPE_CODE_INT, "65 'A'", None)
        value.type.sizeof = 1

        result = snapshot.to_variable("c", value, [])

        self.assertEqual(result["value"], "A")

    def test_char_array_value_strips_null_characters(self):
        # char nome[6] = "ana" -> lixo depois do primeiro \0
        chars = []
        for text in [
            "97 'a'",
            "110 'n'",
            "97 'a'",
            "0 '\\000'",
            "120 'x'",
            "0 '\\000'",
        ]:
            char = create_value("char", gdb.TYPE_CODE_INT, text, None)
            char.type.sizeof = 1
            chars.append(char)

        value = create_value("char [6]", gdb.TYPE_CODE_ARRAY, '"ana\\000x"', 4096)
        value.type.target.return_value = chars[0].type
        value.type.sizeof = 6
        value.type.range.return_value = (0, 5)
        value.string.return_value = "ana\0x\0"
        value.__getitem__.side_effect = chars.__getitem__

        result = snapshot.to_variable("nome", value, [])

        self.assertEqual(result["kind"], "array")
        self.assertEqual(result["value"], '"ana"')
        self.assertEqual(
            [cell["value"] for cell in result["fields"]],
            ["a", "n", "a", "\\000", "x", "\\000"],
        )
        self.assertEqual(result["fields"][0]["name"], "nome[0]")
        value.string.assert_called_once_with(length=6, errors="replace")


def create_symbol(
    name, is_variable=True, is_argument=False, is_function=False, addr_class=0
):
    symbol = Mock()
    symbol.name = name
    symbol.is_variable = is_variable
    symbol.is_argument = is_argument
    symbol.is_function = is_function
    symbol.addr_class = addr_class
    return symbol


def create_block(symbols, function=None, superblock=None):
    block = MagicMock()
    block.__iter__.return_value = symbols
    block.function = function
    block.superblock = superblock
    return block


class EnrichHeapTests(unittest.TestCase):
    def setUp(self):
        self.block = {
            "id": "alloc-1",
            "address": "0x1000",
            "size": 4,
            "status": "allocated",
        }
        patcher = patch.object(snapshot, "to_variable")
        self.to_variable = patcher.start()
        self.addCleanup(patcher.stop)
        self.to_variable.return_value = {
            "name": "*alloc-1",
            "kind": "scalar",
            "value": "42",
        }

        types = patch.dict(snapshot.block_types, clear=True)
        types.start()
        self.addCleanup(types.stop)

    def mock_pointer(self, address=4096, target_code=gdb.TYPE_CODE_INT, target_size=4):
        target = create_value("int", target_code, "42", address)
        target.type.sizeof = target_size

        pointer = create_value("int *", gdb.TYPE_CODE_PTR, hex(address), None, target)
        pointer.__int__.return_value = address
        return pointer

    def test_single_element_block_is_dereferenced_and_converted(self):
        pointer = self.mock_pointer()
        pointers = [pointer]

        snapshot.enrich_heap([self.block], pointers)

        self.assertEqual(self.block["content"], self.to_variable.return_value)
        self.to_variable.assert_called_once_with(
            "*alloc-1", pointer.dereference.return_value, pointers
        )

        pointer.dereference.assert_called_once_with()
        pointer.cast.assert_not_called()

    def test_block_with_many_elements_becomes_array(self):
        self.block["size"] = 20  # int *v = malloc(5 * sizeof(int))
        pointer = self.mock_pointer()
        target = pointer.type.target.return_value

        snapshot.enrich_heap([self.block], [pointer])

        target.array.assert_called_once_with(4)  # array(n) do gdb vai de 0 até n
        pointer.cast.assert_called_once_with(
            target.array.return_value.pointer.return_value
        )
        self.to_variable.assert_called_once_with(
            "*alloc-1", pointer.cast.return_value.dereference.return_value, [pointer]
        )

    def test_block_reached_by_two_pointers_is_typed_once(self):
        # sem isso uma lista circular (a->prox = a) recoloca o ponteiro e o loop nunca termina
        pointers = [self.mock_pointer(), self.mock_pointer()]

        with patch("builtins.print"):
            snapshot.enrich_heap([self.block], pointers)

        self.to_variable.assert_called_once()

    def test_block_without_live_pointer_keeps_last_type(
        self,
    ):  # isso acontece em return values de functions por exemplo, ta no registrador
        pointer = self.mock_pointer()
        snapshot.enrich_heap([dict(self.block)], [pointer])

        with patch.object(snapshot.gdb, "Value") as value:
            value.return_value.cast.return_value = pointer
            snapshot.enrich_heap([self.block], [])

        value.assert_called_once_with(4096)
        value.return_value.cast.assert_called_once_with(pointer.type)
        self.assertEqual(self.block["content"], self.to_variable.return_value)

    def test_live_pointer_wins_over_last_type(self):
        snapshot.enrich_heap([dict(self.block)], [self.mock_pointer()])
        live = self.mock_pointer()

        with patch.object(snapshot.gdb, "Value") as value:
            snapshot.enrich_heap([self.block], [live])

        value.assert_not_called()
        self.to_variable.assert_called_with(
            "*alloc-1", live.dereference.return_value, [live]
        )
        self.assertIs(snapshot.block_types["alloc-1"], live.type)

    def test_block_never_typed_without_pointer_stays_empty(self):
        with patch.object(snapshot.gdb, "Value") as value:
            snapshot.enrich_heap([self.block], [])

        value.assert_not_called()
        self.assertNotIn("content", self.block)

    def test_freed_blocks_are_enriched(self):
        self.block["status"] = "freed"
        pointer = self.mock_pointer()

        snapshot.enrich_heap([self.block], [pointer])

        self.assertEqual(self.block["content"], self.to_variable.return_value)

    def test_reused_address_fills_only_latest_block(self):
        freed = {**self.block, "status": "freed"}
        latest = {**self.block, "id": "alloc-3"}

        snapshot.enrich_heap([freed, latest], [self.mock_pointer()])

        self.assertNotIn("content", freed)
        self.assertEqual(latest["content"], self.to_variable.return_value)
        self.to_variable.assert_called_once()
        self.assertEqual(self.to_variable.call_args.args[0], "*alloc-3")

    def test_invalid_target_types_and_sizes_are_skipped(self):
        for target_code, target_size in [
            (gdb.TYPE_CODE_VOID, 1),
            (gdb.TYPE_CODE_FUNC, 1),
            (gdb.TYPE_CODE_STRUCT, 0),
            (gdb.TYPE_CODE_INT, 8),
        ]:
            with self.subTest(target_code=target_code, target_size=target_size):
                pointer = self.mock_pointer(
                    target_code=target_code, target_size=target_size
                )

                snapshot.enrich_heap([self.block], [pointer])

                self.assertNotIn("content", self.block)
                pointer.dereference.assert_not_called()
                self.to_variable.assert_not_called()


class BuildFrameTests(unittest.TestCase):
    def setUp(self):
        self.frame = Mock()
        self.frame.name.return_value = "main"
        self.frame.find_sal.return_value.line = 12

    def test_arguments_and_sorted_locals_are_separated(self):
        argument = create_symbol("count", is_variable=False, is_argument=True)
        last = create_symbol("zebra")
        first = create_symbol("apple")
        self.frame.block.return_value = create_block(
            [argument, last, first], function=Mock()
        )

        for symbol, text in [(argument, "2"), (last, "20"), (first, "10")]:
            symbol.value.return_value = create_value(
                "int", gdb.TYPE_CODE_INT, text, None
            )

        result = snapshot.build_frame(self.frame, [])

        self.assertEqual(
            result,
            {
                "function": "main",
                "line": 12,
                "args": [
                    {"name": "count", "type": "int", "value": "2", "kind": "scalar"}
                ],
                "locals": [
                    {"name": "apple", "type": "int", "value": "10", "kind": "scalar"},
                    {"name": "zebra", "type": "int", "value": "20", "kind": "scalar"},
                ],
            },
        )
        argument.value.assert_called_once_with(self.frame)

    def test_static_variables_and_non_variable_symbols_are_skipped(self):
        static = create_symbol("counter", addr_class=gdb.SYMBOL_LOC_STATIC)
        type_symbol = create_symbol("Node", is_variable=False)
        self.frame.block.return_value = create_block(
            [static, type_symbol], function=Mock()
        )

        result = snapshot.build_frame(self.frame, [])

        self.assertEqual(result["args"], [])
        self.assertEqual(result["locals"], [])
        static.value.assert_not_called()
        type_symbol.value.assert_not_called()

    def test_no_block_returns_frame_without_variables(self):
        self.frame.block.return_value = None

        result = snapshot.build_frame(self.frame, [])

        self.assertEqual(
            result, {"function": "main", "line": 12, "args": [], "locals": []}
        )


class StaticSymbolsTests(unittest.TestCase):
    def setUp(self):
        snapshot.static_symbols.cache_clear()
        self.addCleanup(snapshot.static_symbols.cache_clear)

        for name in ["lookup_global_symbol", "block_for_pc"]:
            patcher = patch.object(snapshot.gdb, name)
            setattr(self, name, patcher.start())
            self.addCleanup(patcher.stop)

        self.symtab = self.lookup_global_symbol.return_value.symtab
        self.symtab.global_block.return_value = []
        self.symtab.static_block.return_value = []

    def test_global_and_file_static_variables_are_sorted_by_name(self):
        global_symbol = create_symbol("c")
        file_static = create_symbol("a", addr_class=gdb.SYMBOL_LOC_STATIC)
        type_symbol = create_symbol("b", is_variable=False)
        self.symtab.global_block.return_value = [global_symbol, type_symbol]
        self.symtab.static_block.return_value = [file_static]

        result = snapshot.static_symbols()

        self.assertEqual(result, [("a", file_static), ("c", global_symbol)])
        self.lookup_global_symbol.assert_called_once_with("main")
        self.block_for_pc.assert_not_called()

    def test_static_inside_function_is_prefixed_with_function_name(self):
        function = create_symbol("count", is_variable=False, is_function=True)
        function.value.return_value.address = 4096
        calls = create_symbol("calls", addr_class=gdb.SYMBOL_LOC_STATIC)
        local = create_symbol("i")
        self.symtab.global_block.return_value = [function]
        self.block_for_pc.return_value = create_block([calls, local])

        result = snapshot.static_symbols()

        self.assertEqual(result, [("count::calls", calls)])
        self.block_for_pc.assert_called_once_with(4096)


if __name__ == "__main__":
    unittest.main()
