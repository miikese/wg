import {direction} from './model.js';

export function stick(x = 0, z = 0, deadzone = .18) {
  if (!Number.isFinite(x) || !Number.isFinite(z)) return {x:0, z:0};
  const length = Math.hypot(x, z);
  if (length <= deadzone) return {x:0, z:0};
  const strength = Math.min(1, (length - deadzone) / (1 - deadzone));
  return {x:x / length * strength, z:z / length * strength};
}

const BUTTONS = {0:'confirm', 1:'back', 2:'home', 3:'missions', 4:'revive', 5:'ping', 8:'view', 9:'menu', 10:'wave', 11:'jump', 12:'previous', 13:'next', 14:'previous', 15:'next'};

export class PadState {
  constructor() {this.id = '';this.reset();}
  reset() {this.armed = false;this.previous = new Set();this.navAt = 0;this.nav = '';}
  sample(pads, active, now) {
    const pad = [...pads].find(p => p?.connected && p.mapping === 'standard');
    const empty = {move:{x:0,z:0}, look:{x:0,z:0}, zoom:0, actions:[], connected:!!pad};
    if (!pad) {this.id = '';this.reset();return empty;}
    const id = `${pad.index}:${pad.id}`;
    if (id !== this.id) {this.id = id;this.reset();}
    const move = stick(pad.axes[0], pad.axes[1]), look = stick(pad.axes[2], pad.axes[3]);
    const held = new Set(pad.buttons.flatMap((b, i) => b.pressed || b.value > .5 ? [i] : []));
    const zoom = (pad.buttons[6]?.value || 0) - (pad.buttons[7]?.value || 0);
    if (!active) {this.reset();return empty;}
    if (!this.armed) {
      if (!held.size && Math.hypot(move.x,move.z,look.x,look.z) === 0 && Math.abs(zoom) < .1) this.armed = true;
      return empty;
    }
    const actions = [...held].filter(i => !this.previous.has(i) && BUTTONS[i]).map(i => BUTTONS[i]);
    const nav = held.has(12) || held.has(14) || move.z < -.6 ? 'previous' : held.has(13) || held.has(15) || move.z > .6 ? 'next' : '';
    if (nav !== this.nav) {this.nav = nav;this.navAt = now + 400;if (nav && !actions.includes(nav)) actions.push(nav);}
    else if (nav && now >= this.navAt) {if (!actions.includes(nav)) actions.push(nav);this.navAt = now + 180;}
    this.previous = held;
    return {move, look, zoom, actions, connected:true};
  }
}

export class BrowserControls {
  constructor(joystick, onRelease) {
    this.joystick = joystick;this.knob = joystick.querySelector('span');this.onRelease = onRelease;
    this.pad = new PadState();this.touch = {x:0,z:0};this.pointer = null;
    joystick.addEventListener('pointerdown', e => {
      if (this.pointer !== null || e.button !== 0) return;
      e.preventDefault();this.pointer = e.pointerId;joystick.setPointerCapture(e.pointerId);this.updateTouch(e);
    });
    joystick.addEventListener('pointermove', e => {if (e.pointerId === this.pointer) {e.preventDefault();this.updateTouch(e);}});
    for (const name of ['pointerup','pointercancel','lostpointercapture']) joystick.addEventListener(name, e => {
      if (e.pointerId !== this.pointer) return;
      this.resetTouch();this.onRelease();
    });
  }
  updateTouch(e) {
    const rect = this.joystick.getBoundingClientRect(), radius = rect.width * .32;
    const vector = direction((e.clientX - rect.left - rect.width / 2) / radius, (e.clientY - rect.top - rect.height / 2) / radius);
    this.touch = stick(vector.x, vector.z, .08);
    this.knob.style.transform = `translate(${vector.x * radius}px,${vector.z * radius}px)`;
  }
  resetTouch() {
    const pointer = this.pointer;this.pointer = null;this.touch = {x:0,z:0};this.knob.style.transform = '';
    if (pointer !== null && this.joystick.hasPointerCapture(pointer)) this.joystick.releasePointerCapture(pointer);
  }
  reset() {
    this.resetTouch();
    this.pad.reset();this.gamepad = {x:0,z:0};
  }
  poll(active, now) {
    let pads = [];
    try {pads = globalThis.navigator?.getGamepads?.() || [];} catch {}
    const sample = this.pad.sample(pads, active, now);this.gamepad = sample.move;return sample;
  }
  movement(x, z) {const value=direction(x + this.touch.x + (this.gamepad?.x || 0), z + this.touch.z + (this.gamepad?.z || 0));const scale=this.speedProvider?.()??this.speedScale??1;return {x:value.x*scale,z:value.z*scale};}
}

// Each action owns its pointers: releasing aim never releases fire or movement.
export class HeldActions {
  constructor() {this.sources = new Map();this.events = new AbortController();}
  set(action, source, down) {
    if (!this.sources.has(action)) this.sources.set(action, new Set());
    const sources = this.sources.get(action);
    if (down) sources.add(source); else sources.delete(source);
  }
  held(action) {return !!this.sources.get(action)?.size;}
  toggle(action, source = 'toggle') {this.set(action,source,!this.sources.get(action)?.has(source));}
  reset() {this.sources.clear();}
  bind(element, action, {toggle = false} = {}) {
    const options = {signal:this.events.signal};
    element.addEventListener('pointerdown', event => {
      if (event.button !== 0) return;
      event.preventDefault();
      if(toggle){this.toggle(action,'touch-toggle');element.setAttribute('aria-pressed',String(this.held(action)));}
      else this.set(action,event.pointerId,true);
      element.setPointerCapture(event.pointerId);
    }, options);
    for (const type of ['pointerup','pointercancel','lostpointercapture']) element.addEventListener(type,event => {
      if(!toggle)this.set(action,event.pointerId,false);
    }, options);
    element.addEventListener('contextmenu',event=>event.preventDefault(),options);
  }
  dispose() {this.reset();this.events.abort();}
}
