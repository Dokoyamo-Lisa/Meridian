// Authentic Rosélune SVG marks + living background worlds (Time dial, Minecraft voxel sky/land, Stranding Timefall)

const UMB_D = 0.7071;

export const BUILTIN_MARKS = {
  rose: [
    ['M12 12C9.41 10.24 6.92 6.32 8.62 3.38C9.74 2.15 11.44 2.18 12 2.9C12.56 2.18 14.26 2.15 15.38 3.38C17.08 6.32 14.59 10.24 12 12Z', '#c13a66', false, 0, -1, 0],
    ['M12 12C12.88 9 15.84 5.42 19.16 6.12C20.67 6.81 21.17 8.43 20.65 9.19C21.51 9.5 22.07 11.1 21.25 12.55C18.97 15.07 14.48 13.91 12 12Z', '#c13a66', false, 0.9511, -0.309, 1],
    ['M12 12C15.13 11.91 19.45 13.61 19.81 16.99C19.61 18.64 18.23 19.61 17.35 19.36C17.32 20.28 15.96 21.29 14.33 20.97C11.23 19.58 10.95 14.95 12 12Z', '#c13a66', false, 0.5878, 0.809, 2],
    ['M12 12C13.05 14.95 12.77 19.58 9.67 20.97C8.04 21.29 6.68 20.28 6.65 19.36C5.77 19.61 4.39 18.64 4.19 16.99C4.55 13.61 8.87 11.91 12 12Z', '#c13a66', false, -0.5878, 0.809, 3],
    ['M12 12C9.52 13.91 5.03 15.07 2.75 12.55C1.93 11.1 2.49 9.5 3.35 9.19C2.83 8.43 3.33 6.81 4.84 6.12C8.16 5.42 11.12 9 12 12Z', '#c13a66', false, -0.9511, -0.309, 4],
    ['M12 12C11.32 10.13 11.49 7.19 13.46 6.32C14.51 6.1 15.36 6.76 15.38 7.35C15.95 7.18 16.84 7.79 16.95 8.86C16.73 11 13.99 12.07 12 12Z', '#fbe1e9', false, 0.5878, -0.809, 2.5],
    ['M12 12C13.57 10.78 16.42 10.03 17.86 11.63C18.39 12.56 18.03 13.58 17.47 13.78C17.8 14.26 17.5 15.3 16.52 15.74C14.42 16.19 12.55 13.91 12 12Z', '#fbe1e9', false, 0.9511, 0.309, 3.5],
    ['M12 12C13.65 13.12 15.24 15.6 14.16 17.46C13.44 18.25 12.36 18.22 12 17.75C11.64 18.22 10.56 18.25 9.84 17.46C8.76 15.6 10.35 13.12 12 12Z', '#fbe1e9', false, 0, 1, 4.5],
    ['M12 12C11.45 13.91 9.58 16.19 7.48 15.74C6.5 15.3 6.2 14.26 6.53 13.78C5.97 13.58 5.61 12.56 6.14 11.63C7.58 10.03 10.43 10.78 12 12Z', '#fbe1e9', false, -0.9511, 0.309, 5.5],
    ['M12 12C10.01 12.07 7.27 11 7.05 8.86C7.16 7.79 8.05 7.18 8.62 7.35C8.64 6.76 9.49 6.1 10.54 6.32C12.51 7.19 12.68 10.13 12 12Z', '#fbe1e9', false, -0.5878, -0.809, 6.5],
    ['M12.2 9.71A2.3 2.3 0 1 0 14.09 12.97A1.89 1.89 0 1 1 12.2 9.71Z', '#9e2a50', false, 0, 0, 7.5],
  ],
  umbrella: [
    ['M12 12L16.02 2.3L7.98 2.3Z', '#d8232a', false, 0, -1, 0],
    ['M12 12L21.7 7.98L16.02 2.3Z', '#f5f3ef', true, UMB_D, -UMB_D, 1],
    ['M12 12L21.7 16.02L21.7 7.98Z', '#d8232a', false, 1, 0, 2],
    ['M12 12L16.02 21.7L21.7 16.02Z', '#f5f3ef', true, UMB_D, UMB_D, 3],
    ['M12 12L7.98 21.7L16.02 21.7Z', '#d8232a', false, 0, 1, 4],
    ['M12 12L2.3 16.02L7.98 21.7Z', '#f5f3ef', true, -UMB_D, UMB_D, 5],
    ['M12 12L2.3 7.98L2.3 16.02Z', '#d8232a', false, -1, 0, 6],
    ['M12 12L7.98 2.3L2.3 7.98Z', '#f5f3ef', true, -UMB_D, -UMB_D, 7],
  ],
  confetti: [
    ['M9 8.4A6.6 6.6 0 1 1 22.2 8.4A6.6 6.6 0 1 1 9 8.4Z', '#17151a', false, UMB_D, -UMB_D, 0],
    ['M10 8.4A5.6 5.6 0 1 1 21.2 8.4A5.6 5.6 0 1 1 10 8.4Z', '#ffd23f', false, UMB_D, -UMB_D, 0.6],
    ['M1.8 4.55L3.5 1.85L5.2 4.55L6.9 1.85L8.6 4.55L8.6 6.25L6.9 3.55L5.2 6.25L3.5 3.55L1.8 6.25Z', '#6fdcb9', true, -UMB_D, -UMB_D, 1.4],
    ['M14.4 22.3L22.3 22.3L22.3 14.4Z', '#ff9dc2', true, UMB_D, UMB_D, 2.2],
    ['M7.01 6.87A7.9 7.9 0 1 0 16.82 17.12A7.1 7.1 0 0 1 7.01 6.87Z', '#2346d8', false, -1, 0, 3],
    ['M9.05 2.1A1.25 1.25 0 1 1 11.55 2.1A1.25 1.25 0 1 1 9.05 2.1Z', '#2346d8', false, 0, -1, 3.8],
  ],
  pixel: [
    ['M9 0h6v1.5h-6zM3 1.5h6v1.5h-6zM15 1.5h6v1.5h-6z', '#9e2a50', false, 0, -1, 0],
    ['M9 1.5h6v1.5h-6zM3 3h7.5v1.5h-7.5zM13.5 3h7.5v1.5h-7.5zM6 4.5h12v1.5h-12zM6 6h3v1.5h-3zM15 6h3v1.5h-3z', '#c13a66', false, 0, -1, 0],
    ['M10.5 3h3v1.5h-3zM4.5 4.5h1.5v1.5h-1.5zM18 4.5h1.5v1.5h-1.5z', '#e76a93', false, 0, -1, 0],
    ['M21 3h1.5v1.5h-1.5zM21 4.5h1.5v1.5h-1.5zM21 6h1.5v1.5h-1.5zM19.5 7.5h1.5v1.5h-1.5zM21 9h1.5v1.5h-1.5zM22.5 10.5h1.5v1.5h-1.5zM22.5 12h1.5v1.5h-1.5zM21 13.5h1.5v1.5h-1.5zM19.5 15h1.5v1.5h-1.5zM21 16.5h1.5v1.5h-1.5zM21 18h1.5v1.5h-1.5zM21 19.5h1.5v1.5h-1.5z', '#9e2a50', false, 1, 0, 1],
    ['M19.5 4.5h1.5v1.5h-1.5zM18 6h3v1.5h-3zM16.5 7.5h3v1.5h-3zM18 9h3v1.5h-3zM18 10.5h4.5v1.5h-4.5zM18 12h1.5v1.5h-1.5zM21 12h1.5v1.5h-1.5zM18 13.5h3v1.5h-3zM16.5 15h3v1.5h-3zM18 16.5h3v1.5h-3zM19.5 18h1.5v1.5h-1.5z', '#c13a66', false, 1, 0, 1],
    ['M19.5 12h1.5v1.5h-1.5z', '#e76a93', false, 1, 0, 1],
    ['M6 16.5h3v1.5h-3zM15 16.5h3v1.5h-3zM6 18h12v1.5h-12zM3 19.5h6v1.5h-6zM10.5 19.5h3v1.5h-3zM15 19.5h6v1.5h-6zM9 21h1.5v1.5h-1.5zM13.5 21h1.5v1.5h-1.5z', '#c13a66', false, 0, 1, 2],
    ['M4.5 18h1.5v1.5h-1.5zM18 18h1.5v1.5h-1.5zM10.5 21h3v1.5h-3z', '#e76a93', false, 0, 1, 2],
    ['M9 19.5h1.5v1.5h-1.5zM13.5 19.5h1.5v1.5h-1.5zM3 21h6v1.5h-6zM15 21h6v1.5h-6zM9 22.5h6v1.5h-6z', '#9e2a50', false, 0, 1, 2],
    ['M1.5 3h1.5v1.5h-1.5zM1.5 4.5h1.5v1.5h-1.5zM1.5 6h1.5v1.5h-1.5zM3 7.5h1.5v1.5h-1.5zM1.5 9h1.5v1.5h-1.5zM0 10.5h1.5v1.5h-1.5zM0 12h1.5v1.5h-1.5zM1.5 13.5h1.5v1.5h-1.5zM3 15h1.5v1.5h-1.5zM1.5 16.5h1.5v1.5h-1.5zM1.5 18h1.5v1.5h-1.5zM1.5 19.5h1.5v1.5h-1.5z', '#9e2a50', false, -1, 0, 3],
    ['M3 4.5h1.5v1.5h-1.5zM3 6h3v1.5h-3zM4.5 7.5h3v1.5h-3zM3 9h3v1.5h-3zM1.5 10.5h4.5v1.5h-4.5zM1.5 12h1.5v1.5h-1.5zM4.5 12h1.5v1.5h-1.5zM3 13.5h3v1.5h-3zM4.5 15h3v1.5h-3zM3 16.5h3v1.5h-3zM3 18h1.5v1.5h-1.5z', '#c13a66', false, -1, 0, 3],
    ['M3 12h1.5v1.5h-1.5z', '#e76a93', false, -1, 0, 3],
    ['M9 6h6v1.5h-6zM7.5 7.5h3v1.5h-3zM13.5 7.5h3v1.5h-3zM6 9h3v1.5h-3zM12 9h6v1.5h-6zM6 10.5h3v1.5h-3zM12 10.5h6v1.5h-6zM6 12h3v1.5h-3zM12 12h6v1.5h-6zM6 13.5h4.5v1.5h-4.5zM13.5 13.5h4.5v1.5h-4.5zM7.5 15h4.5v1.5h-4.5zM15 15h1.5v1.5h-1.5zM9 16.5h6v1.5h-6z', '#fbe1e9', true, 0, 0, 5],
    ['M10.5 7.5h3v1.5h-3zM9 9h3v1.5h-3zM9 10.5h3v1.5h-3zM9 12h3v1.5h-3zM10.5 13.5h3v1.5h-3zM12 15h3v1.5h-3z', '#9e2a50', false, 0, 0, 6],
  ],
  bridge: [
    ['M1.8 16.33A10.2 10.2 0 0 1 22.2 16.33L21.92 16.33A9.92 9.92 0 0 0 2.08 16.33Z', '#8193ad', false, 0, -1, 0],
    ['M3.04 16.33A8.96 8.96 0 0 1 20.96 16.33L20.83 16.33A8.83 8.83 0 0 0 3.17 16.33Z', '#8193ad59', false, 0, -1, 0.4],
    ['M11.92 6.27L11.92 9.31L12.08 9.31L12.08 6.27Z', '#8193ad8c', false, 0, -1, 0.8],
    ['M3.93 16.33L4.1 10.95L4.63 10.13L5.15 10.95L5.33 16.33ZM4.51 14.34L6.38 14.34L6.38 15.04L4.51 15.04ZM5.89 14.69A0.49 0.49 0 1 1 6.87 14.69A0.49 0.49 0 1 1 5.89 14.69ZM6.08 14.69A0.3 0.3 0 1 0 6.69 14.69A0.3 0.3 0 1 0 6.08 14.69Z', '#8193ad', false, -1, 0, 1.2],
    ['M18.67 16.33L18.85 10.95L19.37 10.13L19.9 10.95L20.07 16.33ZM17.62 14.34L19.49 14.34L19.49 15.04L17.62 15.04ZM17.13 14.69A0.49 0.49 0 1 1 18.11 14.69A0.49 0.49 0 1 1 17.13 14.69ZM17.31 14.69A0.3 0.3 0 1 0 17.92 14.69A0.3 0.3 0 1 0 17.31 14.69Z', '#8193ad', false, 1, 0, 1.5],
    ['M4.6 10.52L8.71 13.77L8.77 13.69L4.66 10.44ZM4.6 10.52L10.4 13.82L10.45 13.74L4.65 10.44ZM4.61 10.52L11.87 13.86L11.91 13.78L4.65 10.44Z', '#8193ad8c', false, -UMB_D, -UMB_D, 2.1],
    ['M19.34 10.44L15.23 13.69L15.29 13.77L19.4 10.52ZM19.35 10.44L13.55 13.74L13.6 13.82L19.4 10.52ZM19.35 10.44L12.09 13.78L12.13 13.86L19.39 10.52Z', '#8193ad8c', false, UMB_D, -UMB_D, 2.4],
    ['M6.03 14.15L12 14.41L12 14.97L6.03 15.23Z', '#8193ad', false, -UMB_D, UMB_D, 2.9],
    ['M17.97 14.15L12 14.41L12 14.97L17.97 15.23Z', '#8193ad', false, UMB_D, UMB_D, 3.2],
    ['M6.61 13.58L11.76 13.81L11.77 13.7L6.62 13.46ZM7.14 14.22L7.14 13.59L7.03 13.59L7.03 14.22ZM8.19 14.26L8.19 13.63L8.09 13.63L8.09 14.26ZM9.24 14.29L9.24 13.66L9.14 13.66L9.14 14.29ZM10.3 14.33L10.3 13.7L10.19 13.7L10.19 14.33ZM11.35 14.36L11.35 13.73L11.25 13.73L11.25 14.36Z', '#8193ad8c', false, -UMB_D, UMB_D, 3.5],
    ['M17.38 13.46L12.23 13.7L12.24 13.81L17.39 13.58ZM16.97 14.22L16.97 13.59L16.86 13.59L16.86 14.22ZM15.91 14.26L15.91 13.63L15.81 13.63L15.81 14.26ZM14.86 14.29L14.86 13.66L14.76 13.66L14.76 14.29ZM13.81 14.33L13.81 13.7L13.7 13.7L13.7 14.33ZM12.75 14.36L12.75 13.73L12.65 13.73L12.65 14.36Z', '#8193ad8c', false, UMB_D, UMB_D, 3.8],
    ['M10.95 14.69A1.05 0.42 0 1 1 13.05 14.69A1.05 0.42 0 1 1 10.95 14.69Z', '#8fb8ff', false, 0, 0, 4.4],
    ['M1 16.41L23 16.41L23 16.25L1 16.25Z', '#8193ad8c', false, 0, 1, 4.8],
    ['M4.28 17.08L4.98 17.08L4.98 16.98L4.28 16.98ZM5.56 17.08L6.27 17.08L6.27 16.98L5.56 16.98ZM6.85 17.08L7.55 17.08L7.55 16.98L6.85 16.98ZM8.14 17.08L8.84 17.08L8.84 16.98L8.14 16.98ZM9.43 17.08L10.13 17.08L10.13 16.98L9.43 16.98ZM13.64 17.08L14.34 17.08L14.34 16.98L13.64 16.98ZM14.93 17.08L15.63 17.08L15.63 16.98L14.93 16.98ZM16.21 17.08L16.91 17.08L16.91 16.98L16.21 16.98ZM17.5 17.08L18.2 17.08L18.2 16.98L17.5 16.98ZM18.79 17.08L19.49 17.08L19.49 16.98L18.79 16.98ZM8.02 17.79L8.72 17.79L8.72 17.68L8.02 17.68ZM9.31 17.79L10.01 17.79L10.01 17.68L9.31 17.68ZM10.6 17.79L11.3 17.79L11.3 17.68L10.6 17.68ZM11.88 17.79L12.59 17.79L12.59 17.68L11.88 17.68ZM13.17 17.79L13.87 17.79L13.87 17.68L13.17 17.68ZM14.46 17.79L15.16 17.79L15.16 17.68L14.46 17.68ZM15.74 17.79L15.98 17.79L15.98 17.68L15.74 17.68Z', '#8193ad59', false, 0, 1, 5.2],
  ],
};

export function renderMarkSVG(mark, animClass = 'umb-once') {
  const pieces = BUILTIN_MARKS[mark] || BUILTIN_MARKS.rose;
  const cls = ['umb-mark', animClass].filter(Boolean).join(' ');
  const paths = pieces
    .map(([d, fill, white, dx, dy, i]) => {
      const w = white ? 'w white' : 'w';
      return `<path class="${w}" d="${d}" fill="${fill}" style="--i:${i};--dx:${dx};--dy:${dy}"/>`;
    })
    .join('');
  return `<svg class="${cls}" viewBox="0 0 24 24" aria-hidden="true" focusable="false">${paths}</svg>`;
}

// ------------------------------------------------------------------ Time Dial
export function startTimeDial() {
  const NS = 'http://www.w3.org/2000/svg';
  const html = document.documentElement;
  let stop = null;

  const handAngles = (h, m, s) => ({
    hour: (h % 12) * 30 + m / 2 + s / 120,
    minute: m * 6 + s / 10,
    second: s * 6,
  });
  const forward = (last, angle) => {
    const turns = Math.floor(last / 360) * 360;
    const next = turns + angle;
    return next < last ? next + 360 : next;
  };
  const el = (tag, attrs, parent) => {
    const e = document.createElementNS(NS, tag);
    for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, String(v));
    parent.append(e);
    return e;
  };

  function createFace() {
    const root = document.createElement('div');
    root.className = 'tm-dial';
    root.setAttribute('aria-hidden', 'true');
    const svg = el('svg', { viewBox: '0 0 1000 1000' }, root);
    el('circle', { cx: 500, cy: 500, r: 497, class: 'tm-ring tm-face' }, svg);
    el('circle', { cx: 500, cy: 500, r: 486, class: 'tm-ring' }, svg);
    for (let i = 0; i < 60; i++) {
      if (i % 5 === 0) continue;
      const a = (i * 6 * Math.PI) / 180;
      el('line', {
        x1: 500 + 484 * Math.sin(a),
        y1: 500 - 484 * Math.cos(a),
        x2: 500 + 470 * Math.sin(a),
        y2: 500 - 470 * Math.cos(a),
        class: 'tm-tick',
      }, svg);
    }
    for (let i = 0; i < 12; i++) {
      const at = (x) => el('rect', { x, y: 18, width: 7, height: 62, class: 'tm-baton', transform: `rotate(${i * 30} 500 500)` }, svg);
      if (i === 0) { at(487.5); at(505.5); }
      else at(496.5);
    }
    const leaf = (cls, tip, half, tail) => {
      const g = el('g', { class: `tm-hand ${cls}` }, svg);
      el('path', { d: `M500 ${tip} L${500 - half} 500 L500 ${tail} Z`, class: 'tm-lit' }, g);
      el('path', { d: `M500 ${tip} L${500 + half} 500 L500 ${tail} Z`, class: 'tm-shade' }, g);
      return g;
    };
    const hour = leaf('tm-hour', 232, 15, 548);
    const minute = leaf('tm-minute', 62, 11, 566);
    const second = el('g', { class: 'tm-hand tm-second' }, svg);
    el('line', { x1: 500, y1: 612, x2: 500, y2: 44 }, second);
    el('circle', { cx: 500, cy: 596, r: 8 }, second);
    el('circle', { cx: 500, cy: 500, r: 11, class: 'tm-cap' }, svg);
    el('circle', { cx: 500, cy: 500, r: 3.5, class: 'tm-pin' }, svg);
    return { root, hour, minute, second };
  }

  const start = () => {
    const { root, hour, minute, second } = createFace();
    document.body.prepend(root);
    const at = { hour: 0, minute: 0, second: 0 };
    const set = () => {
      const d = new Date();
      const a = handAngles(d.getHours(), d.getMinutes(), d.getSeconds());
      at.hour = forward(at.hour, a.hour);
      at.minute = forward(at.minute, a.minute);
      at.second = forward(at.second, a.second);
      hour.style.transform = `rotate(${at.hour}deg)`;
      minute.style.transform = `rotate(${at.minute}deg)`;
      second.style.transform = `rotate(${at.second}deg)`;
    };
    set();
    root.classList.add('on');
    const tick = window.setInterval(() => {
      if (!document.hidden) set();
    }, 1000);
    stop = () => {
      clearInterval(tick);
      root.remove();
    };
  };

  const sync = () => {
    const on = html.dataset.theme === 'time';
    if (on && !stop) start();
    if (!on && stop) { stop(); stop = null; }
  };

  new MutationObserver(sync).observe(html, { attributes: true, attributeFilter: ['data-theme'] });
  sync();
}

// ------------------------------------------------------------------ Minecraft Procedural World
export function startMcWorld() {
  const BW = 160;
  const BH = 72;
  const P = 16;
  const SEA = 25;
  const GRASS = [98, 164, 56];
  const DIRT = [128, 90, 60];
  const STONE = [126, 126, 130];
  const SAND = [222, 208, 156];
  const ORES = [[34, 34, 38], [216, 175, 147], [252, 225, 70], [230, 40, 40], [90, 232, 240]];
  const WOOD = {
    oak: [[104, 78, 46], [62, 130, 50]],
    birch: [[222, 222, 212], [104, 156, 70]],
    spruce: [[70, 50, 32], [38, 86, 52]],
  };

  function hash(x, y) {
    let h = Math.imul(x, 374761393) + Math.imul(y, 668265263);
    h = Math.imul(h ^ (h >>> 13), 1274126177);
    return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
  }
  const wave = (x, n, phase) => Math.sin((2 * Math.PI * n * x) / BW + phase);
  const ground = (x) => Math.round(27 + 7 * wave(x, 2, 1) + 3.5 * wave(x, 5, 0.7) + 1.5 * wave(x, 11, 2.1));
  const ridge = (px, base, amp, seed, step) => {
    const x = (Math.floor(px / step) * step) / P;
    return base + amp * (wave(x, 2, seed) + 0.55 * wave(x, 5, seed * 2.3) + 0.3 * wave(x, 13, seed * 3.7) + 0.12 * wave(x, 29, seed));
  };
  const lump = (x, y, s, k) => hash((x >> s) * 7 + k, (y >> s) * 13 + k);

  function skyAt(hour) {
    const stops = [
      [0, [8, 10, 28], [18, 22, 50], 0.34, 0],
      [5, [14, 16, 40], [40, 36, 70], 0.38, 0],
      [6.5, [70, 110, 180], [245, 170, 120], 0.8, 0.5],
      [8.5, [96, 156, 242], [200, 228, 255], 1, 0],
      [16.5, [96, 156, 242], [200, 228, 255], 1, 0],
      [18.5, [70, 80, 150], [250, 140, 90], 0.72, 0.6],
      [20, [14, 16, 40], [50, 36, 70], 0.38, 0.1],
      [24, [8, 10, 28], [18, 22, 50], 0.34, 0],
    ];
    let i = 0;
    while (i < stops.length - 2 && hour >= stops[i + 1][0]) i++;
    const [h0, t0, l0, a0, w0] = stops[i];
    const [h1, t1, l1, a1, w1] = stops[i + 1];
    const f = Math.min(1, Math.max(0, (hour - h0) / (h1 - h0)));
    const mix = (a, b) => [0, 1, 2].map((k) => Math.round(a[k] + (b[k] - a[k]) * f));
    return { top: mix(t0, t1), low: mix(l0, l1), light: a0 + (a1 - a0) * f, warm: w0 + (w1 - w0) * f };
  }

  function sunAt(hour) {
    const day = hour >= 6 && hour < 18;
    const t = day ? (hour - 6) / 12 : ((hour + 6) % 24) / 12;
    return { body: day ? 'sun' : 'moon', x: 0.08 + 0.84 * t, y: Math.sin(Math.PI * t) };
  }

  function blocks() {
    const w = Array.from({ length: BW }, () => []);
    for (let x = 0; x < BW; x++) {
      const g = ground(x);
      for (let y = 0; y < g; y++) {
        const depth = g - y;
        if (g <= SEA + 1) w[x][y] = { kind: depth > 3 ? 'stone' : 'sand', depth };
        else if (depth === 1) w[x][y] = { kind: 'grass', depth };
        else if (depth < 5) w[x][y] = { kind: 'dirt', depth };
        else {
          const ore = hash(x, y) < 0.05 ? ORES[Math.min(4, Math.floor((depth / g) * 3 + hash(y, x) * 3))] : undefined;
          w[x][y] = { kind: ore ? 'ore' : 'stone', ore, depth };
        }
      }
    }
    const leaf = (x, y, tree) => {
      const c = (x + BW) % BW;
      if (!w[c][y]) w[c][y] = { kind: 'leaf', tree };
    };
    let last = -9;
    for (let x = 4; x < BW - 4; x++) {
      const g = ground(x);
      if (g <= SEA + 1 || x - last < 4 || hash(x, 7) > 0.34) continue;
      last = x;
      const r = hash(x, 21);
      const tree = r < 0.5 ? 'oak' : r < 0.75 ? 'birch' : 'spruce';
      const h = tree === 'spruce' ? 6 + Math.floor(hash(x, 9) * 3) : 4 + Math.floor(hash(x, 9) * 2);
      for (let y = 0; y < h; y++) w[x][g + y] = { kind: 'log', tree };
      if (tree === 'spruce') {
        for (let dy = -4; dy <= 1; dy++) {
          const rr = dy === 1 ? 0 : (dy + 4) % 2 === 0 ? 2 : 1;
          for (let dx = -rr; dx <= rr; dx++) leaf(x + dx, g + h + dy, tree);
        }
      } else {
        for (let dy = -2; dy <= 1; dy++) {
          const rr = dy < 0 ? 2 : 1;
          for (let dx = -rr; dx <= rr; dx++) {
            if (Math.abs(dx) === rr && dy >= 0 && hash(x + dx, dy + 40) < 0.5) continue;
            leaf(x + dx, g + h + dy, tree);
          }
        }
      }
    }
    return w;
  }

  function texel(b, X, Y, px, py) {
    const ax = X * P + px;
    const ay = Y * P + py;
    const r = hash(ax, ay);
    const tint = (c, k) => [c[0] * k, c[1] * k, c[2] * k];
    const deep = 1 - Math.min(0.5, (b.depth ?? 0) * 0.03);
    switch (b.kind) {
      case 'grass': {
        const edge = 3 + Math.floor(hash(ax >> 1, 5) * 4);
        if (py < edge) return [tint(GRASS, (py === 0 ? 1.18 : 0.92) + 0.2 * lump(ax, ay, 1, 3)), 1];
        return [tint(DIRT, 0.82 + 0.26 * lump(ax, ay, 1, 1) - 0.08 * (py === edge ? 1 : 0)), 1];
      }
      case 'dirt':
        return [tint(lump(ax, ay, 2, 9) < 0.05 ? [150, 140, 128] : DIRT, (0.8 + 0.28 * lump(ax, ay, 1, 1)) * deep), 1];
      case 'sand':
        return [tint(SAND, (0.92 + 0.12 * r) * deep), 1];
      case 'ore': {
        const q = lump(ax, ay, 1, 4);
        if (q < 0.3 && px > 1 && px < 14 && py > 1 && py < 14) return [tint(b.ore, 0.8 + 0.4 * r), 1];
        return [tint(STONE, (0.8 + 0.26 * lump(ax, ay, 1, 2)) * deep), 1];
      }
      case 'stone':
        return [tint(STONE, (0.76 + 0.2 * lump(ax, ay, 2, 2) + 0.12 * r) * deep), 1];
      case 'log': {
        const [bark] = WOOD[b.tree];
        if (b.tree === 'birch') return [tint(lump(ax, ay >> 1, 1, 6) < 0.16 ? [46, 44, 40] : bark, 0.9 + 0.14 * r), 1];
        return [tint(bark, ((px >> 1) % 3 === 0 ? 0.7 : 0.95) + 0.15 * r), 1];
      }
      case 'leaf': {
        const [, green] = WOOD[b.tree];
        if (lump(ax, ay, 1, 8) < 0.13) return [green, 0];
        return [tint(green, 0.66 + 0.5 * lump(ax, ay, 1, 7) + (py < 3 ? 0.1 : 0)), 1];
      }
      default:
        return [tint(STONE, 1), 1];
    }
  }

  function picture(paint) {
    const c = document.createElement('canvas');
    c.width = BW * P;
    c.height = BH * P;
    const ctx = c.getContext('2d');
    const img = ctx.createImageData(c.width, c.height);
    paint(img.data, c.width, c.height);
    ctx.putImageData(img, 0, 0);
    return c;
  }

  function landPicture(hour) {
    const { light, warm, low } = skyAt(hour);
    const w = blocks();
    const lit = (c) => [c[0] * light * (1 + 0.18 * warm), c[1] * light, c[2] * light * (1 - 0.14 * warm) + (1 - light) * 20];
    return picture((d, W, H) => {
      const put = (x, y, c, a = 1) => {
        if (y < 0 || y >= H) return;
        const i = (y * W + x) * 4;
        const under = d[i + 3] / 255;
        const keep = under * (1 - a);
        d[i] = c[0] * a + d[i] * keep;
        d[i + 1] = c[1] * a + d[i + 1] * keep;
        d[i + 2] = c[2] * a + d[i + 2] * keep;
        d[i + 3] = (a + keep) * 255;
      };
      const haze = (c, k) => [c[0] + (low[0] - c[0]) * k, c[1] + (low[1] - c[1]) * k, c[2] + (low[2] - c[2]) * k];
      const ridges = [
        [640, 90, 1.3, 8, [118, 138, 160], 0.68],
        [520, 64, 2.6, 4, [66, 110, 74], 0.42],
      ];
      for (const [base, amp, seed, step, col, k] of ridges) {
        for (let x = 0; x < W; x++) {
          const top = H - Math.round(ridge(x, base, amp, seed, step));
          for (let y = top; y < H; y++) {
            const n = 0.86 + 0.24 * lump(x, y, 2, 11);
            const fade = Math.min(1, (y - top) / 240) * 0.3;
            put(x, y, lit(haze([col[0] * n, col[1] * n, col[2] * n], k + fade)));
          }
        }
      }
      const surface = H - SEA * P;
      for (let x = 0; x < W; x++) {
        for (let y = surface; y < H; y++) {
          const dp = Math.min(1, (y - surface) / 150);
          const glint = y - surface < 90 && lump(x, y, 2, 15) > 0.965 - (y === surface ? 0.3 : 0);
          const c = glint ? [220, 236, 255] : [70 - 44 * dp, 136 - 78 * dp, 232 - 92 * dp];
          put(x, y, lit(c), 0.92);
        }
      }
      for (let y = 0; y < H; y++) {
        const by = BH - 1 - Math.floor(y / P);
        for (let x = 0; x < W; x++) {
          const bx = Math.floor(x / P);
          const b = w[bx][by];
          if (!b) continue;
          const [c, a] = texel(b, bx, by, x % P, y % P);
          if (a > 0) put(x, y, lit(c), a);
        }
      }
      for (let x = 0; x < W; x++) {
        const bx = Math.floor(x / P);
        const g = ground(bx);
        if (g <= SEA + 1 || w[bx][g]) continue;
        const y0 = H - g * P - 1;
        const r = hash(x, 77);
        if (r < 0.34) {
          const h = 3 + Math.floor(hash(x, 78) * 8);
          for (let k = 0; k < h; k++) put(x, y0 - k, lit([70 + k * 8, 150 + k * 6, 50]));
        } else if (r < 0.36 && x % P > 1 && x % P < 14) {
          const col = [[230, 60, 50], [250, 210, 70], [240, 240, 250]][Math.floor(hash(x, 79) * 3)];
          for (let k = 0; k < 7; k++) put(x, y0 - k, lit([60, 130, 50]));
          for (const [dx, dy] of [[0, -7], [1, -7], [0, -8], [1, -8], [-1, -7], [0, -6]]) {
            put((x + dx + W) % W, y0 + dy, lit(col));
          }
        }
      }
    });
  }

  function cloudPicture(hour) {
    const { light, warm } = skyAt(hour);
    return picture((d, W) => {
      const put = (x, y, k) => {
        const i = (y * W + x) * 4;
        const v = 255 * Math.max(0.26, light) * k;
        d[i] = v;
        d[i + 1] = v * (1 - 0.1 * warm);
        d[i + 2] = v * (1 - 0.2 * warm);
        d[i + 3] = 225;
      };
      for (let n = 0; n < 16; n++) {
        const cx = Math.floor(hash(n, 3) * W);
        const cy = 50 + Math.floor(hash(n, 5) * 300);
        const cell = 12;
        const cols = 8 + Math.floor(hash(n, 6) * 18);
        for (let c = 0; c < cols; c++) {
          const t = 1 - Math.abs(c / cols - 0.5) * 2;
          const rows = 1 + Math.round(t * 3 * hash(c, n + 40));
          for (let r = 0; r < rows; r++) {
            for (let y = 0; y < cell; y++) {
              for (let x = 0; x < cell; x++) {
                put((cx + c * cell + x + W) % W, cy - r * cell + y, r === 0 && y > cell - 4 ? 0.8 : 1);
              }
            }
          }
        }
      }
    });
  }

  function starPicture() {
    const c = document.createElement('canvas');
    c.width = 640;
    c.height = 360;
    const ctx = c.getContext('2d');
    for (let i = 0; i < 170; i++) {
      ctx.fillStyle = `rgba(255, 255, 255, ${(0.35 + 0.65 * hash(i, 2)).toFixed(2)})`;
      ctx.fillRect(Math.floor(hash(i, 3) * 640), Math.floor(hash(i, 4) * 360), 1, 1);
    }
    return c.toDataURL('image/png');
  }

  function paint(host) {
    const now = new Date();
    const hour = now.getHours() + now.getMinutes() / 60;
    const sky = skyAt(hour);
    const rgb = (c) => `rgb(${c.join(' ')})`;
    host.style.setProperty('--mc-sky', `linear-gradient(${rgb(sky.top)}, ${rgb(sky.low)} 62%)`);
    const stars = host.querySelector('.mc-stars');
    stars.style.opacity = String(Math.max(0, Math.min(1, (0.62 - sky.light) * 3.4)));
    if (!stars.style.backgroundImage) stars.style.backgroundImage = `url(${starPicture()})`;
    const pictures = [
      [host.querySelector('.mc-land'), landPicture(hour)],
      [host.querySelector('.mc-clouds'), cloudPicture(hour)],
    ];
    for (const [el, c] of pictures) {
      let url = c.toDataURL('image/webp', 0.9);
      if (url.length > 1900000) {
        const half = document.createElement('canvas');
        half.width = c.width / 2;
        half.height = c.height / 2;
        half.getContext('2d').drawImage(c, 0, 0, half.width, half.height);
        url = half.toDataURL('image/png');
      }
      el.style.setProperty('--world', `url(${url})`);
    }
    const body = host.querySelector('.mc-sky-body');
    const s = sunAt(hour);
    body.dataset.body = s.body;
    body.style.left = `${(s.x * 100).toFixed(1)}%`;
    body.style.top = `${((1 - s.y) * 46 + 6).toFixed(1)}%`;
  }

  let host = null;
  let shown = -1;
  const sync = () => {
    const on = document.documentElement.dataset.theme === 'minecraft';
    if (!on) {
      host?.remove();
      host = null;
      shown = -1;
      return;
    }
    if (!host) {
      host = document.createElement('div');
      host.className = 'mc-world';
      host.setAttribute('aria-hidden', 'true');
      host.innerHTML = '<i class="mc-stars"></i><i class="mc-sky-body"></i><i class="mc-clouds"></i><i class="mc-land"></i>';
      document.body.prepend(host);
    }
    const quarter = Math.floor((new Date().getHours() * 60 + new Date().getMinutes()) / 15);
    if (quarter !== shown && !document.hidden) {
      shown = quarter;
      paint(host);
    }
  };
  sync();
  new MutationObserver(sync).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  setInterval(sync, 60000);
}

// ------------------------------------------------------------------ Stranding World (Timefall / Clear)
export function startStrandingWorld() {
  const src = (kind) => `/status/stranding-${kind}${window.innerWidth * Math.min(window.devicePixelRatio || 1, 2) > 1600 ? '' : '-small'}.webp`;

  function createLand() {
    const mkPic = (cls, aw, ah) => {
      const el = document.createElement('div');
      el.className = cls;
      return { el, aw, ah, asked: false };
    };
    const pics = {
      clear: mkPic('sd-pic', 3840, 2160),
      timefall: mkPic('sd-pic sd-pic-timefall', 1920, 823),
    };
    const rain = document.createElement('canvas');
    rain.className = 'sd-rain';
    const el = document.createElement('div');
    el.className = 'sd-land';
    el.append(pics.clear.el, pics.timefall.el, rain);

    let ground = 1e4;
    const place = (k) => {
      const p = pics[k];
      const W = window.innerWidth;
      const H = window.innerHeight;
      const s = Math.max(W / p.aw, H / p.ah);
      const b = { w: p.aw * s, h: p.ah * s, x: (W - p.aw * s) / 2, y: (H - p.ah * s) / 2 };
      Object.assign(p.el.style, { width: `${b.w}px`, height: `${b.h}px`, left: `${b.x}px`, top: `${b.y}px` });
      if (k === 'timefall') ground = b.y + 0.79 * b.h;
    };
    const ask = (k) => {
      const p = pics[k];
      if (p.asked) return;
      p.asked = true;
      const url = src(k);
      const img = new Image();
      img.onload = () => {
        p.aw = img.naturalWidth || p.aw;
        p.ah = img.naturalHeight || p.ah;
        place(k);
      };
      img.src = url;
      p.el.style.backgroundImage = `url("${url}")`;
    };

    const LAYERS = [
      { per: 1 / 3000, len: [9, 16], v: [430, 560], wd: 1, a: [0.26, 0.44], land: [0, 0], splash: 0 },
      { per: 1 / 6500, len: [26, 42], v: [780, 980], wd: 1.4, a: [0.34, 0.58], land: [0, 0.75], splash: 1 },
      { per: 1 / 36000, len: [80, 130], v: [1400, 1750], wd: 2.6, a: [0.24, 0.4], land: [0.55, 1], splash: 2 },
    ];
    let layers = [];
    const splashes = [];
    const streak = document.createElement('canvas');
    streak.width = 4;
    streak.height = 128;
    const sg = streak.getContext('2d');
    if (sg) {
      const gr = sg.createLinearGradient(0, 0, 0, 128);
      gr.addColorStop(0, 'rgba(196, 210, 224, 0)');
      gr.addColorStop(0.65, 'rgba(196, 210, 224, .5)');
      gr.addColorStop(0.93, 'rgba(236, 243, 250, 1)');
      gr.addColorStop(1, 'rgba(236, 243, 250, 0)');
      sg.fillStyle = gr;
      sg.fillRect(1, 0, 2, 128);
    }

    const spawn = (d, L, W, H, top) => {
      d.len = L.len[0] + Math.random() * (L.len[1] - L.len[0]);
      d.v = L.v[0] + Math.random() * (L.v[1] - L.v[0]);
      d.a = L.a[0] + Math.random() * (L.a[1] - L.a[0]);
      d.x = Math.random() * (W + H * 0.3);
      d.y = top ? -d.len - Math.random() * H * 0.2 : Math.random() * H;
      d.floor = L.splash && ground < H ? ground + (L.land[0] + Math.random() * (L.land[1] - L.land[0])) * (H - ground) : H + d.len;
    };

    const g = rain.getContext('2d');
    let blank = false;
    let shown = -1;
    const resize = () => {
      place('clear');
      place('timefall');
      const W = window.innerWidth;
      const H = window.innerHeight;
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      rain.width = Math.round(W * dpr);
      rain.height = Math.round(H * dpr);
      blank = false;
      layers = LAYERS.map((L) => Array.from({ length: Math.round(W * H * L.per) }, () => {
        const d = { x: 0, y: 0, len: 0, v: 0, a: 0, floor: 0 };
        spawn(d, L, W, H, false);
        return d;
      }));
      splashes.length = 0;
    };
    const lean = (t) => 0.15 + 0.05 * Math.sin(t * 0.11) + 0.05 * Math.max(0, Math.sin(t * 0.37 + 1)) ** 3;
    resize();

    return {
      el,
      resize,
      draw(t, dt, w) {
        if (w < 0.999) ask('clear');
        if (w > 0.001) ask('timefall');
        if (Math.abs(w - shown) > 0.005) {
          shown = w;
          pics.timefall.el.style.opacity = w.toFixed(3);
          el.style.setProperty('--timefall', w.toFixed(3));
        }
        if (!g) return;
        const W = window.innerWidth;
        const H = window.innerHeight;
        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        if (w < 0.02) {
          if (!blank) {
            g.setTransform(dpr, 0, 0, dpr, 0, 0);
            g.clearRect(0, 0, W, H);
            splashes.length = 0;
            blank = true;
          }
          return;
        }
        blank = false;
        const step = Math.min(dt, 0.05);
        const k = lean(t);
        const c = 1 / Math.hypot(1, k);
        const sn = k * c;
        g.setTransform(dpr, 0, 0, dpr, 0, 0);
        g.clearRect(0, 0, W, H);
        g.setTransform(dpr * c, dpr * sn, -dpr * sn, dpr * c, 0, 0);
        for (let li = 0; li < LAYERS.length; li++) {
          const L = LAYERS[li];
          const list = layers[li];
          const n = Math.round(list.length * w);
          for (let i = 0; i < n; i++) {
            const d = list[i];
            d.y += d.v * step;
            d.x -= d.v * step * k;
            if (d.y >= d.floor) {
              if (L.splash && splashes.length < 240) {
                const near = (d.floor - ground) / Math.max(1, H - ground);
                splashes.push({ x: d.x, y: d.floor, age: 0, s: L.splash * (0.55 + near * 0.9), a: d.a });
              }
              spawn(d, L, W, H, true);
            }
            const band = 0.45 + 0.55 * (0.5 + 0.5 * Math.sin(d.x * 0.004 + t * 0.8)) * (0.6 + 0.4 * Math.sin(d.x * 0.0013 - t * 0.21));
            g.globalAlpha = Math.min(1, d.a * w * band);
            g.drawImage(streak, d.x * c + d.y * sn - L.wd, -d.x * sn + d.y * c - d.len, L.wd * 2, d.len);
          }
        }
        g.setTransform(dpr, 0, 0, dpr, 0, 0);
        g.globalAlpha = 1;
        if (splashes.length) {
          g.lineWidth = 0.6;
          for (let i = splashes.length - 1; i >= 0; i--) {
            const sp = splashes[i];
            sp.age += step;
            const p = sp.age / 0.34;
            if (p >= 1) { splashes.splice(i, 1); continue; }
            const a = Math.min(1, sp.a * w * (1 - p) * (1 - p) * 0.8);
            g.strokeStyle = `rgba(214, 226, 238, ${a})`;
            g.beginPath();
            g.ellipse(sp.x, sp.y, sp.s * (1 + 5 * p), sp.s * (0.3 + 1.2 * p), 0, 0, Math.PI * 2);
            g.stroke();
            g.fillStyle = `rgba(226, 236, 246, ${a * 0.7})`;
            const up = sp.s * 7 * p * (1 - p);
            g.fillRect(sp.x - sp.s * 3 * p - 0.5, sp.y - up - 0.5, 1, 1);
            g.fillRect(sp.x + sp.s * 2.6 * p - 0.5, sp.y - up * 1.2 - 0.5, 1, 1);
          }
        }
      },
    };
  }

  let host = null;
  let land = null;
  let raf = 0;
  let last = 0;
  let weather = 1; // 1 = Timefall (rain), 0 = Clear valley
  const t0 = performance.now();
  const still = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  const frame = (ms) => {
    raf = requestAnimationFrame(frame);
    const dt = Math.min(0.05, last ? (ms - last) / 1000 : 0.016);
    last = ms;
    land?.draw((ms - t0) / 1000, dt, weather);
  };
  const stop = () => {
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
    last = 0;
  };
  const sync = () => {
    if (document.documentElement.dataset.theme !== 'stranding') {
      stop();
      host?.remove();
      host = null;
      land = null;
      return;
    }
    if (!host) {
      host = document.createElement('div');
      host.className = 'sd-world';
      host.setAttribute('aria-hidden', 'true');
      land = createLand();
      host.append(land.el);
      document.body.prepend(host);
    }
    if (document.hidden || still()) {
      stop();
      land?.draw(30, 0, weather);
    } else if (!raf) {
      raf = requestAnimationFrame(frame);
    }
  };

  let rt = 0;
  window.addEventListener('resize', () => {
    clearTimeout(rt);
    rt = window.setTimeout(() => {
      land?.resize();
      if (!raf) land?.draw(30, 0, weather);
    }, 120);
  });
  document.addEventListener('visibilitychange', sync);
  new MutationObserver(sync).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  sync();

  return {
    getWeather: () => (weather > 0.5 ? 'timefall' : 'clear'),
    toggleWeather: () => {
      weather = weather > 0.5 ? 0 : 1;
      if (!raf) land?.draw(30, 0, weather);
      return weather > 0.5 ? 'timefall' : 'clear';
    },
  };
}
