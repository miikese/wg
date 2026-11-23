#!/usr/bin/env python3
"""Run in Blender 2.93+: convert licensed artist meshes into shared game GLBs.

BLENDER --background --factory-startup --disable-autoexec --python this_file
FIREARM_SOURCE_ROOT points to downloaded source archives; content/weapon_art.json
records each source/license. Converts units, embeds PBR maps and real sockets.
"""
import json
import math
import os
from pathlib import Path
import shutil
import struct

import bpy
from mathutils import Vector

ROOT = Path(__file__).resolve().parents[2]
SOURCE = Path(os.environ.get('FIREARM_SOURCE_ROOT', str(ROOT / '.devdata/licensed-assets/firearms')))
MANIFEST = json.loads((ROOT / 'content/weapon_art.json').read_text())
HUB = json.loads((ROOT / 'content/client_hub.json').read_text())
WORLD = json.loads((ROOT / 'content/world.json').read_text())


def image_node(nodes, image, color=True):
    node = nodes.new('ShaderNodeTexImage')
    if max(image.size) > 1024:
        image.scale(1024,1024)
    node.image = image
    image.colorspace_settings.name = 'sRGB' if color else 'Non-Color'
    return node


def material_for(obj, definition, folder):
    material = bpy.data.materials.new('licensed_' + obj.name)
    material.use_nodes = True
    nodes, links = material.node_tree.nodes, material.node_tree.links
    shader = nodes.get('Principled BSDF')
    shader.inputs['Base Color'].default_value = (.035, .041, .039, 1)
    shader.inputs['Metallic'].default_value = .72
    shader.inputs['Roughness'].default_value = .48
    finish = definition.get('finish')
    if finish == 'm4_pbr':
        for suffix, input_name, color in [('Base_Color', 'Base Color', True), ('Metallic', 'Metallic', False), ('Roughness', 'Roughness', False)]:
            image = bpy.data.images.load(str(folder / ('M4A1_' + suffix + '.png')), check_existing=True)
            links.new(image_node(nodes, image, color).outputs['Color'], shader.inputs[input_name])
        image = bpy.data.images.load(str(folder / 'M4A1_Normal.png'), check_existing=True)
        normal = nodes.new('ShaderNodeNormalMap')
        links.new(image_node(nodes, image, False).outputs['Color'], normal.inputs['Color'])
        links.new(normal.outputs['Normal'], shader.inputs['Normal'])
    elif definition['file'] == 'pistol.blend' and (SOURCE / 'pistol_diffuse.png').exists():
        image = bpy.data.images.load(str(SOURCE / 'pistol_diffuse.png'), check_existing=True)
        links.new(image_node(nodes, image).outputs['Color'], shader.inputs['Base Color'])
    elif finish == 'hunting_pbr':
        image = bpy.data.images.load(str(folder / 'Hunting Rifle.png'), check_existing=True)
        links.new(image_node(nodes, image).outputs['Color'], shader.inputs['Base Color'])
        normal = nodes.new('ShaderNodeNormalMap')
        image = bpy.data.images.load(str(folder / 'Hunting Rifle_NRM.png'), check_existing=True)
        links.new(image_node(nodes, image, False).outputs['Color'], normal.inputs['Color'])
        links.new(normal.outputs['Normal'], shader.inputs['Normal'])
        shader.inputs['Metallic'].default_value = .25
        shader.inputs['Roughness'].default_value = .50
    else:
        # Recover packed diffuse maps from older Blender sources when available.
        candidates = [i for i in bpy.data.images if i.packed_file and i.type == 'IMAGE' and any(t in i.name.lower() for t in ['diff', 'col', 'albedo', '.tga'])]
        if definition['file'].startswith('shotgunreal'):
            candidates = [bpy.data.images.load(str(folder / 'Escopeta_Cube.tga'), check_existing=True)]
        if candidates:
            links.new(image_node(nodes, candidates[0]).outputs['Color'], shader.inputs['Base Color'])
        else:
            noise = nodes.new('ShaderNodeTexNoise')
            noise.inputs['Scale'].default_value = 180
            ramp = nodes.new('ShaderNodeValToRGB')
            ramp.color_ramp.elements[0].color = (.022, .026, .025, 1)
            ramp.color_ramp.elements[1].color = (.058, .065, .061, 1)
            links.new(noise.outputs['Fac'], ramp.inputs['Fac'])
            links.new(ramp.outputs['Color'], shader.inputs['Base Color'])
            # Exporters cannot bake procedural nodes; use original tile finish.
            import random
            rng = random.Random(2917)
            image_path = SOURCE / 'original_parkerized_finish.png'
            if not image_path.exists():
                generated = bpy.data.images.new('original parkerized finish', width=256, height=256)
                values = [rng.randint(35, 57) / 255 for _ in range(256 * 256)]
                generated.pixels = [channel for value in values for channel in [value, value + 2 / 255, value + 1 / 255, 1]]
                generated.filepath_raw = str(image_path)
                generated.file_format = 'PNG'
                generated.save()
            image = bpy.data.images.load(str(image_path), check_existing=True)
            links.new(image_node(nodes, image).outputs['Color'], shader.inputs['Base Color'])
    return material


def load_source(path):
    if path.suffix == '.blend':
        bpy.ops.wm.open_mainfile(filepath=str(path), load_ui=False, use_scripts=False)
    else:
        bpy.ops.object.select_all(action='SELECT')
        bpy.ops.object.delete(use_global=False)
        bpy.ops.import_scene.fbx(filepath=str(path))
    # Arm/weapon animation previews are never exported as extra characters.
    return [o for o in bpy.context.scene.objects if o.type == 'MESH']


def convert(weapon, definition):
    path = SOURCE / definition['file']
    objects = load_source(path)
    if definition.get('objects'):
        objects = [o for o in objects if o.name in definition['objects']]
    assert objects, path
    points = [obj.matrix_world @ v.co for obj in objects for v in obj.data.vertices]
    lo = [min(p[i] for p in points) for i in range(3)]
    hi = [max(p[i] for p in points) for i in range(3)]
    major = max(range(3), key=lambda i: hi[i] - lo[i])
    up = max((i for i in range(3) if i != major), key=lambda i: hi[i] - lo[i])
    thin = next(i for i in range(3) if i not in [major, up])
    span = hi[major] - lo[major]
    # A muzzle has a narrower cross section than the shoulder stock.
    slices = [[p for p in points if p[major] < lo[major] + span * .08], [p for p in points if p[major] > hi[major] - span * .08]]
    area = lambda rows: (max(p[up] for p in rows) - min(p[up] for p in rows)) * (max(p[thin] for p in rows) - min(p[thin] for p in rows))
    sign = -1 if area(slices[0]) < area(slices[1]) else 1
    front = slices[0] if sign == -1 else slices[1]
    barrel_height = sorted(p[up] for p in front)[len(front) // 2]
    unit = definition['length'] / span
    midpoint = (lo[thin] + hi[thin]) / 2

    def position(p):
        distance = (p[major] - lo[major]) if sign == 1 else (hi[major] - p[major])
        return Vector(((p[thin] - midpoint) * unit, .042 + (p[up] - barrel_height) * unit, .035 - distance * unit))

    depsgraph = bpy.context.evaluated_depsgraph_get()
    converted = []
    shared_material = None
    for original in objects:
        evaluated = original.evaluated_get(depsgraph)
        mesh = bpy.data.meshes.new_from_object(evaluated, depsgraph=depsgraph)
        for vertex in mesh.vertices:
            vertex.co = position(original.matrix_world @ vertex.co)
        # Transform reflections change winding. Recalculate visible face normals.
        name = 'magazine' if 'mag' in original.name.lower() else 'bolt' if original.name == 'Ejector_2' else original.name
        obj = bpy.data.objects.new(name, mesh)
        bpy.context.scene.collection.objects.link(obj)
        mesh.materials.clear()
        if shared_material is None:
            shared_material = material_for(original, definition, path.parent)
        mesh.materials.append(shared_material)
        converted.append(obj)
    for obj in list(bpy.context.scene.objects):
        if obj not in converted:
            bpy.data.objects.remove(obj, do_unlink=True)
    bpy.ops.object.select_all(action='DESELECT')
    for obj in converted:
        obj.select_set(True)
        bpy.context.view_layer.objects.active = obj
        bpy.ops.object.mode_set(mode='EDIT')
        bpy.ops.mesh.select_all(action='SELECT')
        bpy.ops.mesh.normals_make_consistent(inside=False)
        if not obj.data.uv_layers:
            bpy.ops.uv.smart_project(island_margin=.025)
        bpy.ops.object.mode_set(mode='OBJECT')
        if len(obj.data.polygons) < 500:
            bevel = obj.modifiers.new('small machined edge bevels', 'BEVEL')
            bevel.width = .00065
            bevel.segments = 2
            bevel.limit_method = 'ANGLE'
        total_faces = sum(len(o.data.polygons) for o in converted)
        if total_faces > 7000:
            decimate = obj.modifiers.new('bounded gameplay geometry', 'DECIMATE')
            decimate.ratio = min(.65, 5500 / (total_faces * 2))
        for polygon in obj.data.polygons:
            polygon.use_smooth = True
        obj.data.use_auto_smooth = True
        obj.data.auto_smooth_angle = math.radians(35)
    # Bake edge/LOD modifiers before merging static parts into one draw batch.
    for obj in converted:
        bpy.context.view_layer.objects.active = obj
        for modifier in list(obj.modifiers):
            bpy.ops.object.modifier_apply(modifier=modifier.name)
    static = [o for o in converted if o.name not in ['magazine', 'bolt', 'slide', 'pump']]
    if len(static) > 1:
        bpy.ops.object.select_all(action='DESELECT')
        for obj in static:
            obj.select_set(True)
        bpy.context.view_layer.objects.active = static[0]
        bpy.ops.object.join()
        static[0].name = 'body'
    converted = [o for o in bpy.context.scene.objects if o.type == 'MESH']
    bpy.ops.object.select_all(action='DESELECT')
    for obj in converted:
        obj.select_set(True)
    # Keep stable animated-part names and metre-aligned view/IK sockets.
    for name in ['magazine', 'bolt']:
        if not any(o.name == name for o in converted):
            node = bpy.data.objects.new(name, None)
            bpy.context.scene.collection.objects.link(node)
            node.select_set(True)
    grip = [0, -.1, -.08] if weapon['class'] == 'pistol' else [0, -.11, -.27]
    for name, xyz in [('muzzle_socket', [0, .042, .035 - definition['length']]), ('right_grip', grip), ('left_grip', [0, -.1, -.15] if weapon['class'] == 'pistol' else [0, -.05, -.6]), ('optic_socket', [0, .12, -.3])]:
        node = bpy.data.objects.new(name, None)
        # Blender is Z-up, glTF is Y-up; already converted vertices are Y-up.
        node.location = xyz
        bpy.context.scene.collection.objects.link(node)
        node.select_set(True)
    target = ROOT / '.devdata/licensed-assets/firearms' / (weapon['id'] + '.glb')
    bpy.ops.export_scene.gltf(filepath=str(target), export_format='GLB', use_selection=True, export_yup=False, export_apply=True, export_animations=False, export_cameras=False, export_lights=False)
    data = target.read_bytes()
    size = struct.unpack_from('<I', data, 12)[0]
    asset = json.loads(data[20:20 + size])
    triangles = sum(asset['accessors'][p['indices']]['count'] // 3 for m in asset['meshes'] for p in m['primitives'])
    for directory in [ROOT / 'client/assets/weapons', ROOT / 'server/internal/launcher/web/play/assets/weapons']:
        shutil.copyfile(target, directory / (weapon['id'] + '.glb'))
    old = HUB['weapon_models'][weapon['id']]
    old.update(length=definition['length'] - .035, triangles=triangles, source_license=definition['license'])
    print('IMPORTED', weapon['id'], triangles, 'triangles', len(data), 'bytes', flush=True)


for weapon in WORLD['zones'][0]['training']['weapons']:
    if os.environ.get('WEAPON_ART_ONLY') and weapon['id'] not in os.environ['WEAPON_ART_ONLY'].split(','):
        continue
    convert(weapon, MANIFEST[weapon['id']])
(ROOT / 'content/client_hub.json').write_text(json.dumps(HUB, indent=2) + '\n')
