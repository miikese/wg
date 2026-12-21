#!/usr/bin/env python3
"""Generate the original synthetic AR-4 candidate pipeline test fixture.

This is a deliberately detailed, fictional carbine used only to exercise the
weapon import pipeline (scale/orientation normalisation, material merging,
decimation, sockets, LODs and validation).  It is a clearly labelled temporary
fixture standing in for the AR-4 slot, not final production artwork.
Source authoring coordinates are centimetres, +X muzzle and +Z up, so the
importer must rotate and scale it into metres, Y-up, -Z muzzle with the origin
at the right grip.  The test fixture is original Project Mission work, CC0-1.0.
"""
from __future__ import annotations

import json
import math
import struct
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "assets_src/weapons/ar4"

MATERIALS = [
    {"name": "fixture_polymer", "pbrMetallicRoughness": {"baseColorFactor": [0.20, 0.23, 0.23, 1.0], "metallicFactor": 0.08, "roughnessFactor": 0.78}},
    {"name": "fixture_steel", "pbrMetallicRoughness": {"baseColorFactor": [0.42, 0.45, 0.44, 1.0], "metallicFactor": 0.82, "roughnessFactor": 0.36}},
    {"name": "fixture_accent", "pbrMetallicRoughness": {"baseColorFactor": [0.52, 0.41, 0.25, 1.0], "metallicFactor": 0.65, "roughnessFactor": 0.46}},
]


class MeshBuilder:
    def __init__(self, name):
        self.name = name
        self.prims = {}

    def group(self, material):
        return self.prims.setdefault(material, {"positions": [], "uvs": [], "tris": []})

    def _vert(self, group, p, uv):
        idx = len(group["positions"])
        group["positions"].append([float(p[0]), float(p[1]), float(p[2])])
        group["uvs"].append([float(uv[0]), float(uv[1])])
        return idx

    def _quad(self, group, p0, p1, p2, p3):
        a = self._vert(group, p0, (0, 0))
        b = self._vert(group, p1, (1, 0))
        c = self._vert(group, p2, (1, 1))
        d = self._vert(group, p3, (0, 1))
        group["tris"].append([a, b, c, a, c, d])

    def box(self, material, lo, hi, segments=1):
        g = self.group(material)
        x0, y0, z0 = lo
        x1, y1, z1 = hi
        nx, ny, nz = (max(1, int(segments)),) * 3 if isinstance(segments, int) else segments

        def face(axis, sign, n1, n2):
            def point(i, j):
                u, v = i / n1, j / n2
                if axis == 0:
                    return (x1 if sign > 0 else x0, y0 + (y1 - y0) * u, z0 + (z1 - z0) * v)
                if axis == 1:
                    return (x0 + (x1 - x0) * u, y1 if sign > 0 else y0, z0 + (z1 - z0) * v)
                return (x0 + (x1 - x0) * u, y0 + (y1 - y0) * v, z1 if sign > 0 else z0)

            for i in range(n1):
                for j in range(n2):
                    p00, p10, p11, p01 = point(i, j), point(i + 1, j), point(i + 1, j + 1), point(i, j + 1)
                    quad = [p00, p10, p11, p01] if sign > 0 else [p00, p01, p11, p10]
                    if axis == 1:
                        quad.reverse()
                    if axis == 2 and sign < 0:
                        quad.reverse()
                    if axis == 0 and sign < 0:
                        quad.reverse()
                    # Ensure outward normals with a deterministic winding correction.
                    a, b, c = quad[0], quad[1], quad[2]
                    normal = (
                        (b[1] - a[1]) * (c[2] - a[2]) - (b[2] - a[2]) * (c[1] - a[1]),
                        (b[2] - a[2]) * (c[0] - a[0]) - (b[0] - a[0]) * (c[2] - a[2]),
                        (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]),
                    )
                    expected = (sign if axis == 0 else 0, sign if axis == 1 else 0, sign if axis == 2 else 0)
                    if normal[0] * expected[0] + normal[1] * expected[1] + normal[2] * expected[2] < 0:
                        quad.reverse()
                    self._quad(g, *quad)

        for sign in (-1, 1):
            face(0, sign, ny, nz)
            face(1, sign, nx, nz)
            face(2, sign, nx, ny)

    def cylinder(self, material, start, end, radius, radial=28, rings=8):
        """Cylinder along an axis with axis-aligned start/end points."""
        g = self.group(material)
        axis = max(range(3), key=lambda i: abs(end[i] - start[i]))
        others = [i for i in range(3) if i != axis]
        if radius <= 0:
            return
        grid = []
        for ring in range(rings + 1):
            t = ring / rings
            center = [start[i] + (end[i] - start[i]) * t for i in range(3)]
            row = []
            for seg in range(radial):
                angle = 2 * math.pi * seg / radial
                p = list(center)
                p[others[0]] += math.cos(angle) * radius
                p[others[1]] += math.sin(angle) * radius
                row.append((p, (seg / radial, t)))
            grid.append(row)
        for ring in range(rings):
            for seg in range(radial):
                a, b = grid[ring][seg], grid[ring][(seg + 1) % radial]
                c, d = grid[ring + 1][(seg + 1) % radial], grid[ring + 1][seg]
                for tri in ((a, b, c), (a, c, d)):
                    pts = [tri[0][0], tri[1][0], tri[2][0]]
                    n = (
                        (pts[1][1] - pts[0][1]) * (pts[2][2] - pts[0][2]) - (pts[1][2] - pts[0][2]) * (pts[2][1] - pts[0][1]),
                        (pts[1][2] - pts[0][2]) * (pts[2][0] - pts[0][0]) - (pts[1][0] - pts[0][0]) * (pts[2][2] - pts[0][2]),
                        (pts[1][0] - pts[0][0]) * (pts[2][1] - pts[0][1]) - (pts[1][1] - pts[0][1]) * (pts[2][0] - pts[0][0]),
                    )
                    mid = [sum(p[i] for p in pts) / 3 for i in range(3)]
                    center = [start[i] + (end[i] - start[i]) * ((ring + 0.5) / rings) for i in range(3)]
                    radial_vec = [mid[others[0]] - center[others[0]], mid[others[1]] - center[others[1]]]
                    del radial_vec
                    dot = n[others[0]] * (mid[others[0]] - center[others[0]]) + n[others[1]] * (mid[others[1]] - center[others[1]])
                    order = tri if dot >= 0 else (tri[0], tri[2], tri[1])
                    ids = [self._vert(g, item[0], item[1]) for item in order]
                    # Reuse vertex indices is not required; TR-1 fixture is a source mesh.
                    g["tris"].append(ids)
        # End caps as triangle fans.
        for ring, flip in ((0, True), (rings, False)):
            center = [0.0, 0.0, 0.0]
            center[axis] = start[axis] if ring == 0 else end[axis]
            for s in range(radial):
                p, uvp = grid[ring][s]
                q, uvq = grid[ring][(s + 1) % radial]
                tri_pts = (center, p, q)
                n = (
                    (p[1] - center[1]) * (q[2] - center[2]) - (p[2] - center[2]) * (q[1] - center[1]),
                    (p[2] - center[2]) * (q[0] - center[0]) - (p[0] - center[0]) * (q[2] - center[2]),
                    (p[0] - center[0]) * (q[1] - center[1]) - (p[1] - center[1]) * (q[0] - center[0]),
                )
                want = (end[axis] - start[axis])
                outward = n[axis] * (1 if ring == 0 else -1) * want
                order = [center, p, q] if outward > 0 else [center, q, p]
                g["tris"].append([self._vert(g, item, (0.5, 0.5)) for item in order])


def build_fixture():
    body = MeshBuilder("body")
    # Receiver, stock, handguard, grip and furniture.
    body.box("fixture_polymer", (0, -3.0, 1.5), (34, 3.0, 8.5), (24, 8, 8))
    body.box("fixture_steel", (34, -2.2, 2.0), (68, 2.2, 8.0), (40, 10, 12))
    body.box("fixture_polymer", (4, -2.6, 0.0), (45, 2.6, 2.2), (30, 6, 6))
    body.box("fixture_polymer", (-4, -2.1, 2.0), (5, 2.1, 7.0), (12, 6, 8))
    body.box("fixture_steel", (-5, -2.4, 1.5), (-4, 2.4, 7.4), (6, 8, 8))
    # Pistol grip angled below the receiver.
    body.box("fixture_polymer", (-3, -1.9, -9.5), (3.5, 1.9, 1.0), (8, 6, 16))
    # Trigger guard and trigger.
    body.box("fixture_polymer", (3.0, -0.8, -4.2), (13.0, 0.8, -3.4), (12, 2, 2))
    body.box("fixture_steel", (2.0, -0.8, -4.2), (3.2, 0.8, 0.2), (2, 2, 8))
    body.box("fixture_steel", (10.5, -1.0, -4.4), (11.6, 1.0, -0.5), (2, 2, 8))
    # Barrel, muzzle crown and bore.
    body.cylinder("fixture_steel", (33, 0, 5.0), (84, 0, 5.0), 1.35, radial=64, rings=32)
    body.cylinder("fixture_steel", (81, 0, 5.0), (86, 0, 5.0), 1.7, radial=64, rings=8)
    body.cylinder("fixture_polymer", (85.7, 0, 5.0), (86.4, 0, 5.0), 0.65, radial=32, rings=2)
    # Upper rail with teeth and vents.
    body.box("fixture_steel", (2, -1.6, 8.5), (66, 1.6, 9.3), (48, 4, 2))
    for i in range(18):
        x = 4 + i * 3.3
        body.box("fixture_steel", (x, -1.3, 9.3), (x + 1.5, 1.3, 9.9), (2, 2, 2))
    for side in (-1, 1):
        for i in range(9):
            x = 39 + i * 3.1
            body.box("fixture_polymer", (x, side * 2.15, 3.2), (x + 1.2, side * 2.7, 6.4), (2, 2, 4))
    # Front/rear iron sights, hand stop, sling loops, bolt channel detail.
    body.box("fixture_steel", (74, -1.1, 8.0), (77, 1.1, 10.5), (4, 2, 2))
    body.box("fixture_steel", (76.4, -0.35, 10.3), (76.9, 0.35, 11.4), (2, 2, 2))
    body.box("fixture_steel", (3, -1.3, 9.4), (7, 1.3, 10.8), (4, 2, 2))
    body.box("fixture_polymer", (44, -1.2, -1.2), (56, 1.2, -0.2), (8, 2, 2))
    body.box("fixture_steel", (20, -3.4, 4.4), (30, -2.8, 6.4), (8, 2, 2))
    body.box("fixture_steel", (21, -3.6, 4.8), (29, -3.2, 6.0), (8, 2, 2))
    for x in (15, 39, 56):
        body.box("fixture_steel", (x, -3.0, 0.8), (x + 2.4, 3.0, 1.8), (2, 4, 2))
    # More detailed ribbing on the handguard and receiver side for useful decimation.
    for side in (-1, 1):
        for i in range(12):
            x = 2 + i * 2.6
            body.box("fixture_steel", (x, side * 3.0, 2.3), (x + 1.1, side * 3.4, 3.2), (2, 2, 2))
    body.name = "body"

    magazine = MeshBuilder("magazine")
    magazine.box("fixture_steel", (14, -1.9, -13.5), (21.5, 1.9, 1.0), (8, 4, 24))
    magazine.box("fixture_polymer", (13.4, -2.1, -14.2), (22.1, 2.1, -12.6), (8, 4, 4))
    for i in range(5):
        z = -11.0 + i * 2.2
        magazine.box("fixture_steel", (14.0, -2.05, z), (21.5, 2.05, z + 0.7), (8, 4, 2))

    bolt = MeshBuilder("bolt")
    bolt.cylinder("fixture_steel", (25, -3.8, 5.5), (31, -3.8, 5.5), 0.8, radial=32, rings=8)
    bolt.box("fixture_steel", (28.0, -3.3, 4.6), (31.5, -2.9, 6.4), (4, 2, 4))
    bolt.box("fixture_accent", (25, -3.9, 4.3), (28.5, -2.8, 5.0), (2, 2, 2))

    builders = [body, magazine, bolt]
    return builders


class Writer:
    def __init__(self):
        self.data = bytearray()
        self.views = []
        self.accessors = []

    def blob(self, data, target=None):
        self.data.extend(b"\0" * (-len(self.data) % 4))
        offset = len(self.data)
        self.data.extend(data)
        view = {"buffer": 0, "byteOffset": offset, "byteLength": len(data)}
        if target is not None:
            view["target"] = target
        self.views.append(view)
        return len(self.views) - 1

    def accessor(self, rows, kind, integer=False):
        width = {"SCALAR": 1, "VEC2": 2, "VEC3": 3}[kind]
        flat = [x for row in rows for x in (row if isinstance(row, (list, tuple)) else [row])]
        payload = struct.pack("<" + ("I" if integer else "f") * len(flat), *flat)
        acc = {
            "bufferView": self.blob(payload, 34963 if integer else 34962),
            "componentType": 5125 if integer else 5126,
            "count": len(rows),
            "type": kind,
        }
        if kind == "VEC3":
            acc["min"] = [min(flat[i::3]) for i in range(3)]
            acc["max"] = [max(flat[i::3]) for i in range(3)]
        self.accessors.append(acc)
        return len(self.accessors) - 1


def write_fixture_glb(builders, path):
    writer = Writer()
    meshes = []
    nodes = []
    for builder in builders:
        primitives = []
        for material_name, geom in builder.prims.items():
            if not geom["tris"]:
                continue
            mat_index = [m["name"] for m in MATERIALS].index(material_name)
            indices = [v for item in geom["tris"] for v in (item if isinstance(item, (list, tuple)) else [item])]
            primitives.append(
                {
                    "attributes": {
                        "POSITION": writer.accessor(geom["positions"], "VEC3"),
                        "TEXCOORD_0": writer.accessor(geom["uvs"], "VEC2"),
                    },
                    "indices": writer.accessor(indices, "SCALAR", True),
                    "material": mat_index,
                }
            )
        meshes.append({"name": builder.name, "primitives": primitives})
        nodes.append({"name": builder.name, "mesh": len(meshes) - 1})
    asset = {
        "asset": {"version": "2.0", "generator": "Project Mission TR-1 synthetic pipeline fixture"},
        "scene": 0,
        "scenes": [{"name": "TR1 source fixture", "nodes": list(range(len(nodes)))}],
        "nodes": nodes,
        "meshes": meshes,
        "materials": MATERIALS,
        "accessors": writer.accessors,
        "bufferViews": writer.views,
        "buffers": [{"byteLength": len(writer.data)}],
    }
    writer.data.extend(b"\0" * (-len(writer.data) % 4))
    asset["buffers"][0]["byteLength"] = len(writer.data)
    raw = json.dumps(asset, separators=(",", ":")).encode()
    raw += b" " * (-len(raw) % 4)
    data = (
        struct.pack("<III", 0x46546C67, 2, 12 + 8 + len(raw) + 8 + len(writer.data))
        + struct.pack("<II", len(raw), 0x4E4F534A)
        + raw
        + struct.pack("<II", len(writer.data), 0x004E4942)
        + bytes(writer.data)
    )
    path.write_bytes(data)
    return data


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    builders = build_fixture()
    glb = write_fixture_glb(builders, OUT / "model.glb")
    # Sockets are authored in the source model's centimetre, +X-muzzle, +Z-up space.
    sockets = {
        "muzzle_socket": [86.0, 0.0, 5.0],
        "ejection_port": [30.0, -3.6, 5.8],
        "optic_socket": [22.0, 0.0, 10.0],
        "right_grip": [0.0, 0.0, 0.0],
        "left_grip": [48.0, 0.0, 2.2],
        "magazine": [18.0, 0.0, -6.0],
        "underbarrel": [52.0, 0.0, 0.4],
    }
    (OUT / "sockets.json").write_text(
        json.dumps(
            {
                "coordinate_space": "source model units: centimetres, +X muzzle, +Z up",
                "sockets": sockets,
            },
            indent=2,
        )
        + "\n"
    )
    (OUT / "LICENSE.txt").write_text(
        "Model: AR-4 synthetic candidate fixture (temporary test weapon, not final production art)\n"
        "Source: Project Mission original work, generated by tools/assets/make_test_weapon_fixture.py\n"
        "Author: Project Mission\n"
        "License: CC0-1.0 (https://creativecommons.org/publicdomain/zero/1.0/)\n"
    )
    triangles = sum((len(v) if isinstance(v, list) else 1) for builder in builders for g in builder.prims.values() for v in g["tris"]) // 3
    print("WROTE", OUT / "model.glb", len(glb), "bytes", triangles, "triangles")


if __name__ == "__main__":
    main()
