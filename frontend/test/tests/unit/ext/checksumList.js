import scar from 'scar';
import server from '../../../../src/js/lib/server.js';
import Item from '../../../../src/js/lib/model/item.js';
import checksumList from '../../../../src/js/lib/ext/checksum-list.js';

const {test, assert} = scar;
const win = global.window;
const sum = 'ab'.repeat(32);
const other = 'cd'.repeat(32);
let count = 0;

// What the files of a folder say about the sum of the first one: the name of the
// list and whether it is the same, or null. The texts are those of the server.
const check = async (name, texts, {isSearch = false} = {}) => {
    const href = `/sums-${count += 1}/`;
    const toHref = label => href + encodeURIComponent(label);
    const {XMLHttpRequest} = win;
    const {request} = server;
    const loaded = [];
    win.XMLHttpRequest = class {
        static DONE = 4;
        open(method, address) {
            this.address = address;
            loaded.push(decodeURIComponent(address.slice(href.length)));
        }
        setRequestHeader() {/* skip */}
        getResponseHeader() {
            return null;
        }
        send() {
            const text = texts[decodeURIComponent(this.address.slice(href.length))];
            Object.assign(this, {readyState: 4, status: text === null ? 404 : 200, responseText: text || ''});
            this.onreadystatechange();
        }
    };
    server.request = async () => ({items: Object.keys(texts).map(label => ({href: toHref(label), size: 100}))});
    try {
        const item = Item.get({href: toHref(name), size: 1000});
        item.parent.isCurrentFolder = () => !isSearch;
        if (!isSearch) {
            Object.keys(texts).forEach(label => Item.get({href: toHref(label), size: 100}));
        }
        const found = (await checksumList.load(item))(sum);
        return {result: found && `${found.isSame} ${found.list.label}`, loaded};
    } finally {
        win.XMLHttpRequest = XMLHttpRequest;
        server.request = request;
    }
};
const resultOf = async (...args) => (await check(...args)).result;

test('ext.checksum-list reads the formats of the common tools', async () => {
    for (const line of [
        `${sum}  a.iso`,
        `${sum} *a.iso`,
        `${sum} a.iso`,
        `${sum}  ./a.iso`,
        `${sum.toUpperCase()}  a.iso`,
        `SHA256 (a.iso) = ${sum}`,
        `SHA256(a.iso)= ${sum}`,
        `SHA2-256(a.iso)= ${sum}`
    ]) {
        const text = `# a.iso: 1000 bytes\r\n${other}  b.iso\r\n${line}\r\n`;
        assert.equal(await resultOf('a.iso', {SHA256SUMS: text}), 'true SHA256SUMS', line);
        assert.equal(await resultOf('a.iso', {SHA256SUMS: text.replaceAll(line, line.replace(/ab/ig, 'ef'))}), 'false SHA256SUMS', line);
    }
});

test('ext.checksum-list knows the names of lists', async () => {
    const text = `${sum}  a.iso\n`;
    for (const name of ['SHA256SUMS', 'sha256sum.txt', 'SHA256SUMS.asc', 'tool_1.2_checksums.txt', 'Rocky-10-x86_64-CHECKSUM', 'CHECKSUM', 'checksums.txt', 'a.iso.sha256', 'a.iso.sha256sum', 'A.ISO.SHA256']) {
        assert.equal(await resultOf('a.iso', {[name]: text}), 'true ' + name);
    }
    for (const name of ['SHA256SUMS.gpg', 'SHA256SUMS.sig', 'SHA512SUMS', 'MD5SUMS', 'notes.txt', 'mychecksums.md', 'a.iso.sha512']) {
        const {result, loaded} = await check('a.iso', {[name]: text});
        assert.deepEqual([result, loaded], [null, []], name);
    }
});

test('ext.checksum-list says nothing without a sum for the file', async () => {
    for (const text of [
        '',
        `${other}  b.iso\n`,
        `${other}  sub/a.iso\n`,
        `${other}\n`, // of which file?
        `${'ab'.repeat(64)}  a.iso\n`, // SHA-512
        `${'ab'.repeat(16)}  a.iso\n`, // MD5
        `BLAKE2s-256 (a.iso) = ${other}\n`,
        `${other}  a.iso.sig\n`,
        null // 404
    ]) {
        assert.equal(await resultOf('a.iso', {SHA256SUMS: text}), null, String(text));
    }
});

test('ext.checksum-list prefers the file for one file alone', async () => {
    assert.equal(await resultOf('a.iso', {'a.iso.sha256': sum + '\n', SHA256SUMS: `${other}  a.iso\n`}), 'true a.iso.sha256');
    assert.equal(await resultOf('a.iso', {'a.iso.sha256': `${sum}  /build/out/a.iso\n`}), 'true a.iso.sha256');
    assert.equal(await resultOf('a.iso', {'a.iso.sha256': `${sum} *C:\\out\\a.iso\n`}), 'true a.iso.sha256');
    assert.equal(await resultOf('a.iso', {'a.iso.sha256': `${sum}  b.iso\n`, SHA256SUMS: `${other}  a.iso\n`}), 'false SHA256SUMS');
    // the one of another file is not read
    const {result, loaded} = await check('a.iso', {'b.iso': '', 'b.iso.sha256': `${sum}  a.iso\n`});
    assert.deepEqual([result, loaded], [null, []]);
});

test('ext.checksum-list compares names as they are', async () => {
    const name = 'Übersicht (1) = 中文 *.iso';
    assert.equal(await resultOf(name, {SHA256SUMS: `${sum}  ${name}\n`}), 'true SHA256SUMS');
    assert.equal(await resultOf(name, {SHA256SUMS: `${sum}  ${name.normalize('NFD')}\n`}), 'true SHA256SUMS');
    assert.equal(await resultOf(name, {SHA256SUMS: `SHA256 (${name}) = ${sum}\n`}), 'true SHA256SUMS');
    assert.equal(await resultOf('A.iso', {SHA256SUMS: `${sum}  a.iso\n`}), null);
});

test('ext.checksum-list asks for the folder of a search result and reads three lists at most', async () => {
    assert.equal(await resultOf('a.iso', {SHA256SUMS: `${sum}  a.iso\n`}, {isSearch: true}), 'true SHA256SUMS');
    const texts = Object.fromEntries([1, 2, 3, 4, 5].map(i => [`v${i}_checksums.txt`, '']));
    assert.equal((await check('a.iso', texts)).loaded.length, 3);
    // the list itself has none
    assert.equal(await resultOf('SHA256SUMS', {SHA256SUMS: `${other}  a.iso\n`}), null);
});
