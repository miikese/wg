#!/usr/bin/env python3
"""Convert licensed Unvanquished IQE art, its authored motions, and our traversal clips.
Uses Pillow for resized PBR textures; never generates replacement anatomy.
"""
import array, copy, io, json, math, shlex, struct, sys, urllib.request
from pathlib import Path
from PIL import Image, ImageOps
ROOT=Path(__file__).resolve().parents[2]
SOURCE=ROOT/'.devdata/licensed-assets/unvanquished'
URL='https://raw.githubusercontent.com/UnvanquishedAssets/res-players_src.dpkdir/master/models/players/human_male/'
IDENTITY=(0.,0.,0.,1.)
BASIS=(-.5,.5,.5,.5) # Quake X-forward/Z-up -> game -Z-forward/Y-up.

def mul(a,b):
 x,y,z,w=a;X,Y,Z,W=b
 return (w*X+x*W+y*Z-z*Y,w*Y-x*Z+y*W+z*X,w*Z+x*Y-y*X+z*W,w*W-x*X-y*Y-z*Z)
def inv(q):return (-q[0],-q[1],-q[2],q[3])
def rotate(q,v):return mul(mul(q,(*v,0)),inv(q))[:3]
def add(a,b):return tuple(x+y for x,y in zip(a,b))
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
def scale(a,s):return tuple(x*s for x in a)
def normalized(q):
 n=math.sqrt(sum(x*x for x in q));return tuple(x/n for x in q)
def matrix(q,t):
 x,y,z,w=q
 return [1-2*y*y-2*z*z,2*x*y+2*z*w,2*x*z-2*y*w,0,2*x*y-2*z*w,1-2*x*x-2*z*z,2*y*z+2*x*w,0,2*x*z+2*y*w,2*y*z-2*x*w,1-2*x*x-2*y*y,0,*t,1]
def globals_for(joints,poses):
 result=[]
 for (_,parent),pose in zip(joints,poses):
  p,q=pose[:3],normalized(pose[3:7])
  if parent>=0:P,Q=result[parent];p,q=add(P,rotate(Q,p)),mul(Q,q)
  result.append((p,q))
 return result

def source(name):
 SOURCE.mkdir(parents=True,exist_ok=True);p=SOURCE/name
 if not p.exists():
  with urllib.request.urlopen(URL+name,timeout=40) as response:p.write_bytes(response.read())
 return p

def parse_iqe():
 joints=[];rest=[];meshes=[];animations=[];mesh=animation=frame=None
 for line in source('human_male.iqe').open():
  words=line.strip().split()
  if not words:continue
  command=words[0]
  if command=='joint':joints.append((shlex.split(line)[1],int(words[-1])))
  elif command=='mesh':mesh={'name':shlex.split(line)[1],'vp':[],'vn':[],'vt':[],'vb':[],'fm':[]};meshes.append(mesh)
  elif command=='material':mesh['material']=shlex.split(line)[1].rsplit('/',1)[-1]
  elif command=='animation':animation={'name':shlex.split(line)[1],'frames':[],'fps':60};animations.append(animation)
  elif command=='framerate':animation['fps']=float(words[1])
  elif command=='frame':frame=[];animation['frames'].append(frame)
  elif command=='pq':(frame if animation is not None else rest).append(tuple(map(float,words[1:])))
  elif command in ['vp','vn','vt','vb']:mesh[command].append(tuple(map(float,words[1:])))
  elif command=='fm':mesh['fm'].append(tuple(map(int,words[1:])))
 assert len(rest)==len(joints) and all(len(f)==len(joints) for a in animations for f in a['frames'])
 return joints,rest,meshes,animations

class GLB:
 def __init__(self):
  self.binary=bytearray();self.views=[];self.accessors=[];self.images=[];self.materials=[];self.textures=[]
  cached=ROOT/'client/assets/operators/warden.glb';self.cached=read_glb(cached) if cached.exists() else None
 def blob(self,data):
  while len(self.binary)%4:self.binary.append(0)
  self.views.append({'buffer':0,'byteOffset':len(self.binary),'byteLength':len(data)});self.binary.extend(data);return len(self.views)-1
 def accessor(self,values,kind,component=5126,bounds=False):
  values=list(values);flat=[x for row in values for x in (row if isinstance(row,(tuple,list)) else [row])]
  data=array.array({5126:'f',5123:'H',5125:'I'}[component],flat)
  if sys.byteorder!='little':data.byteswap()
  a={'bufferView':self.blob(data.tobytes()),'componentType':component,'count':len(values),'type':kind}
  if bounds:
   width={'SCALAR':1,'VEC3':3}[kind];a['min']=[min(flat[i::width]) for i in range(width)];a['max']=[max(flat[i::width]) for i in range(width)]
  self.accessors.append(a);return len(self.accessors)-1
 def texture(self,name,mode='color'):
  label=name+'_'+mode
  if self.cached:
   old,data=self.cached
   for image in old.get('images',[]):
    if image.get('name')==label:
     view=old['bufferViews'][image['bufferView']];start=view.get('byteOffset',0);raw=data[start:start+view['byteLength']]
     self.images.append({'bufferView':self.blob(raw),'mimeType':image['mimeType'],'name':label});self.textures.append({'source':len(self.images)-1,'sampler':0});return len(self.textures)-1
  image=Image.open(source(name)).convert('RGB');image.thumbnail((1024,1024),Image.Resampling.LANCZOS)
  if mode=='roughness':
   rough=ImageOps.invert(image.getchannel('R')).point(lambda v:int(100+v*.58));image=Image.merge('RGB',(Image.new('L',image.size,255),rough,Image.new('L',image.size,0)))
  out=io.BytesIO();image.save(out,format='PNG',optimize=True);self.images.append({'bufferView':self.blob(out.getvalue()),'mimeType':'image/png','name':name+'_'+mode});self.textures.append({'source':len(self.images)-1,'sampler':0});return len(self.textures)-1
 def animation(self,name,frames,fps,joints):
  stride=max(1,round(fps/30));indices=list(range(0,len(frames),stride))
  if indices[-1]!=len(frames)-1:indices.append(len(frames)-1)
  if len(indices)==1:indices.append(indices[0])
  times=[i/fps for i in indices]
  if times[-1]==0:times[-1]=1
  ta=self.accessor(times,'SCALAR',bounds=True);samplers=[];channels=[]
  for bone in range(len(joints)):
   poses=[frames[i][bone] for i in indices]
   for path,values,kind in [('translation',[p[:3] for p in poses],'VEC3'),('rotation',[normalized(p[3:7]) for p in poses],'VEC4')]:
    samplers.append({'input':ta,'output':self.accessor(values,kind),'interpolation':'LINEAR'});channels.append({'sampler':len(samplers)-1,'target':{'node':bone,'path':path}})
  return {'name':name,'samplers':samplers,'channels':channels}


def read_glb(path):
 data=path.read_bytes();n=struct.unpack_from('<I',data,12)[0];j=json.loads(data[20:20+n]);return j,data[28+n:]
def values(j,data,index):
 a=j['accessors'][index];view=j['bufferViews'][a['bufferView']];width={'SCALAR':1,'VEC3':3,'VEC4':4}[a['type']];offset=view.get('byteOffset',0)+a.get('byteOffset',0)
 flat=struct.unpack_from('<'+'f'*(width*a['count']),data,offset);return [flat[i:i+width] for i in range(0,len(flat),width)]
def slerp(a,b,t):
 dot=sum(x*y for x,y in zip(a,b))
 if dot<0:b=tuple(-x for x in b);dot=-dot
 if dot>.9995:return normalized(tuple(x+(y-x)*t for x,y in zip(a,b)))
 theta=math.acos(max(-1,min(1,dot)));den=math.sin(theta);return tuple((x*math.sin((1-t)*theta)+y*math.sin(t*theta))/den for x,y in zip(a,b))

LEG_SYMMETRY_BASES=('thigh','shin','ankle','foot','toe','knee','IKankle')

def _lerp(a,b,t):return tuple(x+(y-x)*t for x,y in zip(a,b))
def _sample_frames(frames,phase):
 period=len(frames)-1;x=(phase%1.0)*period;i=int(math.floor(x))%period;u=x-math.floor(x);j=(i+1)%period
 a,b=frames[i],frames[j]
 return [(*_lerp(p[:3],q[:3],u),*slerp(p[3:7],q[3:7],u)) for p,q in zip(a,b)]
def _mirror_quat(q):return (-q[0],q[1],-q[2],q[3])
def _mirror_rotation(q,rest_source,rest_target):
 # Reflection across source y=0 is improper, so mirroring a bone's world
 # orientation needs its rest-frame correction; left/right ankle and foot
 # bind frames differ by ~180 degrees even though their rest geometry mirrors.
 return normalized(mul(mul(_mirror_quat(q),inv(_mirror_quat(rest_source))),rest_target))
def _mirror_world(pose,rest_source,rest_target):
 p,q=pose
 return ((p[0],-p[1],p[2]),_mirror_rotation(q,rest_source,rest_target))
def _average_world(a,b):
 return (tuple((x+y)/2 for x,y in zip(a[0],b[0])),normalized(slerp(a[1],b[1],.5)))
def symmetrize_locomotion(joints,rest,frames,fps):
 # The licensed walk/run/walk_back cycles were authored with slightly
 # different left/right stride lengths, phase and lateral offsets (run is
 # ~15% shorter on the right). Build each frame from the average of the left
 # leg at phase p and the mirrored right leg at p+0.5, then derive the right
 # leg as the mirror of the left at p+0.5. The result satisfies
 # R(p) = mirror(L(p+0.5)) exactly, including IK helper bones, while keeping
 # the source's average stride speed and duration. Export at ~30 Hz with an
 # even number of intervals so the half-cycle partner lands on a keyframe.
 period=len(frames)-1;duration=period/fps
 out_period=max(2,2*int(round(duration*30/2)));out_fps=out_period/duration
 names=[n for n,_ in joints];index={n:i for i,n in enumerate(names)}
 rest_world=globals_for(joints,rest)
 pairs=[(base+'.L',base+'.R') for base in LEG_SYMMETRY_BASES if base+'.L' in index and base+'.R' in index]
 result=[]
 for frame_index in range(out_period):
  phase=frame_index/out_period
  base=_sample_frames(frames,phase);shifted=_sample_frames(frames,phase+.5)
  g=globals_for(joints,base);gs=globals_for(joints,shifted);desired={}
  for left,right in pairs:
   li,ri=index[left],index[right]
   desired[li]=_average_world(g[li],_mirror_world(gs[ri],rest_world[ri][1],rest_world[li][1]))
   desired[ri]=_average_world(_mirror_world(gs[li],rest_world[li][1],rest_world[ri][1]),g[ri])
  pose=list(base)
  for left,right in pairs:
   for name in (left,right):
    i=index[name];p,q=desired[i];parent=joints[i][1]
    if parent>=0:
     P,Q=desired[parent] if parent in desired else g[parent]
     p=rotate(inv(Q),sub(p,P));q=mul(inv(Q),q)
    pose[i]=(*p,*normalized(q))
  result.append(pose)
 result.append(list(result[0]))
 return result,out_fps

def retarget(joints,rest,height_scale,root_rotation):
 # The IQE clips keep `origin` at the authored animation root rotation; the
 # rest bind rotation faces the opposite way (180 deg yaw). Retargeted clips
 # must be rooted at the same orientation or the character turns around.
 root_index=next(i for i,(name,parent) in enumerate(joints) if name=='origin' and parent<0)
 legacy,blob=read_glb(ROOT/'client/assets/operators/outrider.glb');old_nodes=legacy['nodes'];old_joints=[(n['name'],-1) for n in old_nodes if n.get('name') in ['root','pelvis','spine','head'] or n.get('name','').startswith(('arm_','forearm_','hand_','thigh_','calf_','foot_'))]
 old_count=len(old_joints)
 for parent,n in enumerate(old_nodes[:old_count]):
  for child in n.get('children',[]):
   if child<old_count:old_joints[child]=(old_joints[child][0],parent)
 old_rest=[tuple(n.get('translation',[0,0,0]))+tuple(n.get('rotation',IDENTITY)) for n in old_nodes[:old_count]]
 source_bind=globals_for(joints,rest);bind=[(scale(rotate(BASIS,p),height_scale),mul(BASIS,q)) for p,q in source_bind]
 mapping={'origin':'root','hips':'pelvis','spine':'spine','head':'head'}
 for side in ['L','R']:
  tag='left' if side=='L' else 'right'
  for actual,old in [('upper_arm','arm'),('forearm','forearm'),('hand','hand'),('thigh','thigh'),('shin','calf'),('foot','foot')]:mapping[actual+'.'+side]=old+'_'+tag
 old_ids={name:i for i,(name,_) in enumerate(old_joints)};target_ids={old:i for i,(name,_) in enumerate(joints) if (old:=mapping.get(name)) in old_ids}
 retargeted=[]
 for animation in legacy['animations']:
  if animation['name'] not in ['vault','mantle','slide','dodge','sit','wave','reload','switch','melee']:continue
  tracks=[];length=0
  for channel in animation['channels']:
   sampler=animation['samplers'][channel['sampler']];times=[v[0] for v in values(legacy,blob,sampler['input'])];track=values(legacy,blob,sampler['output']);tracks.append((channel['target'],times,track));length=max(length,times[-1])
  frames=[];fps=30
  for step in range(math.ceil(length*fps)+1):
   t=min(length,step/fps);poses=[list(p) for p in old_rest]
   for target,times,track in tracks:
    node=target['node']
    if node>=old_count:continue
    k=next((i for i in range(1,len(times)) if times[i]>=t),len(times)-1);u=(t-times[k-1])/max(1e-9,times[k]-times[k-1]);a,b=track[k-1],track[k]
    if target['path']=='rotation':poses[node][3:7]=slerp(a,b,max(0,min(1,u)))
    elif target['path']=='translation':poses[node][:3]=[x+(y-x)*max(0,min(1,u)) for x,y in zip(a,b)]
   old_world=globals_for(old_joints,poses);old_bind=globals_for(old_joints,old_rest);desired=[None]*len(joints)
   def target_pose(i):
    if desired[i] is not None:return desired[i]
    name,parent=joints[i];old_name=mapping.get(name)
    if old_name in old_ids:
     oi=old_ids[old_name];op=old_joints[oi][1];q=mul(old_world[oi][1],bind[i][1])
     parent_name=old_joints[op][0] if op>=0 else None;ti=target_ids.get(parent_name)
     if ti is not None:
      p=add(target_pose(ti)[0],rotate(old_world[op][1],sub(bind[i][0],bind[ti][0])))
      local_delta=sub(poses[oi][:3],old_rest[oi][:3]);p=add(p,rotate(old_world[op][1],local_delta))
     else:p=add(bind[i][0],sub(old_world[oi][0],old_bind[oi][0]))
    elif parent>=0:
     P,Q=target_pose(parent);local=scale(rotate(BASIS,rotate(inv(source_bind[parent][1]),sub(source_bind[i][0],source_bind[parent][0]))),height_scale)
     # Nonmapped facial/finger/accessory bones inherit their authored bind transform.
     delta=mul(Q,inv(bind[parent][1]));p=add(P,rotate(delta,sub(bind[i][0],bind[parent][0])));q=mul(delta,bind[i][1])
    else:p,q=bind[i]
    desired[i]=(p,q);return p,q
   for i in range(len(joints)):target_pose(i)
   frame=[]
   for i,(_,parent) in enumerate(joints):
    p,q=desired[i]
    if parent>=0:P,Q=desired[parent];p=rotate(inv(Q),sub(p,P));q=mul(inv(Q),q)
    else:p=scale(rotate(inv(BASIS),p),1/height_scale);q=mul(inv(BASIS),q)
    # Convert local axes back to the IQE hierarchy (basis conjugation).
    if parent>=0:p=scale(p,1/height_scale)
    if i==root_index:q=root_rotation
    frame.append((*p,*normalized(q)))
   frames.append(frame)
  retargeted.append((animation['name'],frames,fps))
 return retargeted

def build():
 joints,rest,meshes,animations=parse_iqe();g=GLB();mat_ids={}
 for name in ['base','armor','head','helmet']:
  ext='jpg' if name=='head' else 'png';color=g.texture(name+'.'+ext);normal=g.texture(name+'_n.'+ext);rough=g.texture(name+'_s.'+ext,'roughness')
  mat_ids[name] = len(g.materials);g.materials.append({'name':'warden_'+name,'pbrMetallicRoughness':{'baseColorTexture':{'index':color},'metallicRoughnessTexture':{'index':rough},'metallicFactor':1,'roughnessFactor':1},'normalTexture':{'index':normal}})
 nodes=[{'name':name,'translation':list(p[:3]),'rotation':list(normalized(p[3:7])),'children':[]} for (name,_),p in zip(joints,rest)]
 for i,(_,parent) in enumerate(joints):
  if parent>=0:nodes[parent]['children'].append(i)
 bind=globals_for(joints,rest);inverse=[matrix(inv(q),rotate(inv(q),scale(p,-1))) for p,q in bind];ibm=g.accessor(inverse,'MAT4');gltf_meshes=[]
 min_z=min(p[2] for m in meshes for p in m['vp']);max_z=max(p[2] for m in meshes for p in m['vp']);height_scale=1.9/(max_z-min_z)
 for m in meshes:
  indices=[]
  for face in m['fm']:
   for i in range(1,len(face)-1):indices.extend((face[0],face[i+1],face[i]))
  bone_ids=[];weights=[]
  for vb in m['vb']:
   pairs=sorted([(int(vb[i]),vb[i+1]) for i in range(0,len(vb),2)],key=lambda x:-x[1])[:4];total=sum(w for _,w in pairs);assert total>0;pairs += [(0,0)]*(4-len(pairs));bone_ids.append([b for b,_ in pairs]);weights.append([w/total for _,w in pairs])
  material=m['material'];material='base' if material in ['body','base'] else material
  attrs={'POSITION':g.accessor(m['vp'],'VEC3',bounds=True),'NORMAL':g.accessor(m['vn'],'VEC3'),'TEXCOORD_0':g.accessor([(u,1-v) for u,v,*_ in m['vt']],'VEC2'),'JOINTS_0':g.accessor(bone_ids,'VEC4',5123),'WEIGHTS_0':g.accessor(weights,'VEC4')}
  gltf_meshes.append({'name':m['name'],'primitives':[{'attributes':attrs,'indices':g.accessor(indices,'SCALAR',5123),'material':mat_ids[material]}]});nodes.append({'name':m['name'],'mesh':len(gltf_meshes)-1,'skin':0})
 clips=[]
 aliases={'idle':'idle','walk':'walk','run':'run','sprint':'run','backward':'walk_back','jump':'jump','fall':'drop','land':'land','crouch':'crouch_forward','crouch_idle':'crouch','aim':'rifle_delta','fire':'attack','jog':'run'}
 by_name={a['name']:a for a in animations}
 symmetrized={name:symmetrize_locomotion(joints,rest,by_name[name]['frames'],by_name[name]['fps']) for name in ['walk','run','walk_back','crouch_forward']}
 def clip_data(name):return symmetrized.get(name,(by_name[name]['frames'],by_name[name]['fps']))
 for name,source_name in aliases.items():
  frames,fps=clip_data(source_name);clips.append(g.animation(name,frames,fps,joints))
 # Directional lower-body motions reuse the licensed walk trajectories, with
 # authored upper-body poses retained. All changes are baked, not runtime limb swings.
 lower=lambda n:n=='hips' or n.startswith(('thigh.','shin.','ankle.','foot.','toe.','knee.'))
 for name,source_name,angle in [('strafe_left','walk',90),('strafe_right','walk',-90),('forward_left','walk',45),('forward_right','walk',-45),('backward_left','walk_back',-45),('backward_right','walk_back',45)]:
  source_frames,source_fps=clip_data(source_name);frames=[];q=(0,0,math.sin(math.radians(angle)/2),math.cos(math.radians(angle)/2));hip=next(i for i,(n,_) in enumerate(joints) if n=='hips')
  cycle=source_frames[:-1] if len(source_frames)>1 else source_frames
  hip_positions=[globals_for(joints,frame)[hip][0] for frame in cycle]
  # Rotate around one fixed vertical axis. A per-frame hip pivot adds the
  # hip's sway to the rotated coordinates at a different phase for each leg
  # and reintroduces the very left/right asymmetry we just removed.
  pivot=tuple(sum(p[k] for p in hip_positions)/len(hip_positions) for k in range(3))
  for frame in source_frames:
   global_pose=globals_for(joints,frame);desired=[]
   for (bone,_),(position,rotation) in zip(joints,global_pose):desired.append((add(pivot,rotate(q,sub(position,pivot))),mul(q,rotation)) if lower(bone) else (position,rotation))
   result=[]
   for i,(_,parent) in enumerate(joints):
    position,rotation=desired[i]
    if parent>=0:P,Q=desired[parent];position=rotate(inv(Q),sub(position,P));rotation=mul(inv(Q),rotation)
    result.append((*position,*rotation))
   frames.append(result)
  clips.append(g.animation(name,frames,source_fps,joints))
 carry=by_name['raise']['frames'][0];run_frames,run_fps=clip_data('run');frames=[]
 for frame in run_frames:
  frames.append([carry[i] if n.startswith(('shoulder.','upper_arm.','forearm.','hand.','finger_','thumb.','IKhand.','elbow.','IKfinger','IKthumb','tag_weapon')) else pose for i,((n,_),pose) in enumerate(zip(joints,frame))])
 clips.append(g.animation('tactical',frames,run_fps,joints))
 root_index=next(i for i,(name,parent) in enumerate(joints) if name=='origin' and parent<0)
 root_rotation=normalized(next(a for a in animations if a['name']=='idle')['frames'][0][root_index][3:7])
 for name,frames,fps in retarget(joints,rest,height_scale,root_rotation):clips.append(g.animation(name,frames,fps,joints))
 children=[i for i,(_,parent) in enumerate(joints) if parent<0]+list(range(len(joints),len(nodes)))
 scene_root=len(nodes);nodes.append({'name':'Warden licensed operator','translation':[0,-min_z*height_scale,0],'rotation':list(BASIS),'scale':[height_scale]*3,'children':children})
 asset={'asset':{'version':'2.0','generator':'Project Mission IQE/PBR/animation importer','copyright':'Unvanquished contributors — CC BY-SA 2.5; see LICENSE.md'},'scene':0,'scenes':[{'nodes':[scene_root]}],'nodes':nodes,'meshes':gltf_meshes,'skins':[{'name':'Warden facial/finger rig','joints':list(range(len(joints))),'inverseBindMatrices':ibm}],'animations':clips,'materials':g.materials,'textures':g.textures,'images':g.images,'samplers':[{'magFilter':9729,'minFilter':9987,'wrapS':10497,'wrapT':10497}],'accessors':g.accessors,'bufferViews':g.views,'buffers':[{'byteLength':len(g.binary)}]}
 while len(g.binary)%4:g.binary.append(0)
 raw=json.dumps(asset,separators=(',',':')).encode();raw+=b' '*((-len(raw))%4);data=struct.pack('<III',0x46546c67,2,28+len(raw)+len(g.binary))+struct.pack('<II',len(raw),0x4e4f534a)+raw+struct.pack('<II',len(g.binary),0x004e4942)+g.binary
 out=ROOT/'.devdata/licensed-assets/warden.glb';out.write_bytes(data);print('Warden',sum(len(m['fm']) for m in meshes),'triangles,',len(joints),'bones,',len(clips),'clips,',len(data),'bytes')
 (SOURCE/'conversion.json').write_text(json.dumps({'height_scale':height_scale,'min_z':min_z,'max_z':max_z,'meshes':[m['name'] for m in meshes],'bones':[j[0] for j in joints],'clips':[a['name'] for a in clips]},indent=2))
if __name__=='__main__':build()
