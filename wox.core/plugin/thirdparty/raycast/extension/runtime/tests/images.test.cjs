const { test } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const { Icon, Color, resolveImage, resolveColor } = require('../src/images.cjs');

const config = { assetsPath: path.resolve('assets'), dark: true };

test('SDK icon aliases, persisted values and legacy symbols resolve without asset lookups', () => {
  assert.equal(Object.keys(Icon).length, 563);
  assert.equal(Icon.CopyClipboard, Icon.Clipboard);
  assert.equal(Icon.CircleFilled, 'circle-filled-16');
  for (const [key, value] of Object.entries(Icon)) {
    const image = resolveImage(value, config);
    assert.equal(image.ImageType, 'raycast', key);
    assert.ok(image.ImageData, key);
    assert.deepEqual(resolveImage('wox-icon:' + key, config), image);
  }
  assert.equal(resolveImage(Icon.UnreleasedSymbol, config).ImageData, '');
  assert.equal(resolveImage('🧭', config).ImageType, 'emoji');
  assert.equal(resolveImage('🧭.png', config).ImageType, 'absolute');
});

test('dynamic colors, CSS notation, alpha and contrast opt-out', () => {
  const shade = { dark: '#000', light: '#fff', adjustContrast: false };
  assert.equal(resolveColor(shade, true), '#000000');
  assert.equal(resolveColor(shade, false), '#ffffff');
  assert.notEqual(resolveColor('#000', true), '#000000');
  assert.notEqual(resolveColor('#fff', false), '#ffffff');
  assert.equal(resolveColor('rgba(0,255,0,0.5)', true), '#00ff0080');
  assert.equal(resolveColor('hsl(120,100%,50%)', true), '#00ff00');
  assert.equal(resolveColor('lime', true), '#00ff00');
  assert.equal(resolveColor('url(invalid)', false), '');
  for (const color of Object.values(Color)) {
    assert.match(resolveColor(color, false), /^#[0-9a-f]{6}$/);
    assert.notEqual(resolveColor(color, true), resolveColor(color, false));
  }
});

test('template tint preserves image locations, data URLs and themed sources', () => {
  const paint = source => resolveImage({ source, tintColor: '#0f0' }, config);
  assert.deepEqual(paint({ light: 'a.png', dark: 'b.png' }), {
    ImageType: 'absolute#00ff00', ImageData: path.join(config.assetsPath, 'b.png')
  });
  const url = 'https://example.org/test.png#anchor';
  assert.deepEqual(paint(url), { ImageType: 'url#00ff00', ImageData: url });
  const data = paint('data:image/svg+xml,%3Csvg%2F%3E');
  assert.equal(data.ImageType, 'base64#00ff00');
  assert.equal(Buffer.from(data.ImageData.split(',')[1], 'base64').toString(), '<svg/>');
  assert.deepEqual(paint('data:image/svg+xml,%zz'), {});
});
