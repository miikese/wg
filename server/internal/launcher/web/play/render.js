import * as THREE from './vendor/three.module.js';
import {colorFor} from './model.js';

export class Renderer {
  constructor(canvas, minimap, model, scene) {
    this.canvas=canvas; this.map=minimap; this.model=model; this.scene=scene; this.ctx=canvas.getContext('2d'); this.topDown=false; this.scale=19; this.camera={x:0,z:0}; this.width=0; this.height=0;
  }
  project(x,y,z) {
    const dx=x-this.camera.x,dz=z-this.camera.z;
    return this.topDown ? {x:this.width/2+dx*this.scale,y:this.height/2+dz*this.scale-y*this.scale} : {x:this.width/2+(dx-dz)*this.scale*.87,y:this.height*.56+(dx+dz)*this.scale*.43-y*this.scale};
  }
  polygon(points,color) {
    const c=this.ctx;c.fillStyle=color;c.beginPath();points.forEach((p,i)=>i?c.lineTo(p.x,p.y):c.moveTo(p.x,p.y));c.closePath();c.fill();
  }
  cube(x,z,w,d,h,color,base=0) {
    const p=(xx,yy,zz)=>this.project(xx,yy,zz);
    const a=p(x-w/2,base,z-d/2), b=p(x+w/2,base,z-d/2), cc=p(x+w/2,base,z+d/2), dd=p(x-w/2,base,z+d/2);
    const A=p(x-w/2,base+h,z-d/2), B=p(x+w/2,base+h,z-d/2), C=p(x+w/2,base+h,z+d/2), D=p(x-w/2,base+h,z+d/2);
    this.polygon([b,cc,C,B],color);this.polygon([cc,dd,D,C],color);
    this.ctx.fillStyle='#000';this.ctx.globalAlpha*=.2;this.polygon([cc,dd,D,C],'#000');this.ctx.globalAlpha/=.2;
    this.polygon([A,B,C,D],color);
    this.ctx.strokeStyle='#ffffff18';this.ctx.lineWidth=1;this.ctx.beginPath();this.ctx.moveTo(A.x,A.y);this.ctx.lineTo(B.x,B.y);this.ctx.lineTo(C.x,C.y);this.ctx.stroke();
    // Keep all faces computed above in the same coordinate system.
    void a;
  }
  ring(p,radius,color) {
    const c=this.ctx,q=this.project(p.x,.04,p.z);c.strokeStyle=color;c.lineWidth=2;c.beginPath();c.ellipse(q.x,q.y,Math.max(4,radius*this.scale*(this.topDown?1:1.22)),Math.max(3,radius*this.scale*(this.topDown?1:.61)),0,0,Math.PI*2);c.stroke();
  }
  label(p,text,color='#e5efff',height=2.7) {
    const c=this.ctx,q=this.project(p.x,height,p.z);c.font='12px system-ui';c.textAlign='center';c.lineJoin='round';c.lineWidth=4;c.strokeStyle='#0b1425';c.strokeText(text,q.x,q.y);c.fillStyle=color;c.fillText(text,q.x,q.y);
  }
  marker(point,title,color,shape='board') {
    this.ring(point.position,point.radius || 1,color);
    if(shape==='door') this.cube(point.position.x,point.position.z,.85,.35,2.3,color);
    else if(shape==='mirror') this.cube(point.position.x,point.position.z,.7,.18,1.9,color);
    else this.cube(point.position.x,point.position.z,.8,.3,1.3,color);
    this.label(point.position,title,color,2.7);
  }
  avatar(entity,p) {
    const self=entity.id===this.model.selfID,appearance=entity.appearance || {};
    this.ring(p,self?.48:.36,self?'#91f1ce':'#739bd9');
    const top=colorFor(appearance.full_skin || appearance.top,'#637eab'),bottom=colorFor(appearance.full_skin || appearance.bottom,'#344967');
    this.cube(p.x-.16,p.z,.23,.4,.4,colorFor(appearance.shoes,'#1f2c43'));
    this.cube(p.x+.16,p.z,.23,.4,.4,colorFor(appearance.shoes,'#1f2c43'));
    this.cube(p.x,p.z,.55,.38,.55,bottom,.35);this.cube(p.x,p.z,.8,.48,.75,top,.85);
    this.cube(p.x,p.z,.43,.43,.43,'#d9bfa1',1.65);
    if(appearance.head)this.cube(p.x,p.z,.68,.57,.2,colorFor(appearance.head),2.04);
    if(appearance.accessory){const q=this.project(p.x,2.35,p.z);this.ctx.strokeStyle=colorFor(appearance.accessory);this.ctx.lineWidth=3;this.ctx.beginPath();this.ctx.ellipse(q.x,q.y,9,4,0,0,Math.PI*2);this.ctx.stroke();}
    if(appearance.full_skin){this.cube(p.x-.5,p.z,.15,.6,1.05,top,.6);this.cube(p.x+.5,p.z,.15,.6,1.05,top,.6);}
    this.label(p,`${entity.name}${self?' · you':''}`,self?'#afffe3':'#edf3ff',appearance.accessory?3:2.7);
  }
  draw(house,now) {
    const canvas=this.canvas,c=this.ctx,dpr=Math.min(2,globalThis.devicePixelRatio || 1),rect=canvas.getBoundingClientRect();
    this.width=rect.width;this.height=rect.height;
    if(canvas.width!==Math.round(rect.width*dpr)||canvas.height!==Math.round(rect.height*dpr)){canvas.width=Math.round(rect.width*dpr);canvas.height=Math.round(rect.height*dpr);}
    c.setTransform(dpr,0,0,dpr,0,0);c.globalAlpha=1;
    const clock=this.model.clock();const night=clock.phase==='night',dawn=clock.phase==='dawn',dusk=clock.phase==='dusk';
    const daylight=Math.max(0,Math.sin((clock.fraction-.25)*Math.PI*2));
    const gradient=c.createLinearGradient(0,0,0,this.height);gradient.addColorStop(0,night?'#12213e':dawn?'#665366':dusk?'#654c62':'#547c91');gradient.addColorStop(1,night?'#091327':'#1c3445');c.fillStyle=gradient;c.fillRect(0,0,this.width,this.height);
    const p=this.model.position;
    this.camera.x+=(p.x-this.camera.x)*.15;this.camera.z+=(p.z-this.camera.z)*.15;
    const interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission;
    const bounds=this.model.zone.bounds;
    this.polygon([this.project(bounds.min.x,0,bounds.min.z),this.project(bounds.max.x,0,bounds.min.z),this.project(bounds.max.x,0,bounds.max.z),this.project(bounds.min.x,0,bounds.max.z)],interior?'#303144':night?'#111f32':'#284453');
    const reach=32,minX=Math.max(bounds.min.x,Math.floor(p.x-reach)),maxX=Math.min(bounds.max.x,Math.ceil(p.x+reach)),minZ=Math.max(bounds.min.z,Math.floor(p.z-reach)),maxZ=Math.min(bounds.max.z,Math.ceil(p.z+reach));
    c.strokeStyle=interior?'#60617c30':'#8cbed91a';c.lineWidth=1;
    for(let x=Math.ceil(minX/2)*2;x<=maxX;x+=2){const a=this.project(x,0,minZ),b=this.project(x,0,maxZ);c.beginPath();c.moveTo(a.x,a.y);c.lineTo(b.x,b.y);c.stroke();}
    for(let z=Math.ceil(minZ/2)*2;z<=maxZ;z+=2){const a=this.project(minX,0,z),b=this.project(maxX,0,z);c.beginPath();c.moveTo(a.x,a.y);c.lineTo(b.x,b.y);c.stroke();}
    const objects=[];
    const add=(x,z,draw)=>objects.push({depth:this.topDown?z:x+z,draw});
    if(!interior&&!mission){
      this.polygon([this.project(-3,0,minZ),this.project(3,0,minZ),this.project(3,0,maxZ),this.project(-3,0,maxZ)],night?'#192c44':'#3b5869');
      this.polygon([this.project(minX,0,-3),this.project(maxX,0,-3),this.project(maxX,0,3),this.project(minX,0,3)],night?'#192c44':'#3b5869');
      for(const b of this.scene.buildings || []) {const [x,,z]=b.position;if(Math.hypot(x-p.x,z-p.z)>55)continue;add(x,z,()=>{c.globalAlpha=.78;this.cube(x,z,b.size[0],b.size[2],b.size[1],`#${b.color}`);c.globalAlpha=1;for(let i=-1;i<=1;i++){const q=this.project(x+i*2,b.size[1]*.55,z+b.size[2]/2+.01);c.fillStyle=night?'#f5d48b':'#a0bed05a';c.fillRect(q.x-3,q.y-5,6,10);}});}
      for(const [x,z] of this.scene.trees || [])add(x,z,()=>{this.cube(x,z,.3,.3,1.5,'#77634e');this.cube(x,z,2,2,1.6,night?'#274d48':'#548575',1.4);});
      for(const [x,z] of this.scene.lamps || [])add(x,z,()=>{this.cube(x,z,.12,.12,2.5,'#697b8e');const q=this.project(x,2.6,z);c.fillStyle=night?'#ffda8f':'#b5c8d2';c.beginPath();c.arc(q.x,q.y,3,0,Math.PI*2);c.fill();});
      if(house?.layout.zone_id===this.model.zoneID)add(house.layout.door.position.x,house.layout.door.position.z,()=>this.marker(house.layout.door,'Home · H','#91f1ce','door'));
      if(this.scene.board)add(this.scene.board.x,this.scene.board.z,()=>this.marker({position:this.scene.board,radius:1},'Missions · M','#f8ce85'));
      for(const store of this.model.zone.clothing_stores || [])add(store.position.x,store.position.z,()=>this.marker(store,'Clothing store · E','#cfafff'));
    }
    if(interior&&house){add(house.layout.exit.position.x,house.layout.exit.position.z,()=>this.marker(house.layout.exit,'Exit · H','#91f1ce','door'));add(house.layout.mirror.position.x,house.layout.mirror.position.z,()=>this.marker(house.layout.mirror,'Mirror · E','#cfafff','mirror'));}
    if(mission){
      for(const o of mission.objectives || [])if(o.position){const color=o.state==='complete'?'#65b69a':o.state==='locked'?'#697b96':'#f8cf8e';this.ring(o.position,o.radius,color);this.label(o.position,`${o.state==='complete'?'✓ ':''}${o.title || o.id}`,color,.5);}
      for(const ping of mission.pings || []){this.ring(ping.position,1,'#e4afff');this.label(ping.position,'Ping','#e4afff',1);}
    }
    const entities=[...this.model.entities.values()];
    if(mission&&!this.model.entities.has(this.model.selfID))entities.push({id:this.model.selfID,name:this.playerName || 'You',position:p,appearance:this.selfAppearance || {}});
    for(const e of entities){const ep=this.model.renderPosition(e);add(ep.x,ep.z,()=>this.avatar(e,ep));}
    objects.sort((a,b)=>a.depth-b.depth);for(const o of objects)o.draw();
    // The clock controls continuous ambient brightness as well as phase colours.
    c.fillStyle=night?'#0b173b':'#153453';c.globalAlpha=night?.2:.12*(1-daylight);c.fillRect(0,0,this.width,this.height);c.globalAlpha=1;
    c.fillStyle='#c2d4e7';c.font='11px system-ui';c.textAlign='left';c.fillText(this.topDown?'N ↑  ·  E →':'N ↗  ·  E ↘',18,this.height-15);
    this.drawMap(house,entities);
    void now;
  }
  drawMap(house,entities) {
    const c=this.map.getContext('2d'),w=this.map.width,h=this.map.height,p=this.model.position,interior=this.model.zoneID.startsWith('house:'),mission=this.model.mission;
    const range=interior?12:mission?Math.max(12,(this.model.zone.bounds.max.x-this.model.zone.bounds.min.x)/2):64;
    c.fillStyle='#0a1425';c.fillRect(0,0,w,h);c.strokeStyle='#2c4260';c.strokeRect(1,1,w-2,h-2);const q=pos=>({x:w/2+(pos.x-p.x)/range*(w/2-7),y:h/2+(pos.z-p.z)/range*(h/2-7)});
    const dot=(pos,color,r=3)=>{const a=q(pos);if(a.x<4||a.x>w-4||a.y<4||a.y>h-4)return;c.fillStyle=color;c.beginPath();c.arc(a.x,a.y,r,0,Math.PI*2);c.fill();};
    if(mission){for(const o of mission.objectives || [])if(o.position)dot(o.position,o.state==='complete'?'#65b69a':'#f8ce85');}
    else if(interior&&house){dot(house.layout.exit.position,'#91f1ce',4);dot(house.layout.mirror.position,'#cfafff',4);}
    else{if(house)dot(house.layout.door.position,'#91f1ce',4);if(this.scene.board)dot(this.scene.board,'#f8ce85',4);for(const store of this.model.zone.clothing_stores || [])dot(store.position,'#cfafff',4);}
    for(const e of entities)dot(this.model.renderPosition(e),e.id===this.model.selfID?'#afffe3':'#78a6ec',e.id===this.model.selfID?4:3);
    c.fillStyle='#829cb9';c.font='9px system-ui';c.fillText(`N ↑  ·  ±${Math.round(range)}m`,7,12);
  }
}
