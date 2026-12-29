'use strict';
// Music and hit sounds, all synthesised in the browser with WebAudio: no files, nothing for the server to do.
// Both tunes are original. index.html calls GameAudio.scene() and GameAudio.snapshot().
const GameAudio = (() => {
  const on = { music: true, sfx: true };
  for (const k in on) { try { on[k] = localStorage.getItem('audio.' + k) !== '0'; } catch (e) { /* private mode */ } }

  let ac = null, musicBus, sfxBus, noiseBuf, voices = 0;
  const MAX_VOICES = 40; // hit sounds at once: a flurry of punches must not pile up and clip

  function init() {
    if (ac) return;
    const Ctx = window.AudioContext || window.webkitAudioContext;
    if (!Ctx) return;
    ac = new Ctx();
    const comp = ac.createDynamicsCompressor();
    comp.connect(ac.destination);
    musicBus = ac.createGain(); musicBus.gain.value = 0; musicBus.connect(comp);
    sfxBus = ac.createGain(); sfxBus.gain.value = on.sfx ? 0.5 : 0; sfxBus.connect(comp);
    noiseBuf = ac.createBuffer(1, ac.sampleRate, ac.sampleRate);
    const d = noiseBuf.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
    setInterval(schedule, 100);
  }

  function play(src, out, t, dur, vol, bus) {
    const g = ac.createGain();
    g.gain.setValueAtTime(0.0001, t);
    g.gain.exponentialRampToValueAtTime(vol, t + 0.008);
    g.gain.exponentialRampToValueAtTime(0.0001, t + dur);
    out.connect(g); g.connect(bus);
    if (bus === sfxBus) { voices++; src.onended = () => { voices--; }; }
    src.start(t); src.stop(t + dur + 0.02);
  }

  // tone: an oscillator sliding from f0 to f1 over dur seconds.
  function tone(f0, f1, dur, type, vol, t, bus = sfxBus) {
    if (bus === sfxBus && voices >= MAX_VOICES) return;
    const o = ac.createOscillator();
    o.type = type;
    o.frequency.setValueAtTime(f0, t);
    if (f1 !== f0) o.frequency.exponentialRampToValueAtTime(f1, t + dur);
    play(o, o, t, dur, vol, bus);
  }

  // noise: filtered white noise, the filter sliding from f0 to f1.
  function noise(dur, filter, f0, f1, vol, t, bus = sfxBus) {
    if (bus === sfxBus && voices >= MAX_VOICES) return;
    const s = ac.createBufferSource(), f = ac.createBiquadFilter();
    s.buffer = noiseBuf; s.loop = true;
    f.type = filter;
    f.frequency.setValueAtTime(f0, t);
    f.frequency.exponentialRampToValueAtTime(f1, t + dur);
    s.connect(f);
    play(s, f, t, dur, vol, bus);
  }

  // ---- hit sounds: a few families shared by all the skills ----
  // Impacts are stacked: a click for the attack, a body, a sub bass and a short tail. p raises the pitch in a combo.
  const SOUNDS = {
    hit: (t, p) => { noise(0.03, 'highpass', 4000, 6000, 0.6, t); noise(0.11, 'lowpass', 3000, 300, 0.7, t); tone(230 * p, 60, 0.12, 'square', 0.35, t); tone(120 * p, 40, 0.14, 'sine', 0.6, t); },
    punch: (t, p) => { noise(0.03, 'highpass', 3500, 6000, 0.8, t); noise(0.14, 'bandpass', 1600 * p, 250, 1, t); tone(180 * p, 45, 0.18, 'sine', 1, t); tone(360 * p, 90, 0.08, 'square', 0.3, t); noise(0.12, 'lowpass', 700, 100, 0.5, t + 0.05); },
    heavy: (t, p) => { noise(0.04, 'highpass', 3000, 5000, 0.9, t); noise(0.6, 'lowpass', 2400, 70, 1, t); tone(120 * p, 25, 0.7, 'sine', 1, t); tone(260 * p, 35, 0.3, 'sawtooth', 0.45, t); noise(0.4, 'lowpass', 900, 60, 0.6, t + 0.09); tone(70, 30, 0.45, 'triangle', 0.6, t + 0.09); },
    boom: (t, p) => { noise(0.04, 'highpass', 2500, 4000, 0.7, t); noise(0.45, 'lowpass', 1800, 80, 1, t); tone(105 * p, 30, 0.45, 'sine', 0.9, t); tone(200 * p, 50, 0.2, 'square', 0.25, t); noise(0.3, 'bandpass', 500, 120, 0.4, t + 0.08); },
    elec: (t, p) => { for (let i = 0; i < 8; i++) tone((900 + Math.random() * 1800) * p, 200 + Math.random() * 500, 0.05, i % 2 ? 'square' : 'sawtooth', 0.22, t + i * 0.028); noise(0.28, 'highpass', 2500, 6000, 0.5, t); tone(110, 45, 0.25, 'sine', 0.6, t); },
    water: (t) => { noise(0.35, 'bandpass', 500, 2200, 0.6, t); tone(320, 620, 0.12, 'sine', 0.25, t); },
    ice: (t) => { for (const [i, f] of [1760, 2350, 2960].entries()) tone(f, f * 0.98, 0.18, 'triangle', 0.22, t + i * 0.03); noise(0.15, 'highpass', 5000, 7000, 0.3, t); },
    fire: (t) => { noise(0.3, 'lowpass', 600, 2400, 0.6, t); },
    leaf: (t) => { noise(0.14, 'highpass', 2200, 6000, 0.45, t); },
    // a rushing skill: air tearing past, a climbing whine and the ring of a blade
    dash: (t) => { noise(0.32, 'bandpass', 500, 4200, 1, t); tone(160, 620, 0.22, 'sawtooth', 0.3, t); noise(0.14, 'highpass', 5000, 8000, 0.6, t + 0.08); tone(2100, 900, 0.16, 'triangle', 0.3, t + 0.08); },
    // Jigglypuff: the swing of a slap, the smack of one landing, a stomp on someone in the air, a springy hop.
    // Mostly in the middle and high range, so the music and small speakers do not swallow them.
    slap: (t) => { noise(0.12, 'bandpass', 900, 4500, 1, t); tone(500, 950, 0.09, 'triangle', 0.3, t); },
    smack: (t, p) => { noise(0.035, 'highpass', 2500, 5000, 1, t); noise(0.1, 'bandpass', 2000 * p, 700, 1, t); tone(760 * p, 180, 0.09, 'square', 0.45, t); tone(220 * p, 60, 0.13, 'sine', 0.8, t); },
    stomp: (t, p) => { noise(0.03, 'highpass', 3000, 5000, 1, t); tone(620 * p, 90, 0.24, 'sine', 1, t); tone(420 * p, 80, 0.18, 'square', 0.4, t); noise(0.2, 'bandpass', 1400, 200, 1, t); },
    boing: (t) => { tone(240, 760, 0.18, 'square', 0.25, t); tone(480, 1500, 0.14, 'triangle', 0.3, t); },
    swish: (t) => { noise(0.18, 'bandpass', 700, 3200, 0.45, t); },
    magic: (t) => { for (const [i, f] of [523, 659, 784].entries()) tone(f, f * 1.01, 0.16, 'triangle', 0.25, t + i * 0.06); },
    power: (t) => { tone(110, 880, 0.6, 'sawtooth', 0.25, t); tone(165, 1320, 0.6, 'square', 0.12, t); noise(0.6, 'bandpass', 300, 3000, 0.3, t); },
  };

  // Game event type (see Event.T in game.go) -> sound family. An event not listed is silent.
  const EVENTS = {};
  const families = {
    punch: 'xslash cvhit kickhit uphit bite lickhit evhit evkick rollhit mwhit mwkick',
    heavy: 'mega megahit bpfinale glameteor jslam evslam evstar tree gstarboom',
    boom: 'pslam meteor explode bbboom infboom infpop bpboom gslam rslam slam quake',
    elec: 'thunder skybolt paralyze voltburst ult lpbolt volttail',
    water: 'surf surfhit waterhit evsplash geyser evpillar bubblepop mwpop whirlrain whirl',
    ice: 'freeze iceburst storm glacast glaslam',
    fire: 'evflame',
    leaf: 'leaf airhit gvcast gvplant gvrise gvslam',
    dash: 'xstart',
    slap: 'slap ptail', smack: 'slaphit ptailhit', stomp: 'stomp jstomp', boing: 'jumpair bounce pjump',
    swish: 'pspin metfall tail cvpunch lpunch bpunch lick evleap evhop mwtp mwshot mwwave gthrow rollkick',
    magic: 'sing mark doze sleep wake gwell devour gsplit evhug evsand mwrecall mwstorm',
    power: 'gmax gmaxend gult evolve',
  };
  for (const [name, list] of Object.entries(families)) for (const ev of list.split(' ')) EVENTS[ev] = name;

  const last = {};
  let combo = 0, comboAt = 0;

  // ---- an ultimate gathering: a riser with a pulse that quickens, for as long as the gathering lasts ----
  const charges = []; // by slot: { out, left, nodes } while it gathers

  function startCharge(i, dur) {
    if (!ac || !on.sfx || ac.state !== 'running') return;
    const t = ac.currentTime, out = ac.createGain(), nodes = [];
    out.connect(sfxBus);
    const voice = (type, f0, f1, v0, v1, at, len) => {
      const o = ac.createOscillator(), g = ac.createGain();
      o.type = type;
      o.frequency.setValueAtTime(f0, at); o.frequency.exponentialRampToValueAtTime(f1, at + len);
      g.gain.setValueAtTime(0.0001, at);
      g.gain.exponentialRampToValueAtTime(v0, at + 0.02); g.gain.exponentialRampToValueAtTime(v1, at + len);
      o.connect(g); g.connect(out); o.start(at); o.stop(at + len + 0.02);
      nodes.push(o);
    };
    voice('sawtooth', 90, 720, 0.08, 0.32, t, dur); // two detuned saws climbing three octaves
    voice('sawtooth', 91.5, 731, 0.08, 0.32, t, dur);
    voice('sine', 45, 180, 0.4, 0.6, t, dur); // the rumble under it
    for (let at = 0, gap = 0.22; at < dur - 0.04; at += gap, gap = Math.max(0.055, gap * 0.87)) { // the quickening pulse
      const f = 330 * Math.pow(2, 2 * at / dur);
      voice('square', f, f * 1.5, 0.25, 0.01, t + at, Math.min(0.07, gap));
    }
    charges[i] = { out, nodes, left: dur };
  }

  // ---- a Hyper Beam firing: a roar that lasts as long as the sweep ----
  const beams = []; // by slot

  function startBeam(i, dur) {
    if (!ac || !on.sfx || ac.state !== 'running') return;
    const t = ac.currentTime, out = ac.createGain(), nodes = [];
    out.gain.setValueAtTime(0.0001, t);
    out.gain.exponentialRampToValueAtTime(1, t + 0.05);
    out.gain.setValueAtTime(1, t + Math.max(dur - 0.1, 0.06));
    out.gain.exponentialRampToValueAtTime(0.0001, t + dur);
    out.connect(sfxBus);
    const run = (src, through, vol) => {
      const g = ac.createGain();
      g.gain.value = vol;
      through.connect(g); g.connect(out);
      src.start(t); src.stop(t + dur);
      nodes.push(src);
    };
    for (const [type, f, vol] of [['sawtooth', 110, 0.3], ['sawtooth', 113, 0.3], ['square', 440, 0.1], ['sine', 55, 0.6]]) {
      const o = ac.createOscillator();
      o.type = type; o.frequency.setValueAtTime(f, t); o.frequency.linearRampToValueAtTime(f * 1.25, t + dur);
      run(o, o, vol);
    }
    const n = ac.createBufferSource(), band = ac.createBiquadFilter(), lfo = ac.createOscillator(), depth = ac.createGain();
    n.buffer = noiseBuf; n.loop = true;
    band.type = 'bandpass'; band.frequency.value = 1400;
    lfo.frequency.value = 24; depth.gain.value = 800; // the flutter of the beam
    lfo.connect(depth); depth.connect(band.frequency); lfo.start(t); lfo.stop(t + dur); nodes.push(lfo);
    n.connect(band);
    run(n, band, 0.7);
    beams[i] = { out, nodes };
  }

  function endBeam(i) {
    const b = beams[i];
    if (!b) return;
    beams[i] = null;
    b.out.gain.cancelScheduledValues(ac.currentTime);
    b.out.gain.setTargetAtTime(0.0001, ac.currentTime, 0.02);
    for (const o of b.nodes) { try { o.stop(ac.currentTime + 0.12); } catch (e) { /* already over */ } }
  }

  // Is player p running at someone: Ice Punch, the dash of Seismic Toss, High Jump Kick, Uppercut, Golem's or
  // Jigglypuff's roll. (X Slash sends an event instead; the Volt Tackle is below.)
  const rushing = (p) => [p.ud > 0, p.gp === 1, p.kkp > 0, p.upp > 0, p.gort > 0, p.rlt > 0];

  // endCharge silences slot i's gathering; fired is whether it got to the end (then it bursts).
  function endCharge(i, fired) {
    const c = charges[i];
    if (!c) return;
    charges[i] = null;
    const t = ac.currentTime;
    c.out.gain.setTargetAtTime(0.0001, t, 0.02);
    for (const o of c.nodes) { try { o.stop(t + 0.12); } catch (e) { /* already over */ } }
    if (fired) { sfx('power'); sfx('heavy'); }
  }
  function sfx(name) {
    if (!ac || !on.sfx || ac.state !== 'running') return;
    const t = ac.currentTime;
    if (t - (last[name] || 0) < 0.07) return; // the same sound again this soon is only noise
    last[name] = t;
    const impact = name === 'hit' || name === 'punch' || name === 'heavy' || name === 'boom' || name === 'elec' || name === 'smack' || name === 'stomp';
    if (impact) { combo = t - comboAt < 1.2 ? Math.min(combo + 1, 8) : 0; comboAt = t; } // hits in a row climb in pitch
    SOUNDS[name](t, impact ? 1 + combo * 0.07 : 1);
  }

  // snapshot plays what happened between two snapshots: the events, and a plain hit for any other loss of HP.
  function snapshot(old, m) {
    scene('battle');
    for (let i = 0; i < m.p.length; i++) {
      const b = m.p[i], a = old && old.p[i];
      const left = b.uct > 0 ? b.uct : b.mgt > 0 ? b.mgt : 0; // an ultimate gathering (mgt: the Mega Punch's)
      if (left > 0 && a && !(a.uct > 0 || a.mgt > 0)) startCharge(i, left);
      else if (left > 0 && charges[i]) charges[i].left = left;
      else if (left === 0 && charges[i]) endCharge(i, charges[i].left < 0.2); // cut short well before the end: no burst
    }
    let impact = false;
    for (const ev of m.e || []) {
      const name = EVENTS[ev.t];
      if (!name) continue;
      sfx(name);
      impact = true;
    }
    if (!old) return;
    let hurt = false;
    for (let i = 0; i < m.p.length; i++) {
      const a = old.p[i], b = m.p[i];
      if (!a) continue;
      if (b.hp < a.hp && !(a.gmt > 0 && !(b.gmt > 0))) hurt = true; // leaving a giant form is not a hit
      if (b.vd > 0 && !(a.vd > 0)) { sfx('elec'); sfx('dash'); } // a Volt Tackle dash starts: it has no event of its own
      const was = rushing(a);
      if (rushing(b).some((go, k) => go && !was[k])) sfx('dash');
      if (b.st > 0 && !(a.st > 0)) startBeam(i, b.st);
      else if (!(b.st > 0)) endBeam(i);
    }
    if (hurt && !impact) sfx('hit');
  }

  // ---- music: two looping original tunes in the style of old handhelds (two pulse voices, a triangle bass, noise
  // drums), scheduled a little ahead of the clock ----
  // A bar is eight eighth notes: a note name, "." a rest, "-" the note before held on. Its chord follows the "|".
  const TUNES = {
    // Choosing a character: a bright little town march, C major. Verse, chorus, verse with an arpeggio.
    pick: {
      level: 0.22, bpm: 116, drums: 'light', intro: [],
      loop: [
        'G4 - C5 E5 D5 - C5 G4 |C', 'A4 - C5 F5 E5 - D5 - |F', 'E5 - G5 E5 C5 - A4 C5 |Am', 'D5 - - B4 G4 - . . |G',
        'G4 - C5 E5 G5 - E5 C5 |C', 'F5 - E5 D5 C5 - A4 - |F', 'D5 E5 F5 D5 B4 - D5 - |G', 'C5 - - - . . G4 . |C',
        'A5 - - G5 F5 - E5 F5 |F', 'G5 - - E5 C5 - - . |C', 'F5 - - E5 D5 - C5 D5 |Dm', 'E5 - D5 - B4 - G4 - |G',
        'A5 - G5 A5 C6 - A5 - |F', 'G5 - E5 G5 C5 - E5 - |Am', 'F5 E5 D5 C5 B4 C5 D5 F5 |G', 'E5 - C5 - . . . . |C',
        'G5 . E5 . C5 . E5 G5 |C', 'A5 . F5 . C5 . F5 A5 |F', 'G5 . E5 . A4 . C5 E5 |Am', 'D5 . G5 . B5 . G5 . |G',
        'C6 - G5 E5 G5 - C6 - |C', 'A5 - F5 C5 F5 - A5 - |F', 'G5 F5 D5 B4 D5 F5 G5 B5 |G', 'C6 - - - G5 - . . |C',
      ],
    },
    // In a match: a rising fanfare to open, two bouncy parts in G major, then a driving one that leans to E minor.
    battle: {
      level: 0.12, bpm: 186, drums: 'full',
      intro: ['D5 . D5 D5 G5 - B5 - |G', 'E5 . E5 E5 A5 - C6 - |C', 'F#5 G5 A5 B5 C6 D6 E6 F#6 |D', 'G6 - D6 - B5 - G5 - |G'],
      loop: [
        'G5 . B5 D6 . B5 G5 A5 |G', 'B5 . G5 . E5 G5 B5 . |Em', 'C6 . E6 . D6 C6 B5 A5 |C', 'B5 - A5 . F#5 A5 D6 . |D',
        'G5 . B5 D6 . G6 D6 B5 |G', 'C6 . A5 . E5 A5 C6 E6 |Am', 'D6 C6 B5 A5 F#5 A5 D6 F#6 |D', 'G6 - . D6 G6 - . . |G',
        'E6 . C6 G5 E6 - D6 C6 |C', 'D6 . B5 G5 D6 - B5 . |G', 'C6 . A5 E5 C6 - B5 A5 |Am', 'B5 C6 D6 . D6 . D6 . |D',
        'E6 . C6 G5 E6 - G6 E6 |C', 'F#6 . D6 A5 F#6 - A6 . |D', 'G6 - D6 B5 G5 B5 D6 G6 |G', 'F#6 - - D6 A5 B5 C6 D6 |D',
        'E5 E5 . E5 . G5 . E5 |C', 'F#5 F#5 . F#5 . A5 . F#5 |D', 'G5 G5 . G5 . B5 . G5 |Em', 'B5 - A5 - G5 - F#5 - |Em',
        'E5 E5 . E5 . G5 . C6 |C', 'D6 D6 . D6 . A5 . F#5 |D', 'B5 - - - D#6 - - - |B', 'B5 A5 G5 F#5 F5 F#5 G5 D#5 |B',
      ],
    },
  };
  const hz = (n) => 440 * Math.pow(2, (n - 69) / 12);
  const midi = (s) => {
    const m = /^([A-G])(#?)(\d)$/.exec(s);
    return 12 * (+m[3] + 1) + 'C D EF G A B'.indexOf(m[1]) + (m[2] ? 1 : 0);
  };
  // A bar -> what starts at each of its eighths, with the length in eighths, and the three notes of its chord.
  function bar(line) {
    const [notes, chord] = line.split('|'), starts = [];
    let held = null;
    notes.trim().split(/\s+/).forEach((w, i) => {
      if (w === '-' && held) { held.len++; return; }
      held = w === '.' ? null : { n: midi(w), len: 1 };
      starts[i] = held;
    });
    const root = midi(chord.replace('m', '') + '2');
    return { starts, chord: [root, root + (chord.endsWith('m') ? 3 : 4), root + 7] };
  }
  for (const t of Object.values(TUNES)) { t.intro = t.intro.map(bar); t.loop = t.loop.map(bar); }

  // pulse: the thin square wave of an old sound chip; duty is the share of each cycle it is high.
  const waves = {};
  function pulse(duty) {
    if (!waves[duty]) {
      const re = new Float32Array(32), im = new Float32Array(32);
      for (let n = 1; n < 32; n++) re[n] = 2 / (n * Math.PI) * Math.sin(n * Math.PI * duty);
      waves[duty] = ac.createPeriodicWave(re, im);
    }
    return waves[duty];
  }
  // note: a music voice, held at its volume and let go at the end.
  function note(n, dur, wave, vol, t) {
    const o = ac.createOscillator(), g = ac.createGain();
    if (wave === 'triangle') o.type = wave; else o.setPeriodicWave(pulse(wave));
    o.frequency.value = hz(n);
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(vol, t + 0.005);
    g.gain.linearRampToValueAtTime(vol * 0.6, t + dur * 0.8);
    g.gain.linearRampToValueAtTime(0, t + dur);
    o.connect(g); g.connect(musicBus);
    o.start(t); o.stop(t + dur);
  }

  let want = 'pick', playing = null, step = 0, next = 0; // step counts sixteenth notes

  function scene(name) {
    want = name;
    if (name !== 'pick') return;
    for (let i = 0; i < charges.length; i++) endCharge(i, false);
    for (let i = 0; i < beams.length; i++) endBeam(i);
  }

  function schedule() {
    if (!ac || ac.state !== 'running' || !on.music) return;
    if (playing !== want) { playing = want; step = 0; next = ac.currentTime + 0.05; musicBus.gain.value = TUNES[want].level; }
    if (next < ac.currentTime) next = ac.currentTime + 0.05; // fell behind (a throttled tab): no burst to catch up
    const tune = TUNES[playing], len = 15 / tune.bpm; // one sixteenth note
    for (; next < ac.currentTime + 0.3; next += len, step++) {
      const i = Math.floor(step / 16), s = step % 16, intro = i < tune.intro.length;
      const k = intro ? 0 : (i - tune.intro.length) % tune.loop.length;
      const b = intro ? tune.intro[i] : tune.loop[k], [root, third, fifth] = b.chord;
      const full = tune.drums === 'full';
      if (s % 2 === 0) {
        const eighth = s / 2, lead = b.starts[eighth];
        if (lead) note(lead.n, lead.len * 2 * len * 0.95, 0.25, 0.2, next);
        if (lead && full && !intro) note(lead.n - 12, lead.len * 2 * len * 0.95, 0.5, 0.09, next); // doubled an octave down
        // bass: an octave-jumping drive in a match, a root-and-fifth walk on the select screen
        if (full) note(eighth % 2 ? root + 12 : root, len * 1.7, 'triangle', 0.55, next);
        else if (eighth % 2 === 0) note(eighth % 4 ? fifth : root, len * 3, 'triangle', 0.55, next);
      }
      // second voice: a soft held harmony for eight bars, then a running arpeggio for eight
      if (!full && Math.floor(k / 8) % 2 === 0) {
        if (s % 8 === 0) note((s ? fifth : third) + 24, len * 7.5, 0.5, 0.05, next);
      } else {
        note([root, third, fifth, root + 12][s % 4] + 24, len * 0.9, 0.125, 0.07, next);
      }
      // drums
      if (full ? s % 4 === 0 || s === 10 : s % 8 === 0) tone(140, 40, 0.11, 'sine', 0.8, next, musicBus); // kick
      if (full ? s % 8 === 4 : s === 12) noise(0.09, 'bandpass', 1900, 1200, full ? 0.45 : 0.25, next, musicBus); // snare
      if (full && k % 8 === 7 && s >= 8) noise(0.06, 'bandpass', 1500 + s * 90, 900, 0.2 + s * 0.02, next, musicBus); // a snare roll into the next part
      if (s % (full ? 2 : 4) === 0) noise(0.025, 'highpass', 7000, 8000, full ? 0.14 : 0.09, next, musicBus); // hat
    }
  }

  // Browsers only let a page make sound after the player has touched it.
  function unlock() {
    init();
    if (ac && ac.state !== 'running' && !document.hidden) ac.resume();
  }
  for (const e of ['pointerdown', 'touchend', 'click', 'keydown']) window.addEventListener(e, unlock, true);
  document.addEventListener('visibilitychange', () => { if (ac) { if (document.hidden) ac.suspend(); else ac.resume(); } });

  function toggle(k) {
    on[k] = !on[k];
    try { localStorage.setItem('audio.' + k, on[k] ? '1' : '0'); } catch (e) { /* private mode */ }
    if (ac) (k === 'music' ? musicBus : sfxBus).gain.value = on[k] && k === 'sfx' ? 0.5 : 0; // the music's own level is set as its tune starts
    if (k === 'music') playing = null; // start the tune over when it comes back
  }

  // Two small switches in the top left corner.
  const box = document.createElement('div');
  box.id = 'toggles'; // the page adds its own switch beside these
  box.style.cssText = 'position:fixed;left:6px;top:calc(6px + env(safe-area-inset-top));z-index:5;display:flex;gap:4px';
  for (const [k, label] of [['music', '🎵'], ['sfx', '🔊']]) {
    const b = document.createElement('button');
    const paint = () => { b.style.opacity = on[k] ? '0.9' : '0.35'; b.setAttribute('aria-pressed', on[k]); };
    b.textContent = label;
    b.title = k === 'music' ? '背景音樂' : '音效';
    b.setAttribute('aria-label', b.title);
    b.style.cssText = 'font-size:14px;line-height:1;padding:5px 7px;border-radius:8px;border:1px solid #556;background:#1c1f26;color:#fff;cursor:pointer';
    b.addEventListener('mousedown', (e) => e.preventDefault()); // keep the focus off it, or the space bar (a skill) presses it
    b.addEventListener('click', () => { toggle(k); paint(); b.blur(); });
    paint();
    box.appendChild(b);
  }
  document.body.appendChild(box);

  // Try at once: a browser that already trusts this site lets the music start with no touch at all.
  init();
  if (ac) ac.resume().catch(() => {});

  return { scene, snapshot };
})();
