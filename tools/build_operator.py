#!/usr/bin/env python3
"""Build the original Outrider operator: skinned contour meshes and authored clips.
No downloaded models or dependencies. Deterministic glTF 2.0 output for both clients.
"""
import copy, json, math, random, struct, zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
blob = bytearray()
views, accessors, nodes, joints, primitives = [], [], [], [], []
buckets = {}

def accessor(values, kind, component=5126, bounds=False):
    flat = [x for row in values for x in (row if isinstance(row, (list, tuple)) else [row])]
    while len(blob) % 4: blob.append(0)
    start = len(blob)
    blob.extend(struct.pack('<' + {5126:'f',5123:'H'}[component]*len(flat), *flat))
    views.append({'buffer':0,'byteOffset':start,'byteLength':len(blob)-start})
    a = {'bufferView':len(views)-1,'componentType':component,'count':len(values),'type':kind}
    if bounds:
        width = {'SCALAR':1,'VEC3':3}[kind]
        a['min']=[min(flat[i::width]) for i in range(width)]
        a['max']=[max(flat[i::width]) for i in range(width)]
    accessors.append(a)
    return len(accessors)-1

world = []
def bone(name, xyz, parent=None):
    index=len(nodes)
    nodes.append({'name':name,'translation':list(xyz),'children':[]})
    if parent is not None: nodes[parent]['children'].append(index)
    world.append(tuple(xyz[i]+(world[parent][i] if parent is not None else 0) for i in range(3)))
    joints.append(index)
    return index

root=bone('root',(0,0,0))
hip=bone('pelvis',(0,.94,0),root)
chest=bone('spine',(0,.36,0),hip)
head=bone('head',(0,.39,0),chest)
limbs=[]
for side in [-1,1]:
    tag='left' if side<0 else 'right'
    arm=bone('arm_'+tag,(side*.25,.22,0),chest)
    elbow=bone('forearm_'+tag,(side*.055,-.28,0),arm)
    hand=bone('hand_'+tag,(0,-.25,0),elbow)
    thigh=bone('thigh_'+tag,(side*.115,-.04,0),hip)
    calf=bone('calf_'+tag,(0,-.41,0),thigh)
    foot=bone('foot_'+tag,(0,-.37,-.025),calf)
    limbs.append((side,arm,elbow,hand,thigh,calf,foot))

# Smooth contour lofts are authored in world bind coordinates, then skinned.
def loft(joint,material,center,rings,segments=12):
    positions, normals, uv, indices = [], [], [], []
    for ri,(y,rx,rz,offset) in enumerate(rings):
        for n in range(segments):
            angle=n*2*math.pi/segments
            positions.append((center[0]+math.cos(angle)*rx,center[1]+y,center[2]+math.sin(angle)*rz+offset))
            normal=(math.cos(angle)/max(rx,.001),0,math.sin(angle)/max(rz,.001))
            length=math.hypot(normal[0],normal[2]);normals.append((normal[0]/length,0,normal[2]/length))
            uv.append((n/segments*3,ri/max(1,len(rings)-1)*3))
    for ri in range(len(rings)-1):
        for n in range(segments):
            a=ri*segments+n;b=ri*segments+(n+1)%segments;c=a+segments;d=b+segments
            indices.extend([a,c,b,b,c,d])
    # Capped contours with correct winding.
    for n in range(1,segments-1):indices.extend([0,n,(n+1),(len(rings)-1)*segments,(len(rings)-1)*segments+n+1,(len(rings)-1)*segments+n])
    bucket=buckets.setdefault(material,{'positions':[],'normals':[],'uv':[],'joints':[],'indices':[]})
    offset=len(bucket['positions'])
    bucket['positions'].extend(positions);bucket['normals'].extend(normals);bucket['uv'].extend(uv)
    bucket['joints'].extend([(joint,0,0,0)]*len(positions));bucket['indices'].extend(i+offset for i in indices)


def form(joint,material,xyz,size,segments=12):
    x,y,z=size
    loft(joint,material,xyz,[(-y/2,x*.32,z*.32,0),(-y*.38,x/2,z/2,0),(y*.38,x/2,z/2,0),(y/2,x*.32,z*.32,0)],segments)

# Materials: woven woodland, canvas, rubber, steel, exposed skin, glass, labels.
colors=[(.45,.48,.33),(.29,.32,.22),(.08,.095,.10),(.22,.25,.27),(.64,.43,.32),(.075,.14,.16),(.76,.66,.43)]
materials=[{'name':name,'pbrMetallicRoughness':{'baseColorFactor':[*col,1],'metallicFactor':.72 if n==3 else .05,'roughnessFactor':.24 if n==5 else .86}} for n,(name,col) in enumerate(zip(['woodland ripstop','olive canvas','rubber and gloves','gunmetal','skin','smoked visor','sand webbing'],colors))]
loft(chest,0,(0,0,0),[(.96,.16,.115,0),(1.1,.19,.125,0),(1.3,.215,.13,0),(1.48,.24,.12,0),(1.55,.17,.105,0)],16)
form(hip,8,(0,.94,0),(.34,.23,.25),16)
form(head,4,(0,1.59,0),(.11,.17,.11))
# Anatomical jaw, cheekbones, cranium; sculpted nose, ears and eyebrows.
loft(head,4,(0,0,0),[(1.62,.06,.065,-.008),(1.66,.091,.085,-.01),(1.73,.105,.091,0),(1.8,.098,.086,.008),(1.85,.07,.06,.009),(1.86,.01,.01,.01)],16)
form(head,4,(0,1.741,-.092),(.036,.055,.038),8)
for side in [-1,1]:
    form(head,4,(side*.104,1.738,0),(.025,.064,.032),8)
    form(head,2,(side*.041,1.771,-.086),(.056,.012,.014),8)
    form(head,5,(side*.045,1.748,-.09),(.07,.027,.014),8)
# Contoured tactical face covering and wraparound ballistic eye protection.
loft(head,2,(0,0,0),[(1.622,.069,.076,-.008),(1.66,.094,.09,-.016),(1.718,.107,.1,-.009)],12)
form(head,5,(0,1.757,-.103),(.195,.041,.023),12)
# Fitted helmet with rim, NVG mount, comms and chin straps.
loft(head,9,(0,0,0),[(1.775,.116,.102,.008),(1.815,.119,.105,.008),(1.87,.09,.079,.012),(1.905,.01,.01,.014)],16)
form(head,2,(0,1.817,-.104),(.058,.05,.036),8)
form(head,6,(0,1.835,.105),(.07,.015,.014),8)
for side in [-1,1]:
    form(head,2,(side*.123,1.75,.014),(.041,.069,.043),8)
    form(head,6,(side*.092,1.687,-.005),(.013,.11,.018),6)
# Plate carrier, MOLLE bands, individually shaped magazine pouches and closures.
form(chest,1,(0,1.29,-.134),(.37,.35,.092),16)
form(chest,1,(0,1.29,.135),(.36,.36,.095),16)
for side in [-1,1]:
    form(chest,6,(side*.13,1.493,0),(.059,.068,.27),8)
for y in [1.2,1.26,1.32,1.38]: form(chest,6,(0,y,-.186),(.33,.012,.009),8)
for x in [-.115,0,.115]:
    form(chest,1,(x,1.175,-.208),(.092,.145,.073),8)
    form(chest,6,(x,1.242,-.25),(.066,.017,.014),8)
form(chest,2,(.185,1.405,-.11),(.043,.11,.045),8)
form(chest,3,(.185,1.49,-.11),(.009,.095,.009),6)
form(chest,6,(-.067,1.395,-.189),(.095,.039,.012),8)
# Hydration pack with shoulder webbing, belt, side pouches.
form(chest,11,(0,1.3,.224),(.255,.37,.15),12)
form(chest,6,(0,1.3,.306),(.017,.28,.014),6)
form(hip,2,(0,1.002,0),(.36,.055,.27),16)
form(hip,3,(0,1.003,-.144),(.06,.044,.016),8)
for side in [-1,1]:
    form(hip,1,(side*.205,.965,.01),(.10,.14,.14),8)
for side,arm,elbow,hand,thigh,calf,foot in limbs:
    x=side*.27
    loft(arm,0,(x,0,0),[(1.23,.055,.064,0),(1.31,.07,.074,0),(1.46,.083,.08,0),(1.525,.06,.067,0)],12)
    form(arm,1,(side*.32,1.46,.008),(.032,.093,.088),8)
    loft(elbow,0,(side*.305,0,0),[(1.0,.042,.046,-.006),(1.10,.049,.058,0),(1.23,.055,.061,0)],12)
    form(elbow,2,(side*.305,1.22,.042),(.092,.071,.05),8)
    form(hand,2,(side*.305,.962,-.009),(.094,.103,.074),12)
    for finger in range(4):form(hand,2,(side*.305+(finger-1.5)*.017,.909,-.022),(.014,.044,.018),4)
    form(hand,2,(side*.265,.968,-.048),(.032,.055,.033),4)
    loft(thigh,8,(side*.115,0,0),[(.48,.076,.078,0),(.65,.085,.086,0),(.81,.101,.101,0),(.93,.10,.097,0)],12)
    form(thigh,1,(side*.2,.733,.01),(.047,.15,.14),8)
    loft(calf,8,(side*.115,0,0),[(.115,.048,.055,0),(.28,.063,.07,.004),(.45,.072,.076,0),(.52,.077,.08,0)],12)
    form(calf,2,(side*.115,.49,-.074),(.109,.104,.045),12)
    form(calf,6,(side*.115,.48,.01),(.153,.018,.17),8)
    loft(foot,10,(side*.115,0,0),[(.04,.065,.124,-.044),(.085,.073,.136,-.045),(.14,.063,.105,-.015),(.235,.054,.059,.005)],12)
    form(foot,2,(side*.115,.045,-.045),(.148,.045,.278),12)
    for y in [.125,.15,.175]:form(foot,6,(side*.115,y,-.062),(.071,.009,.012),4)

# Rigid components of an original carbine are bone-attached via skin weights.
# The right hand weapon is posed by action clips; its distinct silhouette uses contour surfaces.
right=limbs[1][3]
form(right,7,(.305,.84,-.20),(.065,.11,.37),12)
form(right,7,(.305,.855,-.01),(.075,.095,.22),8)
form(right,7,(.305,.865,-.445),(.031,.032,.19),8)
form(right,7,(.305,.865,-.55),(.044,.045,.043),8)
form(right,7,(.305,.747,-.14),(.05,.14,.09),8)
form(right,7,(.305,.913,-.18),(.043,.028,.08),8)

# Weapon surface is separate so each client can attach a class-specific weapon.
materials.append({"name":"weapon steel","pbrMetallicRoughness":{"baseColorFactor":[.14,.17,.16,1],"metallicFactor":.65,"roughnessFactor":.45}})

materials[0]['name']='operator_top'
for slot,source in [('bottom',0),('head',1),('shoes',1),('accessory',1)]:
    material=copy.deepcopy(materials[source]);material['name']='operator_'+slot;materials.append(material)

# Twelve shared material surfaces retain independent wardrobe slot colours.
for material,b in buckets.items():
    primitives.append({'attributes':{'POSITION':accessor(b['positions'],'VEC3',bounds=True),'NORMAL':accessor(b['normals'],'VEC3'),'TEXCOORD_0':accessor(b['uv'],'VEC2'),'JOINTS_0':accessor(b['joints'],'VEC4',5123),'WEIGHTS_0':accessor([(1,0,0,0)]*len(b['positions']),'VEC4')},'indices':accessor(b['indices'],'SCALAR',5123),'material':material})

# Embedded deterministic camouflage weave texture.
def png():
    rng=random.Random(61); data=bytearray()
    for y in range(128):
        data.append(0)
        for x in range(128):
            field=math.sin(x*.18+math.sin(y*.14)*2)+math.cos(y*.21+x*.04)
            col=[(88,96,63),(57,66,43),(108,101,73),(40,48,36)][int((field+2)*1.0)%4]
            noise=rng.randrange(-6,7)+(3 if (x+y)%2 else -3)
            data.extend(max(0,min(255,c+noise)) for c in col)
    def chunk(k,v):return struct.pack('>I',len(v))+k+v+struct.pack('>I',zlib.crc32(k+v))
    return b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',128,128,8,2,0,0,0))+chunk(b'IDAT',zlib.compress(data))+chunk(b'IEND',b'')
texture=png()
materials[0]['pbrMetallicRoughness']['baseColorFactor']=[1,1,1,1]
materials[0]['pbrMetallicRoughness']['baseColorTexture']={'index':0}
materials[8]['pbrMetallicRoughness']['baseColorFactor']=[1,1,1,1]
materials[8]['pbrMetallicRoughness']['baseColorTexture']={'index':0}
while len(blob)%4:blob.append(0)
views.append({'buffer':0,'byteOffset':len(blob),'byteLength':len(texture)})
blob.extend(texture);image_view=len(views)-1
inverse=[]
for x,y,z in world:inverse.append([1,0,0,0,0,1,0,0,0,0,1,0,-x,-y,-z,1])
ibm=accessor(inverse,'MAT4')
mesh_node=len(nodes);nodes.append({'name':'Outrider woodland operator','mesh':0,'skin':0})
animations=[]
def clip(name,duration,poses):
    times=[0,duration*.25,duration*.5,duration*.75,duration]
    ta=accessor(times,'SCALAR',bounds=True);samplers=[];channels=[]
    rotations={}
    for joint,axis,values in poses:
        angles=rotations.setdefault(joint,[[0,0,0] for _ in times])
        for index,value in enumerate(values):angles[index][axis]=value
    for joint,angles in rotations.items():
        qs=[]
        for x,y,z in angles:
            sx,cx=math.sin(x/2),math.cos(x/2);sy,cy=math.sin(y/2),math.cos(y/2);sz,cz=math.sin(z/2),math.cos(z/2)
            qs.append([sx*cy*cz+cx*sy*sz,cx*sy*cz-sx*cy*sz,cx*cy*sz+sx*sy*cz,cx*cy*cz-sx*sy*sz])
        samplers.append({'input':ta,'output':accessor(qs,'VEC4'),'interpolation':'LINEAR'})
        channels.append({'sampler':len(samplers)-1,'target':{'node':joint,'path':'rotation'}})
    animations.append({'name':name,'samplers':samplers,'channels':channels})
for name,amplitude,duration in [('idle',.012,3),('walk',.36,1),('run',.63,.65),('sprint',.85,.48),('forward_left',.36,1),('forward_right',.36,1),('backward_left',-.30,1),('backward_right',-.30,1),('backward',-.30,1),('strafe_left',.23,.9),('strafe_right',.23,.9),('crouch',.15,1.25)]:
    poses=[(chest,0,[.025,.025+amplitude*.07,.025,.025-amplitude*.07,.025])]
    if name=='crouch':poses=[(chest,0,[.2]*5)]
    for side,arm,elbow,hand,thigh,calf,foot in limbs:
        a=amplitude*side
        if name=='idle':
            poses.extend([(arm,2,[side*.12]*5),(elbow,0,[.12,.135,.12,.105,.12])])
        if name=='crouch':
            poses.extend([(thigh,0,[.55,.55+a,.55,.55-a,.55]),(calf,0,[-.95]*5),(arm,0,[.3]*5)])
            continue
        poses.extend([(thigh,2 if name.startswith('strafe') else 0,[0,a,0,-a,0]),(calf,0,[0,-abs(amplitude)*.7,0,-abs(amplitude)*.15,0]),(arm,0,[0,-a*.6,0,a*.6,0])])
        if name.endswith('_left') or name.endswith('_right'):
            poses.append((thigh,2,[0,a*.45,0,-a*.45,0]))
    clip(name,duration,poses)
for name,values,duration in [('jump',[0,-.25,-.35,-.15,0],.65),('land',[-.2,-.35,-.15,0,0],.3),('slide',[-.55,-.65,-.65,-.4,0],.8),('reload',[0,-1.1,-1.3,-.7,0],1.8),('aim',[1.15]*5,1),('ads',[1.25]*5,1),('fire',[1.15,1.23,1.15,1.15,1.15],.16),('stand',[.25,.2,.1,0,0],.35),('switch',[0,.6,.8,.3,0],.35),('melee',[0,-1.8,-.8,.6,0],.6),('damage',[0,-.15,.15,-.07,0],.3),('death',[0,.4,1.1,1.5,1.57],1.2),('victory',[0,-2.4,-2.2,-2.4,0],2),('wave',[0,-2.1,-2.5,-2.1,0],1.8),('sit',[1.3]*5,2)]:
    joint=hip if name in ['death','slide','land'] else limbs[1][1]
    if name=='sit':joint=limbs[1][4]
    if name=='wave':joint=limbs[0][1]
    poses=[(joint,0 if name!='wave' else 2,values)]
    if name in ['aim','ads','fire']:
        poses += [(limbs[0][1],0,values),(limbs[1][3],0,[-v for v in values]),(limbs[0][2],0,[.3]*5)]
    if name=='slide':
        duration=.75
        poses=[(hip,0,[-.4]*5),(chest,0,[.15]*5)]+[(joint,0,[angle]*5) for side,arm,elbow,hand,thigh,calf,foot in limbs for joint,angle in [(thigh,1.2 if side<0 else .9),(calf,-.8 if side<0 else -.6),(arm,.35),(elbow,.5)]]
    if name=='sit':poses=[(limbs[i][j],0,[1.35 if j==4 else -1.35]*5) for i in range(2) for j in [4,5]]
    clip(name,duration,poses)
clip('crouch_idle',2,[(chest,0,[.2]*5)]+[(joint,0,[angle]*5) for side,arm,elbow,hand,thigh,calf,foot in limbs for joint,angle in [(thigh,.55),(calf,-.95),(arm,.3)]])
clip('dodge',.35,[(hip,0,[0,.18,.22,.12,0]),(chest,2,[0,-.15,-.1,.05,0])]+[(joint,0,values) for side,arm,elbow,hand,thigh,calf,foot in limbs for joint,values in [(thigh,[0,.8,.4,-.25,0]),(calf,[0,-1.1,-.6,-.2,0]),(arm,[.3,.6,.5,.3,.3])]])
# Original traversal poses: approach reach, compact sill crossing and recovery.
# Path translation belongs exclusively to Go; pelvis offsets are visual rig tracks.
for name,duration in [('vault',.9),('mantle',.7)]:
    poses=[(chest,0,[0,.65,.95,.65,0])]
    for side,arm,elbow,hand,thigh,calf,foot in limbs:
        poses.extend([(thigh,0,[0,1.15,1.35,1.1,0]),(calf,0,[0,-1.45,-1.8,-1.4,0]),(arm,0,[.1,1.1,1.25,.55,.1]),(elbow,0,[.12,.45,.65,.4,.12])])
    clip(name,duration,poses)
    animation=animations[-1]
    times=[0,duration*.25,duration*.5,duration*.75,duration]
    translation=[(0,y,0) for y in [.94,.57,.48,.57,.94]]
    animation['samplers'].append({'input':accessor(times,'SCALAR',bounds=True),'output':accessor(translation,'VEC3'),'interpolation':'LINEAR'})
    animation['channels'].append({'sampler':len(animation['samplers'])-1,'target':{'node':hip,'path':'translation'}})
asset={'asset':{'version':'2.0','generator':'Project Mission original Outrider contour/skin pipeline'},'scene':0,'scenes':[{'nodes':[root,mesh_node]}],'nodes':nodes,'meshes':[{'name':'Outrider','primitives':primitives}],'skins':[{'name':'Outrider anatomical rig','joints':joints,'skeleton':root,'inverseBindMatrices':ibm}],'materials':materials,'textures':[{'source':0,'sampler':0}],'samplers':[{'magFilter':9729,'minFilter':9987,'wrapS':10497,'wrapT':10497}],'images':[{'bufferView':image_view,'mimeType':'image/png'}],'animations':animations,'bufferViews':views,'accessors':accessors,'buffers':[{'byteLength':len(blob)}]}
raw=json.dumps(asset,separators=(',',':')).encode()
while len(raw)%4:raw+=b' '
while len(blob)%4:blob.append(0)
glb=struct.pack('<III',0x46546c67,2,12+8+len(raw)+8+len(blob))+struct.pack('<II',len(raw),0x4e4f534a)+raw+struct.pack('<II',len(blob),0x004e4942)+blob
for path in ['server/internal/launcher/web/play/assets/characters/operators/outrider.glb','client/assets/operators/outrider.glb']:
    out=ROOT/path;out.parent.mkdir(parents=True,exist_ok=True);out.write_bytes(glb)
# Godot's Extract Textures importer uses this derived, original PNG.
(ROOT/'client/assets/operators/outrider_0.png').write_bytes(texture)
triangles=sum(accessors[p['indices']]['count']//3 for p in primitives)
print(f'Outrider: {triangles} triangles, {len(joints)} joints, {len(animations)} clips, {len(glb)} bytes')
