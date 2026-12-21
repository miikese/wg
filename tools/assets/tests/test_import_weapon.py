#!/usr/bin/env python3
"""Tests for the weapon importer and validator.

Run: python3 -m unittest discover -s tools/assets/tests -v
"""
from __future__ import annotations

import copy
import json
import shutil
import struct
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/assets"))

import import_weapon as iw  # noqa: E402

FIXTURE = ROOT / "assets_src/weapons/ar4"
TARGET_LENGTH = 0.815


_FIXTURE_CACHE = {}


def _normalized_fixture():
    if not _FIXTURE_CACHE:
        primitives, materials, source_texture = iw.load_model(FIXTURE / "model.glb")
        source_sockets = iw.read_sockets(FIXTURE / "sockets.json")
        parts, sockets, _ = iw.normalize_weapon(
            primitives, materials, source_sockets, TARGET_LENGTH
        )
        texture, metallic, roughness = iw.prepare_materials(
            primitives, materials, source_texture
        )
        license_text = iw.read_license(FIXTURE)
        _FIXTURE_CACHE["value"] = (parts, sockets, texture, metallic, roughness, license_text)
    return copy.deepcopy(_FIXTURE_CACHE["value"])


def _decimated_fixture_parts():
    parts, sockets, texture, metallic, roughness, license_text = _normalized_fixture()
    decimated = iw.decimate(parts, 15120, 18000, 12000)
    return decimated, sockets, texture, metallic, roughness, license_text


def _export(parts, sockets, texture, metallic, roughness, license_text) -> bytes:
    for part in parts.values():
        iw.ensure_uvs(part)
    return iw.export_glb(
        parts,
        sockets,
        texture,
        metallic,
        roughness,
        license_text,
        "tests/cube",
    )


def _tamper_glb(data: bytes, mutate) -> bytes:
    g, binary = iw.parse_glb(data)
    mutate(g)
    raw = json.dumps(g, separators=(",", ":")).encode("utf-8")
    raw += b" " * (-len(raw) % 4)
    binary += b"\0" * (-len(binary) % 4)
    total = 12 + 8 + len(raw) + 8 + len(binary)
    return (
        struct.pack("<III", 0x46546C67, 2, total)
        + struct.pack("<II", len(raw), 0x4E4F534A)
        + raw
        + struct.pack("<II", len(binary), 0x004E4942)
        + binary
    )


def _cube():
    vertices = [
        (-5.0, -3.0, 0.0),
        (40.0, -3.0, 0.0),
        (40.0, 3.0, 0.0),
        (-5.0, 3.0, 0.0),
        (-5.0, -3.0, 8.0),
        (40.0, -3.0, 8.0),
        (40.0, 3.0, 8.0),
        (-5.0, 3.0, 8.0),
    ]
    quads = [
        (0, 1, 2, 3),
        (4, 7, 6, 5),
        (0, 4, 5, 1),
        (1, 5, 6, 2),
        (2, 6, 7, 3),
        (3, 7, 4, 0),
    ]
    sockets = {
        "muzzle_socket": [40.0, 0.0, 4.0],
        "ejection_port": [15.0, -3.0, 4.0],
        "optic_socket": [15.0, 0.0, 8.0],
        "right_grip": [0.0, 0.0, 0.0],
        "left_grip": [25.0, 0.0, 0.0],
        "magazine": [10.0, 0.0, -3.0],
        "underbarrel": [30.0, 0.0, -2.0],
    }
    return vertices, quads, sockets


def _obj_text(vertices, quads) -> str:
    lines = ["o body"]
    lines.extend(
        f"v {x:.6f} {y:.6f} {z:.6f}" for x, y, z in vertices
    )
    lines.extend(
        "f " + " ".join(str(index + 1) for index in quad) for quad in quads
    )
    return "\n".join(lines) + "\n"


def _fbx_ascii_text(vertices, quads) -> str:
    indices: list[int] = []
    for quad in quads:
        encoded = [quad[0], quad[1], quad[2], -(quad[3] + 1)]
        indices.extend(encoded)
    uv_values: list[float] = []
    for _ in quads:
        uv_values.extend([0.0, 0.0, 1.0, 0.0, 1.0, 1.0, 0.0, 1.0])
    verts = ", ".join(f"{value:.6f}" for point in vertices for value in point)
    polys = ", ".join(str(value) for value in indices)
    uvs = ", ".join(f"{value:.6f}" for value in uv_values)
    return f"""; Project Mission FBX reader test fixture
FBXHeaderExtension:  {{
    FBXVersion: 7400
}}
Objects:  {{
    Geometry: 100, "Geometry::body", "Mesh" {{
        Vertices: *{len(vertices) * 3} {{
            a: {verts}
        }}
        PolygonVertexIndex: *{len(indices)} {{
            a: {polys}
        }}
        LayerElementUV: 0 {{
            MappingInformationType: "ByPolygonVertex"
            ReferenceInformationType: "Direct"
            UV: *{len(uv_values)} {{
                a: {uvs}
            }}
        }}
    }}
    Model: 200, "Model::body", "Mesh" {{
    }}
}}
Connections:  {{
    C: "OO", 100, 200
}}
"""


def _fbx_prop_int(value: int) -> bytes:
    return b"I" + struct.pack("<i", value)


def _fbx_prop_str(value: str) -> bytes:
    raw = value.encode("utf-8")
    return b"S" + struct.pack("<I", len(raw)) + raw


def _fbx_prop_array(kind: str, values: list[float] | list[int]) -> bytes:
    fmt = "f" if kind == "f" else "i"
    raw = struct.pack("<" + fmt * len(values), *values)
    return kind.encode() + struct.pack("<III", len(values), 0, len(raw)) + raw


def _encode_fbx_node(node, base: int) -> tuple[bytes, int]:
    name, props, children = node
    name_bytes = name.encode("utf-8")
    props_blob = b"".join(props)
    cursor = base + 13 + len(name_bytes) + len(props_blob)
    child_chunks: list[bytes] = []
    for child in children:
        chunk, cursor = _encode_fbx_node(child, cursor)
        child_chunks.append(chunk)
    end = cursor + 13
    header = struct.pack(
        "<IIIB", end, len(props), len(props_blob), len(name_bytes)
    )
    return (
        header
        + name_bytes
        + props_blob
        + b"".join(child_chunks)
        + b"\0" * 13,
        end,
    )


def _fbx_binary_bytes(vertices, quads) -> bytes:
    indices: list[int] = []
    for quad in quads:
        indices.extend([quad[0], quad[1], quad[2], -(quad[3] + 1)])
    uv_values: list[float] = []
    for _ in quads:
        uv_values.extend([0.0, 0.0, 1.0, 0.0, 1.0, 1.0, 0.0, 1.0])
    flat_vertices = [value for point in vertices for value in point]
    objects = (
        "Objects",
        [],
        [
            (
                "Geometry",
                [_fbx_prop_int(100), _fbx_prop_str("Geometry::body"), _fbx_prop_str("Mesh")],
                [
                    (
                        "Vertices",
                        [_fbx_prop_array("f", flat_vertices)],
                        [],
                    ),
                    (
                        "PolygonVertexIndex",
                        [_fbx_prop_array("i", indices)],
                        [],
                    ),
                    (
                        "LayerElementUV",
                        [_fbx_prop_int(0)],
                        [
                            (
                                "MappingInformationType",
                                [_fbx_prop_str("ByPolygonVertex")],
                                [],
                            ),
                            (
                                "ReferenceInformationType",
                                [_fbx_prop_str("Direct")],
                                [],
                            ),
                            ("UV", [_fbx_prop_array("f", uv_values)], []),
                        ],
                    ),
                ],
            ),
            (
                "Model",
                [_fbx_prop_int(200), _fbx_prop_str("Model::body"), _fbx_prop_str("Mesh")],
                [],
            ),
        ],
    )
    connections = (
        "Connections",
        [],
        [
            (
                "C",
                [_fbx_prop_str("OO"), _fbx_prop_int(100), _fbx_prop_int(200)],
                [],
            )
        ],
    )
    header = b"Kaydara FBX Binary  \x00\x1a\x00" + struct.pack("<I", 7400)
    cursor = len(header)
    chunks: list[bytes] = []
    for node in (objects, connections):
        chunk, cursor = _encode_fbx_node(node, cursor)
        chunks.append(chunk)
    return header + b"".join(chunks) + b"\0" * 13


class WeaponImportTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = Path(tempfile.mkdtemp(prefix="weapon-import-"))
        self.addCleanup(shutil.rmtree, self.temp, True)
        self.hub_path = self.temp / "client_hub.json"
        self.world_path = self.temp / "world.json"
        shutil.copy2(ROOT / "content/client_hub.json", self.hub_path)
        shutil.copy2(ROOT / "content/world.json", self.world_path)
        self.original_hub = json.loads(self.hub_path.read_text())
        self.original_world = json.loads(self.world_path.read_text())

    def test_import_unapproved_keeps_fallback_and_registers_lods(self) -> None:
        client_assets = self.temp / "client_assets"
        browser_assets = self.temp / "browser_assets"
        turntable = self.temp / "ar4-turntable.png"
        result = iw.import_weapon(
            FIXTURE,
            target_length=TARGET_LENGTH,
            weapon_id="ar4",
            approved=False,
            client_assets=client_assets,
            browser_assets=browser_assets,
            hub_path=self.hub_path,
            world_path=self.world_path,
            docs_output=turntable,
            update_registry=True,
        )
        self.assertEqual(result["source_triangles"], 25024)
        triangles = result["triangles"]
        self.assertEqual(triangles[0], 15120)
        self.assertTrue(12000 <= triangles[0] <= 18000)
        self.assertTrue(0 < triangles[1] < triangles[0])
        self.assertTrue(0 < triangles[2] <= 3000)
        self.assertLess(triangles[2], triangles[1])

        for level in (0, 1, 2):
            name = f"ar4_lod{level}.glb"
            native = (client_assets / name).read_bytes()
            browser = (browser_assets / name).read_bytes()
            self.assertEqual(native, browser)
            stats = iw.glb_stats(native)
            self.assertEqual(stats["triangles"], triangles[level])
            self.assertEqual(len(stats["json"].get("materials", [])), 1)
            self.assertTrue(stats["json"].get("images"))
            self.assertIn("bufferView", stats["json"]["images"][0])
            nodes = stats["json"]["nodes"]
            names = [node.get("name") for node in nodes]
            for socket in iw.SOCKET_NAMES:
                self.assertIn(socket, names, f"LOD{level} missing {socket}")
            self.assertEqual(
                iw.validate_glb_bytes(native, level, TARGET_LENGTH, name), []
            )
            if level == 0:
                muzzle = next(n for n in nodes if n.get("name") == "muzzle_socket")
                grip = next(n for n in nodes if n.get("name") == "right_grip")
                port = next(n for n in nodes if n.get("name") == "ejection_port")
                self.assertAlmostEqual(muzzle["translation"][2], -TARGET_LENGTH, places=5)
                self.assertTrue(all(abs(v) < 1e-6 for v in grip.get("translation", [0, 0, 0])))
                self.assertIn("translation", port)

        self.assertEqual(
            iw.validate_weapon(
                FIXTURE,
                expected_length=TARGET_LENGTH,
                client_assets=client_assets,
                hub_path=self.hub_path,
            ),
            [],
        )
        self.assertTrue(turntable.exists())
        self.assertEqual(turntable.read_bytes()[:8], b"\x89PNG\r\n\x1a\n")
        self.assertGreater(turntable.stat().st_size, 20_000)

        hub = json.loads(self.hub_path.read_text())
        world = json.loads(self.world_path.read_text())
        definition = hub["weapon_models"]["ar4"]
        previous = self.original_hub["weapon_models"]["ar4"]
        # The shipped fallback stays active until explicit approval.
        self.assertEqual(definition["browser_model"], previous["browser_model"])
        self.assertEqual(definition["native_model"], previous["native_model"])
        self.assertEqual(definition["triangles"], previous["triangles"])
        self.assertEqual(definition["source_license"], "CC0-1.0")
        self.assertFalse(definition["approved"])
        self.assertEqual(definition["candidate_license"], "CC0-1.0")
        self.assertEqual(definition["source"], "assets_src/weapons/ar4")
        self.assertEqual(
            definition["fallback"],
            {
                "browser_model": previous["browser_model"],
                "native_model": previous["native_model"],
                "triangles": previous["triangles"],
                "source_license": "CC0-1.0",
            },
        )
        self.assertEqual(
            definition["lods"],
            [
                {
                    "level": level,
                    "browser_model": f"weapons/ar4_lod{level}.glb",
                    "native_model": f"res://assets/weapons/ar4_lod{level}.glb",
                    "triangles": triangles[level],
                }
                for level in (0, 1, 2)
            ],
        )
        self.assertEqual(set(hub["weapon_models"]), set(self.original_hub["weapon_models"]))
        for weapon_id, model in hub["weapon_models"].items():
            if weapon_id != "ar4":
                self.assertEqual(model, self.original_hub["weapon_models"][weapon_id])

        # Only the asset link is added; stats, attachments and loadout content stay identical.
        self.assertEqual(set(world), set(self.original_world))
        self.assertEqual(
            world["zones"][0]["training"]["attachments"],
            self.original_world["zones"][0]["training"]["attachments"],
        )
        new_weapons = world["zones"][0]["training"]["weapons"]
        old_weapons = self.original_world["zones"][0]["training"]["weapons"]
        self.assertEqual(len(new_weapons), len(old_weapons))
        for new_weapon, old_weapon in zip(new_weapons, old_weapons):
            expected = dict(old_weapon)
            if old_weapon["id"] == "ar4":
                expected["asset"] = "ar4"
            self.assertEqual(new_weapon, expected)
        for key in world["zones"][0]:
            if key != "training":
                self.assertEqual(world["zones"][0][key], self.original_world["zones"][0][key])

    def test_import_approved_switches_active_model(self) -> None:
        client_assets = self.temp / "client_assets"
        browser_assets = self.temp / "browser_assets"
        turntable = self.temp / "ar4-turntable.png"
        iw.import_weapon(
            FIXTURE,
            target_length=TARGET_LENGTH,
            weapon_id="ar4",
            approved=True,
            client_assets=client_assets,
            browser_assets=browser_assets,
            hub_path=self.hub_path,
            world_path=self.world_path,
            docs_output=turntable,
        )
        hub = json.loads(self.hub_path.read_text())
        definition = hub["weapon_models"]["ar4"]
        self.assertTrue(definition["approved"])
        self.assertEqual(definition["browser_model"], "weapons/ar4_lod0.glb")
        self.assertEqual(definition["native_model"], "res://assets/weapons/ar4_lod0.glb")
        self.assertEqual(definition["triangles"], 15120)
        self.assertEqual(definition["source_license"], "CC0-1.0")
        self.assertEqual(definition["fallback"]["browser_model"], "weapons/ar4.glb")
        world = json.loads(self.world_path.read_text())
        old_weapons = self.original_world["zones"][0]["training"]["weapons"]
        new_weapons = world["zones"][0]["training"]["weapons"]
        for old_weapon, new_weapon in zip(old_weapons, new_weapons):
            expected = dict(old_weapon)
            if old_weapon["id"] == "ar4":
                expected["asset"] = "ar4"
            self.assertEqual(new_weapon, expected)

    def test_validator_rejects_over_budget(self) -> None:
        parts, sockets, texture, metallic, roughness, license_text = _normalized_fixture()
        data = _export(parts, sockets, texture, metallic, roughness, license_text)
        self.assertEqual(iw.glb_stats(data)["triangles"], 25024)
        errors = iw.validate_glb_bytes(data, 0, TARGET_LENGTH, "too_heavy.glb")
        self.assertTrue(any("over 18000 triangle budget" in error for error in errors), errors)

    def test_validator_rejects_missing_sockets_and_license(self) -> None:
        folder = self.temp / "broken"
        shutil.copytree(FIXTURE, folder)
        (folder / "LICENSE.txt").unlink()
        errors = iw.validate_source(folder)
        self.assertTrue(any("missing LICENSE.txt" in error for error in errors), errors)

        shutil.copy2(FIXTURE / "LICENSE.txt", folder / "LICENSE.txt")
        sockets = json.loads((folder / "sockets.json").read_text())
        del sockets["sockets"]["underbarrel"]
        (folder / "sockets.json").write_text(json.dumps(sockets))
        errors = iw.validate_source(folder)
        self.assertTrue(any("underbarrel" in error for error in errors), errors)

        parts, source_sockets, texture, metallic, roughness, license_text = _decimated_fixture_parts()
        data = _export(parts, source_sockets, texture, metallic, roughness, license_text)
        self.assertEqual(iw.validate_glb_bytes(data, 0, TARGET_LENGTH), [])

        def remove_port(g):
            g["nodes"] = [n for n in g["nodes"] if n.get("name") != "ejection_port"]

        broken = _tamper_glb(data, remove_port)
        errors = iw.validate_glb_bytes(broken, 0, TARGET_LENGTH, "no_port.glb")
        self.assertTrue(any("missing socket ejection_port" in error for error in errors), errors)

    def test_validator_rejects_wrong_scale_and_flipped_orientation(self) -> None:
        parts, sockets, texture, metallic, roughness, license_text = _decimated_fixture_parts()
        valid = _export(parts, sockets, texture, metallic, roughness, license_text)
        self.assertEqual(iw.validate_glb_bytes(valid, 0, TARGET_LENGTH), [])

        scaled = {}
        for name, part in parts.items():
            clone = {**part, "positions": [], "uvs": list(part["uvs"]), "tris": list(part["tris"])}
            clone["positions"] = [(p[0] * 0.35, p[1] * 0.35, p[2] * 0.35) for p in part["positions"]]
            scaled[name] = clone
        wrong_scale = _export(scaled, sockets, texture, metallic, roughness, license_text)
        errors = iw.validate_glb_bytes(wrong_scale, 0, TARGET_LENGTH, "wrong_scale.glb")
        self.assertTrue(any("wrong scale" in error for error in errors), errors)

        flipped = {}
        for name, part in parts.items():
            clone = {**part, "positions": [], "uvs": list(part["uvs"]), "tris": list(part["tris"])}
            clone["positions"] = [(p[0], p[1], -p[2]) for p in part["positions"]]
            flipped[name] = clone
        flipped_sockets = {name: (p[0], p[1], -p[2]) for name, p in sockets.items()}
        wrong_way = _export(flipped, flipped_sockets, texture, metallic, roughness, license_text)
        errors = iw.validate_glb_bytes(wrong_way, 0, TARGET_LENGTH, "flipped.glb")
        self.assertTrue(
            any("flipped" in error or "not forward" in error for error in errors), errors
        )

    def test_validator_detects_exported_over_budget_file(self) -> None:
        parts, sockets, texture, metallic, roughness, license_text = _normalized_fixture()
        client_assets = self.temp / "client_assets"
        client_assets.mkdir()
        for level in (0, 1, 2):
            data = _export(parts, sockets, texture, metallic, roughness, license_text)
            (client_assets / f"ar4_lod{level}.glb").write_bytes(data)
        errors = iw.validate_weapon(
            FIXTURE,
            expected_length=TARGET_LENGTH,
            client_assets=client_assets,
            hub_path=self.hub_path,
        )
        self.assertTrue(any("ar4_lod0.glb" in error and "over" in error for error in errors), errors)

    def test_validate_follows_source_folder_to_registered_weapon_id(self) -> None:
        source_folder = self.temp / "carbine_candidate"
        source_folder.mkdir()
        vertices, quads, sockets_dict = _cube()
        sockets_source = {name: tuple(value) for name, value in sockets_dict.items()}
        (source_folder / "model.obj").write_text(_obj_text(vertices, quads))
        (source_folder / "sockets.json").write_text(json.dumps({"sockets": sockets_dict}))
        shutil.copy2(FIXTURE / "LICENSE.txt", source_folder / "LICENSE.txt")
        primitives, materials, source_texture = iw.load_model(source_folder / "model.obj")
        parts, sockets, _ = iw.normalize_weapon(
            primitives, materials, sockets_source, 0.6
        )
        texture, metallic, roughness = iw.prepare_materials(
            primitives, materials, source_texture
        )
        license_text = iw.read_license(source_folder)
        data = _export(parts, sockets, texture, metallic, roughness, license_text)
        client_assets = self.temp / "client_assets"
        client_assets.mkdir()
        for level in (0, 1, 2):
            (client_assets / f"carbine_candidate_lod{level}.glb").write_bytes(data)
        hub = json.loads(self.hub_path.read_text())
        hub["weapon_models"]["ar4"]["source"] = "assets_src/weapons/carbine_candidate"
        hub["weapon_models"]["ar4"]["length"] = 0.6
        self.hub_path.write_text(json.dumps(hub))
        self.assertEqual(
            iw.validate_weapon(
                source_folder,
                client_assets=client_assets,
                hub_path=self.hub_path,
            ),
            [],
        )
        self.assertEqual(
            iw.registry_definition_for_asset(hub, "carbine_candidate"),
            hub["weapon_models"]["ar4"],
        )

    def test_obj_and_fbx_readers_normalize_to_valid_glb(self) -> None:
        vertices, quads, sockets_dict = _cube()
        sockets_source = {name: tuple(value) for name, value in sockets_dict.items()}
        license_text = iw.read_license(FIXTURE)
        sources = {
            "model.obj": _obj_text(vertices, quads),
            "model_ascii.fbx": _fbx_ascii_text(vertices, quads),
        }
        binary_path = self.temp / "model_binary.fbx"
        binary_path.write_bytes(_fbx_binary_bytes(vertices, quads))
        for name, text in sources.items():
            path = self.temp / name
            path.write_text(text)

        paths = [
            self.temp / "model.obj",
            self.temp / "model_ascii.fbx",
            binary_path,
        ]
        for path in paths:
            with self.subTest(path=path.name):
                primitives, materials, source_texture = iw.load_model(path)
                self.assertEqual(sum(len(p["tris"]) for p in primitives), 12)
                parts, sockets, _ = iw.normalize_weapon(
                    primitives, materials, sockets_source, 0.6
                )
                texture, metallic, roughness = iw.prepare_materials(
                    primitives, materials, source_texture
                )
                data = _export(parts, sockets, texture, metallic, roughness, license_text)
                self.assertEqual(iw.glb_stats(data)["triangles"], 12)
                self.assertEqual(iw.validate_glb_bytes(data, 0, 0.6), [])


if __name__ == "__main__":
    unittest.main()
