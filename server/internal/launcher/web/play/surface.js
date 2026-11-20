import * as THREE from './vendor/three.module.js';
// Original deterministic plaster grain. Generated locally; no downloaded textures.
export function fieldSurface() {
  const canvas=document.createElement('canvas');canvas.width=128;canvas.height=128;
  const ctx=canvas.getContext('2d'),image=ctx.createImageData(128,128);let seed=781;
  for(let i=0;i<128*128;i++){seed=(Math.imul(seed,1664525)+1013904223)>>>0;const grain=218+(seed>>>27);image.data.set([grain,grain,grain,255],i*4);}
  ctx.putImageData(image,0,0);const texture=new THREE.CanvasTexture(canvas);texture.wrapS=texture.wrapT=THREE.RepeatWrapping;texture.colorSpace=THREE.SRGBColorSpace;return texture;
}
