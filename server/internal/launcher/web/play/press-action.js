// Touch actions fire on press so they also work beside a captured thumbstick.
// Keep keyboard/assistive clicks and mouse activation, without a second touch action.
export function bindPressAction(button, action) {
  const direct = event => event.pointerType === 'touch' || event.pointerType === 'pen';
  button.addEventListener('pointerdown', event => {
    if (event.button !== 0 || !direct(event)) return;
    event.preventDefault();
    action();
  });
  button.addEventListener('click', event => {
    if (event.detail === 0 || !direct(event)) action();
  });
}
