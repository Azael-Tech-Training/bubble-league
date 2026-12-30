(() => {
  const prefersReduced = window.matchMedia('(prefers-reduced-motion: reduce)');

  // 1. Theme switcher synced with data-theme + localStorage (no flash on reload)
  window.blToggleTheme = () => {
    const root = document.documentElement;
    const next = root.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
    root.setAttribute('data-theme', next);
    try {
      localStorage.setItem('bl-theme', next);
    } catch (_) {}
  };

  // 2. Keyboard shortcuts: Cmd/Ctrl+B toggles arena sidebar; Escape closes drawer
  window.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'b') {
      const btn = document.querySelector('[aria-controls="arena-drawer"]');
      if (btn) {
        e.preventDefault();
        btn.click();
      }
    } else if (e.key === 'Escape') {
      const drawer = document.getElementById('arena-drawer');
      if (drawer && drawer.classList.contains('is-open')) {
        const closeBtn = drawer.querySelector('[aria-label="Close sidebar"]');
        if (closeBtn) closeBtn.click();
      }
    }
  });

  // 3. Subtle 2.5D pointer parallax for the 3-plane Sky Bubble Stadium stage
  if (!prefersReduced.matches) {
    let rafId = 0;
    let targetX = 0;
    let targetY = 0;

    window.addEventListener(
      'pointermove',
      (e) => {
        targetX = (e.clientX / window.innerWidth - 0.5) * 2;
        targetY = (e.clientY / window.innerHeight - 0.5) * 2;
        if (!rafId) {
          rafId = requestAnimationFrame(() => {
            rafId = 0;
            document.documentElement.style.setProperty('--px', targetX.toFixed(3));
            document.documentElement.style.setProperty('--py', targetY.toFixed(3));
          });
        }
      },
      { passive: true }
    );
  }

  // 4. Lightweight synthesized Web Audio SFX driven by server-patched data-sfx attributes
  let audioCtx = null;
  let lastSfxKey = '';

  function ensureAudio() {
    if (!audioCtx && (window.AudioContext || window.webkitAudioContext)) {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      audioCtx = new Ctx();
    }
    if (audioCtx && audioCtx.state === 'suspended') {
      audioCtx.resume().catch(() => {});
    }
    return audioCtx;
  }

  function playTone(freq, endFreq, dur, type = 'triangle', gainVal = 0.14) {
    const ctx = ensureAudio();
    if (!ctx) return;
    const now = ctx.currentTime;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = type;
    osc.frequency.setValueAtTime(freq, now);
    osc.frequency.exponentialRampToValueAtTime(Math.max(40, endFreq), now + dur);
    gain.gain.setValueAtTime(gainVal, now);
    gain.gain.exponentialRampToValueAtTime(0.001, now + dur);
    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start(now);
    osc.stop(now + dur);
  }

  function isMuted() {
    const btn = document.querySelector('[aria-label="Toggle sound effects"]');
    return btn && btn.getAttribute('aria-pressed') === 'true';
  }

  function triggerSfx(cue) {
    if (!cue || isMuted()) return;
    switch (cue) {
      case 'bomb':
        playTone(190, 48, 0.28, 'sawtooth', 0.16);
        break;
      case 'heal':
        playTone(520, 880, 0.22, 'sine', 0.13);
        break;
      case 'lock':
        playTone(300, 140, 0.2, 'square', 0.1);
        break;
      case 'reselect':
        playTone(660, 880, 0.14, 'triangle', 0.12);
        break;
      case 'reveal':
        playTone(440, 620, 0.16, 'triangle', 0.1);
        break;
      case 'victory':
        playTone(523, 784, 0.18, 'triangle', 0.14);
        setTimeout(() => playTone(784, 1046, 0.28, 'triangle', 0.14), 160);
        break;
    }
  }

  window.addEventListener('pointerdown', ensureAudio, { once: true, passive: true });

  const observer = new MutationObserver(() => {
    const live = document.getElementById('arena-live');
    if (!live) return;
    const key = live.getAttribute('data-sfx-key') || '';
    const cue = live.getAttribute('data-sfx') || '';
    if (key && key !== lastSfxKey) {
      lastSfxKey = key;
      triggerSfx(cue);
    }
  });
  observer.observe(document.documentElement, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['data-sfx-key'],
  });
})();
