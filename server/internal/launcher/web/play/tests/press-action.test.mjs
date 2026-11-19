import test from 'node:test';
import assert from 'node:assert/strict';
import {bindPressAction} from '../press-action.js';

function button() {
  const handlers = {};
  let presses = 0, prevented = 0;
  bindPressAction({addEventListener: (name, handler) => handlers[name] = handler}, () => presses++);
  return {handlers, count: () => presses, prevented: () => prevented,
    event: (pointerType, detail = 1, button = 0) => ({pointerType, detail, button, preventDefault() {prevented++;}})};
}

test('touch and pen activate immediately even when multitouch suppresses click', () => {
  for (const type of ['touch', 'pen']) {
    const b = button();
    b.handlers.pointerdown(b.event(type));
    assert.equal(b.count(), 1);
    assert.equal(b.prevented(), 1);
    b.handlers.click(b.event(type));
    assert.equal(b.count(), 1, 'compatibility click must not repeat the jump');
  }
});

test('mouse clicks and keyboard or assistive activation fire once', () => {
  const b = button();
  b.handlers.pointerdown(b.event('mouse'));
  assert.equal(b.count(), 0);
  b.handlers.click(b.event('mouse'));
  b.handlers.click(b.event('', 0));
  assert.equal(b.count(), 2);
  b.handlers.pointerdown(b.event('pen', 1, 2));
  assert.equal(b.count(), 2, 'secondary pointer button does not jump');
});
