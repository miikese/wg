import {deathInputError} from './combat-feedback.js';
import {mountGunsmith} from './gunsmith.js';
import {Shooter} from './shooter.js';
import {WorldModel, inCircle, colorFor, distance, movementKey, keyboardDirection, isTextInput, movementDebug} from './model.js';
import {CharacterPreview} from './characters.js';
import {Renderer} from './render.js';
import {InputCadence} from './input-cadence.js';
import {createGuest} from './guest.js';
import {BrowserControls} from './controls.js';
import {bindPressAction} from './press-action.js';
import {buildingAt} from './building-layout.js';
import {nearbyTraversal,traversalRequest} from './traversal.js';
import {nearbyFurniture} from './furniture-layout.js';
import {MatchHUD} from './match.js';

const $=id=>document.getElementById(id);
const keys=new Set();
let lastInput={x:0,z:0},jumpQueued=false;
const fpsPanel=document.createElement('output');fpsPanel.id='fps-panel';fpsPanel.hidden=true;
Object.assign(fpsPanel.style,{position:'absolute',top:'56px',left:'16px',zIndex:'3',maxWidth:'calc(100% - 32px)',padding:'6px 9px',background:'#101a2eea',color:'#e5efff',font:'11px monospace',whiteSpace:'pre-wrap',pointerEvents:'auto'});
const fpsText=document.createElement('span'),colliderLabel=document.createElement('label'),colliderToggle=document.createElement('input');colliderToggle.type='checkbox';colliderToggle.id='colliders-toggle';colliderLabel.append(colliderToggle,' Colliders');fpsPanel.append(fpsText,document.createElement('br'),colliderLabel);
Object.assign(colliderLabel.style,{display:'inline-flex',alignItems:'center',gap:'6px',margin:'4px 0 0'});Object.assign(colliderToggle.style,{width:'auto',margin:'0'});
colliderToggle.addEventListener('change',()=>{renderer?.setColliderDebug(colliderToggle.checked);$('world').focus();});
$('world').parentElement.append(fpsPanel);
let wardrobePreview=null,gunsmithUI=null,gunsmithPresets=[];
let register=false,tokens=null,expiresAt=0,refreshing=null,refreshTimer=0,socket=null,connectionEpoch=0,sessionEpoch=0,reconnectTimer=0,joinTimer=0,noticeTimer=0;
let character=null,content=null,model=null,renderer=null,home=null,insideHome=null,wardrobe=null,social=null,panelKind='',boardBusy=false,board=null,missionAt=0,readyRun='',lastMissionRun='',resultSeen='',pollAt=0,transition=false,terminalAt=0,lastError=null;
const homes=new Map(),graphs=new Map();
const controls=new BrowserControls($('touch-stick'),()=>{});
let controlAt=0,shooter=null;
const matchHUD=new MatchHUD({bar:$('match-hud'),alpha:$('match-alpha'),bravo:$('match-bravo'),timer:$('match-timer'),phase:$('match-phase'),feed:$('killfeed'),board:$('scoreboard'),boardTitle:$('scoreboard-title'),boardRows:$('scoreboard-rows')});
function clearInputs(){keys.clear();controls.reset();shooter?.reset();jumpQueued=false;}
function traversalHint(){const self=model?.entities.get(model.selfID);return renderer?.pitch>=-.2&&model?.canMove()&&!model.mission&&!model.movement.traversal?.route_id&&!(model.movement.traversal_cooldown>0)&&!self?.pose&&model.flight.velocity===0?nearbyTraversal(model.zone,model.position,self?.yaw||0,model.flight.height):null;}
function queueJump(){if(model?.canMove()&&!transition&&!panelKind&&$('result').hidden&&!isTextInput(document.activeElement)){const target=traversalHint();if(target){const request=traversalRequest(target);send(request.type,{target_id:request.target_id});jumpQueued=false;}else if(!model.movement.traversal?.route_id)jumpQueued=true;}}

function node(tag,text,cls) {const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;}
function button(text,fn,cls) {const b=node('button',text,cls);b.type='button';b.addEventListener('click',()=>guard(fn));return b;}
function notice(message) {$('notice').textContent=message;$('notice').hidden=false;clearTimeout(noticeTimer);noticeTimer=setTimeout(()=>$('notice').hidden=true,7000);}
async function guard(fn) {try {await fn();}catch(e){notice(e.message || 'Action unavailable.');}}
function connection(text) {const output=$('connection');if(output.textContent!==text)output.textContent=text;}
function screen(id) {for(const s of ['accounts','characters','game'])$(s).hidden=s!==id;$('logout').hidden=!tokens;$('reconnect').hidden=id!=='game';}
async function request(path,body,bearer) {
  const headers={};if(body!==undefined)headers['Content-Type']='application/json';if(bearer)headers.Authorization=`Bearer ${bearer}`;
  const response=await fetch(path,{method:body===undefined?'GET':'POST',headers,body:body===undefined?undefined:JSON.stringify(body),cache:'no-store',signal:AbortSignal.timeout(10000)});
  const data=response.status===204?null:await response.json();
  if(!response.ok){const e=new Error(`${data?.error?.message || 'Request failed.'}${response.status===429?' Try again in '+(response.headers.get('Retry-After') || '60')+' seconds.':''}`);e.status=response.status;throw e;}
  return data;
}
function adopt(pair) {
  tokens=pair;expiresAt=Date.now()+pair.expires_in*1000;clearTimeout(refreshTimer);
  const epoch=sessionEpoch;
  refreshTimer=setTimeout(()=>guard(async()=>{if(epoch!==sessionEpoch||!tokens)return;await refresh();if(model&&socket)await reconnect();}),Math.max(1000,(pair.expires_in-30)*1000));
}
async function refresh() {
  if(refreshing)return refreshing;
  if(!tokens)throw new Error('Log in to continue.');
  const token=tokens.refresh_token,epoch=sessionEpoch;
  refreshing=(async()=>{try{const pair=await request('/api/v1/auth/refresh',{refresh_token:token});if(epoch!==sessionEpoch)throw new Error('Session ended.');adopt(pair);}catch(e){if(epoch===sessionEpoch){endSession();notice('Session refresh failed. Log in again.');}throw e;}finally{refreshing=null;}})();
  return refreshing;
}
async function api(path,body) {if(!tokens)throw new Error('Log in first.');if(expiresAt-Date.now()<10000)await refresh();return request(path,body,tokens.access_token);}
function send(type,fields={}) {
  if(!socket||socket.readyState!==WebSocket.OPEN)throw new Error('Reconnect to the world first.');
  if(socket.bufferedAmount>16384)throw new Error('Connection is catching up.');
  socket.send(JSON.stringify({version:1,type,...fields}));
  if(['mission_start','mission_queue','mission_invite','mission_accept','mission_group_create','mission_group_join','mission_leave','enter_house','exit_house'].includes(type)){transition=true;clearInputs();}
}
function socialCommand(action,fields={}) {send('social',{social:{action,...fields}});}
function validID(value) {const id=value.trim().toLowerCase();if(!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(id))throw new Error('Paste the complete player ID.');return id;}
function textInput(placeholder,maxLength=64) {const n=node('input');n.placeholder=placeholder;n.maxLength=maxLength;return n;}
function field(label,input) {const n=node('label',label);n.append(input);return n;}
function group(...items) {const n=node('div',undefined,'row');n.append(...items);return n;}
function item(title,description) {const n=node('div',undefined,'item');n.append(node('h3',title));if(description)n.append(node('p',description));return n;}
function openPanel(kind,title) {gunsmithUI?.dispose();gunsmithUI=null;wardrobePreview?.dispose();wardrobePreview=null;stopMovement();panelKind=kind;$('panel-title').textContent=title;$('panel-body').replaceChildren();$('panel').hidden=false;return $('panel-body');}
function closePanel() {gunsmithUI?.dispose();gunsmithUI=null;wardrobePreview?.dispose();wardrobePreview=null;panelKind='';$('panel').hidden=true;clearInputs();$('world').focus();}

function accountMode(value){register=value;$('account-title').textContent=register?'Create your account':'Welcome back';$('account-submit').textContent=register?'Create account':'Log in';$('account-toggle').textContent=register?'Already registered? Log in':'New here? Create an account';$('password').autocomplete=register?'new-password':'current-password';}
function accountBusy(value){for(const id of ['guest-play','account-submit','account-toggle'])$(id).disabled=value;}
$('guest-play').onclick=()=>guard(async()=>{
  if($('guest-play').disabled)return;
  accountBusy(true);const epoch=++sessionEpoch;
  try{connection('Creating guest…');const guest=await createGuest(request,()=>epoch===sessionEpoch);adopt(guest.pair);await enter(guest.character);}
  catch(e){if(epoch===sessionEpoch&&tokens&&!renderer){try{await loadCharacters();}catch{endSession();}}throw e;}
  finally{accountBusy(false);if(!tokens)connection('Offline');}
});
$('account-toggle').onclick=()=>accountMode(!register);
$('account-form').onsubmit=e=>{e.preventDefault();guard(async()=>{
  if($('account-submit').disabled)return;
  const password=$('password').value,email=$('email').value.trim();const bytes=new TextEncoder().encode(password).length;if(bytes<12||bytes>128)throw new Error('Password must contain 12–128 bytes.');
  accountBusy(true);const epoch=++sessionEpoch;
  try{connection(register?'Creating account…':'Logging in…');if(register){await request('/api/v1/auth/register',{email,password});accountMode(false);}const pair=await request('/api/v1/auth/login',{email,password});if(epoch!==sessionEpoch)return;adopt(pair);$('password').value='';$('logout').hidden=false;await loadCharacters();}finally{accountBusy(false);connection(tokens?'Choose a character':'Offline');}
});};
async function loadCharacters() {
  const epoch=sessionEpoch,data=await api('/api/v1/characters');if(epoch!==sessionEpoch)return;screen('characters');$('character-list').replaceChildren();$('character-form').hidden=data.characters.length!==0;
  for(const c of data.characters){const n=item(c.name,`Level ${c.level} · ${c.xp} XP · ${c.coins} coins`);n.append(button('Enter town',()=>enter(c),'primary wide'));$('character-list').append(n);}
}
$('character-form').onsubmit=e=>{e.preventDefault();guard(async()=>{const epoch=sessionEpoch;const c=await api('/api/v1/characters',{name:$('character-name').value.trim()});if(epoch===sessionEpoch)await enter(c);});};
async function enter(c) {
  const epoch=sessionEpoch;character=c;content=await api('/api/v1/play/content');if(epoch!==sessionEpoch)return;
  matchHUD.configure({minPlayers:content.world?.zones?.[0]?.match?.min_players||0});
  for(const d of content.missions)graphs.set(d.id,d);
  shooter?.dispose();shooter=null;renderer?.dispose();model=new WorldModel(content);model.selfID=c.id;
  try{renderer=new Renderer($('world'),$('minimap'),model,content.hub);}catch{model=null;renderer=null;throw new Error('3D play requires WebGL. Enable graphics acceleration and enter town again.');}
  renderer.playerName=c.name;renderer.setQuality($('quality').value);
  renderer.setColliderDebug(colliderToggle.checked);
  shooter=new Shooter({renderer,model,controls,send,blocked:()=>renderer.ready===false||!model?.zoneID||socket?.readyState!==WebSocket.OPEN||socket.bufferedAmount>16384||transition||document.hidden||!document.hasFocus()||!!panelKind||!$('result').hidden||isTextInput(document.activeElement),openSettings:settingsPanel});
  $('player-name').textContent=c.name;$('copy-character').dataset.id=c.id;screen('game');await reconnect();$('world').focus();
}
async function reconnect() {
  if(!tokens||!model)return;
  const epoch=++connectionEpoch;clearTimeout(joinTimer);clearTimeout(reconnectTimer);clearInputs();
  const old=socket;socket=null;if(old){old.close(1000,'Reconnect');await new Promise(resolve=>{if(old.readyState===WebSocket.CLOSED)return resolve();old.addEventListener('close',resolve,{once:true});setTimeout(resolve,1500);});}
  if(epoch!==connectionEpoch||!tokens)return;
  if(expiresAt-Date.now()<10000)await refresh();if(epoch!==connectionEpoch||!tokens)return;
  model.disconnect();model.selfID=character.id;insideHome=null;transition=false;connection('Connecting…');
  const url=new URL('/api/v1/ws',location.href);url.protocol=location.protocol==='https:'?'wss:':'ws:';
  const ws=new WebSocket(url,['mission.v1',`bearer.${tokens.access_token}`]);socket=ws;
  let joined=false,fatal=false;
  ws.onopen=()=>{if(epoch!==connectionEpoch)return;connection('Joining town…');joinTimer=setTimeout(()=>{if(epoch===connectionEpoch&&!joined)guard(()=>send('join_zone',{zone_id:content.world.zones[0].id}));},650);};
  ws.onmessage=e=>{if(epoch!==connectionEpoch)return;guard(()=>{const m=JSON.parse(e.data);if(m.version!==1)throw new Error('Unsupported server protocol.');if(m.type==='snapshot'||m.type==='mission'){joined=true;clearTimeout(joinTimer);}if(m.type==='error'&&['already_joined','mission_active'].includes(m.error.code)){fatal=true;connection('Session stopped');}receive(m);});};
  ws.onclose=()=>{if(epoch!==connectionEpoch)return;clearTimeout(joinTimer);clearInputs();model.pending=[];connection('Disconnected');if(tokens&&!fatal)reconnectTimer=setTimeout(()=>guard(reconnect),2000);else if(fatal)notice('This character may already be active in another tab, or the session was rejected. Use a separate account or log in again.');};
  ws.onerror=()=>{if(epoch===connectionEpoch)connection('Connection failed');};
}
function endSession() {
  wardrobePreview?.dispose();wardrobePreview=null;shooter?.dispose();shooter=null;renderer?.dispose();
  sessionEpoch++;connectionEpoch++;tokens=null;expiresAt=0;clearTimeout(refreshTimer);clearTimeout(reconnectTimer);clearTimeout(joinTimer);socket?.close(1000,'Logout');socket=null;clearInputs();model=null;renderer=null;character=null;home=null;insideHome=null;social=null;wardrobe=null;homes.clear();graphs.clear();board=null;panelKind='';matchHUD.reset();$('panel').hidden=true;$('mission-hud').hidden=true;$('result').hidden=true;$('chat-history').replaceChildren();$('copy-social').dataset.id='';screen('accounts');connection('Offline');
}
$('logout').onclick=()=>guard(async()=>{if(refreshing)await refreshing;const token=tokens?.refresh_token;endSession();if(token)await request('/api/v1/auth/logout',{refresh_token:token});});
$('reconnect').onclick=()=>guard(reconnect);
$('scoreboard-button').onclick=()=>matchHUD.toggle();

function receive(m) {
  if(m.time)model.observeTime(m.time);
  switch(m.type){
    case 'snapshot':transition=false;model.snapshot(m,insideHome);matchHUD.receive(m.match||null);connection('Online');$('mission-hud').hidden=true;$('result').hidden=true;socialCommand('list');send('list_inventory');break;
    case 'match':matchHUD.receive(m.match);break;
    case 'killfeed':matchHUD.kill(m.killfeed);break;
    case 'delta':model.delta(m);if(lastError&&performance.now()-lastError.at<1000&&deathInputError(lastError,model.entities.get(model.selfID)?.health))$('notice').hidden=true;break;
    case 'house':{
      if(m.action==='home')home=m.house;
      if(m.action==='invited'){homes.set(m.house.home_id,m.house);notice('Home invitation received. Open Home to visit.');}
      if(m.action==='entered'){insideHome=m.house;homes.delete(m.house.home_id);clearInputs();closePanel();}
      if(['exited','kicked','owner_left'].includes(m.action)){insideHome=null;clearInputs();closePanel();}
      if(panelKind==='home')homePanel();break;
    }
    case 'combat':shooter?.receive(m.combat);gunsmithUI?.combat(m.combat);break;
    case 'shot':shooter?.receiveShot(m.shot);break;
    case 'gunsmith':gunsmithPresets=m.gunsmith.presets;gunsmithUI?.receive(m);break;
    case 'wardrobe':wardrobe=m.wardrobe;renderer.itemMetadata=wardrobe.items;renderer.selfAppearance=Object.fromEntries(wardrobe.items.filter(i=>wardrobe.equipped[i.slot]===i.id).map(i=>[i.slot,i.asset_key]));if(panelKind==='wardrobe')wardrobePanel();break;
    case 'social':if(m.action!=='chat'){social=m.social;$('copy-social').dataset.id=social.self_id;if(panelKind==='social')socialPanel();}break;
    case 'chat':{const line=node('div',`[${m.chat.channel}] ${m.chat.name}: ${m.chat.text}`,'chat-line');$('chat-history').append(line);while($('chat-history').childElementCount>200)$('chat-history').firstChild.remove();$('chat-history').scrollTop=$('chat-history').scrollHeight;break;}
    case 'mission':{
      transition=false;
      matchHUD.receive(null);
      const state=m.mission;
      if(state.lifecycle==='cleanup'){model.disconnect();model.selfID=character.id;insideHome=null;$('mission-hud').hidden=true;$('result').hidden=true;clearInputs();readyRun='';lastMissionRun='';resultSeen='';send('join_zone',{zone_id:content.world.zones[0].id});guard(loadBoard);break;}
      if(state.run_id!==lastMissionRun){lastMissionRun=state.run_id;readyRun='';clearInputs();closePanel();$('result').hidden=true;}
      model.missionState(state,graphs.get(state.mission_id));
      if(state.combat){shooter?.receive(state.combat);for(const event of state.shots||[])shooter?.receiveShot(event);}
      const self=model.entities.get(model.selfID);if(self){self.name=character.name;if(self.appearance===undefined){const saved=Object.keys(renderer.selfAppearance||{}).length?renderer.selfAppearance:undefined;if(saved)self.appearance=saved;}}
      missionAt=performance.now();connection('Online · mission');missionHUD();
      if(['success','fail'].includes(state.lifecycle)&&resultSeen!==state.run_id){resultSeen=state.run_id;terminalAt=performance.now();if(lastError&&terminalAt-lastError.at<500&&['mission_state','objective_unavailable','mission_not_found'].includes(lastError.code))$('notice').hidden=true;clearInputs();closePanel();$('result-title').textContent=state.lifecycle==='success'?'Mission complete':'Mission ended';$('result-details').textContent=state.rewards?`${state.rewards.xp} XP · ${state.rewards.coins} coins · ${(state.rewards.item_drops || []).join(', ') || 'No item drops'}`:`Reason: ${state.failure || 'Mission failed'}`;$('result').hidden=false;send('list_inventory');}
      break;
    }
    case 'error':gunsmithUI?.error(m.error?.message||'Request rejected');transition=false;lastError={code:m.error.code,message:m.error.message,at:performance.now()};if(deathInputError(m.error,model.entities.get(model.selfID)?.health))break;if(['success','fail'].includes(model.mission?.lifecycle)&&lastError.at-terminalAt<500&&['mission_state','objective_unavailable','mission_not_found'].includes(m.error.code))break;notice(`${m.error.message} (${m.error.code})`);if(panelKind==='missions')guard(loadBoard);break;
    case 'left':model.disconnect();send('join_zone',{zone_id:content.world.zones[0].id});break;
  }
}
async function loadBoard() {
  if(boardBusy||!tokens)return;boardBusy=true;const epoch=sessionEpoch;
  try{const response=await api('/api/v1/missions');if(epoch!==sessionEpoch)return;board=response;for(const d of board.missions)graphs.set(d.id,d);if(model&&!model.time)model.observeTime(board.time);if(panelKind==='missions')missionPanel(false);}finally{boardBusy=false;}
}
function missionPanel(fetch=true) {
  const drafts=panelKind==='missions'?[...$('panel-body').querySelectorAll('input')].map((input,index)=>({key:input.placeholder || input.type+index,value:input.value,focused:document.activeElement===input})):[];
  const body=openPanel('missions','Mission board');
  body.append(node('p',`Available for your level and the server's ${board?.time.phase || 'current'} phase.`,'muted'),button('Refresh board',loadBoard));
  if(model.mission){body.append(node('p','Finish or leave your current mission before starting another.','muted'));return;}
  for(const invite of board?.invitations || []){const n=item('Partner invitation',`From character ${invite.inviter_id}`);n.append(button('Accept mission',()=>send('mission_accept',{target_id:invite.inviter_id}),'primary'));body.append(n);}
  for(const d of board?.missions || []){
    const n=item(d.title,`${d.type} · ${d.min_players}–${d.max_players} players · ${d.rewards.xp} XP / ${d.rewards.coins} coins`);
    if(d.type==='solo')n.append(button('Start solo mission',()=>send('mission_start',{mission_id:d.id}),'primary'));
    if(d.type==='partner'){
      n.append(button('Find partner / NPC',()=>send('mission_queue',{mission_id:d.id}),'primary'));
      const target=textInput('Partner character ID');n.append(field('Invite a partner',target),button('Invite to mission',()=>send('mission_invite',{mission_id:d.id,target_id:validID(target.value)})),node('p','Press Ready in the lobby. If you queue alone, an NPC joins after 30 seconds.','muted'));
    }
    if(d.type==='group'){
      const count=node('input');count.type='number';count.min=d.min_players;count.max=d.max_players;count.value=d.min_players;
      n.append(field('Operation roster size',count),button('Create operation',()=>{const player_count=Number(count.value);if(!Number.isInteger(player_count)||player_count<d.min_players||player_count>d.max_players)throw new Error('Choose an allowed roster size.');send('mission_group_create',{mission_id:d.id,player_count});},'primary'));
    }
    body.append(n);
  }
  if(board&&!board.missions.length)body.append(node('p','No missions are available right now.','muted'));
  const run=textInput('Shared group run ID');body.append(field('Join an existing operation',run),button('Join operation',()=>{const run_id=run.value.trim();if(!run_id||run_id.length>64)throw new Error('Paste the group run ID.');send('mission_group_join',{run_id});}));
  [...body.querySelectorAll('input')].forEach((input,index)=>{const saved=drafts.find(d=>d.key===(input.placeholder || input.type+index));if(saved){input.value=saved.value;if(saved.focused)input.focus();}});
  if(fetch)guard(loadBoard);
}
function missionHUD() {
  const m=model.mission;if(!m)return;$('mission-hud').hidden=false;$('mission-title').textContent=graphs.get(m.mission_id)?.title || m.mission_id;
  $('mission-status').textContent=`${m.lifecycle} · ${m.role}${m.group?' · '+m.group.stage:''}`;
  $('mission-objectives').replaceChildren();for(const o of m.objectives){const n=node('div',`${o.state==='complete'?'✓':o.state==='locked'?'○':'◆'} ${o.title || o.id}${o.required?' · '+(o.contributors || 0)+'/'+o.required:''}`,`objective ${o.state}`);n.dataset.step=o.id;$('mission-objectives').append(n);}
  $('mission-dialogue')?.replaceChildren();for(const line of (m.dialogue||[]).slice(-4)){const d=node('div',line,'dialogue-line');d.style.cssText='color:#ffe9b0;font-style:italic;margin-top:2px;';$('mission-dialogue').append(d);}
  $('mission-team').replaceChildren();
  if(m.group){$('mission-team').append(node('p',`Squad operation · ${m.group.player_count} players · hold ${Math.ceil(m.group.hold_progress_ms || 0)}/${m.group.hold_required_ms}ms`));const run=node('p',`Run ID: ${m.run_id}`,'id');$('mission-team').append(run,button('Copy group run ID',()=>copy(m.run_id)));}
  for(const p of m.participants || [])$('mission-team').append(node('p',`${p.npc?'NPC':p.character_id===character.id?'You':p.role} · ${p.role}${p.squad?' · squad '+p.squad:''} · ${p.downed?'DOWNED':p.ready?'ready':'waiting'}${p.connected?'':' · disconnected'}`));
  $('ready').hidden=m.lifecycle!=='lobby';$('ready').disabled=readyRun===m.run_id;$('interact').hidden=m.lifecycle!=='running';$('revive').hidden=m.lifecycle!=='running'||!m.participants?.some(p=>p.downed);$('ping').hidden=!m.participants?.length;
}
function missionInteract() {
  const m=model.mission;if(!m||m.lifecycle!=='running')throw new Error('Wait for the mission to start.');
  const eligible=m.objectives.filter(o=>o.kind==='interact'&&o.state==='available'&&(!o.roles?.length||o.roles.includes(m.role))&&inCircle(m.position,{position:o.position,radius:o.radius}));
  // In-world pickups (weapons/objects) are collected with the same interact
  // intent when the player is standing inside their radius and uncollected.
  const pickup=(m.pickups||[]).find(g=>!g.collected&&inCircle(m.position,{position:g.position,radius:g.radius}));
  if(pickup){send('mission_interact',{step_id:pickup.id});return;}
  if(!eligible.length)throw new Error('Walk into an available checkpoint for your role, then press E.');send('mission_interact',{step_id:eligible[0].id});
}
$('ready').onclick=()=>guard(()=>{send('mission_ready');readyRun=model.mission.run_id;$('ready').disabled=true;});
$('interact').onclick=()=>guard(missionInteract);$('revive').onclick=()=>guard(()=>send('mission_revive'));$('ping').onclick=()=>guard(()=>send('mission_ping'));$('leave-mission').onclick=()=>guard(()=>send('mission_leave'));$('return-town').onclick=()=>guard(()=>send('mission_leave'));

function wardrobeAllowed() {if(!model||model.mission)return false;const p=model.entities.get(model.selfID)?.position || model.position;return insideHome?inCircle(p,insideHome.layout.mirror):(model.zone.clothing_stores || []).some(s=>inCircle(p,s));}
function wardrobePanel() {
  if(!wardrobeAllowed())throw new Error('Walk to your home mirror or the clothing store to change outfits.');
  const body=openPanel('wardrobe','Your wardrobe');body.append(node('p','Your confirmed outfit is visible to nearby players.','muted'));
  if(!wardrobe){send('list_inventory');return;}
  const preview=node('canvas');preview.id='wardrobe-preview';preview.setAttribute('aria-label','Live rotating preview of your confirmed outfit');body.append(preview);wardrobePreview=new CharacterPreview(preview,renderer.characters,renderer.selfAppearance||{},wardrobe.items);
  for(const i of wardrobe.items){const n=item(i.name,`${i.slot} · ${i.rarity}`),swatch=node('span',undefined,'swatch');swatch.style.background=colorFor(i.asset_key);n.firstChild.prepend(swatch);const equipped=wardrobe.equipped[i.slot]===i.id;n.append(button(equipped?'Unequip':'Equip',()=>send(equipped?'unequip':'equip',equipped?{slot:i.slot}:{item_id:i.id}),equipped?'':'primary'));body.append(n);}
  if((content?.outfits||[]).length){body.append(node('h3','Outfit sets'));for(const o of content.outfits){const missing=Object.values(o.outfit||{}).filter(id=>!wardrobe.items.some(i=>i.id===id));const can=!missing.length;const n=item(o.name,can?'Complete look':'Missing: '+missing.join(', '));n.append(button(can?'Wear this set':'Locked',can?()=>send('apply_outfit_set',{outfit_id:o.id}):()=>{throw new Error('Earn the missing items to wear this set.');},can?'primary':''));body.append(n);}}
  body.append(node('h3','Outfit presets'));
  const preset=node('select');preset.setAttribute('aria-label','Preset slot');for(let i=1;i<=5;i++){const n=node('option',`Slot ${i}${wardrobe.presets.find(p=>p.preset_id===i)?' · '+wardrobe.presets.find(p=>p.preset_id===i).name:''}`);n.value=i;preset.append(n);}
  const name=textInput('Preset name',32);body.append(field('Preset slot',preset),field('Name for saving',name),group(button('Save current outfit',()=>{const value=name.value.trim();if(!value)throw new Error('Name your preset.');send('save_preset',{preset_id:Number(preset.value),name:value});}),button('Load preset',()=>send('load_preset',{preset_id:Number(preset.value)}))));
}
function homeAction() {
  if(model.mission)throw new Error('Leave your mission before using a home.');
  if(insideHome)send('exit_house');else if(home)send('enter_house',{home_id:home.home_id});else throw new Error('Wait for your home to load.');
}
function homePanel() {
  const body=openPanel('home','Home & visits');body.append(node('p','Walk to the marked door and press H. E opens the wardrobe at the mirror.','muted'));
  if(home){body.append(item(home.layout.name,insideHome?'You are inside a private home.':'Your private apartment in town.'),button(insideHome?'Exit home · H':'Enter my home · H',homeAction,'primary'));}
  for(const h of homes.values()){const n=item('Home invitation',`Home ${h.home_id}`);n.append(button('Visit home',()=>send('enter_house',{home_id:h.home_id})));body.append(n);}
  const target=textInput('Visitor character ID');body.append(field('Invite an online visitor',target),button('Invite to my home',()=>send('invite_house',{target_id:validID(target.value)})));
  if(insideHome?.owner_id===character.id)for(const id of insideHome.visitors || [])body.append(group(node('span',id,'id'),button('Return visitor outside',()=>send('kick_house',{target_id:id}))));
}
function socialPanel() {
  const body=openPanel('social','Friends & party');body.append(node('p','Use social IDs for friends, parties and whispers. Character IDs are for homes and missions.','muted'),button('Refresh friends',()=>socialCommand('list')));
  if(!social){socialCommand('list');return;}
  body.append(node('p',`Your social ID: ${social.self_id}`,'id'));
  const target=textInput('Friend social ID');body.append(field('Add a friend',target),button('Send friend request',()=>socialCommand('friend_request',{target_id:validID(target.value)})));
  for(const f of social.friends || []){const n=item(f.name,`${f.status} · ${f.online?'online':'offline'}`);n.append(node('p',f.player_id,'id'));if(f.status==='incoming')n.append(button('Accept friend',()=>socialCommand('friend_accept',{target_id:f.player_id}),'primary'));if(f.status==='accepted')n.append(button('Invite to party',()=>socialCommand('party_invite',{target_id:f.player_id})));n.append(button(f.status==='accepted'?'Remove friend':'Cancel / decline',()=>socialCommand('friend_remove',{target_id:f.player_id})));body.append(n);}
  if(!social.party)body.append(button('Create party',()=>socialCommand('party_create'),'primary'));
  else{const n=item('Your party',`${social.party.members.length}/4 members`);for(const m of social.party.members)n.append(node('p',`${m.name} · ${m.rank} · ${m.online?'online':'offline'}`));const invite=textInput('Player social ID');n.append(field('Invite a player',invite),button('Send party invite',()=>socialCommand('party_invite',{target_id:validID(invite.value)})),button('Leave party',()=>socialCommand('party_leave')));body.append(n);}
  for(const i of social.party_invites || []){const n=item('Party invitation',`From ${i.inviter}`);n.append(group(button('Accept party',()=>socialCommand('party_accept',{group_id:i.group_id}),'primary'),button('Decline',()=>socialCommand('party_decline',{group_id:i.group_id}))));body.append(n);}
}
async function copy(value) {if(!value)throw new Error('Wait for your ID to load.');try{await navigator.clipboard.writeText(value);notice('ID copied.');}catch{notice(`Copy this ID: ${value}`);}}
$('copy-character').onclick=()=>guard(()=>copy(character?.id));$('copy-social').onclick=()=>guard(()=>copy(social?.self_id));
$('chat-channel').onchange=()=>{$('whisper-target').hidden=$('chat-channel').value!=='whisper';};
$('chat-form').onsubmit=e=>{e.preventDefault();guard(()=>{const text=$('chat-text').value.trim();if(!text||[...text].length>500||/[\p{Cc}]/u.test(text))throw new Error('Use 1–500 characters of plain text.');const channel=$('chat-channel').value;const fields={channel,text};if(channel==='whisper')fields.target_id=validID($('whisper-target').value);socialCommand('chat',fields);$('chat-text').value='';$('world').focus();});};
function helpPanel() {
  const body=openPanel('help','How to play');const list=node('ul',undefined,'help-list');for(const line of ['Phone: drag the left thumbstick to walk, drag the world with another finger to look, and use + / − to zoom. Home uses your door; Use opens nearby doors/outfits or interacts. Use becomes Ready in a mission lobby.','Controller: left stick walks; right stick looks; triggers zoom. A / Cross uses or confirms, B / Circle closes, X / Square uses Home, Y / Triangle opens Missions. D-pad or left stick navigates menus.','Controller: LB / L1 revives, RB / R1 pings, View changes camera, Menu opens help, left-stick click waves, and right-stick click jumps. Press a controller button to connect, then release sticks and buttons to neutral.','Space / phone Jump / controller right-stick click: jump. Release and press again for another jump. Jumping also stands up from a seat.','WASD or arrow keys: move relative to the camera. Drag the world to orbit and scroll to zoom.','B: wave. Your character breathes, blinks, turns and swings its limbs as you move.', 'V: switch between third-person 3D and north-up top-down. Low quality caps rendering at 30 FPS with no shadows. Minimap dots show nearby players and destinations.','H: enter your home at its mint door, or exit near the interior door. E: use a wardrobe mirror or mission briefing table, sit near a chair or sofa, or stand again. Move to stand; mission checkpoints also use E.','M: open the filtered mission board. Start First Delivery, press Ready, walk to each amber checkpoint and press E. The return checkpoint completes automatically.','Night Delivery: invite a character or queue. Both humans press Ready; an NPC fills an empty queue after 30 seconds. Coordinate support/handoff, R revives and P pings.','Operation Blackout: create an 8–20-player lobby and share its run ID. Every player must join and press Ready. Follow your role and squad objectives.','F: friends and parties. Enter: focus chat. Select Zone, Party or Whisper; whisper targets use social IDs.','Esc: close panels. Changing tabs or losing focus stops movement. Return controller sticks to neutral before resuming. Two tabs need separate accounts or separate guest sessions.','Buildings and solid props block movement. Walk along a wall to slide, and walk through sliding doors into furnished shared rooms. Press ~ and enable Colliders to view the blocking geometry. The server decides access, objectives, inventory and rewards.'])list.append(node('li',line));body.append(list,button('Back to world',closePanel,'primary'));
}
$('missions-button').onclick=()=>guard(()=>missionPanel());$('social-button').onclick=()=>guard(()=>{socialPanel();socialCommand('list');});$('home-button').onclick=()=>guard(homePanel);$('wardrobe-button').onclick=()=>guard(wardrobePanel);$('help-button').onclick=helpPanel;$('close-panel').onclick=closePanel;
function toggleView() {renderer.topDown=!renderer.topDown;$('view-button').firstChild.textContent=renderer.topDown?'3D view ':'Top-down ';}
$('view-button').onclick=()=>{if(renderer)toggleView();};
$('quality').onchange=()=>{renderer?.setQuality($('quality').value);if(shooter)shooter.applySettings({...shooter.settings,quality:$('quality').value});};
function useAction(){
  if(model.mission){if(model.mission.lifecycle==='lobby')$('ready').click();else if(model.mission.lifecycle==='running')missionInteract();return;}
  if(model.entities.get(model.selfID)?.pose?.kind==='sit'){stopMovement();send('furniture_stand');return;}
  const targets=nearbyFurniture(model.zone,model.position,renderer.furnishings?.targets);
  const occupied=new Set([...model.entities.values()].map(e=>e.pose?.target_id).filter(Boolean));
  const target=targets.find(t=>t.kind!=='seat'||!occupied.has(t.id))||targets[0];
  if(target?.kind==='seat'){stopMovement();send('furniture_interact',{target_id:target.id});return;}
  if(target?.kind==='missions')missionPanel();
  else if(wardrobeAllowed())wardrobePanel();
  else if(insideHome&&inCircle(model.position,insideHome.layout.exit)||home&&inCircle(model.position,home.layout.door))homeAction();
  else if(content.hub.board&&distance(model.position,content.hub.board)<=2)missionPanel();
  else notice('Walk to a marked door, mirror, store or mission checkpoint.');
}
bindPressAction($('touch-jump'),queueJump);
$('touch-action').onclick=()=>guard(useAction);$('touch-home').onclick=()=>guard(homeAction);$('touch-wave').onclick=()=>renderer?.wave(performance.now());
$('zoom-in').onclick=()=>renderer?.zoom(-2);$('zoom-out').onclick=()=>renderer?.zoom(2);
function menuRoot(){return !$('result').hidden?$('result'):panelKind?$('panel'):!$('accounts').hidden?$('accounts'):!$('characters').hidden?$('characters'):null;}
function focusMenu(step){
  const root=menuRoot();if(!root)return;
  const items=[...root.querySelectorAll('button,input,select,a[href]')].filter(n=>!n.disabled&&n.getClientRects().length);
  if(!items.length)return;const index=items.indexOf(document.activeElement);
  items[index<0?(step<0?items.length-1:0):(index+step+items.length)%items.length].focus();
}
function controllerFrame(now){
  const seconds=Math.min(.05,Math.max(0,(now-controlAt)/1000));controlAt=now;
  const pad=controls.poll(!document.hidden&&document.hasFocus()&&!transition,now);
  $('controller-status').hidden=!pad.connected;$('controller-status').textContent='Controller · A / ✕ Use · R3 Jump';
  const menu=menuRoot(),typing=isTextInput(document.activeElement);
  if(menu&&pad.connected&&!menu.contains(document.activeElement))focusMenu(0);
  if(model&&!menu&&!typing){renderer.orbit(pad.look.x,pad.look.z,seconds);if(!shooter||model.mission||insideHome)renderer.zoom(pad.zoom*seconds*12);}
  for(const action of pad.actions){
    if(action==='back'){if(panelKind)closePanel();else if(typing){document.activeElement.blur();$('world').focus();}continue;}
    if(menu){
      if(action==='next'||action==='previous')focusMenu(action==='next'?1:-1);
      if(action==='confirm'){const active=document.activeElement;if(active?.tagName==='BUTTON'||active?.tagName==='A')active.click();else if(active?.tagName==='INPUT')active.focus();}
      continue;
    }
    if(!model||typing)continue;
    guard(()=>{
      if(action==='jump')queueJump();if(action==='confirm')useAction();if(action==='home')homeAction();if(action==='missions')missionPanel();if(action==='menu')helpPanel();if(action==='view')toggleView();if(action==='wave')renderer.wave(now);
      if(action==='revive'&&model.mission)send('mission_revive');if(action==='ping'&&model.mission)send('mission_ping');
    });
  }
}
const movement=new Set(['w','a','s','d','arrowup','arrowdown','arrowleft','arrowright']);
document.addEventListener('keydown',e=>{
  if(!model)return;const key=e.key.toLowerCase();const typing=isTextInput(document.activeElement);
  if(key==='escape'){closePanel();document.activeElement?.blur();return;}
  if(typing)return;
  const moveKey=movementKey(e);
  if(movement.has(moveKey)){e.preventDefault();if(!panelKind&&$('result').hidden)keys.add(moveKey);return;}
  if(e.code==='Space'||key===' '){if(panelKind||!$('result').hidden)return;e.preventDefault();if(!e.repeat)queueJump();return;}
  if(e.repeat)return;
  if(e.code==='Backquote'||key==='~'||key==='`'){e.preventDefault();fpsPanel.hidden=!fpsPanel.hidden;return;}
  if(key==='tab'){e.preventDefault();matchHUD.toggle();return;}
  if(key==='enter'){e.preventDefault();stopMovement();$('chat-text').focus();return;}
  if(key==='b')renderer.wave(performance.now());
  if(key==='m')guard(()=>missionPanel());if(key==='f')guard(()=>{socialPanel();socialCommand('list');});if(key==='h')guard(homeAction);if(key==='v')toggleView();
  if(key==='e')guard(useAction);if(key==='r'&&model.mission)guard(()=>send('mission_revive'));if(key==='p'&&model.mission)guard(()=>send('mission_ping'));
});
document.addEventListener('keyup',e=>keys.delete(movementKey(e)));
document.addEventListener('focusin',e=>{if(isTextInput(e.target))stopMovement();});
function sendInput(input){if(input){socket.send(JSON.stringify(input));lastInput={...input.move};}}
function stopMovement(){clearInputs();if(model?.canMove()&&socket?.readyState===WebSocket.OPEN)sendInput(model.input({x:0,z:0}));}
window.addEventListener('blur',stopMovement);document.addEventListener('visibilitychange',stopMovement);$('world').addEventListener('pointerdown',()=>{$('world').focus();});
const inputCadence=new InputCadence();
setInterval(()=>{
  if(!model||transition||!socket||socket.readyState!==WebSocket.OPEN||socket.bufferedAmount>16384)return;
  const now=performance.now();shooter?.input(now);
  if(renderer.ready===false)return;
  if(!inputCadence.ready(now))return;
  const {x,z}=keyboardDirection(keys);
  const blocked=document.hidden||!document.hasFocus()||panelKind||!$('result').hidden||isTextInput(document.activeElement);
  const move=blocked?{x:0,z:0}:controls.movement(x,z);
  const input=model.input(renderer.movement(move.x,move.z),!blocked&&jumpQueued,blocked?null:shooter?.movementIntent());
  if(input){input.view={yaw:Math.atan2(Math.sin(renderer.yaw),Math.cos(renderer.yaw)),pitch:-renderer.pitch};jumpQueued=false;if(shooter)shooter.dodgeQueued=null;sendInput(input);}
},16);
setInterval(()=>{
  if(!model||!tokens||socket?.readyState!==WebSocket.OPEN)return;
  if(['INPUT','SELECT'].includes(document.activeElement?.tagName)&&document.activeElement.closest('#panel'))return;
  if(panelKind==='social')guard(()=>socialCommand('list'));
  if(panelKind==='missions')guard(loadBoard);
},5000);
let worldHUDAt=0;
function frame(now) {
  controllerFrame(now);shooter?.update(now);
  if(model&&renderer&&!$('game').hidden){
    renderer.draw(insideHome || home,now);wardrobePreview?.draw(now);
    if(socket?.readyState===WebSocket.OPEN&&!transition){if(!renderer.ready)connection('Preparing graphics…');else if($('connection').textContent==='Preparing graphics…')connection('Online');}
    if(now<worldHUDAt){requestAnimationFrame(frame);return;}worldHUDAt=now+100;
    const room=buildingAt(model.zone,model.position),clock=model.clock();$('clock').textContent=`Day ${clock.day} · ${clock.label}`;$('sun').style.left=`${clock.fraction*100}%`;
    if(!fpsPanel.hidden)fpsText.textContent=`FPS: ${$('world').dataset.fps||'…'}\n${movementDebug(keys,lastInput,renderer.topDown?0:renderer.yaw,model.position,model.serverPosition)}`;
    $('zone-name').textContent=model.mission?'Private mission':insideHome?insideHome.layout.name:room?.title||'Town';$('population').textContent=`${Math.max(0,model.entities.size-(model.entities.has(model.selfID)?1:0))} nearby · you ${model.position.x.toFixed(1)}, ${model.position.z.toFixed(1)}`;
    const m=model.mission;
    const sitting=model.entities.get(model.selfID)?.pose?.kind==='sit',furniture=nearbyFurniture(model.zone,model.position,renderer.furnishings?.targets)[0];
    const traverse=traversalHint();$('touch-jump').textContent=model.movement.ledge?.id?'Climb':traverse?traverse.kind.toUpperCase():'Jump';
    $('touch-action').textContent=m?.lifecycle==='lobby'?'Ready':sitting?'Stand':furniture?.kind==='seat'?'Sit':wardrobeAllowed()?'Outfit':'Use';
    if(m){const remaining=Math.max(0,m.remaining_ms-(['running','briefing','lobby'].includes(m.lifecycle)?now-missionAt:0));$('mission-timer').textContent=`${Math.floor(remaining/60000)}:${String(Math.floor(remaining/1000)%60).padStart(2,'0')} remaining${m.match_remaining_ms?' · partner '+Math.ceil(Math.max(0,m.match_remaining_ms-(now-missionAt))/1000)+'s':''}${m.downed_remaining_ms?' · REVIVE '+Math.ceil(Math.max(0,m.downed_remaining_ms-(now-missionAt))/1000)+'s':''}`;
      const nearest=m.objectives.filter(o=>o.state==='available'&&o.position&&(!o.roles?.length||o.roles.includes(m.role))).sort((a,b)=>distance(model.position,a.position)-distance(model.position,b.position))[0];$('context').textContent=nearest?`${nearest.title || nearest.id} · ${distance(model.position,nearest.position).toFixed(1)}m${nearest.kind==='interact'?' · E to interact':''}`:'Follow the mission HUD · wait for your team';
    }else $('context').textContent=sitting?'E · Stand up · Move to stand':furniture?.kind==='seat'?'E · Sit down':furniture?.kind==='missions'?'E · Open mission briefing':wardrobeAllowed()?'E · Open wardrobe mirror/store':insideHome?'H · Exit at the mint door':home&&inCircle(model.position,home.layout.door)?'H · Enter your private home · M · Missions':'WASD / arrows · Space jump · H home · M missions';
    if(traverse)$('context').textContent=traverse.kind.toUpperCase()+' - PRESS SPACE';
    if(panelKind==='wardrobe'&&!wardrobeAllowed()){closePanel();notice('Return to the mirror or clothing store to change outfits.');}
    if(now-pollAt>1000){pollAt=now;$('wardrobe-button').disabled=!wardrobeAllowed();}
  }
  requestAnimationFrame(frame);
}
requestAnimationFrame(frame);

function settingsPanel(){
  if(document.pointerLockElement)document.exitPointerLock();
  const body=openPanel('settings','Operator settings');
  const copy=node('p','C changes camera · double-click the world to capture the mouse · Esc releases it. Settings save on this device.','muted');body.append(copy);
  const inputs={};
  for(const [key,title,min,max,step] of [['sensitivity','Look sensitivity',.2,3,.1],['fov','Field of view',55,100,1],['touchSize','Touch button size',.7,1.4,.05],['touchLeft','Left controls inset (%)',0,20,1],['touchRight','Right controls inset (%)',0,20,1]]){
    const input=node('input');input.type='range';input.min=min;input.max=max;input.step=step;input.value=shooter.settings[key];inputs[key]=input;body.append(field(title,input));
  }
  for(const [key,title,values] of [['perspective','Camera',['third','first']],['quality','Graphics',['low','medium','high','ultra']],['frameLimit','Frame limit',['30','60','120']],['goldenHour','Golden hour',['auto','always','off']]]){const input=node('select');for(const value of values){const option=node('option',value);option.value=value;input.append(option);}input.value=String(shooter.settings[key]??(key==='goldenHour'?'auto':undefined));inputs[key]=input;body.append(field(title,input));}
  const overrideCheck=node('input');overrideCheck.type='checkbox';overrideCheck.checked=shooter.settings.overrideTime===true;body.append(field('Override time of day (client-only review)',overrideCheck));
  const timeInput=node('input');timeInput.type='range';timeInput.min=0;timeInput.max=1;timeInput.step=.01;timeInput.value=Number.isFinite(shooter.settings.timeOverride)?shooter.settings.timeOverride:.5;body.append(field('Time of day (0 night → 1 day)',timeInput));inputs.timeOverride=timeInput;
  const invert=node('input');invert.type='checkbox';invert.checked=shooter.settings.invert;body.append(field('Invert vertical look',invert));
  const applyVisuals=(values)=>{const sky=renderer?.skyCycle;if(sky){sky.goldenHour=values.goldenHour||'auto';if(values.overrideTime)sky.timeOverride=Math.max(0,Math.min(1,Number(values.timeOverride)||0));else sky.timeOverride=null;}};
  body.append(button('Save settings',()=>{const values=Object.fromEntries(Object.entries(inputs).map(([k,v])=>[k,v.value]));values.invert=invert.checked;values.overrideTime=overrideCheck.checked;applyVisuals(values);shooter.applySettings(values);closePanel();$('world').focus();},'primary'));
}


function gunsmithPanel(){if(!model||model.mission||model.zoneID.startsWith('house:')){notice('Practice gunsmith is available in town.');return;}const body=openPanel('gunsmith','Gunsmith / weapon inspection');gunsmithUI=mountGunsmith(body,{training:content.world.zones[0].training,profiles:content.hub.weapon_profiles,assets:content.hub.weapon_models,state:shooter?.state,presets:gunsmithPresets,send:request=>send('gunsmith',{gunsmith:request})});send('gunsmith',{gunsmith:{action:'list'}});}
$('gunsmith-button').onclick=gunsmithPanel;
