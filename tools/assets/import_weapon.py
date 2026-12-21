#!/usr/bin/env python3
"""Import a weapon model into Project Mission's metre-scale, socketed GLB pipeline.

Input folder: assets_src/weapons/<name>/
  model.glb | model.gltf | model.obj | model.fbx   artist source mesh
  sockets.json                                     required socket positions in source space
  LICENSE.txt                                      source, author and licence

The importer normalises units to metres, orientation to Y-up / -Z muzzle,
origin to the right grip, merges materials to one PBR material, decimates to
LOD0/LOD1/LOD2 budgets, embeds the seven required sockets and writes identical
GLBs to both client asset trees.  Output is validated before content is touched.
"""
from __future__ import annotations

import argparse
import base64
import io
import json
import math
import re
import shutil
import struct
import sys
import zlib
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
CLIENT_ASSETS = ROOT / "client/assets/weapons"
BROWSER_ASSETS = ROOT / "server/internal/launcher/web/play/assets/weapons"
WORLD_PATH = ROOT / "content/world.json"
HUB_PATH = ROOT / "content/client_hub.json"
DOCS_DIR = ROOT / "docs"

SOCKET_NAMES = (
    "muzzle_socket",
    "ejection_port",
    "optic_socket",
    "right_grip",
    "left_grip",
    "magazine",
    "underbarrel",
)
ANIMATED_PARTS = ("magazine", "bolt", "slide", "pump")
LOD_BUDGETS = {0: 18000, 1: 9000, 2: 3000}
LOD_TARGETS = {0: 15000, 1: 7500, 2: 2800}
LOD_MIN_RECOMMENDED = {0: 12000, 1: 4000, 2: 1200}


class AssetError(RuntimeError):
    """Raised when an input or exported weapon violates the pipeline contract."""


def _vec(value: Any, label: str) -> tuple[float, float, float]:
    if not isinstance(value, (list, tuple)) or len(value) != 3:
        raise AssetError(f"{label} must be a 3-element array")
    try:
        out = tuple(float(v) for v in value)
    except (TypeError, ValueError) as exc:
        raise AssetError(f"{label} must contain finite numbers") from exc
    if not all(math.isfinite(v) for v in out):
        raise AssetError(f"{label} must contain finite numbers")
    return out  # type: ignore[return-value]


def _dot(a: tuple[float, float, float], b: tuple[float, float, float]) -> float:
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def _cross(a: tuple[float, float, float], b: tuple[float, float, float]) -> tuple[float, float, float]:
    return (
        a[1] * b[2] - a[2] * b[1],
        a[2] * b[0] - a[0] * b[2],
        a[0] * b[1] - a[1] * b[0],
    )


def _sub(a: tuple[float, float, float], b: tuple[float, float, float]) -> tuple[float, float, float]:
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def _norm(a: tuple[float, float, float]) -> float:
    return math.sqrt(_dot(a, a))


def _unit(a: tuple[float, float, float]) -> tuple[float, float, float]:
    length = _norm(a)
    if length <= 1e-12:
        raise AssetError("zero-length direction")
    return (a[0] / length, a[1] / length, a[2] / length)


def _mat_identity() -> list[float]:
    return [1.0, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 0.0, 1.0]


def _mat_mul(a: list[float], b: list[float]) -> list[float]:
    out = [0.0] * 16
    for r in range(4):
        for c in range(4):
            out[r * 4 + c] = sum(a[r * 4 + k] * b[k * 4 + c] for k in range(4))
    return out


def _mat_apply(m: list[float], p: tuple[float, float, float]) -> tuple[float, float, float]:
    x, y, z = p
    return (
        m[0] * x + m[1] * y + m[2] * z + m[3],
        m[4] * x + m[5] * y + m[6] * z + m[7],
        m[8] * x + m[9] * y + m[10] * z + m[11],
    )


def _mat_det3(m: list[float]) -> float:
    return (
        m[0] * (m[5] * m[10] - m[6] * m[9])
        - m[1] * (m[4] * m[10] - m[6] * m[8])
        + m[2] * (m[4] * m[9] - m[5] * m[8])
    )


def _trs(t: tuple[float, float, float], q: tuple[float, float, float, float], s: tuple[float, float, float]) -> list[float]:
    x, y, z, w = q
    n = math.sqrt(x * x + y * y + z * z + w * w) or 1.0
    x, y, z, w = x / n, y / n, z / n, w / n
    r00, r01, r02 = 1 - 2 * (y * y + z * z), 2 * (x * y - z * w), 2 * (x * z + y * w)
    r10, r11, r12 = 2 * (x * y + z * w), 1 - 2 * (x * x + z * z), 2 * (y * z - x * w)
    r20, r21, r22 = 2 * (x * z - y * w), 2 * (y * z + x * w), 1 - 2 * (x * x + y * y)
    return [
        r00 * s[0], r01 * s[1], r02 * s[2], t[0],
        r10 * s[0], r11 * s[1], r12 * s[2], t[1],
        r20 * s[0], r21 * s[1], r22 * s[2], t[2],
        0.0, 0.0, 0.0, 1.0,
    ]


def _euler_xyz(deg: tuple[float, float, float]) -> list[float]:
    rx, ry, rz = (math.radians(v) for v in deg)
    cx, sx, cy, sy, cz, sz = math.cos(rx), math.sin(rx), math.cos(ry), math.sin(ry), math.cos(rz), math.sin(rz)
    mx = [1, 0, 0, 0, 0, cx, -sx, 0, 0, sx, cx, 0, 0, 0, 0, 1]
    my = [cy, 0, sy, 0, 0, 1, 0, 0, -sy, 0, cy, 0, 0, 0, 0, 1]
    mz = [cz, -sz, 0, 0, sz, cz, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1]
    return _mat_mul(mz, _mat_mul(my, mx))


# ---------------------------------------------------------------------------
# Source model readers


def _new_primitive(name: str, material: str = "") -> dict[str, Any]:
    return {"name": name, "positions": [], "uvs": [], "tris": [], "material": material}


def _append_triangle(prim: dict[str, Any], corners: list[tuple[tuple[float, float, float], tuple[float, float]]]) -> None:
    base = len(prim["positions"])
    for p, uv in corners:
        prim["positions"].append(p)
        prim["uvs"].append(uv)
    prim["tris"].append((base, base + 1, base + 2))


def _gltf_accessor(g: dict[str, Any], binary: bytes, index: int, base_dir: Path) -> list[Any]:
    accessor = g["accessors"][index]
    if "sparse" in accessor:
        raise AssetError("sparse glTF accessors are not supported")
    width = {"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[accessor["type"]]
    comp = accessor["componentType"]
    fmt, size = {5120: ("b", 1), 5121: ("B", 1), 5122: ("h", 2), 5123: ("H", 2), 5125: ("I", 4), 5126: ("f", 4)}[comp]
    view = g["bufferViews"][accessor["bufferView"]]
    buffer = g["buffers"][view.get("buffer", 0)]
    if "uri" in buffer:
        uri = buffer["uri"]
        if uri.startswith("data:"):
            raw = base64.b64decode(uri.split(",", 1)[1])
        else:
            raw = (base_dir / uri).read_bytes()
    else:
        raw = binary
    offset = view.get("byteOffset", 0) + accessor.get("byteOffset", 0)
    stride = view.get("byteStride") or width * size
    count = accessor["count"]
    normalized = accessor.get("normalized", False)
    values: list[Any] = []
    for i in range(count):
        start = offset + i * stride
        row = struct.unpack_from("<" + fmt * width, raw, start)
        if normalized and width == 1:
            if fmt in ("b", "h"):
                row = tuple(max(v / (127 if fmt == "b" else 32767), -1.0) for v in row)
            else:
                row = tuple(v / (255 if fmt == "B" else 65535) for v in row)
        values.append(row[0] if width == 1 else row)
    return values


def _read_gltf(data: bytes, base_dir: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]], bytes | None]:
    if data[:4] == b"glTF":
        _, version, length = struct.unpack_from("<4sII", data, 0)
        if version != 2:
            raise AssetError("only glTF 2.0 is supported")
        offset = 12
        g: dict[str, Any] | None = None
        binary = b""
        while offset < min(length, len(data)):
            chunk_len, chunk_type = struct.unpack_from("<II", data, offset)
            chunk = data[offset + 8 : offset + 8 + chunk_len]
            offset += 8 + chunk_len
            if chunk_type == 0x4E4F534A:
                g = json.loads(chunk.decode("utf-8"))
            elif chunk_type == 0x004E4942:
                binary = chunk
        if g is None:
            raise AssetError("GLB has no JSON chunk")
    else:
        g = json.loads(data.decode("utf-8"))
        binary = b""
    nodes = g.get("nodes", [])
    scenes = g.get("scenes", [])
    roots = scenes[g.get("scene", 0)]["nodes"] if scenes else [i for i in range(len(nodes))]
    primitives: list[dict[str, Any]] = []
    material_defs: dict[str, dict[str, Any]] = {}
    texture_bytes: bytes | None = None
    for index, mat in enumerate(g.get("materials", [])):
        name = mat.get("name") or f"material_{index}"
        pbr = mat.get("pbrMetallicRoughness", {})
        base = pbr.get("baseColorFactor", [0.42, 0.45, 0.43, 1.0])
        material_defs[name] = {
            "baseColor": list(base),
            "metallic": float(pbr.get("metallicFactor", 0.65)),
            "roughness": float(pbr.get("roughnessFactor", 0.45)),
        }
        tex = pbr.get("baseColorTexture")
        if tex is not None and texture_bytes is None:
            texture = g.get("textures", [])[tex["index"]]
            image = g.get("images", [])[texture["source"]]
            if "bufferView" in image:
                view = g["bufferViews"][image["bufferView"]]
                start = view.get("byteOffset", 0)
                texture_bytes = binary[start : start + view["byteLength"]]
            elif "uri" in image:
                uri = image["uri"]
                if uri.startswith("data:"):
                    texture_bytes = base64.b64decode(uri.split(",", 1)[1])
                else:
                    texture_bytes = (base_dir / uri).read_bytes()
    if not material_defs:
        material_defs["default"] = {"baseColor": [0.42, 0.45, 0.43, 1.0], "metallic": 0.65, "roughness": 0.45}

    def visit(node_index: int, parent: list[float]) -> None:
        nonlocal texture_bytes
        node = nodes[node_index]
        if "matrix" in node:
            m = node["matrix"]
            local = [m[0], m[4], m[8], m[12], m[1], m[5], m[9], m[13], m[2], m[6], m[10], m[14], m[3], m[7], m[11], m[15]]
        else:
            local = _trs(
                tuple(node.get("translation", [0.0, 0.0, 0.0])),
                tuple(node.get("rotation", [0.0, 0.0, 0.0, 1.0])),
                tuple(node.get("scale", [1.0, 1.0, 1.0])),
            )
        world = _mat_mul(parent, local)
        mirrored = _mat_det3(world) < 0
        if "mesh" in node:
            mesh = g["meshes"][node["mesh"]]
            node_name = node.get("name") or mesh.get("name") or "mesh"
            for prim_index, primitive in enumerate(mesh.get("primitives", [])):
                mode = primitive.get("mode", 4)
                if mode not in (4, 5, 6):
                    continue
                attrs = primitive.get("attributes", {})
                if "POSITION" not in attrs:
                    continue
                positions = _gltf_accessor(g, binary, attrs["POSITION"], base_dir)
                uvs = _gltf_accessor(g, binary, attrs["TEXCOORD_0"], base_dir) if "TEXCOORD_0" in attrs else [(0.0, 0.0)] * len(positions)
                if "indices" in primitive:
                    indices = [int(v) for v in _gltf_accessor(g, binary, primitive["indices"], base_dir)]
                else:
                    indices = list(range(len(positions)))
                mat_index = primitive.get("material")
                mat_name = g.get("materials", [])[mat_index].get("name") or f"material_{mat_index}" if mat_index is not None else next(iter(material_defs))
                if mat_name not in material_defs:
                    mat_name = next(iter(material_defs))
                out = _new_primitive(node_name, mat_name)
                world_positions = [_mat_apply(world, tuple(p)) for p in positions]
                if mode == 4:
                    loops = [indices[i : i + 3] for i in range(0, len(indices) - 2, 3)]
                elif mode == 5:
                    loops = []
                    for i in range(len(indices) - 2):
                        loop = indices[i : i + 3] if i % 2 == 0 else [indices[i + 1], indices[i], indices[i + 2]]
                        loops.append(loop)
                else:
                    loops = [[indices[0], indices[i], indices[i + 1]] for i in range(1, len(indices) - 1)]
                for loop in loops:
                    if len(loop) != 3:
                        continue
                    if mirrored:
                        loop = [loop[0], loop[2], loop[1]]
                    _append_triangle(out, [(world_positions[i], (float(uvs[i][0]), float(uvs[i][1]))) for i in loop])
                if out["tris"]:
                    primitives.append(out)
        for child in node.get("children", []):
            visit(child, world)

    for root in roots:
        visit(root, _mat_identity())
    return primitives, material_defs, texture_bytes


def _load_gltf_file(path: Path, base_dir: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]], bytes | None]:
    return _read_gltf(path.read_bytes(), base_dir)


def _parse_mtl(path: Path) -> dict[str, dict[str, Any]]:
    materials: dict[str, dict[str, Any]] = {}
    current: dict[str, Any] | None = None
    if not path.exists():
        return materials
    for raw in path.read_text(errors="ignore").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split()
        key = parts[0].lower()
        if key == "newmtl" and len(parts) > 1:
            current = {"baseColor": [0.5, 0.5, 0.5, 1.0], "metallic": 0.35, "roughness": 0.5, "map": None}
            materials[parts[1]] = current
        elif current is not None and key == "kd" and len(parts) >= 4:
            r, g, b = (float(v) for v in parts[1:4])
            current["baseColor"] = [r, g, b, 1.0]
        elif current is not None and key == "ks" and len(parts) >= 4:
            current["metallic"] = max(0.0, min(1.0, max(float(v) for v in parts[1:4])))
        elif current is not None and key == "ns" and len(parts) >= 2:
            current["roughness"] = max(0.05, min(1.0, 1.0 - float(parts[1]) / 1000.0))
        elif current is not None and key == "map_kd" and len(parts) >= 2:
            current["map"] = " ".join(parts[1:])
    return materials


def _read_obj(path: Path, base_dir: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]], bytes | None]:
    vertices: list[tuple[float, float, float]] = []
    texcoords: list[tuple[float, float]] = []
    normals: list[tuple[float, float, float]] = []
    material_defs: dict[str, dict[str, Any]] = {}
    primitives_by_key: dict[tuple[str, str], dict[str, Any]] = {}
    current_object = "body"
    current_material = "default"
    texture_bytes: bytes | None = None
    for raw in path.read_text(errors="ignore").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split()
        key = parts[0]
        if key == "v" and len(parts) >= 4:
            vertices.append((float(parts[1]), float(parts[2]), float(parts[3])))
        elif key == "vt" and len(parts) >= 3:
            texcoords.append((float(parts[1]), 1.0 - float(parts[2])))
        elif key == "vn" and len(parts) >= 4:
            normals.append((float(parts[1]), float(parts[2]), float(parts[3])))
        elif key in ("o", "g") and len(parts) >= 2:
            current_object = " ".join(parts[1:])
            if current_object.lower() in ("default", "mesh"):
                current_object = "body"
        elif key == "usemtl" and len(parts) >= 2:
            current_material = " ".join(parts[1:])
            material_defs.setdefault(current_material, {"baseColor": [0.42, 0.45, 0.43, 1.0], "metallic": 0.65, "roughness": 0.45})
        elif key == "mtllib" and len(parts) >= 2:
            mtl_path = base_dir / " ".join(parts[1:])
            for name, definition in _parse_mtl(mtl_path).items():
                material_defs[name] = definition
                if definition.get("map") and texture_bytes is None:
                    candidate = (mtl_path.parent / definition["map"]).resolve()
                    if candidate.exists():
                        texture_bytes = candidate.read_bytes()
        elif key == "f" and len(parts) >= 4:
            corners: list[tuple[tuple[float, float, float], tuple[float, float]]] = []
            for token in parts[1:]:
                chunks = token.split("/")
                vi = int(chunks[0])
                vi = vi - 1 if vi > 0 else len(vertices) + vi
                uv = (0.0, 0.0)
                if len(chunks) > 1 and chunks[1]:
                    ti = int(chunks[1])
                    ti = ti - 1 if ti > 0 else len(texcoords) + ti
                    if 0 <= ti < len(texcoords):
                        uv = texcoords[ti]
                if not (0 <= vi < len(vertices)):
                    raise AssetError(f"OBJ face references missing vertex {token}")
                corners.append((vertices[vi], uv))
            prim = primitives_by_key.setdefault((current_object, current_material), _new_primitive(current_object, current_material))
            for i in range(1, len(corners) - 1):
                _append_triangle(prim, [corners[0], corners[i], corners[i + 1]])
    material_defs.setdefault("default", {"baseColor": [0.42, 0.45, 0.43, 1.0], "metallic": 0.65, "roughness": 0.45})
    return list(primitives_by_key.values()), material_defs, texture_bytes


# --- Minimal static FBX reader (binary and ASCII, mesh/texture-less) --------


def _fbx_array_values(block: bytes, kind: str) -> tuple[list[Any], int]:
    array_len, encoding, compressed_len = struct.unpack_from("<III", block, 0)
    if encoding not in (0, 1):
        raise AssetError("unsupported FBX array encoding")
    payload = block[12 : 12 + compressed_len]
    raw = zlib.decompress(payload) if encoding == 1 else payload
    fmts = {"f": "f", "d": "d", "i": "i", "l": "q", "b": "?"}
    if kind not in fmts:
        raise AssetError(f"unsupported FBX array type {kind!r}")
    size = struct.calcsize("<" + fmts[kind])
    if len(raw) < array_len * size:
        raise AssetError("truncated FBX array")
    values = list(struct.unpack_from("<" + fmts[kind] * array_len, raw, 0))
    return values, 12 + compressed_len


def _fbx_binary_nodes(data: bytes) -> list[dict[str, Any]]:
    if not data.startswith(b"Kaydara FBX Binary"):
        raise AssetError("not a binary FBX file")
    if len(data) < 27:
        raise AssetError("truncated FBX header")
    version = struct.unpack_from("<I", data, 23)[0]
    wide = version >= 7500
    header_size = 25 if wide else 13

    def read_prop(pos: int) -> tuple[Any, int, str]:
        if pos >= len(data):
            raise AssetError("truncated FBX property")
        kind = chr(data[pos])
        pos += 1
        if kind == "Y":
            return struct.unpack_from("<h", data, pos)[0], pos + 2, kind
        if kind == "C":
            return bool(data[pos]), pos + 1, kind
        if kind == "I":
            return struct.unpack_from("<i", data, pos)[0], pos + 4, kind
        if kind == "F":
            return struct.unpack_from("<f", data, pos)[0], pos + 4, kind
        if kind == "D":
            return struct.unpack_from("<d", data, pos)[0], pos + 8, kind
        if kind == "L":
            return struct.unpack_from("<q", data, pos)[0], pos + 8, kind
        if kind in ("S", "R"):
            length = struct.unpack_from("<I", data, pos)[0]
            raw = data[pos + 4 : pos + 4 + length]
            return (raw.decode("utf-8", "replace") if kind == "S" else raw), pos + 4 + length, kind
        if kind in "fdilb":
            values, consumed = _fbx_array_values(data[pos:], kind)
            return values, pos + consumed, kind
        raise AssetError(f"unsupported FBX property type {kind!r}")

    def read_node(pos: int) -> tuple[dict[str, Any] | None, int]:
        if pos + header_size > len(data):
            return None, len(data)
        if wide:
            end, count, prop_len, name_len = struct.unpack_from("<QQQB", data, pos)
        else:
            end, count, prop_len, name_len = struct.unpack_from("<IIIB", data, pos)
        if end == 0:
            return None, pos + header_size
        if end > len(data) or end < pos + header_size + name_len:
            raise AssetError("invalid FBX node bounds")
        name = data[pos + header_size : pos + header_size + name_len].decode("utf-8", "replace")
        prop_pos = pos + header_size + name_len
        props: list[Any] = []
        try:
            for _ in range(count):
                value, prop_pos, kind = read_prop(prop_pos)
                props.append((value, kind))
            children: list[dict[str, Any]] = []
            child_pos = pos + header_size + name_len + prop_len
            while child_pos < end:
                child, next_pos = read_node(child_pos)
                if child is None or next_pos <= child_pos:
                    break
                children.append(child)
                child_pos = next_pos
        except (struct.error, IndexError) as exc:
            raise AssetError(f"corrupt FBX node {name}") from exc
        return {"name": name, "props": props, "children": children}, end

    nodes: list[dict[str, Any]] = []
    pos = 27
    while pos + header_size <= len(data):
        node, next_pos = read_node(pos)
        if node is None:
            if next_pos <= pos:
                break
            pos = next_pos
            continue
        nodes.append(node)
        pos = next_pos
    return nodes


def _ascii_value(text: str) -> Any:
    text = text.strip()
    if text.startswith('"') and text.endswith('"'):
        return text[1:-1]
    try:
        return int(text)
    except ValueError:
        try:
            return float(text)
        except ValueError:
            return text


def _split_ascii_values(text: str) -> list[Any]:
    tokens: list[str] = []
    current = ""
    quoted = False
    for ch in text:
        if ch == '"':
            quoted = not quoted
            current += ch
        elif ch == "," and not quoted:
            if current.strip():
                tokens.append(current.strip())
            current = ""
        else:
            current += ch
    if current.strip():
        tokens.append(current.strip())
    return [_ascii_value(t) for t in tokens]


def _fbx_ascii_nodes(text: str) -> list[dict[str, Any]]:
    lines: list[str] = []
    for raw in text.splitlines():
        line = raw.strip()
        if not line or line.startswith(";"):
            continue
        # Strip unquoted trailing comments.
        quoted = False
        cut = -1
        for index, ch in enumerate(line):
            if ch == '"':
                quoted = not quoted
            elif ch == ";" and not quoted:
                cut = index
                break
        if cut >= 0:
            line = line[:cut].strip()
        if line:
            lines.append(line)

    def parse_nodes(idx: int) -> tuple[list[dict[str, Any]], int]:
        nodes: list[dict[str, Any]] = []
        while idx < len(lines):
            line = lines[idx]
            if line == "}":
                return nodes, idx + 1
            if ":" not in line:
                idx += 1
                continue
            name, rest = line.split(":", 1)
            name = name.strip()
            rest = rest.strip()
            block = rest.endswith("{")
            header = rest[:-1].strip() if block else rest
            props_raw = "" if header.startswith("*") else header
            props = [(v, "ascii") for v in _split_ascii_values(props_raw)] if props_raw else []
            node: dict[str, Any] = {"name": name, "props": props, "children": []}
            if block:
                child_nodes, idx = parse_nodes(idx + 1)
                array_names = {
                    "Vertices", "PolygonVertexIndex", "Normals", "UV", "UVIndex",
                    "Materials", "DiffuseColor", "Diffuse",
                }
                if name in array_names and child_nodes and all(c["name"] == "a" for c in child_nodes):
                    values: list[Any] = []
                    for child in child_nodes:
                        values.extend(_node_values(child))
                    node["array"] = values
                    node["children"] = []
                else:
                    node["children"] = child_nodes
            else:
                if name == "a":
                    node["props"] = [(v, "ascii") for v in _split_ascii_values(rest)]
                idx += 1
            nodes.append(node)
        return nodes, idx

    nodes, _ = parse_nodes(0)
    return nodes


def _node_children(node: dict[str, Any], name: str) -> list[dict[str, Any]]:
    return [c for c in node.get("children", []) if c["name"] == name]


def _node_values(node: dict[str, Any] | None) -> list[Any]:
    if not node:
        return []
    if "array" in node:
        return list(node["array"])
    values: list[Any] = []
    for prop in node.get("props", []):
        value = prop[0] if isinstance(prop, tuple) else prop
        if isinstance(value, (list, tuple)):
            values.extend(value)
        else:
            values.append(value)
    return values


def _fbx_model_transform(model: dict[str, Any]) -> list[float]:
    t = (0.0, 0.0, 0.0)
    r = (0.0, 0.0, 0.0)
    s = (1.0, 1.0, 1.0)
    for p70 in _node_children(model, "Properties70"):
        for prop in _node_children(p70, "P"):
            vals = _node_values(prop)
            if not vals:
                continue
            key = str(vals[0])
            nums = vals[4:]
            if len(nums) >= 3 and all(isinstance(v, (int, float)) for v in nums[:3]):
                if key == "Lcl Translation":
                    t = (float(nums[0]), float(nums[1]), float(nums[2]))
                elif key == "Lcl Rotation":
                    r = (float(nums[0]), float(nums[1]), float(nums[2]))
                elif key == "Lcl Scaling":
                    s = (float(nums[0]), float(nums[1]), float(nums[2]))
    return _mat_mul(
        _trs(t, (0.0, 0.0, 0.0, 1.0), (1.0, 1.0, 1.0)),
        _mat_mul(_euler_xyz(r), _trs((0.0, 0.0, 0.0), (0.0, 0.0, 0.0, 1.0), s)),
    )


def _read_fbx(path: Path, base_dir: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]], bytes | None]:
    del base_dir  # FBX textures are optional; merged finish is generated if absent.
    data = path.read_bytes()
    if data.startswith(b"Kaydara FBX Binary"):
        nodes = _fbx_binary_nodes(data)
    else:
        nodes = _fbx_ascii_nodes(data.decode("utf-8", "replace"))
    objects = next((n for n in nodes if n["name"] == "Objects"), None)
    if not objects:
        raise AssetError("FBX has no Objects section")
    connections = next((n for n in nodes if n["name"] == "Connections"), None)
    geo_parent: dict[int, int] = {}
    if connections:
        for c in _node_children(connections, "C"):
            vals = _node_values(c)
            if len(vals) >= 3 and str(vals[0]) == "OO" and isinstance(vals[1], (int, float)) and isinstance(vals[2], (int, float)):
                geo_parent[int(vals[1])] = int(vals[2])
    models: dict[int, dict[str, Any]] = {}
    for model in _node_children(objects, "Model"):
        props = _node_values(model)
        if len(props) >= 1 and isinstance(props[0], (int, float)):
            models[int(props[0])] = model
    primitives: list[dict[str, Any]] = []
    for geom in _node_children(objects, "Geometry"):
        props = _node_values(geom)
        if len(props) < 1 or not isinstance(props[0], (int, float)):
            continue
        geom_id = int(props[0])
        name = str(props[1]) if len(props) > 1 else "body"
        verts_raw = _node_values(next(iter(_node_children(geom, "Vertices")), None))
        poly_raw = _node_values(next(iter(_node_children(geom, "PolygonVertexIndex")), None))
        if len(verts_raw) < 3 or not poly_raw:
            continue
        if len(verts_raw) % 3:
            raise AssetError("FBX vertices are not a multiple of three")
        positions = [
            (float(verts_raw[i]), float(verts_raw[i + 1]), float(verts_raw[i + 2]))
            for i in range(0, len(verts_raw), 3)
        ]
        uv_values: list[float] = []
        uv_indices: list[int] = []
        uv_mapping = "ByPolygonVertex"
        for layer in _node_children(geom, "LayerElementUV"):
            uv_node = next(iter(_node_children(layer, "UV")), None)
            idx_node = next(iter(_node_children(layer, "UVIndex")), None)
            uv_values = [float(v) for v in _node_values(uv_node)]
            uv_indices = [int(v) for v in _node_values(idx_node)]
            mapping_vals = _node_values(next(iter(_node_children(layer, "MappingInformationType")), None))
            if mapping_vals:
                uv_mapping = str(mapping_vals[0])
            break

        def corner_uv(vertex_index: int, corner_index: int) -> tuple[float, float]:
            if not uv_values:
                return (0.0, 0.0)
            if uv_indices:
                if uv_mapping == "ByControlPoint":
                    ui = uv_indices[vertex_index] if vertex_index < len(uv_indices) else vertex_index
                else:
                    ui = uv_indices[corner_index] if corner_index < len(uv_indices) else corner_index
            else:
                if uv_mapping == "ByControlPoint":
                    ui = vertex_index
                else:
                    ui = corner_index
            if ui * 2 + 1 < len(uv_values):
                return (uv_values[ui * 2], 1.0 - uv_values[ui * 2 + 1])
            return (0.0, 0.0)

        merged = _new_primitive(name, "default")
        corners: list[tuple[int, tuple[float, float]]] = []
        corner_index = 0
        for raw_idx in poly_raw:
            if not isinstance(raw_idx, (int, float)):
                raise AssetError("FBX polygon index is not numeric")
            idx = int(raw_idx)
            end = idx < 0
            if end:
                idx = -idx - 1
            if not (0 <= idx < len(positions)):
                raise AssetError("FBX polygon references missing vertex")
            corners.append((idx, corner_uv(idx, corner_index)))
            corner_index += 1
            if end:
                if len(corners) >= 3:
                    for i in range(1, len(corners) - 1):
                        _append_triangle(
                            merged,
                            [
                                (positions[corners[0][0]], corners[0][1]),
                                (positions[corners[i][0]], corners[i][1]),
                                (positions[corners[i + 1][0]], corners[i + 1][1]),
                            ],
                        )
                corners = []
        if not merged["tris"]:
            continue
        parent_id = geo_parent.get(geom_id)
        transform = _fbx_model_transform(models[parent_id]) if parent_id in models else _mat_identity()
        out = _new_primitive(name, "default")
        mirrored = _mat_det3(transform) < 0
        for p, uv in zip(merged["positions"], merged["uvs"]):
            out["positions"].append(_mat_apply(transform, p))
            out["uvs"].append(uv)
        for a, b, c in merged["tris"]:
            out["tris"].append((a, c, b) if mirrored else (a, b, c))
        primitives.append(out)
    material_defs = {"default": {"baseColor": [0.42, 0.45, 0.43, 1.0], "metallic": 0.65, "roughness": 0.45}}
    if not primitives:
        raise AssetError("FBX contains no polygon geometry")
    return primitives, material_defs, None


def load_model(path: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]], bytes | None]:
    suffix = path.suffix.lower()
    if suffix in (".glb", ".gltf"):
        return _load_gltf_file(path, path.parent)
    if suffix == ".obj":
        return _read_obj(path, path.parent)
    if suffix == ".fbx":
        return _read_fbx(path, path.parent)
    raise AssetError(f"unsupported model format: {path.suffix}")


# ---------------------------------------------------------------------------
# Normalisation, material preparation and decimation


def read_sockets(path: Path, require_all: bool = True) -> dict[str, tuple[float, float, float]]:
    if not path.exists():
        raise AssetError("missing sockets.json")
    try:
        raw = json.loads(path.read_text())
    except json.JSONDecodeError as exc:
        raise AssetError(f"invalid sockets.json: {exc}") from exc
    values = raw.get("sockets", raw) if isinstance(raw, dict) else raw
    if not isinstance(values, dict):
        raise AssetError("sockets.json must map socket names to [x, y, z]")
    sockets: dict[str, tuple[float, float, float]] = {}
    for name, value in values.items():
        sockets[str(name)] = _vec(value, f"socket {name}")
    if require_all:
        missing = [name for name in SOCKET_NAMES if name not in sockets]
        if missing:
            raise AssetError("sockets.json missing required sockets: " + ", ".join(missing))
    return sockets


def find_model_file(folder: Path) -> Path:
    for stem in ("model", "source", "weapon"):
        for suffix in (".glb", ".gltf", ".obj", ".fbx"):
            candidate = folder / (stem + suffix)
            if candidate.exists():
                return candidate
    for suffix in (".glb", ".gltf", ".obj", ".fbx"):
        files = sorted(folder.glob("*" + suffix))
        if files:
            return files[0]
    raise AssetError(f"no model.glb/model.gltf/model.obj/model.fbx in {folder}")


def read_license(folder: Path) -> str:
    path = folder / "LICENSE.txt"
    if not path.exists():
        raise AssetError("missing LICENSE.txt")
    text = path.read_text(errors="replace").strip()
    if not text:
        raise AssetError("LICENSE.txt is empty")
    lowered = text.lower()
    if "source" not in lowered and "author" not in lowered:
        raise AssetError("LICENSE.txt must record the source or author")
    if "license" not in lowered and "licence" not in lowered:
        raise AssetError("LICENSE.txt must record the licence")
    return text


def license_fields(text: str) -> dict[str, str]:
    fields: dict[str, str] = {}
    for line in text.splitlines():
        if ":" in line:
            key, value = line.split(":", 1)
            fields[key.strip().lower()] = value.strip()
    return fields


def license_id(text: str) -> str:
    fields = license_fields(text)
    raw = (fields.get("license") or fields.get("licence") or "CC0-1.0").strip()
    token = raw.split()[0].split("(")[0].strip(" ,;") if raw else "CC0-1.0"
    return token or "CC0-1.0"


def classify_part(name: str) -> str:
    lowered = name.lower()
    if "magazine" in lowered or lowered.startswith("mag"):
        return "magazine"
    if "slide" in lowered:
        return "slide"
    if "pump" in lowered:
        return "pump"
    if "bolt" in lowered:
        return "bolt"
    return "body"


def normalize_weapon(
    primitives: list[dict[str, Any]],
    materials: dict[str, dict[str, Any]],
    source_sockets: dict[str, tuple[float, float, float]],
    target_length: float,
) -> tuple[dict[str, dict[str, Any]], dict[str, tuple[float, float, float]], bool]:
    if target_length <= 0 or not math.isfinite(target_length):
        raise AssetError("target length must be a positive finite number")
    all_points = [p for prim in primitives for p in prim["positions"]]
    if len(all_points) < 3:
        raise AssetError("source model has no triangle geometry")
    lo = [min(p[i] for p in all_points) for i in range(3)]
    hi = [max(p[i] for p in all_points) for i in range(3)]
    spans = [hi[i] - lo[i] for i in range(3)]
    grip = source_sockets["right_grip"]
    muzzle = source_sockets["muzzle_socket"]
    delta = _sub(muzzle, grip)
    if max(abs(v) for v in delta) > 1e-9:
        bore_axis = max(range(3), key=lambda i: abs(delta[i]))
    else:
        bore_axis = max(range(3), key=lambda i: spans[i])
    sign_f = 1.0 if delta[bore_axis] >= 0 else -1.0
    f = [0.0, 0.0, 0.0]
    f[bore_axis] = sign_f
    f_t = (f[0], f[1], f[2])
    up_hint = _sub(source_sockets["optic_socket"], source_sockets["magazine"])
    if _norm(up_hint) < 1e-6:
        up_hint = _sub(source_sockets["optic_socket"], source_sockets["underbarrel"])
    if _norm(up_hint) < 1e-6:
        up_hint = _sub(source_sockets["optic_socket"], grip)
    remaining = [i for i in range(3) if i != bore_axis]
    up_axis = max(remaining, key=lambda i: (abs(up_hint[i]), spans[i]))
    sign_u = 1.0 if up_hint[up_axis] >= 0 else -1.0
    if abs(up_hint[up_axis]) < 1e-9:
        sign_u = 1.0
    u = [0.0, 0.0, 0.0]
    u[up_axis] = sign_u
    u_t = (u[0], u[1], u[2])
    r_t = _cross(f_t, u_t)
    along = abs(_dot(delta, f_t))
    if along < 1e-9:
        along = max(spans) or 1.0
    scale = target_length / along

    def transform_point(p: tuple[float, float, float]) -> tuple[float, float, float]:
        d = _sub(p, grip)
        return (_dot(d, r_t) * scale, _dot(d, u_t) * scale, -_dot(d, f_t) * scale)

    sockets = {name: transform_point(pos) for name, pos in source_sockets.items()}
    sockets["right_grip"] = (0.0, 0.0, 0.0)
    parts: dict[str, dict[str, Any]] = {}
    for prim in primitives:
        part_name = classify_part(prim.get("name", "") or "body")
        part = parts.setdefault(part_name, _new_primitive(part_name))
        base = len(part["positions"])
        for p, uv in zip(prim["positions"], prim["uvs"]):
            part["positions"].append(transform_point(p))
            part["uvs"].append(uv)
        part["tris"].extend((a + base, b + base, c + base) for a, b, c in prim["tris"])
    # Sanity-check orientation/normalisation before expensive decimation.
    mu = sockets["muzzle_socket"]
    if mu[2] > -0.2 * target_length:
        raise AssetError("normalised muzzle does not point down -Z")
    if sockets["optic_socket"][1] <= sockets["underbarrel"][1]:
        raise AssetError("normalised up axis is inverted")
    return parts, sockets, True


def _make_texture(materials: dict[str, dict[str, Any]], used: dict[str, float], source_texture: bytes | None) -> tuple[bytes, float, float]:
    if source_texture:
        try:
            image = Image.open(io.BytesIO(source_texture))
            image.load()
            if max(image.size) > 512:
                scale = 512.0 / max(image.size)
                image = image.resize((max(1, int(image.width * scale)), max(1, int(image.height * scale))), Image.Resampling.LANCZOS)
            if image.mode not in ("RGB", "RGBA"):
                image = image.convert("RGB")
            png = io.BytesIO()
            image.save(png, format="PNG")
            total_weight = sum(used.values()) or 1.0
            metallic = sum(materials[k]["metallic"] * w for k, w in used.items() if k in materials) / total_weight
            roughness = sum(materials[k]["roughness"] * w for k, w in used.items() if k in materials) / total_weight
            return png.getvalue(), metallic, roughness
        except Exception:
            pass  # fall through to a generated finish if the source image is unreadable
    total_weight = sum(used.values()) or 1.0
    base = [0.0, 0.0, 0.0]
    for name, weight in used.items():
        mat = materials.get(name, {"baseColor": [0.42, 0.45, 0.43, 1.0]})
        for c in range(3):
            base[c] += mat["baseColor"][c] * weight / total_weight
    base = [max(0.02, min(0.96, c)) for c in base]
    metallic = sum(materials.get(k, {"metallic": 0.65})["metallic"] * w for k, w in used.items()) / total_weight
    roughness = sum(materials.get(k, {"roughness": 0.45})["roughness"] * w for k, w in used.items()) / total_weight
    size = 128
    rng = 1729
    image = Image.new("RGB", (size, size))
    pixels = []
    for y in range(size):
        for x in range(size):
            rng = (rng * 1103515245 + 12345) & 0x7FFFFFFF
            grain = ((rng >> 16) % 15) / 255.0 - 7.5 / 255.0
            brush = math.sin((y / 9.0) * math.pi * 2.0) * 0.012 + math.sin(x / 31.0 + y / 13.0) * 0.008
            pixels.append(tuple(max(0, min(255, int(round((base[c] + grain + brush) * 255)))) for c in range(3)))
    image.putdata(pixels)
    png = io.BytesIO()
    image.save(png, format="PNG")
    return png.getvalue(), max(0.0, min(1.0, metallic)), max(0.05, min(1.0, roughness))


def prepare_materials(primitives: list[dict[str, Any]], materials: dict[str, dict[str, Any]], source_texture: bytes | None) -> tuple[bytes, float, float]:
    used: dict[str, float] = {}
    for prim in primitives:
        name = prim.get("material") or next(iter(materials))
        if name not in materials:
            name = next(iter(materials))
        used[name] = used.get(name, 0.0) + len(prim["tris"])
    if not used:
        used[next(iter(materials))] = 1.0
    return _make_texture(materials, used, source_texture)


def ensure_uvs(part: dict[str, Any]) -> None:
    positions = part["positions"]
    if not positions:
        part["uvs"] = []
        return
    if len(part["uvs"]) != len(positions) or all(abs(u) < 1e-9 and abs(v) < 1e-9 for u, v in part["uvs"]):
        xs = [p[0] for p in positions]
        ys = [p[1] for p in positions]
        zs = [p[2] for p in positions]
        dx, dz = max(max(xs) - min(xs), 1e-6), max(max(zs) - min(zs), 1e-6)
        dy = max(max(ys) - min(ys), 1e-6)
        part["uvs"] = [
            ((p[0] - min(xs)) / dx * 0.5 + (p[2] - min(zs)) / dz * 0.5, (p[1] - min(ys)) / dy * 0.5 + 0.25)
            for p in positions
        ]


def _cluster(parts: dict[str, dict[str, Any]], cell: float) -> dict[str, dict[str, Any]]:
    result: dict[str, dict[str, Any]] = {}
    for name, part in parts.items():
        positions = part["positions"]
        uvs = part["uvs"]
        tris = part["tris"]
        if not tris:
            continue
        buckets: dict[tuple[int, int, int], int] = {}
        sums: list[list[float]] = []
        uvs_sum: list[list[float]] = []
        remap: list[int] = []
        inv = 1.0 / max(cell, 1e-9)
        for p, uv in zip(positions, uvs):
            key = (int(math.floor(p[0] * inv)), int(math.floor(p[1] * inv)), int(math.floor(p[2] * inv)))
            idx = buckets.get(key)
            if idx is None:
                idx = len(sums)
                buckets[key] = idx
                sums.append([p[0], p[1], p[2]])
                uvs_sum.append([uv[0], uv[1]])
            else:
                sums[idx][0] += p[0]
                sums[idx][1] += p[1]
                sums[idx][2] += p[2]
                uvs_sum[idx][0] += uv[0]
                uvs_sum[idx][1] += uv[1]
            remap.append(idx)
        counts = [0] * len(sums)
        for old in remap:
            counts[old] += 1
        new_positions = [(s[0] / c, s[1] / c, s[2] / c) for s, c in zip(sums, counts)]
        new_uvs = [(s[0] / c, s[1] / c) for s, c in zip(uvs_sum, counts)]
        new_tris: list[tuple[int, int, int]] = []
        seen: set[tuple[int, int, int]] = set()
        for a, b, c in tris:
            aa, bb, cc = remap[a], remap[b], remap[c]
            if aa == bb or bb == cc or aa == cc:
                continue
            key = tuple(sorted((aa, bb, cc)))
            if key in seen:
                continue
            seen.add(key)
            new_tris.append((aa, bb, cc))
        if not new_tris:
            continue
        used_indices = sorted({i for tri in new_tris for i in tri})
        remap_compact = {old: new for new, old in enumerate(used_indices)}
        out = _new_primitive(name)
        for old in used_indices:
            out["positions"].append(new_positions[old])
            out["uvs"].append(new_uvs[old])
        out["tris"] = [(remap_compact[a], remap_compact[b], remap_compact[c]) for a, b, c in new_tris]
        result[name] = out
    return result


def count_triangles(parts: dict[str, dict[str, Any]]) -> int:
    return sum(len(p["tris"]) for p in parts.values())


def decimate(parts: dict[str, dict[str, Any]], target: int, max_tris: int, min_tris: int = 0) -> dict[str, dict[str, Any]]:
    for part in parts.values():
        ensure_uvs(part)
    source_total = count_triangles(parts)
    if source_total <= max_tris and abs(target - source_total) < max(250, int(max_tris * 0.15)):
        return parts
    if source_total <= target:
        return parts
    xs = [p[0] for part in parts.values() for p in part["positions"]]
    ys = [p[1] for part in parts.values() for p in part["positions"]]
    zs = [p[2] for part in parts.values() for p in part["positions"]]
    if not xs:
        return parts
    extent = max(max(xs) - min(xs), max(ys) - min(ys), max(zs) - min(zs), 1e-4)
    lo = extent / 5000.0
    hi = extent * 1.5
    best: dict[str, dict[str, Any]] | None = None
    best_score: tuple[float, float] | None = None
    for _ in range(22):
        mid = math.sqrt(lo * hi)
        candidate = _cluster(parts, mid)
        count = count_triangles(candidate)
        score = (0 if count <= max_tris else 1, abs(count - target))
        if count > 0 and (best_score is None or score < best_score):
            best_score = score
            best = candidate
        if count > target:
            lo = mid
        else:
            hi = mid
    if best is None or count_triangles(best) == 0:
        raise AssetError(f"decimation failed to produce geometry near {target} triangles")
    for part in best.values():
        ensure_uvs(part)
    return best


def recompute_normals(part: dict[str, Any]) -> list[tuple[float, float, float]]:
    normals = [[0.0, 0.0, 0.0] for _ in part["positions"]]
    for a, b, c in part["tris"]:
        pa, pb, pc = part["positions"][a], part["positions"][b], part["positions"][c]
        ab = (pb[0] - pa[0], pb[1] - pa[1], pb[2] - pa[2])
        ac = (pc[0] - pa[0], pc[1] - pa[1], pc[2] - pa[2])
        n = _cross(ab, ac)
        for idx in (a, b, c):
            normals[idx][0] += n[0]
            normals[idx][1] += n[1]
            normals[idx][2] += n[2]
    out = []
    for n in normals:
        length = math.sqrt(n[0] ** 2 + n[1] ** 2 + n[2] ** 2)
        out.append((n[0] / length, n[1] / length, n[2] / length) if length > 1e-12 else (0.0, 1.0, 0.0))
    return out


# ---------------------------------------------------------------------------
# GLB export and validation


class _GlbWriter:
    def __init__(self) -> None:
        self.data = bytearray()
        self.views: list[dict[str, int]] = []
        self.accessors: list[dict[str, Any]] = []

    def blob(self, payload: bytes, target: int | None = None) -> int:
        self.data.extend(b"\0" * (-len(self.data) % 4))
        offset = len(self.data)
        self.data.extend(payload)
        view = {"buffer": 0, "byteOffset": offset, "byteLength": len(payload)}
        if target is not None:
            view["target"] = target
        self.views.append(view)
        return len(self.views) - 1

    def accessor(self, rows: list[Any], kind: str, integer: bool = False) -> int:
        width = {"SCALAR": 1, "VEC2": 2, "VEC3": 3}[kind]
        flat = [x for row in rows for x in (row if isinstance(row, (list, tuple)) else [row])]
        fmt = "I" if integer else "f"
        view = self.blob(struct.pack("<" + fmt * len(flat), *flat), 34963 if integer else 34962)
        acc: dict[str, Any] = {
            "bufferView": view,
            "componentType": 5125 if integer else 5126,
            "count": len(rows),
            "type": kind,
        }
        if kind == "VEC3":
            acc["min"] = [min(flat[i::3]) for i in range(3)]
            acc["max"] = [max(flat[i::3]) for i in range(3)]
        self.accessors.append(acc)
        return len(self.accessors) - 1


def export_glb(
    parts: dict[str, dict[str, Any]],
    sockets: dict[str, tuple[float, float, float]],
    texture_png: bytes,
    metallic: float,
    roughness: float,
    license_text: str,
    source_name: str,
) -> bytes:
    writer = _GlbWriter()
    texture_view = writer.blob(texture_png)
    meshes: list[dict[str, Any]] = []
    nodes: list[dict[str, Any]] = []
    placed: set[str] = set()
    ordered_parts = [name for name in ("body", "magazine", "bolt", "slide", "pump") if name in parts and parts[name]["tris"]]
    ordered_parts += [name for name in parts if name not in ordered_parts and parts[name]["tris"]]

    def add_mesh_node(name: str, mesh: dict[str, Any], translation: tuple[float, float, float] | None = None) -> None:
        mesh["name"] = name
        mesh_index = len(meshes)
        meshes.append(mesh)
        node: dict[str, Any] = {"name": name, "mesh": mesh_index}
        if translation is not None and any(abs(v) > 1e-9 for v in translation):
            node["translation"] = list(translation)
        nodes.append(node)

    for name in ordered_parts:
        part = parts[name]
        positions = list(part["positions"])
        uvs = list(part["uvs"])
        normals = recompute_normals(part)
        translation: tuple[float, float, float] | None = None
        if name == "magazine":
            translation = sockets["magazine"]
            positions = [(p[0] - translation[0], p[1] - translation[1], p[2] - translation[2]) for p in positions]
        indices = [i for tri in part["tris"] for i in tri]
        primitive = {
            "attributes": {
                "POSITION": writer.accessor(positions, "VEC3"),
                "NORMAL": writer.accessor(normals, "VEC3"),
                "TEXCOORD_0": writer.accessor(uvs, "VEC2"),
            },
            "indices": writer.accessor(indices, "SCALAR", True),
            "material": 0,
        }
        add_mesh_node(name, {"primitives": [primitive]}, translation)
        placed.add(name)

    for name in SOCKET_NAMES:
        if name in placed:
            continue
        pos = sockets[name]
        node: dict[str, Any] = {"name": name}
        if any(abs(v) > 1e-9 for v in pos):
            node["translation"] = list(pos)
        nodes.append(node)
        placed.add(name)
    # Preserve any extra animated meshes the artist supplied (for example magazine_2 is merged already).
    asset = {
        "asset": {
            "version": "2.0",
            "generator": "Project Mission weapon import pipeline",
            "extras": {"source": source_name, "license": license_id(license_text)},
        },
        "scene": 0,
        "scenes": [{"name": "Weapon", "nodes": list(range(len(nodes)))}],
        "nodes": nodes,
        "meshes": meshes,
        "materials": [
            {
                "name": "weapon_merged_pbr",
                "pbrMetallicRoughness": {
                    "baseColorFactor": [1.0, 1.0, 1.0, 1.0],
                    "baseColorTexture": {"index": 0},
                    "metallicFactor": metallic,
                    "roughnessFactor": roughness,
                },
            }
        ],
        "textures": [{"source": 0, "sampler": 0}],
        "samplers": [{"magFilter": 9729, "minFilter": 9987, "wrapS": 10497, "wrapT": 10497}],
        "images": [{"name": "weapon_finish", "mimeType": "image/png", "bufferView": texture_view}],
        "accessors": writer.accessors,
        "bufferViews": writer.views,
        "buffers": [{"byteLength": len(writer.data)}],
    }
    writer.data.extend(b"\0" * (-len(writer.data) % 4))
    asset["buffers"][0]["byteLength"] = len(writer.data)
    raw = json.dumps(asset, separators=(",", ":")).encode("utf-8")
    raw += b" " * (-len(raw) % 4)
    binary = bytes(writer.data)
    total = 12 + 8 + len(raw) + 8 + len(binary)
    return (
        struct.pack("<III", 0x46546C67, 2, total)
        + struct.pack("<II", len(raw), 0x4E4F534A)
        + raw
        + struct.pack("<II", len(binary), 0x004E4942)
        + binary
    )


def parse_glb(data: bytes) -> tuple[dict[str, Any], bytes]:
    if len(data) < 20 or data[:4] != b"glTF":
        raise AssetError("not a GLB file")
    version, length = struct.unpack_from("<II", data, 4)
    if version != 2 or length != len(data):
        raise AssetError("invalid GLB header")
    offset = 12
    g: dict[str, Any] | None = None
    binary = b""
    while offset + 8 <= len(data):
        size, kind = struct.unpack_from("<II", data, offset)
        chunk = data[offset + 8 : offset + 8 + size]
        offset += 8 + size
        if kind == 0x4E4F534A:
            g = json.loads(chunk.decode("utf-8"))
        elif kind == 0x004E4942:
            binary = chunk
    if g is None:
        raise AssetError("GLB has no JSON chunk")
    return g, binary


def glb_stats(data: bytes) -> dict[str, Any]:
    g, binary = parse_glb(data)
    triangles = 0
    for mesh in g.get("meshes", []):
        for primitive in mesh.get("primitives", []):
            indices = primitive.get("indices")
            if indices is not None:
                triangles += g["accessors"][indices]["count"] // 3
            else:
                triangles += g["accessors"][primitive["attributes"]["POSITION"]]["count"] // 3
    return {"triangles": triangles, "json": g, "binary": binary}


def _node_translation(node: dict[str, Any]) -> tuple[float, float, float]:
    if "matrix" in node:
        m = node["matrix"]
        return (m[12], m[13], m[14])
    return tuple(float(v) for v in node.get("translation", [0.0, 0.0, 0.0]))  # type: ignore[return-value]


def validate_glb_bytes(data: bytes, lod: int, expected_length: float, label: str = "glb") -> list[str]:
    errors: list[str] = []
    try:
        stats = glb_stats(data)
    except Exception as exc:  # noqa: BLE001 - validator reports parse errors
        return [f"{label}: {exc}"]
    g = stats["json"]
    triangles = stats["triangles"]
    max_budget = LOD_BUDGETS.get(lod, 18000)
    if triangles <= 0:
        errors.append(f"{label}: model has no triangles")
    if triangles > max_budget:
        errors.append(f"{label}: LOD{lod} has {triangles} triangles, over {max_budget} triangle budget")
    if len(g.get("materials", [])) != 1:
        errors.append(f"{label}: expected 1 merged material, found {len(g.get('materials', []))}")
    for image in g.get("images", []):
        if "bufferView" not in image:
            errors.append(f"{label}: image is not embedded in GLB")
    nodes = g.get("nodes", [])
    names = [n.get("name", "") for n in nodes]
    for socket in SOCKET_NAMES:
        count = names.count(socket)
        if count == 0:
            errors.append(f"{label}: missing socket {socket}")
        elif count > 1:
            errors.append(f"{label}: duplicate socket {socket}")
    sockets: dict[str, tuple[float, float, float]] = {}
    for node in nodes:
        if node.get("name") in SOCKET_NAMES:
            sockets[node["name"]] = _node_translation(node)
    if errors:
        return errors
    # Check scale from the muzzle/grip sockets and the mesh bounds.
    if abs(expected_length) <= 1e-9:
        errors.append(f"{label}: missing expected length for scale validation")
        return errors
    grip = sockets["right_grip"]
    muzzle = sockets["muzzle_socket"]
    tolerance = max(1e-4, expected_length * 1e-3)
    if _norm(grip) > tolerance:
        errors.append(f"{label}: origin is not at right_grip (offset {_norm(grip):.4f} m)")
    if abs(muzzle[2] + expected_length) > tolerance:
        errors.append(
            f"{label}: wrong scale or muzzle socket length {abs(muzzle[2]):.3f} m, expected {expected_length:.3f} m"
        )
    if muzzle[2] > -0.5 * expected_length:
        errors.append(f"{label}: muzzle socket is not forward (-Z); orientation may be flipped")
    if sockets["left_grip"][2] > 0.05 * expected_length:
        errors.append(f"{label}: left_grip is not forward of the grip; orientation may be flipped")
    if sockets["optic_socket"][1] <= sockets["underbarrel"][1]:
        errors.append(f"{label}: optic_socket must be above underbarrel (flipped up axis)")
    # Compute mesh bounds in root space using node translations (our exporter uses root nodes only).
    all_points: list[tuple[float, float, float]] = []
    for node in nodes:
        if "mesh" not in node:
            continue
        translation = _node_translation(node)
        mesh = g["meshes"][node["mesh"]]
        for primitive in mesh.get("primitives", []):
            acc_index = primitive["attributes"]["POSITION"]
            rows = _gltf_accessor(g, stats["binary"], acc_index, Path("."))
            for p in rows:
                all_points.append((p[0] + translation[0], p[1] + translation[1], p[2] + translation[2]))
    if not all_points:
        errors.append(f"{label}: no mesh geometry")
        return errors
    xs = [p[0] for p in all_points]
    ys = [p[1] for p in all_points]
    zs = [p[2] for p in all_points]
    span_z = max(zs) - min(zs)
    if span_z > expected_length * 1.35 or span_z < expected_length * 0.45:
        errors.append(f"{label}: wrong scale: mesh length {span_z:.3f} m does not fit {expected_length:.3f} m")
    if min(zs) > -0.55 * expected_length or max(zs) > 0.65 * expected_length:
        errors.append(
            f"{label}: flipped orientation: mesh extends z=[{min(zs):.3f}, {max(zs):.3f}], expected muzzle near -{expected_length:.3f}"
        )
    if max(ys) < 0.005 or min(ys) > 0.02:
        errors.append(f"{label}: flipped orientation: geometry has no vertical extent above the grip")
    return errors


def validate_glb_file(path: Path, lod: int, expected_length: float) -> list[str]:
    try:
        data = path.read_bytes()
    except OSError as exc:
        return [f"{path.name}: {exc}"]
    return validate_glb_bytes(data, lod, expected_length, path.name)


def validate_source(folder: Path, require_license: bool = True) -> list[str]:
    errors: list[str] = []
    if require_license:
        try:
            read_license(folder)
        except AssetError as exc:
            errors.append(f"{folder.name}: {exc}")
    sockets_path = folder / "sockets.json"
    try:
        read_sockets(sockets_path)
    except AssetError as exc:
        errors.append(f"{folder.name}: {exc}")
    try:
        path = find_model_file(folder)
        load_model(path)
    except AssetError as exc:
        errors.append(f"{folder.name}: {exc}")
    return errors


# ---------------------------------------------------------------------------
# Turntable image


def render_turntable(glb_data: bytes, title: str, subtitle: str, output: Path) -> None:
    stats = glb_stats(glb_data)
    g = stats["json"]
    binary = stats["binary"]
    nodes = g.get("nodes", [])
    triangles: list[tuple[tuple[float, float, float], ...]] = []
    for node in nodes:
        if "mesh" not in node:
            continue
        translation = _node_translation(node)
        mesh = g["meshes"][node["mesh"]]
        for primitive in mesh.get("primitives", []):
            positions = _gltf_accessor(g, binary, primitive["attributes"]["POSITION"], Path("."))
            indices = _gltf_accessor(g, binary, primitive["indices"], Path(".")) if "indices" in primitive else list(range(len(positions)))
            for i in range(0, len(indices) - 2, 3):
                tri = []
                for k in range(3):
                    p = positions[indices[i + k]]
                    tri.append((p[0] + translation[0], p[1] + translation[1], p[2] + translation[2]))
                triangles.append(tuple(tri))  # type: ignore[arg-type]
    if not triangles:
        raise AssetError("cannot render turntable: GLB has no triangles")
    texture_color = (120, 128, 124)
    for image in g.get("images", []):
        if "bufferView" in image:
            view = g["bufferViews"][image["bufferView"]]
            raw = binary[view.get("byteOffset", 0) : view.get("byteOffset", 0) + view["byteLength"]]
            try:
                tex = Image.open(io.BytesIO(raw)).convert("RGB")
                texture_color = tex.resize((1, 1)).getpixel((0, 0))
            except Exception:
                pass
            break
    texture_color = tuple(max(0, min(255, int(round(c * 1.22 + 16)))) for c in texture_color)
    pts = [p for tri in triangles for p in tri]
    lo = [min(p[i] for p in pts) for i in range(3)]
    hi = [max(p[i] for p in pts) for i in range(3)]
    center = [(lo[i] + hi[i]) / 2 for i in range(3)]
    extent = max(hi[i] - lo[i] for i in range(3))
    cols, rows = 4, 2
    tile_w, tile_h = 440, 300
    label_h = 34
    header_h = 64
    image = Image.new(
        "RGB",
        (cols * tile_w, rows * (tile_h + label_h) + header_h),
        (15, 22, 26),
    )
    draw = ImageDraw.Draw(image)
    try:
        font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 14)
        bold = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 19)
        small = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 13)
    except Exception:
        font = ImageFont.load_default()
        bold = font
        small = font
    draw.text((16, 12), title, fill=(238, 232, 218), font=bold)
    draw.text((16, 39), subtitle, fill=(170, 187, 181), font=small)
    top = header_h
    phi = 0.30
    cos_phi, sin_phi = math.cos(phi), math.sin(phi)
    view = (cos_phi, sin_phi, 0.0)
    light1 = _unit((0.55, 0.72, -0.42))
    light2 = _unit((-0.35, 0.55, 0.76))
    for frame in range(cols * rows):
        angle = frame * (2.0 * math.pi / (cols * rows))
        ca, sa = math.cos(angle), math.sin(angle)
        ox = (frame % cols) * tile_w
        oy = top + (frame // cols) * (tile_h + label_h)
        draw.rectangle([ox, oy, ox + tile_w - 1, oy + tile_h + label_h - 1], fill=(25, 35, 40), outline=(55, 72, 78))
        draw.rectangle([ox + 2, oy + 2, ox + tile_w - 3, oy + tile_h - 3], fill=(29, 40, 45))
        scale = min((tile_w - 28) / (extent * 1.42), (tile_h - 28) / (extent * 0.78))
        focal = extent * 2.6
        cx = ox + tile_w / 2
        cy = oy + tile_h / 2

        def rotate(p: tuple[float, float, float]) -> tuple[float, float, float]:
            x, y, z = p[0] - center[0], p[1] - center[1], p[2] - center[2]
            return (x * ca - z * sa, y, x * sa + z * ca)

        def project(r: tuple[float, float, float]) -> tuple[float, float, float]:
            rx, ry, rz = r
            depth = rx * cos_phi + ry * sin_phi + focal
            factor = focal / max(depth, 0.05)
            sx = cx - rz * factor * scale
            sy = cy - (ry * cos_phi - rx * sin_phi) * factor * scale
            return sx, sy, depth

        faces = []
        for tri in triangles:
            rotated = [rotate(p) for p in tri]
            n = _cross(
                (
                    rotated[1][0] - rotated[0][0],
                    rotated[1][1] - rotated[0][1],
                    rotated[1][2] - rotated[0][2],
                ),
                (
                    rotated[2][0] - rotated[0][0],
                    rotated[2][1] - rotated[0][1],
                    rotated[2][2] - rotated[0][2],
                ),
            )
            length = _norm(n)
            if length < 1e-12:
                continue
            n = (n[0] / length, n[1] / length, n[2] / length)
            if _dot(n, view) <= -0.02:
                continue
            shade = 0.34 + 0.72 * max(0.0, _dot(n, light1)) + 0.24 * max(0.0, _dot(n, light2))
            colour = tuple(max(0, min(255, int(round(c * (0.55 + 0.55 * shade))))) for c in texture_color)
            projected = [project(r) for r in rotated]
            depth = (projected[0][2] + projected[1][2] + projected[2][2]) / 3.0
            faces.append((depth, [(p[0], p[1]) for p in projected], colour))
        faces.sort(key=lambda item: item[0], reverse=True)
        for _, poly, colour in faces:
            draw.polygon(poly, fill=colour)
        draw.text((ox + 12, oy + tile_h + 9), f"{int(round(math.degrees(angle))):03d} deg", fill=(190, 205, 198), font=font)
    output.parent.mkdir(parents=True, exist_ok=True)
    image.save(output, format="PNG")


# ---------------------------------------------------------------------------
# Content registry


def _find_weapon(world: dict[str, Any], weapon_id: str) -> tuple[dict[str, Any] | None, list[dict[str, Any]]]:
    training = world["zones"][0]["training"]
    weapons = training["weapons"]
    for weapon in weapons:
        if weapon.get("id") == weapon_id:
            return weapon, weapons
    return None, weapons


def _update_registry(
    asset_id: str,
    weapon_id: str,
    length: float,
    triangles: dict[int, int],
    license_text: str,
    approved: bool,
    reload_kind: str | None,
    hub_path: Path,
    world_path: Path,
) -> None:
    hub = json.loads(hub_path.read_text())
    world = json.loads(world_path.read_text())
    weapon, _ = _find_weapon(world, weapon_id)
    if weapon is None:
        raise AssetError(f"weapon {weapon_id!r} is not registered in {world_path}")
    candidate_license = license_id(license_text)
    models = hub.setdefault("weapon_models", {})
    # Keep the registry keyed by the authoritative world weapon id so clients and
    # saved loadouts do not need a second lookup indirection.
    existing = models.get(weapon_id)
    entry = dict(existing or {})
    if existing and existing.get("browser_model") and "fallback" not in entry:
        entry["fallback"] = {
            "browser_model": existing.get("browser_model"),
            "native_model": existing.get("native_model"),
            "triangles": existing.get("triangles"),
            "source_license": existing.get("source_license"),
        }
    lods = [
        {
            "level": level,
            "browser_model": f"weapons/{asset_id}_lod{level}.glb",
            "native_model": f"res://assets/weapons/{asset_id}_lod{level}.glb",
            "triangles": triangles[level],
        }
        for level in (0, 1, 2)
    ]
    entry.update(
        {
            "length": length,
            "reload_kind": reload_kind or entry.get("reload_kind") or "modular",
            "source": f"assets_src/weapons/{asset_id}",
            "candidate_license": candidate_license,
            "approved": bool(approved),
            "lods": lods,
        }
    )
    entry.setdefault("source_license", candidate_license)
    if approved:
        entry["browser_model"] = lods[0]["browser_model"]
        entry["native_model"] = lods[0]["native_model"]
        entry["triangles"] = lods[0]["triangles"]
        entry["source_license"] = candidate_license
    else:
        # Keep the existing shipped model (or procedural fallback) active until
        # the user approves the replacement visually in-game.
        if existing and existing.get("browser_model"):
            entry["browser_model"] = existing["browser_model"]
            entry["native_model"] = existing["native_model"]
            entry["triangles"] = existing["triangles"]
            entry["source_license"] = existing.get("source_license", candidate_license)
        else:
            entry.pop("browser_model", None)
            entry.pop("native_model", None)
            entry["candidate_triangles"] = lods[0]["triangles"]
    models[weapon_id] = entry
    weapon["asset"] = weapon_id
    hub_path.write_text(json.dumps(hub, indent=2) + "\n")
    world_path.write_text(json.dumps(world, indent=2) + "\n")


def _sync_if_present(hub_path: Path, world_path: Path) -> None:
    if hub_path.resolve() != HUB_PATH.resolve() or world_path.resolve() != WORLD_PATH.resolve():
        return
    sync = ROOT / "client/tools/sync_content.py"
    if sync.exists():
        import subprocess

        subprocess.run([sys.executable, str(sync)], check=True)


def import_weapon(
    source_dir: Path,
    *,
    target_length: float | None = None,
    weapon_id: str | None = None,
    approved: bool = False,
    client_assets: Path = CLIENT_ASSETS,
    browser_assets: Path = BROWSER_ASSETS,
    hub_path: Path = HUB_PATH,
    world_path: Path = WORLD_PATH,
    docs_output: Path | None = None,
    update_registry: bool = True,
    turntable: bool = True,
) -> dict[str, Any]:
    source_dir = source_dir.resolve()
    if not source_dir.is_dir():
        raise AssetError(f"source folder not found: {source_dir}")
    asset_id = source_dir.name
    weapon_id = weapon_id or asset_id
    license_text = read_license(source_dir)
    source_sockets = read_sockets(source_dir / "sockets.json")
    model_path = find_model_file(source_dir)
    hub = json.loads(hub_path.read_text())
    world = json.loads(world_path.read_text())
    weapon, _ = _find_weapon(world, weapon_id)
    if weapon is None:
        raise AssetError(f"weapon {weapon_id!r} is not registered in {world_path}")
    if target_length is None:
        existing = hub.get("weapon_models", {}).get(weapon_id, {})
        target_length = existing.get("length")
    if target_length is None:
        raise AssetError("target length unknown; pass --length or register the weapon model first")
    target_length = float(target_length)
    primitives, materials, source_texture = load_model(model_path)
    if not primitives:
        raise AssetError(f"{model_path.name} contains no triangle geometry")
    parts, sockets, _ = normalize_weapon(primitives, materials, source_sockets, target_length)
    texture_png, metallic, roughness = prepare_materials(primitives, materials, source_texture)
    for part in parts.values():
        ensure_uvs(part)
    source_total = count_triangles(parts)
    budgets = {
        0: min(LOD_TARGETS[0], source_total),
        1: min(LOD_TARGETS[1], source_total),
        2: min(LOD_TARGETS[2], source_total),
    }
    if source_total <= LOD_BUDGETS[0] and source_total >= LOD_MIN_RECOMMENDED[0]:
        budgets[0] = source_total
    lod_parts: dict[int, dict[str, dict[str, Any]]] = {}
    lod_bytes: dict[int, bytes] = {}
    triangles: dict[int, int] = {}
    lod_parts[0] = decimate(parts, budgets[0], LOD_BUDGETS[0], LOD_MIN_RECOMMENDED[0])
    lod_parts[1] = decimate(lod_parts[0], min(budgets[1], count_triangles(lod_parts[0])), LOD_BUDGETS[1], LOD_MIN_RECOMMENDED[1])
    lod_parts[2] = decimate(lod_parts[1], min(budgets[2], count_triangles(lod_parts[1])), LOD_BUDGETS[2], LOD_MIN_RECOMMENDED[2])
    for level in (0, 1, 2):
        data = export_glb(lod_parts[level], sockets, texture_png, metallic, roughness, license_text, f"assets_src/weapons/{asset_id}/{model_path.name}")
        errors = validate_glb_bytes(data, level, target_length, f"{asset_id}_lod{level}.glb")
        if errors:
            raise AssetError("validation failed: " + "; ".join(errors))
        lod_bytes[level] = data
        triangles[level] = count_triangles(lod_parts[level])
    # Write both asset trees and verify they are identical.
    for directory in (client_assets, browser_assets):
        directory.mkdir(parents=True, exist_ok=True)
        for level in (0, 1, 2):
            (directory / f"{asset_id}_lod{level}.glb").write_bytes(lod_bytes[level])
    if update_registry:
        _update_registry(asset_id, weapon_id, target_length, triangles, license_text, approved, None, hub_path, world_path)
        _sync_if_present(hub_path, world_path)
    tt_path = docs_output or (DOCS_DIR / "weapons" / f"{asset_id}-turntable.png")
    if turntable:
        fields = license_fields(license_text)
        subtitle = (
            f"LOD0 {triangles[0]:,} tris | LOD1 {triangles[1]:,} | LOD2 {triangles[2]:,} | "
            f"{fields.get('license', 'see LICENSE.txt')}"
        )
        if license_fields(license_text).get("source", "").lower().find("synthetic") >= 0 or "synthetic" in license_text.lower():
            subtitle += " | synthetic test fixture, unapproved"
        render_turntable(lod_bytes[0], f"{asset_id.upper()} weapon turntable (candidate)", subtitle, tt_path)
    return {
        "asset_id": asset_id,
        "weapon_id": weapon_id,
        "length": target_length,
        "source_triangles": source_total,
        "triangles": triangles,
        "bytes": {level: len(data) for level, data in lod_bytes.items()},
        "approved": approved,
        "turntable": str(tt_path),
    }


def registry_definition_for_asset(
    hub: dict[str, Any], asset_id: str
) -> dict[str, Any]:
    """Return the weapon registry entry that owns this source asset folder."""
    models = hub.get("weapon_models", {})
    source = f"assets_src/weapons/{asset_id}"
    if asset_id in models:
        return models[asset_id]
    for definition in models.values():
        if isinstance(definition, dict) and definition.get("source") == source:
            return definition
    for definition in models.values():
        if not isinstance(definition, dict):
            continue
        for lod in definition.get("lods", []):
            if str(lod.get("browser_model", "")).startswith(f"weapons/{asset_id}_lod"):
                return definition
    return {}


def validate_weapon(
    source_dir: Path,
    *,
    expected_length: float | None = None,
    client_assets: Path = CLIENT_ASSETS,
    hub_path: Path = HUB_PATH,
) -> list[str]:
    source_dir = source_dir.resolve()
    errors = validate_source(source_dir)
    if errors:
        return errors
    asset_id = source_dir.name
    if expected_length is None:
        hub = json.loads(hub_path.read_text())
        definition = registry_definition_for_asset(hub, asset_id)
        expected_length = definition.get("length")
        if expected_length is None:
            return [f"{asset_id}: expected length unknown; register the weapon or pass --length"]
    for level in (0, 1, 2):
        path = client_assets / f"{asset_id}_lod{level}.glb"
        if not path.exists():
            errors.append(f"{asset_id}: missing exported {path.name}")
            continue
        errors.extend(validate_glb_file(path, level, float(expected_length)))
    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", help="assets_src/weapons/<name> folder")
    parser.add_argument("--length", type=float, default=None, help="target length in metres (default: registry length)")
    parser.add_argument("--weapon-id", default=None, help="world.json weapon id (default: folder name)")
    parser.add_argument("--approve", action="store_true", help="activate imported LODs; otherwise keep legacy/procedural fallback")
    parser.add_argument("--validate", action="store_true", help="validate source and exported GLBs without importing")
    parser.add_argument("--turntable", type=Path, default=None, help="output PNG path")
    parser.add_argument("--no-turntable", action="store_true")
    parser.add_argument("--client-assets", type=Path, default=CLIENT_ASSETS)
    parser.add_argument("--browser-assets", type=Path, default=BROWSER_ASSETS)
    parser.add_argument("--hub", type=Path, default=HUB_PATH)
    parser.add_argument("--world", type=Path, default=WORLD_PATH)
    parser.add_argument("--no-registry", action="store_true", help="skip content registry/sync updates")
    args = parser.parse_args(argv)
    source_dir = Path(args.source)
    if not source_dir.is_absolute():
        source_dir = (ROOT / source_dir) if (ROOT / source_dir).exists() else source_dir.resolve()
    try:
        if args.validate:
            errors = validate_weapon(source_dir, expected_length=args.length, client_assets=args.client_assets, hub_path=args.hub)
            if errors:
                for error in errors:
                    print("FAIL", error, file=sys.stderr)
                return 1
            print(f"PASS {source_dir.name} weapon source and exported LODs validate")
            return 0
        result = import_weapon(
            source_dir,
            target_length=args.length,
            weapon_id=args.weapon_id,
            approved=args.approve,
            client_assets=args.client_assets,
            browser_assets=args.browser_assets,
            hub_path=args.hub,
            world_path=args.world,
            docs_output=args.turntable,
            update_registry=not args.no_registry,
            turntable=not args.no_turntable,
        )
        print(
            f"IMPORTED {result['asset_id']}: source {result['source_triangles']} tris -> "
            f"LOD0 {result['triangles'][0]}, LOD1 {result['triangles'][1]}, LOD2 {result['triangles'][2]}"
        )
        print("TURNTABLE", result["turntable"])
        return 0
    except AssetError as exc:
        print("FAIL", exc, file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
