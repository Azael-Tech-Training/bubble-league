#!/usr/bin/env node
/**
 * Converts Bubble League generated chroma-keyed plates & sprites into clean RGBA WebP
 * assets using nano-banana-parallax's exportBasePlate, cleanRgbaLayer, and inspectAlphaBounds.
 */

import fsp from 'node:fs/promises';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
const require = createRequire(new URL('./nano-banana-parallax/scripts/package.json', import.meta.url));
const sharp = require('sharp');
import {
  exportBasePlate,
  cleanRgbaLayer,
  inspectAlphaBounds,
} from './nano-banana-parallax/scripts/layer_pipeline.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, '../..');
const WORK_DIR = path.join(__dirname, 'work');
const ASSETS_DIR = path.join(ROOT, 'web/static/assets');
const BRAIN_DIR = process.env.BUBBLE_ASSETS_SRC_DIR || path.join(__dirname, 'source');

function isKeyMatch(r, g, b, mode, tol) {
  if (mode === 'magenta') {
    // High R, low G, high B
    const dist = Math.hypot(255 - r, g, 255 - b);
    return dist < tol || (r > 185 && b > 185 && g < 110 && (r - g) > 85 && (b - g) > 85);
  }
  // green: low R, high G, low B
  const dist = Math.hypot(r, 255 - g, b);
  return dist < tol || (g > 165 && r < 115 && b < 115 && (g - r) > 65 && (g - b) > 65);
}

/**
 * Border-connected flood-fill chroma keying + edge despill so interior matching colors stay intact.
 */
async function chromaKeyToPng(srcPath, tmpPngPath, { mode = 'magenta', tol = 125 } = {}) {
  const { data, info } = await sharp(srcPath).ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  const { width, height } = info;
  const buf = Buffer.from(data);
  const visited = new Uint8Array(width * height);
  const bgMask = new Uint8Array(width * height);
  const queue = new Int32Array(width * height);
  let head = 0;
  let tail = 0;

  const tryPush = (x, y) => {
    const idx = y * width + x;
    if (visited[idx]) return;
    const p = idx * 4;
    if (isKeyMatch(buf[p], buf[p + 1], buf[p + 2], mode, tol)) {
      visited[idx] = 1;
      bgMask[idx] = 1;
      queue[tail++] = idx;
    }
  };

  for (let x = 0; x < width; x++) {
    tryPush(x, 0);
    tryPush(x, height - 1);
  }
  for (let y = 0; y < height; y++) {
    tryPush(0, y);
    tryPush(width - 1, y);
  }

  while (head < tail) {
    const cur = queue[head++];
    const x = cur % width;
    const y = (cur / width) | 0;
    if (x > 0) tryPush(x - 1, y);
    if (x + 1 < width) tryPush(x + 1, y);
    if (y > 0) tryPush(x, y - 1);
    if (y + 1 < height) tryPush(x, y + 1);
  }

  // Also punch out enclosed interior background pockets that strongly match the pure chroma key
  for (let i = 0; i < width * height; i++) {
    if (bgMask[i]) continue;
    const p = i * 4;
    if (isKeyMatch(buf[p], buf[p + 1], buf[p + 2], mode, tol * 0.72)) {
      bgMask[i] = 1;
    }
  }

  // Soft fringe erosion + color despill around boundary pixels
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const idx = y * width + x;
      const p = idx * 4;
      if (bgMask[idx]) {
        buf[p + 3] = 0;
        continue;
      }
      // Count 8-neighbors that are background
      let bgN = 0;
      for (let dy = -1; dy <= 1; dy++) {
        for (let dx = -1; dx <= 1; dx++) {
          if (dx === 0 && dy === 0) continue;
          const nx = x + dx;
          const ny = y + dy;
          if (nx >= 0 && nx < width && ny >= 0 && ny < height && bgMask[ny * width + nx]) {
            bgN++;
          }
        }
      }
      if (bgN > 0) {
        // Despill fringe
        if (mode === 'magenta') {
          const avg = Math.min(buf[p], buf[p + 2]);
          if (avg > buf[p + 1] + 25) {
            buf[p] = Math.min(buf[p], Math.round((buf[p] + buf[p + 1]) * 0.55));
            buf[p + 2] = Math.min(buf[p + 2], Math.round((buf[p + 2] + buf[p + 1]) * 0.55));
          }
        } else {
          const rbMax = Math.max(buf[p], buf[p + 2]);
          if (buf[p + 1] > rbMax + 20) {
            buf[p + 1] = rbMax;
          }
        }
        if (bgN >= 4) {
          buf[p + 3] = Math.round(buf[p + 3] * 0.45);
        } else if (bgN >= 2) {
          buf[p + 3] = Math.round(buf[p + 3] * 0.8);
        }
      }
    }
  }

  await fsp.mkdir(path.dirname(tmpPngPath), { recursive: true });
  await sharp(buf, { raw: { width, height, channels: 4 } }).png().toFile(tmpPngPath);
}

async function processSprite({ src, outRel, mode, size = 512, bleedRgb = [18, 28, 52] }) {
  const tmpPng = path.join(WORK_DIR, `${path.basename(outRel, '.webp')}.keyed.png`);
  const outPath = path.join(ASSETS_DIR, outRel);
  await chromaKeyToPng(src, tmpPng, { mode });
  await cleanRgbaLayer(tmpPng, outPath, {
    canvasSize: [size, size],
    bleedRgb,
    minNeighbors: 10,
    windowRadius: 4,
    quality: 90,
  });
  await inspectAlphaBounds(outPath);
}

async function renderSvgSprite(svg, outRel, size = 384) {
  const outPath = path.join(ASSETS_DIR, outRel);
  await fsp.mkdir(path.dirname(outPath), { recursive: true });
  await sharp(Buffer.from(svg))
    .resize(size, size, { fit: 'contain', background: { r: 0, g: 0, b: 0, alpha: 0 } })
    .webp({ quality: 92, alphaQuality: 100, exact: true })
    .toFile(outPath);
  console.log(`Rendered SVG sprite -> ${outRel}`);
}

async function main() {
  await fsp.mkdir(WORK_DIR, { recursive: true });

  // 1. Stage 3-plane parallax layers
  await exportBasePlate(
    path.join(BRAIN_DIR, 'stage_sky_scene_raw_1797986529373.jpg'),
    path.join(ASSETS_DIR, 'stages/sky-stadium/z-scene.webp'),
    { canvasSize: [1920, 1080], quality: 86 }
  );

  for (const layer of [
    { src: 'stage_sky_mid_raw_1797986539877.jpg', out: 'stages/sky-stadium/z-mid.webp', bleed: [28, 92, 168] },
    { src: 'stage_sky_near_raw_1797986570732.jpg', out: 'stages/sky-stadium/z-near.webp', bleed: [36, 128, 210] },
  ]) {
    const tmp = path.join(WORK_DIR, `${path.basename(layer.out, '.webp')}.keyed.png`);
    await chromaKeyToPng(path.join(BRAIN_DIR, layer.src), tmp, { mode: 'magenta', tol: 130 });
    const outPath = path.join(ASSETS_DIR, layer.out);
    await cleanRgbaLayer(tmp, outPath, {
      canvasSize: [1920, 1080],
      bleedRgb: layer.bleed,
      minNeighbors: 24,
      windowRadius: 7,
      quality: 88,
    });
    await inspectAlphaBounds(outPath);
  }

  // 2. 5 Rear-Isometric Characters
  const chars = [
    { id: 'fizz', file: 'char_fizz_idle_1797986525600.jpg', mode: 'magenta' },
    { id: 'blaze', file: 'char_blaze_idle_1797986535073.jpg', mode: 'green' },
    { id: 'gloop', file: 'char_gloop_idle_1797986542621.jpg', mode: 'magenta' },
    { id: 'volt', file: 'char_volt_idle_1797986558864.jpg', mode: 'magenta' },
    { id: 'puff', file: 'char_puff_idle_1797986568042.jpg', mode: 'green' },
  ];
  for (const ch of chars) {
    await processSprite({
      src: path.join(BRAIN_DIR, ch.file),
      outRel: `chars/${ch.id}/idle.webp`,
      mode: ch.mode,
      size: 512,
    });
  }

  // 3. Generated Item Icons (5 of 7)
  const items = [
    { id: 'border-bomb', file: 'item_border_bomb_1797986527395.jpg' },
    { id: 'health', file: 'item_health_1797986536840.jpg' },
    { id: 'row-bomb', file: 'item_row_bomb_1797986545472.jpg' },
    { id: 'col-bomb', file: 'item_col_bomb_1797986553203.jpg' },
    { id: 'square-bomb', file: 'item_square_bomb_1797986569970.jpg' },
  ];
  for (const it of items) {
    await processSprite({
      src: path.join(BRAIN_DIR, it.file),
      outRel: `items/${it.id}.webp`,
      mode: 'green',
      size: 384,
    });
  }

  // 4. Crisp Arcade Cartoon SVG->WebP for remaining 3 icons (matching dark-navy outline & cel-shaded style)
  await renderSvgSprite(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">
      <defs>
        <radialGradient id="wg" cx="35%" cy="30%" r="70%">
          <stop offset="0%" stop-color="#fff4b8"/>
          <stop offset="45%" stop-color="#ffbe2e"/>
          <stop offset="85%" stop-color="#ff5e99"/>
          <stop offset="100%" stop-color="#7c3aed"/>
        </radialGradient>
      </defs>
      <circle cx="128" cy="128" r="96" fill="url(#wg)" stroke="#14213d" stroke-width="14"/>
      <ellipse cx="92" cy="76" rx="34" ry="18" transform="rotate(-25 92 76)" fill="#ffffff" opacity="0.65"/>
      <path d="M97 96c0-20 15-34 34-34 20 0 35 13 35 31 0 15-9 23-20 30-8 5-10 9-10 17v4h-22v-6c0-15 6-24 18-31 8-5 12-9 12-15 0-8-6-13-14-13-9 0-14 6-14 17H97zm16 64h24v24h-24v-24z" fill="#ffffff" stroke="#14213d" stroke-width="10" stroke-linejoin="round"/>
      <polygon points="46,58 53,73 69,75 57,86 60,102 46,94 32,102 35,86 23,75 39,73" fill="#ffe45e" stroke="#14213d" stroke-width="7" stroke-linejoin="round"/>
      <polygon points="212,172 217,183 229,185 220,193 222,205 212,199 202,205 204,193 195,185 207,183" fill="#5ce1e6" stroke="#14213d" stroke-width="6" stroke-linejoin="round"/>
    </svg>`,
    'items/wildcard.webp',
    384
  );

  await renderSvgSprite(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">
      <defs>
        <linearGradient id="lg" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#ffd166"/>
          <stop offset="100%" stop-color="#f77f00"/>
        </linearGradient>
      </defs>
      <path d="M76 112V82c0-30 22-52 52-52s52 22 52 52v30h-26V82c0-15-11-26-26-26s-26 11-26 26v30H76z" fill="#cbd5e1" stroke="#14213d" stroke-width="14" stroke-linejoin="round"/>
      <rect x="46" y="106" width="164" height="120" rx="28" fill="url(#lg)" stroke="#14213d" stroke-width="14"/>
      <path d="M68 124h120" stroke="#fff3c4" stroke-width="10" stroke-linecap="round" opacity="0.75"/>
      <circle cx="128" cy="156" r="18" fill="#14213d"/>
      <path d="M119 164l-6 34h30l-6-34z" fill="#14213d"/>
      <path d="M36 146L220 202M220 146L36 202" stroke="#14213d" stroke-width="16" stroke-linecap="round" opacity="0.25"/>
    </svg>`,
    'items/disable-lock.webp',
    384
  );

  await renderSvgSprite(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">
      <defs>
        <radialGradient id="eg" cx="50%" cy="50%" r="55%">
          <stop offset="0%" stop-color="#ffffff"/>
          <stop offset="35%" stop-color="#ffe66d"/>
          <stop offset="72%" stop-color="#ff6b35"/>
          <stop offset="100%" stop-color="#e63946"/>
        </radialGradient>
      </defs>
      <polygon points="128,16 156,74 218,44 188,104 244,132 184,158 214,218 152,188 128,244 102,188 42,216 72,158 14,130 72,102 44,44 104,74" fill="url(#eg)" stroke="#14213d" stroke-width="13" stroke-linejoin="round"/>
      <polygon points="128,58 144,98 188,88 160,124 196,154 148,154 128,196 108,154 60,154 96,124 68,88 112,98" fill="#fff8c9"/>
      <circle cx="46" cy="96" r="14" fill="#ffe66d" stroke="#14213d" stroke-width="7"/>
      <circle cx="212" cy="92" r="12" fill="#ff9f1c" stroke="#14213d" stroke-width="7"/>
      <circle cx="198" cy="202" r="11" fill="#ffffff" stroke="#14213d" stroke-width="6"/>
    </svg>`,
    'vfx/explosion.webp',
    512
  );

  console.log('\nAll Bubble League WebP assets processed cleanly!');
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
