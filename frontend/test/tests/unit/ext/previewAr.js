import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;

win.TextDecoder = win.TextDecoder || global.TextDecoder;
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-ar.js');
const overlay = doc.getElementById('pv-overlay') || dom('#pv-overlay')[0];

const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const text = selector => dom(selector).text();
const texts = selector => dom(selector).map(el => el.textContent.trim());
const base64 = (...bytes) => win.btoa(String.fromCharCode(...bytes));

// shows a list with one archive and opens it, answer is what the server sends
const open = async (answer, lang = 'en') => {
    server.request = async () => answer;
    doc.body.innerHTML = `<ul id="items"></ul><select id="langs"><option value="${lang}" selected></option></select>`;
    doc.body.appendChild(overlay);
    const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
    const item = {label: 'x.zip', type: 'ar-zip', absHref: '/x.zip', size: 1000, icon: 'x.svg', $view};
    $view[0]._item = item;
    event.pub('view.changed', [item], []);
    $view.find('a')[0].click();
    await wait(5);
};

const zip = (entries, more = {}) => ({ar: {format: 'zip', total: entries.length, entries, ...more}});

// the visible tree: folders end with a slash, the depth is shown by spaces
const tree = ($el = dom('.ar-tree')[0], depth = 0) => [...$el.children].flatMap(el => {
    const name = el.querySelector('.ar-name').textContent;
    const line = ' '.repeat(depth) + name;
    return el.localName === 'details' ? [`${line}/${el.open ? '' : ' closed'}`, ...tree(el.querySelector('.ar-sub'), depth + 1)] : [line];
});

test('ext.preview-ar shows the files in their folders', async () => {
    await open(zip([
        {name: 'b/file10.txt', size: 3000},
        {name: 'b/file9.txt', size: 2000},
        {name: 'z.txt', size: 5},
        {name: 'b/', size: 0, dir: true, time: 1798131988},
        {name: './a//deep/er/x', size: -1},
        {name: 'empty/', size: 0, dir: true},
        {name: '../up', size: 1, enc: true}
    ]));
    assert.equal(text('.pkg-name'), 'x.zip');
    assert.deepEqual(tree(), ['../', ' up', 'a/', ' deep/', '  er/', '   x', 'b/', ' file9.txt', ' file10.txt', 'empty/', 'z.txt']);
    assert.equal(text('.pkg-version').replace(/\s+/g, ' ').trim(), '5 files6 folders', 'with folders that have no entry');
    assert.deepEqual(texts('.pkg-badges span'), ['ZIP', 'password']);
    assert.deepEqual(texts('.pkg-fields dt'), ['Size', 'Unpacked size']);
    assert.deepEqual(texts('.pkg-fields dd'), ['1 KB', '5 KB']);
    const sizes = texts('.ar-size');
    assert.equal(sizes[6], '5 KB', 'a folder has the size of its files');
    assert.equal(sizes[5], '', 'unknown');
    assert.equal(dom('.ar-note').length, 0);
    preview.exit();
});

test('ext.preview-ar starts with closed folders in large archives', async () => {
    const names = [...Array(30).keys()].map(i => `top/dir${i % 2}/file${i}`);
    await open(zip(names.map(name => ({name, size: 1}))));
    const lines = tree();
    assert.equal(lines[0], 'top/', 'the only one is open');
    assert.deepEqual(lines.filter(line => line.includes('/')), ['top/', ' dir0/ closed', ' dir1/ closed']);
    preview.exit();
});

test('ext.preview-ar shows only the number of too many files', async () => {
    await open({ar: {format: '7z', total: 1515}});
    assert.equal(text('.ar-number'), (1515).toLocaleString());
    assert.equal(text('.l10n-arTooMany'), 'Too many files and folders to list them here.');
    assert.equal(dom('.ar-row').length, 0);
    assert.deepEqual(texts('.pkg-badges span'), ['7Z']);
    preview.exit();

    await open({ar: {format: 'rar5', total: 1000, more: true}});
    assert.equal(text('.ar-number'), '> ' + (1000).toLocaleString());
    preview.exit();

    await open({ar: {format: '7z', total: 0, more: true}});
    assert.equal(dom('.ar-number').length, 0, 'not known');
    assert.equal(dom('.l10n-arTooMany').length, 1);
    preview.exit();
});

test('ext.preview-ar tells what is missing', async () => {
    await open({ar: {format: 'zip', total: 0}});
    assert.equal(text('.ar-many'), 'empty');
    preview.exit();

    await open(zip([{name: 'a', size: 1}], {format: 'rar', more: true, volume: true}));
    assert.deepEqual(tree(), ['a']);
    assert.deepEqual(dom('.ar-note').map(el => el.className), ['ar-note l10n-arIncomplete', 'ar-note l10n-arVolume']);
    preview.exit();

    const messages = {
        ERR_AR_ENCRYPTED: 'The names of the files are encrypted, the list needs the password.',
        ERR_UNSUPPORTED: 'This archive can\'t be read.',
        ERR_DISABLED: 'This archive can\'t be read.'
    };
    for (const err of Object.keys(messages)) {
        await open({err, msg: '<b>message</b>'});
        assert.equal(text('#pv-content-unsupported p'), messages[err]);
        assert.equal(dom('#pv-content-unsupported a').attr('href'), '/x.zip');
        preview.exit();
    }
    for (const answer of [null, {err: new SyntaxError('no JSON'), txt: '<h1>Bad Gateway</h1>'}]) {
        await open(answer);
        assert.equal(text('#pv-content-unsupported p'), 'This file could not be loaded.', 'nobody knows whether it can be read');
        preview.exit();
    }
});

test('ext.preview-ar shows untrusted names as text only', async () => {
    const evil = '<img src=x onerror=alert(1)>';
    await open(zip([{name: `${evil.replace('/', '')}/${evil}`, size: 1}, {name: '__proto__/constructor', size: 1}, {size: 2}], {format: evil}));
    assert.deepEqual(tree(), [evil + '/', ' ' + evil, '__proto__/', ' constructor', '?']);
    assert.equal(dom('#pv-content-pkg [onerror]').length, 0);
    assert.equal(texts('.pkg-badges span')[0], evil);
    preview.exit();
});

test('ext.preview-ar limits the folders of crafted names', async () => {
    await open(zip([...Array(300).keys()].map(i => ({name: `${i}/`.repeat(500) + 'x', size: 1}))));
    const count = dom('#pv-content-pkg details').length;
    assert.ok(count > 5000 && count < 5500, `${count} folders`);
    assert.equal(dom('.ar-row').length, count + 300, 'all files are there');
    preview.exit();
});

test('ext.preview-ar shows the time', async () => {
    const at = new Date(2026, 6, 1, 12, 30);
    const clock = Date.UTC(2026, 6, 1, 8, 5) / 1000;
    await open(zip([{name: 'a', size: 1, time: at.getTime() / 1000}, {name: 'b', size: 1, time: clock, local: true}, {name: 'c', size: 1}]));
    assert.deepEqual(texts('.ar-date'), ['2026-07-01 12:30', '2026-07-01 08:05', '']);
    preview.exit();
});

test('ext.preview-ar guesses the encoding of old names', async () => {
    const gbk = {raw: base64(0xd7, 0xca, 0xc1, 0xcf, 0x2f, 0x61), size: 1}; // 资料/a
    const big5 = {raw: base64(0xb8, 0xea, 0xae, 0xc6, 0xa7, 0xa8, 0xa4, 0x40), size: 1}; // 資料夾一
    const sjis = {raw: base64(0x93, 0xfa, 0x96, 0x7b), size: 1}; // 日本
    const cp866 = {raw: base64(0xa6, 0xe3, 0xaa), size: 1}; // жук
    const cp437 = {raw: base64(0x4d, 0x81, 0x6c, 0x6c, 0x65, 0x72), size: 1}; // Müller
    for (const [lang, entry, want] of [
        ['zh-cn', gbk, ['资料/', ' a']],
        ['en', gbk, ['资料/', ' a']],
        ['zh-tw', big5, ['資料夾一']],
        ['ja', sjis, ['日本']],
        ['ru', cp866, ['жук']],
        ['de', cp437, ['Müller']]
    ]) {
        await open(zip([{...entry}, {name: 'other.txt', size: 1}]), lang);
        assert.deepEqual(tree().filter(line => line !== 'other.txt'), want, lang);
        preview.exit();
    }
});
