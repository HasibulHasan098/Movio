/* Small React bridge so the vanilla-DOM app can use only icon-tree-animate icons.
   Put data-icon="play" on any element; this module hydrates it with the real
   per-icon Lottie component and keeps dynamic renders in sync. */
import React from 'react';
import { createRoot } from 'react-dom/client';
import { EuthIcon } from './euth-icons.js';

import Play from 'icon-tree-animate/icons/play';
import Pause from 'icon-tree-animate/icons/pause';
import Next from 'icon-tree-animate/icons/next';
import Previous from 'icon-tree-animate/icons/previous';
import Back10 from 'icon-tree-animate/icons/backward-10-seconds';
import Forward10 from 'icon-tree-animate/icons/forward-10-seconds';
import VolumeHigh from 'icon-tree-animate/icons/volume-high';
import VolumeMute from 'icon-tree-animate/icons/volume-mute';
import Settings from 'icon-tree-animate/icons/settings';
import Close from 'icon-tree-animate/icons/close-circle';
import Check from 'icon-tree-animate/icons/check';
import Star from 'icon-tree-animate/icons/star';
import Add from 'icon-tree-animate/icons/add';
import ArrowLeft from 'icon-tree-animate/icons/arrow-left';
import ArrowRight from 'icon-tree-animate/icons/arrow-right';
import Speed from 'icon-tree-animate/icons/speedometer';
import Subtitle from 'icon-tree-animate/icons/subtitle';
import Maximize from 'icon-tree-animate/icons/maximize';
import Cast from 'icon-tree-animate/icons/mirroring-screen';
import Pip from 'icon-tree-animate/icons/screenmirroring';
import Lock from 'icon-tree-animate/icons/lock';
import Unlock from 'icon-tree-animate/icons/unlock';
import Menu from 'icon-tree-animate/icons/menu';
import Video from 'icon-tree-animate/icons/video';
import Dot from 'icon-tree-animate/icons/polkadot-dot';
import Refresh from 'icon-tree-animate/icons/refresh-circle';
import PlayCircle from 'icon-tree-animate/icons/play-circle';
import Link from 'icon-tree-animate/icons/link';
import More from 'icon-tree-animate/icons/more-circle';

const ICONS = {
  play: Play, pause: Pause, next: Next, previous: Previous,
  back10: Back10, forward10: Forward10, volumeHigh: VolumeHigh, volumeMute: VolumeMute,
  settings: Settings, close: Close, check: Check, star: Star, add: Add,
  arrowLeft: ArrowLeft, arrowRight: ArrowRight, speed: Speed, subtitle: Subtitle,
  maximize: Maximize, cast: Cast, pip: Pip, lock: Lock, unlock: Unlock,
  menu: Menu, video: Video, dot: Dot, refresh: Refresh, playCircle: PlayCircle,
  link: Link, more: More
};

const roots = new Map();

function render(el) {
  const name = el.dataset.icon;
  const eName = el.dataset.eicon;
  const Comp = eName ? EuthIcon : ICONS[name];
  if (!Comp) return;
  let root = roots.get(el);
  if (!root) {
    root = createRoot(el);
    roots.set(el, root);
  }
  const mode = el.dataset.mode || (name === 'refresh' ? 'loop' : 'static');
  const size = Number(el.dataset.size) || 20;
  const color = el.dataset.color || 'currentColor';
  root.render(eName
    ? React.createElement(EuthIcon, { name: eName, size, color })
    : React.createElement(Comp, { size, color, mode }));
  el.dataset.iconHydrated = '1';
}

const ICON_SEL = '[data-icon],[data-eicon]';
const FRESH_SEL = '[data-icon]:not([data-icon-hydrated]),[data-eicon]:not([data-icon-hydrated])';

function mount(node) {
  if (!node || node.nodeType !== 1) return;
  if (node.matches?.(FRESH_SEL)) render(node);
  node.querySelectorAll?.(FRESH_SEL).forEach(render);
}

function unmount(node) {
  if (!node || node.nodeType !== 1) return;
  const drop = el => {
    const root = roots.get(el);
    if (!root) return;
    roots.delete(el);
    queueMicrotask(() => { try { root.unmount(); } catch {} });
  };
  if (node.matches?.(ICON_SEL)) drop(node);
  node.querySelectorAll?.(ICON_SEL).forEach(drop);
}

export function setIcon(el, name, mode) {
  if (!el) return;
  const target = el.matches?.(ICON_SEL) ? el : el.querySelector(ICON_SEL);
  if (!target) return;
  if (target.dataset.eicon) {
    target.dataset.eicon = name;
    delete target.dataset.icon;
  } else target.dataset.icon = name;
  if (mode) target.dataset.mode = mode;
  render(target);
}

export function setEIcon(el, name) {
  if (!el) return;
  const target = el.matches?.(ICON_SEL) ? el : el.querySelector(ICON_SEL);
  if (!target) return;
  delete target.dataset.icon;
  target.dataset.eicon = name;
  render(target);
}

export function hydrateIcons(root = document) {
  mount(root);
}

if (typeof document !== 'undefined' && document.body) {
  hydrateIcons(document);
  new MutationObserver(mutations => {
    for (const m of mutations) {
      m.addedNodes?.forEach(mount);
      m.removedNodes?.forEach(unmount);
      if (m.type === 'attributes' && m.target?.dataset?.iconHydrated) render(m.target);
    }
  }).observe(document.body, {
    childList: true, subtree: true,
    attributes: true, attributeFilter: ['data-icon', 'data-eicon', 'data-mode', 'data-size', 'data-color']
  });
}
