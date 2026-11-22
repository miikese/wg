#!/usr/bin/env python3
"""Author original, compact firearm meshes; no third-party models or downloads.
All coordinates are metres, Y-up, -Z muzzle. Original assets are offered as CC0.
"""
import io, json, math, random, struct
from pathlib import Path
from PIL import Image
ROOT = Path(__file__).resolve().parents[2]
PAINTS = {'metal': ('414a49', .82, .32), 'polymer': ('252e2d', .1, .7), 'wood': ('785540', .0, .75), 'steel': ('727b7b', .95, .28), 'brass': ('af9451', .78, .32)}


def box(size):
    # Bevel all twelve edges using a rounded cube's 3x3 surface lattice.
    vertices, normals, uv, indices = [], [], [], []
    bevel = min(size) * .14
    inner = [s / 2 - bevel for s in size]
    for axis in range(3):
        axes = [i for i in range(3) if i != axis]
        for sign in (-1, 1):
            base = len(vertices)
            for a in (-1, 0, 1):
                for b in (-1, 0, 1):
                    raw = [0., 0., 0.]; raw[axis] = sign * size[axis]/2
                    raw[axes[0]] = a * size[axes[0]]/2; raw[axes[1]] = b * size[axes[1]]/2
                    core = [max(-inner[i], min(inner[i], raw[i])) for i in range(3)]
                    n = [raw[i]-core[i] for i in range(3)]; length = math.sqrt(sum(x*x for x in n)); n = [x/length for x in n]
                    vertices.append([core[i]+n[i]*bevel for i in range(3)]); normals.append(n); uv.append([(a+1)/2,(b+1)/2])
            for a in range(2):
                for b in range(2):
                    quad = [base+a*3+b,base+(a+1)*3+b,base+(a+1)*3+b+1,base+a*3+b+1]
                    cross_sign = 1 if axis != 1 else -1
                    if sign != cross_sign: quad.reverse()
                    indices.extend([quad[0],quad[1],quad[2],quad[0],quad[2],quad[3]])
    return vertices,normals,uv,indices


def cylinder(radius,length,axis='z',segments=16):
    vertices,normals,uv,indices = [],[],[],[]
    def point(x,y,z): return [x,y,z] if axis=='z' else [x,z,y]
    for i in range(segments+1):
        a=i*2*math.pi/segments; x,y=math.cos(a),math.sin(a)
        for z in (-length/2,length/2): vertices.append(point(x*radius,y*radius,z)); normals.append(point(x,y,0)); uv.append([i/segments,(z/length)+.5])
    for i in range(segments):
        a=i*2; indices.extend([a,a+2,a+1,a+1,a+2,a+3] if axis=='z' else [a,a+1,a+2,a+1,a+3,a+2])
    for sign in (-1,1):
        start=len(vertices); vertices.append(point(0,0,sign*length/2)); normals.append(point(0,0,sign));uv.append([.5,.5])
        for i in range(segments):
            a=i*2*math.pi/segments;vertices.append(point(math.cos(a)*radius,math.sin(a)*radius,sign*length/2));normals.append(point(0,0,sign));uv.append([.5+math.cos(a)/2,.5+math.sin(a)/2])
        for i in range(segments):
            tri=[start,start+1+i,start+1+(i+1)%segments]
            if (sign<0)==(axis=='z'):tri.reverse()
            indices.extend(tri)
    return vertices,normals,uv,indices


def parts(kind,length,variant):
    p=[]
    def add(name,position,size,paint='metal',shape='box',axis='z',tilt=0):p.append(dict(name=name,position=position,size=size,paint=paint,shape=shape,axis=axis,tilt=tilt))
    if kind=='pistol':
        add('frame',[0,-.025,-.13],[.065,.07,.21],'polymer')
        add('slide',[0,.035,-length/2],[.069,.067,length],'metal')
        add('grip',[0,-.13,-.085],[.062,.18,.10],'polymer',tilt=-.12)
        add('magazine',[0,-.20,-.07],[.051,.06,.072],'steel')
        add('barrel',[0,.035,-length+.035],[.013,.10,0],'steel','cylinder')
        for i in range(6):add('slide_serration'+str(i),[.035,.037,-.045-i*.014],[.003,.045,.004],'steel')
    else:
        bull=variant=='bullpup'; wood=variant=='classic'; body=.18 if kind=='lmg' else .12
        add('upper_receiver',[0,.025,-.30],[.078,body,.30],'metal')
        add('lower_receiver',[0,-.045,-.30],[.068,.08,.24],'polymer')
        add('pistol_grip',[0,-.135,-.265],[.062,.17,.082],'polymer',tilt=-.14)
        add('stock',[0,-.015,-.085],[.060,.08,.22],'wood' if wood else 'polymer')
        add('butt_pad',[0,-.025,.025],[.07,.18,.028],'polymer')
        if kind in ('sniper','marksman'):add('cheek_riser',[0,.05,-.07],[.075,.046,.17],'polymer')
        front=length-.10
        add('barrel',[0,.042,-(.44+front)/2],[.014,front-.44,0],'steel','cylinder')
        add('handguard',[0,.005,-.59],[.072,.10,.29],'wood' if wood else 'polymer')
        add('muzzle_crown',[0,.042,-length],[.025,.055,0],'metal','cylinder')
        add('bore',[0,.042,-length-.029],[.012,.002,0],'polymer','cylinder')
        add('magazine',[0,-.17,-(.08 if bull else .405)],[.063,.23,.10],'polymer' if bull else 'steel',tilt=.25 if wood else .07)
        if wood:
            for i in range(3):add('curved_mag_segment'+str(i),[0,-.23-i*.03,-.43-i*.018],[.064,.045,.10],'steel',tilt=.25+i*.12)
        if bull:add('rear_action',[0,.01,-.09],[.083,.17,.19],'polymer')
        if kind=='shotgun':
            add('magazine_tube',[0,-.02,-.65],[.017,.52,0],'steel','cylinder')
            if variant!='semi':add('pump',[0,-.025,-.615],[.080,.072,.20],'polymer')
        if kind=='lmg':
            add('magazine',[0,-.20,-.405],[.15,.18,.17],'polymer')
            add('feed_cover',[0,.12,-.30],[.09,.03,.24],'steel')
            for i in range(8):add('feed_link'+str(i),[.05+i*.015,.02,-.38],[.007,.07,0],'brass','cylinder','y')
            for sign in (-1,1):add('bipod'+str(sign),[sign*.05,-.10,-.76],[.013,.22,.015],'steel',tilt=sign*.3)
        if kind=='sniper' and variant!='semi':
            add('bolt',[.045,.035,-.35],[.014,.08,0],'steel','cylinder')
            add('bolt_handle',[.09,.02,-.30],[.014,.06,0],'steel','cylinder','y')
        else:add('bolt',[.043,.02,-.32],[.008,.025,.07],'steel')
        add('ejection_port',[.041,.035,-.35],[.006,.042,.09],'polymer')
        for i in range(12):add('rail_tooth'+str(i),[0,.097,-.24-i*.033],[.06,.014,.017],'metal')
        for sign in (-1,1):
            for i in range(5):add('vent'+str(sign)+str(i),[sign*.037,.03,-.50-i*.037],[.006,.020,.017],'metal')
    # Iron sights, trigger, guard, pins and sling points remain distinct actual geometry.
    for z in (-.08,-length+.08):add('iron_sight',[0,.11 if kind!='pistol' else .080,z],[.026,.035,.019],'steel')
    grip_z=-.08 if kind=='pistol' else -.27
    add('trigger',[0,-.09,grip_z-.064],[.012,.040,.012],'steel',tilt=.25)
    add('trigger_guard_bottom',[0,-.12,grip_z-.059],[.045,.012,.10],'metal')
    add('trigger_guard_front',[0,-.09,grip_z-.105],[.045,.06,.012],'metal')
    for z in (grip_z,grip_z-.11):
        for side in (-1,1):add('receiver_pin',[side*.039,-.04,z],[.008,.004,0],'steel','cylinder','y')
    return p


class Writer:
    def __init__(self):self.data=bytearray();self.views=[];self.accessors=[]
    def blob(self,data):
        self.data.extend(b'\0'*(-len(self.data)%4));offset=len(self.data);self.data.extend(data);self.views.append({'buffer':0,'byteOffset':offset,'byteLength':len(data)});return len(self.views)-1
    def accessor(self,rows,kind,integer=False):
        width={'SCALAR':1,'VEC2':2,'VEC3':3}[kind];flat=[x for row in rows for x in (row if isinstance(row,list) else [row])];index=len(self.accessors)
        a={'bufferView':self.blob(struct.pack('<'+('I' if integer else 'f')*len(flat),*flat)),'componentType':5125 if integer else 5126,'count':len(rows),'type':kind}
        if kind=='VEC3':a.update(min=[min(flat[i::width]) for i in range(width)],max=[max(flat[i::width]) for i in range(width)])
        self.accessors.append(a);return index


def build(weapon,length,variant):
    writer=Writer(); groups={}; rnd=random.Random(7129)
    texture=Image.new('RGB',(64,64));texture.putdata([(v,v,v) for v in [rnd.randrange(224,256) for _ in range(4096)]]);png=io.BytesIO();texture.save(png,format='PNG');texture_view=writer.blob(png.getvalue())
    materials=[]
    for name,(hex_color,metal,rough) in PAINTS.items():materials.append({'name':name,'pbrMetallicRoughness':{'baseColorFactor':[int(hex_color[i:i+2],16)/255 for i in (0,2,4)]+[1],'metallicFactor':metal,'roughnessFactor':rough,'baseColorTexture':{'index':0}}})
    for part in parts(weapon['class'],length,variant):
        animated=part['name'] in ('magazine','bolt','slide','pump');key=(part['name'] if animated else 'body',part['paint']);group=groups.setdefault(key,[[],[],[],[]]);mesh=box(part['size']) if part['shape']=='box' else cylinder(part['size'][0],part['size'][1],part['axis'])
        positions,normals,uv,indices=mesh;offset=len(group[0]);c,s=math.cos(part['tilt']),math.sin(part['tilt'])
        for position,normal in zip(positions,normals):
            y,z=position[1]*c-position[2]*s,position[1]*s+position[2]*c;group[0].append([position[0]+part['position'][0],y+part['position'][1],z+part['position'][2]])
            group[1].append([normal[0],normal[1]*c-normal[2]*s,normal[1]*s+normal[2]*c])
        group[2].extend(uv);group[3].extend([i+offset for i in indices])
    meshes=[];nodes=[];bodygroups={}
    for (name,paint),group in groups.items():
        primitive={'attributes':{'POSITION':writer.accessor(group[0],'VEC3'),'NORMAL':writer.accessor(group[1],'VEC3'),'TEXCOORD_0':writer.accessor(group[2],'VEC2')},'indices':writer.accessor(group[3],'SCALAR',True),'material':list(PAINTS).index(paint)}
        bodygroups.setdefault(name,[]).append(primitive)
    for name,primitives in bodygroups.items():nodes.append({'name':name,'mesh':len(meshes)});meshes.append({'name':name,'primitives':primitives})
    grip = [0,-.1,-.08] if weapon['class']=='pistol' else [0,-.11,-.27]
    for name,position in [('muzzle_socket',[0,.042,-length]),('right_grip',grip),('left_grip',[0,-.1,-.15] if weapon['class']=='pistol' else [0,-.05,-.6]),('optic_socket',[0,.12,-.3])]:nodes.append({'name':name,'translation':position})
    asset={'asset':{'version':'2.0','generator':'Project Mission original firearm authoring','copyright':'Original Project Mission assets — CC0 1.0'},'scene':0,'scenes':[{'nodes':list(range(len(nodes)))}],'nodes':nodes,'meshes':meshes,'materials':materials,'textures':[{'source':0,'sampler':0}],'samplers':[{'wrapS':10497,'wrapT':10497,'minFilter':9987,'magFilter':9729}],'images':[{'name':'original_finish','mimeType':'image/png','bufferView':texture_view}],'accessors':writer.accessors,'bufferViews':writer.views,'buffers':[{'byteLength':len(writer.data)}]}
    writer.data.extend(b'\0'*(-len(writer.data)%4));raw=json.dumps(asset,separators=(',',':')).encode();raw+=b' '*(-len(raw)%4);data=struct.pack('<III',0x46546c67,2,28+len(raw)+len(writer.data))+struct.pack('<II',len(raw),0x4e4f534a)+raw+struct.pack('<II',len(writer.data),0x004e4942)+writer.data
    for directory in [ROOT/'client/assets/weapons',ROOT/'server/internal/launcher/web/play/assets/weapons']:
        directory.mkdir(exist_ok=True,parents=True);(directory/(weapon['id']+'.glb')).write_bytes(data)
    return sum(len(g[3])//3 for g in groups.values()),len(data)


if __name__=='__main__':
    world=json.loads((ROOT/'content/world.json').read_text());hub=json.loads((ROOT/'content/client_hub.json').read_text());catalog=world['zones'][0]['training']['weapons'];specs={'ar4':(.85,'modular'),'p9':(.27,'compact'),'sg8':(1.00,'pump'),'sr7':(1.20,'bolt'),'sm9':(.72,'compact'),'mr6':(1.08,'precision'),'lm60':(1.14,'belt'),'kr31':(.92,'classic'),'bu30':(.79,'bullpup'),'smx':(.80,'tactical'),'sr12':(1.12,'semi'),'sa12':(.98,'semi'),'hp8':(.32,'heavy')}
    hub['weapon_models']={}
    for weapon in catalog:
        length,variant=specs[weapon['id']];triangles,size=build(weapon,length,variant);hub['weapon_models'][weapon['id']]={'length':length,'browser_model':'weapons/'+weapon['id']+'.glb','native_model':'res://assets/weapons/'+weapon['id']+'.glb','reload_kind':variant,'triangles':triangles};print(weapon['id'],triangles,'triangles',size,'bytes')
    (ROOT/'content/client_hub.json').write_text(json.dumps(hub,indent=2)+'\n')
