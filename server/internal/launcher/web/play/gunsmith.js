import {WeaponPreview} from './weapon-view.js';

export function mountGunsmith(body,{training,profiles,assets={},state,presets=[],send}) {
  const controls={},create=(tag,text)=>{const e=document.createElement(tag);if(text)e.textContent=text;return e;},loadout={...(state?.loadout||{weapon:training.weapons[0].id})};
  const intro=create('p','Choose a weapon and compatible parts. Drag the weapon to inspect; scroll to zoom.');body.append(intro);
  const canvas=create('canvas');canvas.id='weapon-preview';canvas.setAttribute('aria-label','Weapon inspection');canvas.style.cssText='width:100%;height:220px;touch-action:none;background:#182326';body.append(canvas);
  let preview;const status=create('p');status.id='gunsmith-status';status.setAttribute('aria-live','polite');
  const field=(key,title,options)=>{const label=create('label',title),select=create('select');select.id='gunsmith-'+key;for(const [value,text] of options){const option=create('option',text);option.value=value;select.append(option);}label.append(select);body.append(label);controls[key]=select;return select;};
  const weapon=field('weapon','Weapon',training.weapons.map(w=>[w.id,w.name+' · '+w.class]));weapon.value=loadout.weapon;
  for(const slot of ['optic','muzzle','grip','barrel','stock','magazine','ammunition'])field(slot,slot.toUpperCase(),[['','None']]);
  function refreshParts(){const kind=training.weapons.find(w=>w.id===loadout.weapon).class;for(const slot of ['optic','muzzle','grip','barrel','stock','magazine','ammunition']){const select=controls[slot];select.replaceChildren();for(const [id,title] of [['','None'],...training.attachments.filter(a=>a.slot===slot&&a.classes.includes(kind)).map(a=>[a.id,a.name])]){const option=create('option',title);option.value=id;select.append(option);}if([...select.options].some(o=>o.value===loadout[slot]))select.value=loadout[slot];else delete loadout[slot];}preview?.set(kind,loadout);}
  refreshParts();preview=new WeaponPreview(canvas,profiles,training.attachments,training.weapons.find(w=>w.id===loadout.weapon).class,loadout,assets);
  weapon.onchange=()=>{loadout.weapon=weapon.value;refreshParts();status.textContent='Preview build';};
  for(const slot of ['optic','muzzle','grip','barrel','stock','magazine','ammunition'])controls[slot].onchange=()=>{loadout[slot]=controls[slot].value;refreshParts();status.textContent='Preview build';};
  const preset=field('preset','Saved slot',[1,2,3,4,5].map(i=>[String(i),'Slot '+i]));
  const name=create('input');name.id='gunsmith-name';name.placeholder='Build name';name.maxLength=40;name.setAttribute('aria-label','Build name');body.append(name);
  const saved=create('p');saved.id='gunsmith-saved';
  const action=(label,operation)=>{const b=create('button',label);b.onclick=()=>{status.textContent='Waiting for server…';send(operation());};body.append(b);};
  action('Apply build',()=>({action:'configure',loadout:{...loadout}}));
  action('Save build',()=>({action:'save',preset_id:Number(preset.value),name:name.value,loadout:{...loadout}}));
  action('Load build',()=>({action:'load',preset_id:Number(preset.value)}));
  body.append(status,saved);
  function showSaved(list){saved.textContent=list.length?list.map(p=>`Slot ${p.preset_id}: ${p.name||p.loadout.weapon}`).join(' · '):'No saved builds';}
  showSaved(presets);
  return {receive(message){showSaved(message.gunsmith?.presets||presets);status.textContent='Server confirmed '+message.action;},combat(s){for(const key of Object.keys(loadout))delete loadout[key];Object.assign(loadout,s.loadout);weapon.value=loadout.weapon;refreshParts();status.textContent=`Equipped · ${s.magnification}× · recoil ${s.recoil.toFixed(2)} · range ${s.range} m`;},error(text){status.textContent=text;},dispose(){preview.dispose();}};
}
