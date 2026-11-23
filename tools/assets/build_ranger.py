#!/usr/bin/env python3
"""Original cap/equipment and fabric finish on the licensed Warden human rig.

Keeps face, fingers, weights, animations and attribution. Original Warden stays
available; the derived Ranger media is CC BY-SA 2.5. No remote asset is required.
"""
import io
import copy
import json
import math
from pathlib import Path
import struct

from PIL import Image, ImageDraw, ImageOps, ImageFilter
from build_weapons import Writer, box
from import_operator import add, inv, mul, rotate, scale, sub

ROOT = Path(__file__).resolve().parents[2]


def main():
    data = (ROOT / 'client/assets/operators/warden.glb').read_bytes()
    size = struct.unpack_from('<I', data, 12)[0]
    asset = json.loads(data[20:20 + size])
    writer = Writer()
    writer.data = bytearray(data[28 + size:])
    writer.views = asset['bufferViews']
    writer.accessors = asset['accessors']
    nodes = asset['nodes']
    original_nodes = len(nodes)
    scene = nodes[asset['scenes'][0]['nodes'][0]]
    # Remove rigid science-fiction plates, keeping anatomical clothing and boots.
    scene['children'] = [i for i in scene['children'] if not (
        nodes[i]['name'].startswith('armor_') and 'shoe' not in nodes[i]['name']
    ) and nodes[i]['name'] != 'helmet']
    for node in nodes:
        if ('mesh' in node and node['name'].startswith('armor_') and 'shoe' not in node['name']) or node['name'] == 'helmet':
            node.pop('mesh', None)
            node.pop('skin', None)
            node['name'] = 'retired_' + node['name']
    scene['name'] = 'Ranger cap and field uniform — licensed human rig'
    parents = {child: i for i, node in enumerate(nodes) for child in node.get('children', [])}

    def transform(index):
        node = nodes[index]
        p, q, s = node.get('translation', [0, 0, 0]), node.get('rotation', [0, 0, 0, 1]), node.get('scale', [1, 1, 1])[0]
        if index in parents:
            P, Q, S = transform(parents[index])
            return add(P, rotate(Q, scale(p, S))), mul(Q, q), S * s
        return p, q, s

    def texture(image, name):
        out = io.BytesIO()
        image.save(out, format='PNG', optimize=True)
        asset['images'].append({'name': name, 'mimeType': 'image/png', 'bufferView': writer.blob(out.getvalue())})
        asset['textures'].append({'source': len(asset['images']) - 1, 'sampler': 0})
        return len(asset['textures']) - 1

    base = next(m for m in asset['materials'] if m['name'] == 'warden_base')
    source = asset['images'][asset['textures'][base['pbrMetallicRoughness']['baseColorTexture']['index']]['source']]
    view = writer.views[source['bufferView']]
    offset = view.get('byteOffset', 0)
    original = Image.open(io.BytesIO(writer.data[offset:offset + view['byteLength']])).convert('RGB')
    luminance = ImageOps.autocontrast(ImageOps.grayscale(original).filter(ImageFilter.GaussianBlur(4)), cutoff=1)
    fabric = ImageOps.colorize(luminance, '#344336', '#78836d')
    # Preserve baked seams and anatomy while adding restrained woven field cloth.
    pixels = fabric.load()
    for y in range(fabric.height):
        for x in range(fabric.width):
            factor = .94 if (x + y) % 4 == 0 else 1.0
            pixels[x, y] = tuple(round(c * factor) for c in pixels[x, y])
    base['pbrMetallicRoughness'].update(baseColorTexture={'index': texture(fabric, 'ranger_field_fabric')}, baseColorFactor=[.62,.66,.58,1], metallicFactor=.01, roughnessFactor=.95)
    base['normalTexture']['scale'] = .055
    # Keep pants independently paintable by the existing wardrobe slot system.
    pants = copy.deepcopy(base)
    pants['name'] = 'ranger_pants'
    pants_index = len(asset['materials'])
    asset['materials'].append(pants)
    body = next(node for node in nodes if node['name'] == 'body')
    mesh = asset['meshes'][body['mesh']]
    updated = []
    root_p, root_q, root_s = transform(asset['scenes'][0]['nodes'][0])
    for primitive in mesh['primitives']:
        if primitive['material'] != asset['materials'].index(base):
            updated.append(primitive)
            continue
        positions = writer.accessors[primitive['attributes']['POSITION']]
        position_view = writer.views[positions['bufferView']]
        offset = position_view.get('byteOffset', 0) + positions.get('byteOffset', 0)
        xyz = [struct.unpack_from('<fff', writer.data, offset + index * 12) for index in range(positions['count'])]
        indices = writer.accessors[primitive['indices']]
        view = writer.views[indices['bufferView']]
        offset = view.get('byteOffset', 0) + indices.get('byteOffset', 0)
        code = 'H' if indices['componentType'] == 5123 else 'I'
        values = struct.unpack_from('<' + code * indices['count'], writer.data, offset)
        upper, lower = [], []
        for index in range(0, len(values), 3):
            triangle = values[index:index + 3]
            height = sum(add(root_p, rotate(root_q, scale(xyz[v], root_s)))[1] for v in triangle) / 3
            (lower if height < 1.0 else upper).extend(triangle)
        for values, material in [(upper, primitive['material']), (lower, pants_index)]:
            if values:
                part = copy.deepcopy(primitive)
                part['indices'] = writer.accessor(values, 'SCALAR', True)
                part['material'] = material
                updated.append(part)
    mesh['primitives'] = updated

    armor = next(m for m in asset['materials'] if m['name'] == 'warden_armor')
    armor['pbrMetallicRoughness'].update(baseColorFactor=[.18,.20,.18,1], metallicFactor=.05, roughnessFactor=.9)

    cloth = Image.new('RGB', (128, 128), '#d1d2bf')
    draw = ImageDraw.Draw(cloth)
    for n in range(0, 128, 4):
        draw.line((0, n, 127, n), fill='#b6b9a4')
        draw.line((n, 0, n, 127), fill='#d9dbc8')
    cloth_index = texture(cloth, 'ranger_original_ripstop')
    materials = {}
    for name, color in [('cap', '526746'), ('vest', '4a5039'), ('webbing', '6c7055'), ('facecloth', '4b5149'), ('hardware', '242a27')]:
        materials[name] = len(asset['materials'])
        asset['materials'].append({'name': 'ranger_' + name, 'pbrMetallicRoughness': {
            'baseColorFactor': [(int(color[i:i + 2], 16) / 255) ** 2.2 for i in (0, 2, 4)] + [1],
            'baseColorTexture': {'index': cloth_index}, 'metallicFactor': .15 if name == 'hardware' else .02, 'roughnessFactor': .88,
        }})

    def attach(name, bone, position, mesh, material):
        bone_index = next(i for i, node in enumerate(nodes) if node['name'] == bone)
        P, Q, S = transform(asset['scenes'][0]['nodes'][0])
        vertices, normals, uv, indices = mesh
        vertices = [scale(rotate(inv(Q), sub(add(v, position), P)), 1 / S) for v in vertices]
        normals = [rotate(inv(Q), v) for v in normals]
        primitive = {'attributes': {'POSITION': writer.accessor([list(v) for v in vertices], 'VEC3'), 'NORMAL': writer.accessor([list(v) for v in normals], 'VEC3'), 'TEXCOORD_0': writer.accessor(uv, 'VEC2')}, 'indices': writer.accessor(indices, 'SCALAR', True), 'material': materials[material]}
        asset['meshes'].append({'name': name, 'primitives': [primitive]})
        joint = asset['skins'][0]['joints'].index(bone_index)
        writer.views.append({'buffer': 0, 'byteOffset': len(writer.data), 'byteLength': len(vertices) * 8})
        writer.data.extend(struct.pack('<' + 'H' * len(vertices) * 4, *([joint, 0, 0, 0] * len(vertices))))
        writer.accessors.append({'bufferView': len(writer.views) - 1, 'componentType': 5123, 'count': len(vertices), 'type': 'VEC4'})
        primitive['attributes']['JOINTS_0'] = len(writer.accessors) - 1
        writer.views.append({'buffer': 0, 'byteOffset': len(writer.data), 'byteLength': len(vertices) * 16})
        writer.data.extend(struct.pack('<' + 'f' * len(vertices) * 4, *([1, 0, 0, 0] * len(vertices))))
        writer.accessors.append({'bufferView': len(writer.views) - 1, 'componentType': 5126, 'count': len(vertices), 'type': 'VEC4'})
        primitive['attributes']['WEIGHTS_0'] = len(writer.accessors) - 1
        scene['children'].append(len(nodes))
        nodes.append({'name': name, 'mesh': len(asset['meshes']) - 1, 'skin': 0})

    # Fitted elliptical cap with a low forward brim, temple headset and boom mic.
    head_index = next(i for i, node in enumerate(nodes) if node['name'] == 'tag_head')
    head_position = transform(head_index)[0]
    head_y = head_position[1]
    vertices, normals, uv, indices = [], [], [], []
    for ring in range(6):
        a = ring / 5 * math.pi / 2
        for segment in range(25):
            t = segment / 24 * math.tau
            vertices.append([math.cos(t) * .115 * max(.025, math.cos(a)), .10 * math.sin(a), math.sin(t) * .11 * max(.025, math.cos(a))])
            normals.append([math.cos(t) * math.cos(a), math.sin(a), math.sin(t) * math.cos(a)])
            uv.append([segment / 24, ring / 5])
    for ring in range(5):
        for segment in range(24):
            a = ring * 25 + segment
            indices.extend([a, a + 25, a + 1, a + 1, a + 25, a + 26])
    attach('field_cap', 'tag_head', [head_position[0], head_y + .17, head_position[2]], (vertices, normals, uv, indices), 'cap')
    attach('cap_brim', 'tag_head', [head_position[0], head_y + .17, head_position[2] + .13], box([.20, .016, .16]), 'cap')
    attach('cap_badge', 'tag_head', [head_position[0], head_y + .215, head_position[2] + .10], box([.038, .025, .012]), 'webbing')
    for side in [-1, 1]:
        attach('comms_' + str(side), 'tag_head', [head_position[0] + side * .118, head_y + .045, head_position[2]], box([.033, .064, .043]), 'hardware')
    attach('mic', 'tag_head', [head_position[0] - .083, head_y + .015, head_position[2] + .09], box([.025, .013, .10]), 'hardware')
    for side in [-1, 1]:
        attach('ballistic_glasses_' + str(side), 'tag_head', [head_position[0] + side * .043, head_y + .11, head_position[2] + .14], box([.074, .034, .023]), 'hardware')
    vertices, normals, uv, indices = [], [], [], []
    for ring, (height, radius) in enumerate([(-.07, .70), (-.03, .90), (.025, 1), (.075, .97)]):
        for segment in range(17):
            angle = segment / 16 * math.pi
            vertices.append([math.cos(angle) * .106 * radius, height, math.sin(angle) * .145 * radius])
            normals.append([math.cos(angle), 0, math.sin(angle)])
            uv.append([segment / 16, ring / 3])
    for ring in range(3):
        for segment in range(16):
            a = ring * 17 + segment
            indices.extend([a, a + 17, a + 1, a + 1, a + 17, a + 18])
    attach('field_face_covering', 'tag_head', [head_position[0], head_y + .01, head_position[2] + .03], (vertices, normals, uv, indices), 'facecloth')
    attach('field_vest_front', 'spine', [0, 1.29, .143], box([.36, .36, .085]), 'vest')
    attach('field_vest_back', 'spine', [0, 1.29, -.145], box([.34, .35, .08]), 'vest')
    for side in [-1, 1]:
        attach('vest_strap_' + str(side), 'spine', [side * .13, 1.47, 0], box([.055, .05, .30]), 'webbing')
    for y in [1.20, 1.27, 1.34, 1.41]:
        attach('webbing_' + str(y), 'spine', [0, y, .19], box([.31, .012, .012]), 'webbing')
    for x in [-.105, 0, .105]:
        attach('mag_pouch_' + str(x), 'spine', [x, 1.18, .205], box([.087, .14, .07]), 'vest')
        attach('pouch_tab_' + str(x), 'spine', [x, 1.235, .25], box([.04, .013, .012]), 'webbing')

    # One skinned draw batch per material; all original per-vertex bone weights stay.
    def rows(index):
        acc = writer.accessors[index]
        view = writer.views[acc['bufferView']]
        width = {'SCALAR': 1, 'VEC2': 2, 'VEC3': 3, 'VEC4': 4}[acc['type']]
        code = {5126: 'f', 5123: 'H', 5125: 'I'}[acc['componentType']]
        values = struct.unpack_from('<' + code * acc['count'] * width, writer.data, view.get('byteOffset', 0) + acc.get('byteOffset', 0))
        return [list(values[n * width:(n + 1) * width]) for n in range(acc['count'])]

    batches = {}
    for index in range(original_nodes, len(nodes)):
        node = nodes[index]
        for primitive in asset['meshes'][node['mesh']]['primitives']:
            key = primitive['material']
            batch = batches.setdefault(key, {'first': index, 'attributes': {name: [] for name in primitive['attributes']}, 'indices': []})
            offset = len(batch['attributes']['POSITION'])
            for name, accessor in primitive['attributes'].items():
                batch['attributes'][name].extend(rows(accessor))
            batch['indices'].extend(value[0] + offset for value in rows(primitive['indices']))
        node.pop('mesh')
        node.pop('skin')
    for material, batch in batches.items():
        attrs = {}
        for name, values in batch['attributes'].items():
            kind = 'VEC4' if name in ['JOINTS_0', 'WEIGHTS_0'] else 'VEC2' if name == 'TEXCOORD_0' else 'VEC3'
            if kind == 'VEC4':
                integer = name == 'JOINTS_0'
                flat = [v for row in values for v in row]
                view = writer.blob(struct.pack('<' + ('H' if integer else 'f') * len(flat), *flat))
                writer.accessors.append({'bufferView': view, 'componentType': 5123 if integer else 5126, 'count': len(values), 'type': kind})
                attrs[name] = len(writer.accessors) - 1
            else:
                attrs[name] = writer.accessor(values, kind)
        first = nodes[batch['first']]
        asset['meshes'].append({'name': first['name'] + '_batch', 'primitives': [{'attributes': attrs, 'indices': writer.accessor(batch['indices'], 'SCALAR', True), 'material': material}]})
        first['mesh'] = len(asset['meshes']) - 1
        first['skin'] = 0
    asset['asset']['generator'] = 'Project Mission licensed Ranger derivation'
    asset['asset']['copyright'] = 'Unvanquished contributors and Project Mission — CC BY-SA 2.5; see RANGER_LICENSE.md'
    writer.data.extend(b'\0' * (-len(writer.data) % 4))
    asset['buffers'][0]['byteLength'] = len(writer.data)
    raw = json.dumps(asset, separators=(',', ':')).encode()
    raw += b' ' * (-len(raw) % 4)
    result = struct.pack('<III', 0x46546c67, 2, 28 + len(raw) + len(writer.data)) + struct.pack('<II', len(raw), 0x4e4f534a) + raw + struct.pack('<II', len(writer.data), 0x004e4942) + writer.data
    for directory in [ROOT / 'client/assets/operators', ROOT / 'server/internal/launcher/web/play/assets/characters/operators']:
        (directory / 'ranger.glb').write_bytes(result)
        license_text = (ROOT / 'client/assets/operators/WARDEN_LICENSE.md').read_text() + '\nRanger derivative: original fitted cap, comms, plate carrier, webbing, pouches and woven olive fabric finish by Project Mission. Face, anatomy, fingers and movement retain the licensed source. Derivative media remains CC BY-SA 2.5. Reproduce with tools/assets/build_ranger.py; original Warden is preserved.\n'
        (directory / 'RANGER_LICENSE.md').write_text(license_text)
    print('BUILT Ranger', len(result), 'bytes;', len(nodes) - 145, 'original equipment pieces')


if __name__ == '__main__':
    main()
