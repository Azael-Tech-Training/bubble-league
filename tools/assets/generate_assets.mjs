#!/usr/bin/env node
/**
 * Bubble League asset generator powered by google-gemini/demolab's nano-banana-parallax pipeline.
 *
 * Usage:
 *   GEMINI_API_KEY="..." node tools/assets/generate_assets.mjs [all|stage|chars|items|vfx]
 */

import fsp from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';
import {
  generateImage,
  exportBasePlate,
  cleanRgbaLayer,
  inspectAlphaBounds,
} from './nano-banana-parallax/scripts/layer_pipeline.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(__dirname, '../..');
const WORK_DIR = path.join(__dirname, 'work');
const ASSETS_DIR = path.join(ROOT, 'web/static/assets');

const STYLE_ANCHOR =
  'Vibrant stylized 2.5D arcade cartoon game illustration for Bubble League: bold clean dark-navy ink outlines, glossy vinyl-and-soap-bubble specular highlights, cel-shaded warm sunny stadium lighting, playful saturated palette, crisp readable silhouettes, zero text or letters unless explicitly requested.';

async function exists(filePath) {
  try {
    await fsp.access(filePath);
    return true;
  } catch {
    return false;
  }
}

async function generateSprite({ id, outRel, prompt, refPaths = [], size = '1K', exportSize = 512, bleedRgb = [18, 28, 52] }) {
  const rawPath = path.join(WORK_DIR, `${id}.raw.png`);
  const outPath = path.join(ASSETS_DIR, outRel);
  if (await exists(outPath)) {
    console.log(`[skip] ${outRel} already exists`);
    return { rawPath, outPath };
  }

  await generateImage(prompt, rawPath, refPaths, {
    aspectRatio: '1:1',
    imageSize: size,
    thinkingLevel: 'medium',
    background: 'transparent',
  });

  // Clean RGBA at square sprite dimensions and trim-pad cleanly into exportSize x exportSize
  const cleanedPath = path.join(WORK_DIR, `${id}.clean.webp`);
  await cleanRgbaLayer(rawPath, cleanedPath, {
    canvasSize: [exportSize, exportSize],
    bleedRgb,
    minNeighbors: 12,
    windowRadius: 5,
    quality: 90,
  });

  await fsp.mkdir(path.dirname(outPath), { recursive: true });
  await fsp.copyFile(cleanedPath, outPath);
  await inspectAlphaBounds(outPath);
  return { rawPath, outPath };
}

async function generateStage() {
  console.log('\n=== Generating Stage: Sky Bubble Stadium (3-plane parallax) ===');
  const stageDir = path.join(ASSETS_DIR, 'stages/sky-stadium');
  await fsp.mkdir(stageDir, { recursive: true });

  // 1. z-scene (opaque 4K base plate)
  const sceneRaw = path.join(WORK_DIR, 'stage-sky-scene.raw.png');
  const sceneOut = path.join(stageDir, 'z-scene.webp');
  if (!(await exists(sceneOut))) {
    await generateImage(
      `${STYLE_ANCHOR} Full-bleed 16:9 background environment plate of a cheerful floating Sky Bubble Stadium high above bright fluffy white cumulus clouds under a crisp cerulean-to-aqua sky. In the upper far distance sit curved cartoon white-and-coral stadium grandstands with colorful triangular pennant banners and giant iridescent floating bubbles drifting upward. Keep the lower-center 65% of the frame a wide, calm, softly lit open stadium floor/sky basin with clean low-detail open space so an isometric game board placed on top reads effortlessly. No game grid, no characters, no text, no UI.`,
      sceneRaw,
      [],
      {
        aspectRatio: '16:9',
        imageSize: '2K',
        thinkingLevel: 'medium',
        background: 'opaque',
      }
    );
    await exportBasePlate(sceneRaw, sceneOut, { canvasSize: [1920, 1080], quality: 86 });
  } else {
    console.log('[skip] stages/sky-stadium/z-scene.webp already exists');
  }

  // 2. z-mid (transparent midground stadium arches/pylons on outer flanks)
  const midRaw = path.join(WORK_DIR, 'stage-sky-mid.raw.png');
  const midOut = path.join(stageDir, 'z-mid.webp');
  if (!(await exists(midOut))) {
    await generateImage(
      `${STYLE_ANCHOR} Transparent 16:9 midground parallax cutout matching the reference Sky Bubble Stadium style and lighting. Place curved glossy white-and-cyan arcade stadium railing arches, glowing bubble-lamp pylons, and clusters of colorful cheer balloons ONLY along the far left 20% edge and far right 20% edge, bled cleanly off the left, right, and bottom edges. Keep the entire central 60% and top center completely empty and 100% transparent alpha so the arena board stays unobstructed. No background sky, no text.`,
      midRaw,
      (await exists(sceneRaw)) ? [sceneRaw] : [],
      {
        aspectRatio: '16:9',
        imageSize: '2K',
        thinkingLevel: 'medium',
        background: 'transparent',
      }
    );
    await cleanRgbaLayer(midRaw, midOut, {
      canvasSize: [1920, 1080],
      bleedRgb: [28, 92, 168],
      minNeighbors: 35,
      windowRadius: 8,
      quality: 88,
    });
    await inspectAlphaBounds(midOut);
  } else {
    console.log('[skip] stages/sky-stadium/z-mid.webp already exists');
  }

  // 3. z-near (transparent near-lens corner bubble framing)
  const nearRaw = path.join(WORK_DIR, 'stage-sky-near.raw.png');
  const nearOut = path.join(stageDir, 'z-near.webp');
  if (!(await exists(nearOut))) {
    await generateImage(
      `${STYLE_ANCHOR} Transparent 16:9 near-camera foreground parallax frame matching the reference Sky Bubble Stadium lighting. Place oversized glossy rainbow-sheen cartoon soap bubbles and soft floating confetti clusters ONLY tucked tight in the bottom-left and bottom-right corners (bleeding off the outer bottom and side edges). Keep the entire middle 80% and upper frame 100% empty transparent alpha. No text, no solid walls blocking the center.`,
      nearRaw,
      (await exists(sceneRaw)) ? [sceneRaw] : [],
      {
        aspectRatio: '16:9',
        imageSize: '2K',
        thinkingLevel: 'medium',
        background: 'transparent',
      }
    );
    await cleanRgbaLayer(nearRaw, nearOut, {
      canvasSize: [1920, 1080],
      bleedRgb: [36, 128, 210],
      minNeighbors: 25,
      windowRadius: 7,
      quality: 88,
    });
    await inspectAlphaBounds(nearOut);
  } else {
    console.log('[skip] stages/sky-stadium/z-near.webp already exists');
  }
}

const CHARACTERS = [
  {
    id: 'fizz',
    desc: 'Fizz, a chubby glossy sky-blue bubble-drop cartoon mascot wearing oversized bright yellow headphones and a sleek white mini jetpack with twin cyan bubble nozzles on its back, white sneakers',
  },
  {
    id: 'blaze',
    desc: 'Blaze, an energetic crimson-red cartoon fox-imp athlete with a bright flame-tipped tail curling upward, a backwards yellow racing cap on its head, a sporty numberless orange-white jersey back, and chunky white sneakers',
  },
  {
    id: 'gloop',
    desc: 'Gloop, a cheerful glossy lime-green jelly slime cartoon knight wearing a tilted shiny mini golden crown on top and a cute round riveted wooden buckler shield strapped cleanly to its back',
  },
  {
    id: 'volt',
    desc: 'Volt, a plump sunny-yellow round cartoon robot duck-chick with a glowing cyan lightning-bolt tail antenna and twin compact metallic blue booster wings folded on its back',
  },
  {
    id: 'puff',
    desc: 'Puff, a fluffy pastel-lavender cloud-cat cartoon hero wearing a bright magenta cape with a bold yellow star emblem printed on the back and a tiny floating golden halo ring above its ears',
  },
];

async function generateCharacters() {
  console.log('\n=== Generating 5 Rear-Isometric Characters (idle + hit) ===');
  const stageRef = path.join(WORK_DIR, 'stage-sky-scene.raw.png');
  const baseRefs = (await exists(stageRef)) ? [stageRef] : [];

  for (const ch of CHARACTERS) {
    const idlePrompt = `${STYLE_ANCHOR} Single full-body game character sprite of ${ch.desc}. Camera angle: elevated 3/4 REAR isometric view (around 35 degrees above, looking at the BACK of the character as it faces forward-up into the game board). Dynamic bouncy ready stance, feet firmly centered near the lower-center with generous clean transparent margin around all sides, NO ground shadow, NO pedestal, NO tile, pure transparent background.`;
    const { rawPath: idleRaw } = await generateSprite({
      id: `char-${ch.id}-idle`,
      outRel: `chars/${ch.id}/idle.webp`,
      prompt: idlePrompt,
      refPaths: baseRefs,
      exportSize: 512,
    });

    const hitRefs = (await exists(idleRaw)) ? [idleRaw] : baseRefs;
    const hitPrompt = `${STYLE_ANCHOR} Same exact character from the reference image (${ch.desc}), kept at the exact same elevated 3/4 REAR isometric back-facing angle and proportions, now in a funny cartoon startled knockback HIT pose (leaning back slightly with tiny white comic impact stars popping around its head/shoulders). Pure transparent background, NO ground shadow, NO pedestal, NO text.`;
    await generateSprite({
      id: `char-${ch.id}-hit`,
      outRel: `chars/${ch.id}/hit.webp`,
      prompt: hitPrompt,
      refPaths: hitRefs,
      exportSize: 512,
    });
  }
}

const ITEMS = [
  {
    id: 'border-bomb',
    desc: 'a chunky cartoon square-ring perimeter bomb emblem: dark glossy navy-metallic square frame studded with four glowing coral-red lit fuses and crackling orange sparks at the corners, centered icon',
  },
  {
    id: 'health',
    desc: 'a glossy ruby-pink cartoon heart glowing inside a shiny translucent iridescent soap bubble with a crisp white sparkle highlight, centered game power-up icon',
  },
  {
    id: 'row-bomb',
    desc: 'a playful cartoon double-headed horizontal arcade rocket-bomb pointing left and right with fiery orange-and-gold directional blast chevrons on both horizontal sides, centered icon',
  },
  {
    id: 'col-bomb',
    desc: 'a playful cartoon double-headed vertical arcade rocket-bomb pointing straight up and down with glowing electric-cyan directional blast chevrons at top and bottom, centered icon',
  },
  {
    id: 'square-bomb',
    desc: 'a chunky glossy deep-purple cartoon mega-bomb sphere with a bright lit gold fuse surrounded by a glowing square 3x3 shockwave energy ring, centered game icon',
  },
  {
    id: 'wildcard',
    desc: 'a shimmering rainbow-gold glossy cartoon mystery orb featuring a bold chunky white question mark (?) in the center surrounded by tiny celebratory stars and mini bubbles, centered icon',
  },
  {
    id: 'disable-lock',
    desc: 'a heavy chunky cartoon arcade padlock in glossy brushed steel and bright hazard-amber accents with crossed glowing barrier chains around it, centered game icon',
  },
];

async function generateItems() {
  console.log('\n=== Generating 7 Cell Item Icons ===');
  const stageRef = path.join(WORK_DIR, 'stage-sky-scene.raw.png');
  const refs = (await exists(stageRef)) ? [stageRef] : [];

  for (const item of ITEMS) {
    await generateSprite({
      id: `item-${item.id}`,
      outRel: `items/${item.id}.webp`,
      prompt: `${STYLE_ANCHOR} Clean standalone arcade game item badge icon depicting ${item.desc}. Centered with comfortable transparent margin on all edges, bold readable silhouette even at small sizes, pure transparent background, NO box card background, NO drop shadow.`,
      refPaths: refs,
      exportSize: 384,
    });
  }
}

async function generateVfx() {
  console.log('\n=== Generating VFX Sprites ===');
  const stageRef = path.join(WORK_DIR, 'stage-sky-scene.raw.png');
  const refs = (await exists(stageRef)) ? [stageRef] : [];

  await generateSprite({
    id: 'vfx-explosion',
    outRel: 'vfx/explosion.webp',
    prompt: `${STYLE_ANCHOR} Dynamic stylized cartoon arcade explosion burst VFX sprite: bright golden-white star flash core, chunky saturated orange-and-coral comic blast spikes, and playful puffy smoke/bubble rings bursting symmetrically outward. Pure transparent background, centered with generous margin, NO text.`,
    refPaths: refs,
    exportSize: 512,
  });
}

async function main() {
  const target = (process.argv[2] || 'all').toLowerCase();
  await fsp.mkdir(WORK_DIR, { recursive: true });

  if (target === 'stage' || target === 'all') await generateStage();
  if (target === 'chars' || target === 'all') await generateCharacters();
  if (target === 'items' || target === 'all') await generateItems();
  if (target === 'vfx' || target === 'all') await generateVfx();

  console.log('\nDone generating Bubble League assets!');
}

main().catch((err) => {
  console.error(err?.stack || err);
  process.exit(1);
});
