import test from 'node:test';
import assert from 'node:assert/strict';
import {MatchHUD} from '../match.js';

function fakeElement(tag = 'div') {
  return {
    tag,
    textContent: '',
    className: '',
    dataset: {},
    hidden: false,
    children: [],
    parentNode: null,
    appendChild(node) { node.parentNode = this; this.children.push(node); },
    removeChild(node) { this.children = this.children.filter((c) => c !== node); node.parentNode = null; },
    replaceChildren(...nodes) { this.children = nodes; for (const n of nodes) n.parentNode = this; },
    get childElementCount() { return this.children.length; },
    get firstChild() { return this.children[0] || null; },
  };
}

function harness(minPlayers = 2) {
  const elements = {
    bar: fakeElement(), alpha: fakeElement(), bravo: fakeElement(),
    timer: fakeElement(), phase: fakeElement(), feed: fakeElement('ol'),
    board: fakeElement(), boardTitle: fakeElement(), boardRows: fakeElement(),
  };
  const hud = new MatchHUD(elements, {doc: {createElement: (tag) => fakeElement(tag)}, minPlayers});
  return {hud, elements};
}

const state = (overrides = {}) => ({
  mode: 'tdm',
  phase: 'live',
  score_limit: 30,
  scores: {alpha: 12, bravo: 9},
  time_remaining_ms: 125000,
  players: [
    {id: 'a1', name: 'AlphaOne', team: 'alpha', kills: 8, deaths: 3, deployed: true},
    {id: 'b1', name: 'BravoOne', team: 'bravo', kills: 9, deaths: 4, deployed: true},
    {id: 'a2', name: 'AlphaTwo', team: 'alpha', kills: 4, deaths: 5, deployed: false},
  ],
  ...overrides,
});

test('match bar renders server scores, timer and phase for every lifecycle stage', () => {
  const {hud, elements} = harness(2);
  assert.equal(elements.bar.hidden, true);
  hud.receive(state({phase: 'waiting', scores: {alpha: 0, bravo: 0}, time_remaining_ms: 0, players: [{id: 'a1', name: 'A', team: 'alpha', kills: 0, deaths: 0, deployed: true}]}));
  assert.equal(elements.bar.hidden, false);
  assert.equal(elements.alpha.textContent, '0');
  assert.equal(elements.bravo.textContent, '0');
  assert.equal(elements.timer.textContent, '—');
  assert.equal(elements.phase.textContent, 'WAITING · 1/2 DEPLOYED');
  hud.receive(state({phase: 'countdown', scores: {alpha: 0, bravo: 0}, countdown_ms: 4600, time_remaining_ms: 0}));
  assert.equal(elements.timer.textContent, '5');
  assert.equal(elements.phase.textContent, 'MATCH STARTS');
  hud.receive(state());
  assert.equal(elements.alpha.textContent, '12');
  assert.equal(elements.bravo.textContent, '9');
  assert.equal(elements.timer.textContent, '2:05');
  assert.equal(elements.phase.textContent, 'FIRST TO 30');
  hud.receive(state({phase: 'complete', winner: 'alpha', time_remaining_ms: 0}));
  assert.equal(elements.timer.textContent, 'ALPHA WINS');
  hud.receive(state({phase: 'complete', winner: 'draw', time_remaining_ms: 0}));
  assert.equal(elements.timer.textContent, 'DRAW');
  hud.receive(null);
  assert.equal(elements.bar.hidden, true);
  assert.equal(elements.board.hidden, true);
});

test('kill feed deduplicates by sequence, caps entries and mirrors accepted scores', () => {
  const {hud, elements} = harness();
  hud.receive(state());
  const first = hud.kill({seq: 4, killer: 'a1', killer_name: 'AlphaOne', victim: 'b1', victim_name: 'BravoOne', team: 'alpha', weapon: 'ar4', headshot: true, scores: {alpha: 13, bravo: 9}});
  assert.ok(first);
  assert.equal(first.textContent, 'AlphaOne ▸ BravoOne · HEADSHOT');
  assert.ok(first.className.includes('team-alpha') && first.className.includes('headshot'));
  assert.equal(hud.kill({seq: 4, killer: 'a1', victim: 'b1', victim_name: 'BravoOne', scores: {alpha: 13, bravo: 9}}), null);
  assert.equal(elements.feed.childElementCount, 1);
  assert.equal(elements.alpha.textContent, '13');
  for (let seq = 5; seq <= 12; seq++) hud.kill({seq, killer: 'x', killer_name: `K${seq}`, victim: 'y', victim_name: `V${seq}`, team: 'bravo', scores: {alpha: 13, bravo: 9}});
  assert.equal(elements.feed.childElementCount, 6);
  assert.equal(elements.feed.firstChild.textContent, 'K7 ▸ V7');
});

test('scoreboard toggles with Tab action and groups rows by team', () => {
  const {hud, elements} = harness();
  hud.receive(state());
  assert.equal(elements.board.hidden, true);
  hud.toggle();
  assert.equal(elements.board.hidden, false);
  assert.equal(elements.boardTitle.textContent, 'TEAM DEATHMATCH · FIRST TO 30');
  const rows = elements.boardRows.children;
  assert.equal(rows.length, 5);
  assert.equal(rows[0].textContent, 'ALPHA · 12');
  assert.ok(rows[0].className.includes('score-header') && rows[0].className.includes('team-alpha'));
  assert.equal(rows[1].textContent, 'AlphaOne  8/3');
  assert.equal(rows[2].textContent, '(out) AlphaTwo  4/5');
  assert.equal(rows[3].textContent, 'BRAVO · 9');
  assert.equal(rows[4].textContent, 'BravoOne  9/4');
  hud.toggle(false);
  assert.equal(elements.board.hidden, true);
  hud.reset();
  hud.toggle();
  assert.equal(elements.board.hidden, true, 'no state means no scoreboard');
});

test('mission join and session reset clear the match HUD', () => {
  const {hud, elements} = harness();
  hud.receive(state());
  hud.kill({seq: 1, killer: 'a1', killer_name: 'A', victim: 'b1', victim_name: 'B', team: 'alpha', scores: {alpha: 1, bravo: 0}});
  hud.receive(null);
  assert.equal(elements.bar.hidden, true);
  hud.reset();
  assert.equal(hud.lastSeq, 0);
  assert.equal(elements.feed.childElementCount, 0);
});
