const path = require('node:path');
const { colord, extend } = require('colord');
const names = require('colord/plugins/names');
const a11y = require('colord/plugins/a11y');
const icons = require('./icons.json');

extend([names, a11y]);

// Each entry pairs the SDK's serialized value with a Wox catalog name. Deprecated
// aliases share values, including when extensions persist them in local storage.
const catalog = new Map(Object.values(icons));
// Paste has no dedicated SDK symbol. Keep the Wox action default private.
catalog.set('wox-action:paste', 'action.paste');
const values = Object.fromEntries(Object.entries(icons).map(([key, [value]]) => [key, value]));
const Icon = new Proxy(Object.freeze(values), {
  get: (target, key) => typeof key === 'string' && !Object.hasOwn(target, key) ? 'wox-icon:' + key : target[key]
});
const Color = Object.freeze({
  Blue: 'raycast-blue', Green: 'raycast-green', Magenta: 'raycast-magenta', Orange: 'raycast-orange',
  Purple: 'raycast-purple', Red: 'raycast-red', Yellow: 'raycast-yellow',
  PrimaryText: 'raycast-primary-text', SecondaryText: 'raycast-secondary-text'
});

const palette = {
  [Color.Blue]: ['#0066cc', '#64b5ff'], [Color.Green]: ['#16713c', '#52d986'],
  [Color.Magenta]: ['#b2177b', '#ff68c8'], [Color.Orange]: ['#a34900', '#ffa34d'],
  [Color.Purple]: ['#7838c4', '#c596ff'], [Color.Red]: ['#c42b28', '#ff6961'],
  [Color.Yellow]: ['#866000', '#ffd54a'], [Color.PrimaryText]: ['#161616', '#ffffff'],
  [Color.SecondaryText]: ['#585858', '#b6b6b6']
};

// Only normalized hex values cross the host boundary. Explicit swatches can
// disable adjustment, while unreadable raw tints are moved toward the foreground.
function resolveColor(value, dark) {
  if (!value) return '';
  const dynamic = typeof value === 'object';
  const raw = dynamic ? (dark ? value.dark : value.light) : value;
  if (typeof raw !== 'string') return '';
  if (Object.hasOwn(palette, raw)) return palette[raw][dark ? 1 : 0];
  let color = colord(raw);
  if (!color.isValid()) return '';
  if (value.adjustContrast !== false) {
    const background = dark ? '#292929' : '#f5f5f5';
    for (let i = 0; i < 12 && color.contrast(background) < 3; i++) {
      color = dark ? color.lighten(0.06) : color.darken(0.06);
    }
  }
  return color.toHex();
}

// Match the whole value so filenames containing emoji still resolve as image assets.
const emojiPattern = /^(?:\p{Extended_Pictographic}[\uFE0E\uFE0F]?\p{Emoji_Modifier}?(?:\u200D\p{Extended_Pictographic}[\uFE0E\uFE0F]?\p{Emoji_Modifier}?)*(?:[\u{E0020}-\u{E007E}]+\u{E007F})?|\p{Regional_Indicator}{2}|[0-9#*]\uFE0F?\u20E3)$/u;

function resolveImage(value, config) {
  if (!value) return {};
  const paint = resolveColor(value.tintColor, config.dark);
  let source = value.source ?? value;
  if (typeof source === 'object' && typeof source.fileIcon === 'string') {
    return source.fileIcon ? { ImageType: 'fileicon', ImageData: source.fileIcon } : {};
  }
  if (typeof source === 'object') source = config.dark ? source.dark : source.light;
  if (!source || typeof source !== 'string') return {};
  // Older Wox values used a private prefix. Unknown future names must never
  // be interpreted as filenames in the extension's asset directory.
  const legacy = source.startsWith('wox-icon:');
  const name = catalog.get(legacy ? Icon[source.slice(9)] : source);
  if (name || legacy) return { ImageType: 'raycast', ImageData: (name || '') + paint };
  // Keep asset paths, URLs and data intact. The private adapter strips the
  // optional paint suffix before forwarding the image to the Wox loader.
  if (/^https?:/.test(source)) return { ImageType: 'url' + paint, ImageData: source };
  if (/^data:/.test(source)) {
    if (/^data:image\/svg\+xml[^,]*,/i.test(source) && !/;base64,/i.test(source)) {
      try {
        const svg = decodeURIComponent(source.slice(source.indexOf(',') + 1));
        source = 'data:image/svg+xml;base64,' + Buffer.from(svg).toString('base64');
      } catch {
        return {};
      }
    }
    return { ImageType: 'base64' + paint, ImageData: source };
  }
  if (emojiPattern.test(source)) return { ImageType: 'emoji', ImageData: source };
  return { ImageType: 'absolute' + paint, ImageData: path.isAbsolute(source) ? source : path.join(config.assetsPath, source) };
}

module.exports = { Icon, Color, resolveColor, resolveImage };
