// Guest UX uses the normal authenticated API; credentials live only in this call.
export function guestIdentity(random = globalThis.crypto) {
  const hex = bytes => [...random.getRandomValues(new Uint8Array(bytes))].map(n => n.toString(16).padStart(2, '0')).join('');
  const id = hex(16);
  return {email: `guest-${id}@guest.invalid`, password: hex(32), name: `Guest_${id.slice(0, 16)}`};
}

export async function createGuest(request, current = () => true) {
  const {email, password, name} = guestIdentity();
  let pair;
  const check = () => {if (!current()) throw new Error('Session ended.');};
  try {
    check();
    await request('/api/v1/auth/register', {email, password});
    check();
    pair = await request('/api/v1/auth/login', {email, password});
    check();
    const character = await request('/api/v1/characters', {name}, pair.access_token);
    check();
    return {pair, character};
  } catch (error) {
    // Do not leave an issued refresh family active after a failed/cancelled setup.
    if (pair) try {await request('/api/v1/auth/logout', {refresh_token: pair.refresh_token});} catch {}
    throw error;
  }
}
