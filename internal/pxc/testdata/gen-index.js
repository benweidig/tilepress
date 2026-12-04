// Regenerates index.coix with CrossInk's browser encoder.
// Usage: CROSSINK=/workspace/crossink node gen-index.js
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const source = fs.readFileSync(path.join(process.env.CROSSINK, 'web/pages/files.js'), 'utf8');
vm.runInThisContext(source.slice(source.indexOf('function crossInkCrc32('), source.indexOf('async function buildCrossInkPxc(')));
const manifest = new TextEncoder().encode(fs.readFileSync(path.join(__dirname, 'index-manifest.json'), 'utf8'));
const entries = JSON.parse(new TextDecoder().decode(manifest)).images;
fs.writeFileSync(path.join(__dirname, 'index.coix'), buildCrossInkImageIndex(manifest, entries));
