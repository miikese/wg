// MatchHUD renders the server-owned team match: score bar, kill feed, scoreboard.
// Pure state lives here; DOM application uses a tiny injectable document for tests.
export class MatchHUD {
  constructor(elements, {doc = document, now = Date.now, minPlayers = 0} = {}) {
    this.el = elements;
    this.doc = doc;
    this.now = now;
    this.minPlayers = minPlayers;
    this.state = null;
    this.lastSeq = 0;
    this.boardOpen = false;
    this.expiry = [];
    this.render();
  }

  configure({minPlayers}) {
    if (Number.isFinite(minPlayers) && minPlayers > 0) this.minPlayers = minPlayers;
    this.render();
  }

  receive(state) {
    this.state = state && state.phase ? state : null;
    if (!this.state) this.clearFeed();
    this.render();
    return this.state;
  }

  clearFeed() {
    for (const timer of this.expiry) clearTimeout(timer);
    this.expiry = [];
    this.el.feed.replaceChildren();
  }

  kill(entry) {
    if (!entry || !Number.isFinite(entry.seq) || entry.seq <= this.lastSeq) return null;
    this.lastSeq = entry.seq;
    if (this.state && entry.scores) {
      this.state = {...this.state, scores: {...entry.scores}};
      this.render();
    }
    const line = this.doc.createElement('li');
    const killer = entry.killer_name || '';
    const victim = entry.victim_name || entry.victim || '';
    line.textContent = entry.headshot ? `${killer} ▸ ${victim} · HEADSHOT` : `${killer} ▸ ${victim}`;
    line.className = `kill-line team-${entry.team || 'none'}${entry.headshot ? ' headshot' : ''}`;
    line.dataset.seq = String(entry.seq);
    const feed = this.el.feed;
    feed.appendChild(line);
    while (feed.childElementCount > 6) feed.removeChild(feed.firstChild);
    const timer = setTimeout(() => {
      if (line.parentNode) line.parentNode.removeChild(line);
    }, 6000);
    this.expiry.push(timer);
    return line;
  }

  toggle(force) {
    this.boardOpen = force === undefined ? !this.boardOpen : !!force;
    this.render();
    return this.boardOpen;
  }

  reset() {
    this.state = null;
    this.lastSeq = 0;
    this.boardOpen = false;
    this.clearFeed();
    this.render();
  }

  timerText(state) {
    if (state.phase === 'countdown') return `${Math.max(0, Math.ceil((state.countdown_ms || 0) / 1000))}`;
    if (state.phase === 'live') {
      const total = Math.max(0, Math.ceil((state.time_remaining_ms || 0) / 1000));
      return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
    }
    if (state.phase === 'complete') {
      if (state.winner === 'draw') return 'DRAW';
      return `${String(state.winner || '').toUpperCase()} WINS`;
    }
    return '—';
  }

  phaseText(state) {
    if (state.phase === 'waiting') {
      const deployed = (state.players || []).filter((p) => p.deployed).length;
      return this.minPlayers > 0 ? `WAITING · ${deployed}/${this.minPlayers} DEPLOYED` : 'WAITING FOR PLAYERS';
    }
    if (state.phase === 'countdown') return 'MATCH STARTS';
    if (state.phase === 'live') return `FIRST TO ${state.score_limit}`;
    if (state.phase === 'complete') return 'MATCH OVER';
    return '';
  }

  boardRows(state) {
    const rows = [];
    for (const team of ['alpha', 'bravo']) {
      const members = (state.players || []).filter((p) => p.team === team);
      if (!members.length) continue;
      rows.push({header: `${team.toUpperCase()} · ${state.scores?.[team] ?? 0}`, team});
      for (const p of members) {
        rows.push({text: `${p.deployed ? '' : '(out) '}${p.name || p.id}  ${p.kills}/${p.deaths}`, team, player: true});
      }
    }
    return rows;
  }

  render() {
    const {bar, alpha, bravo, timer, phase, board, boardTitle, boardRows} = this.el;
    const state = this.state;
    bar.hidden = !state;
    if (state) {
      alpha.textContent = String(state.scores?.alpha ?? 0);
      bravo.textContent = String(state.scores?.bravo ?? 0);
      timer.textContent = this.timerText(state);
      phase.textContent = this.phaseText(state);
    }
    board.hidden = !(state && this.boardOpen);
    if (state && this.boardOpen) {
      boardTitle.textContent = `TEAM DEATHMATCH · FIRST TO ${state.score_limit}`;
      const nodes = [];
      for (const row of this.boardRows(state)) {
        const node = this.doc.createElement('div');
        node.className = row.header ? `score-row score-header team-${row.team}` : `score-row team-${row.team}`;
        node.textContent = row.header || row.text;
        nodes.push(node);
      }
      boardRows.replaceChildren(...nodes);
    }
  }
}
