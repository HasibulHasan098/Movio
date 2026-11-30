/* Branded loading overlay powered by icon-tree-animate's Lottie icons. */
import React from 'react';
import { createRoot } from 'react-dom/client';
import RefreshIcon from 'icon-tree-animate/icons/refresh-circle';
import PlayIcon from 'icon-tree-animate/icons/play-circle';

let host, root, visible = false;

function View({ text, detail, mode }) {
  const Glyph = mode === 'play' ? PlayIcon : RefreshIcon;
  return React.createElement('div', { className: 'mv-loader', role: 'status', 'aria-live': 'polite' },
    React.createElement('div', { className: 'mv-loader-card' },
      React.createElement('div', { className: 'mv-loader-icon' },
        React.createElement(Glyph, { size: 76, color: '#ff453a', mode: 'loop' })),
      React.createElement('b', null, 'Movio'),
      React.createElement('span', { className: 'mv-loader-text' }, text || 'Loading…'),
      React.createElement('span', { className: 'mv-loader-detail' }, detail || ''),
      React.createElement('div', { className: 'mv-loader-bar' }, React.createElement('i'))
    ));
}

function ensure() {
  if (host) return;
  host = document.createElement('div');
  host.id = 'mv-loader-host';
  document.body.append(host);
  root = createRoot(host);
}

function render(text, detail, mode) {
  ensure();
  root.render(React.createElement(View, { text, detail, mode }));
}

export function showLoading(text = 'Loading…', detail = '', mode = 'refresh') {
  visible = true;
  render(text, detail, mode);
}

export function updateLoading(text, detail = '', mode) {
  if (!visible) return showLoading(text, detail, mode);
  render(text, detail, mode || 'refresh');
}

export function hideLoading() {
  visible = false;
  if (root) root.render(null);
}
