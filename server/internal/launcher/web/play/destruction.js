// Public, server-authored destruction changes traversal availability in both clients.
export function applyDestruction(zone, states, known=new Map()) {
 for(const state of states||[]) {
  known.set(state.id,state);
  if(!state.broken)continue;
  for(const building of zone.buildings||[])for(const [index,opening] of building.windows.entries())
   if(state.id===`${building.id}:window:${index}`)opening.open=true;
 }
 return known;
}
