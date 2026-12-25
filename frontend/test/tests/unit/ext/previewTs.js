import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import preview from '../../../../src/js/lib/ext/preview/preview.js';
import isText from '../../../../src/js/lib/ext/preview/is-text.js';
import util from '../../../../src/js/lib/util/index.js';

// previewTxt.js has loaded the module for the type txt-ts

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const code = new globalThis.TextEncoder().encode('export const größe: number = 1;\r\n\t// a comment\n'.repeat(40));
// packets of a video, with a header of four bytes on discs (188 or 192 bytes)
const video = (size, payload) => Uint8Array.from({length: 40 * size}, (_, i) => {
    const pos = i % size - (size - 188);
    return pos < 0 ? 0x40 : [0x47, 0x41, 0x42, 0x10 + Math.floor(i / size) % 16][pos] ?? payload;
});
let requests = [];

// files: name => content, null if the request fails
const withFiles = async (files, fn, {isRangeIgnored = false} = {}) => {
    const {fetch} = win;
    requests = [];
    win.fetch = async (href, {headers, signal}) => {
        const request = {href, range: headers.Range, sent: 0};
        requests.push(request);
        signal.addEventListener('abort', () => {
            request.isAborted = true;
        });
        const content = files[href.slice(1)];
        if (!content) {
            return {ok: false, status: 404};
        }
        const body = isRangeIgnored ? content : content.slice(0, 1024);
        const read = async () => {
            const value = body.slice(request.sent, request.sent + 700);
            request.sent += value.length;
            return value.length ? {done: false, value} : {done: true};
        };
        return {ok: true, status: 206, body: {getReader: () => ({read})}};
    };
    try {
        await fn();
    } finally {
        win.fetch = fetch;
    }
};

const types = {ts: 'vid-ts', mts: 'vid-ts', m2ts: 'vid-ts', yml: 'txt-yaml'};
const show = names => {
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(dom('#pv-overlay')[0] || overlay); // eslint-disable-line no-use-before-define
    const items = names.map(label => {
        const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
        const item = {label, type: types[label.split('.').pop()], absHref: '/' + label, icon: 'x.svg', size: 9999, $view};
        $view[0]._item = item;
        return item;
    });
    event.pub('view.changed', items, []);
    // clicks that are left to the browser
    const left = [];
    doc.getElementById('items').addEventListener('click', ev => {
        if (!ev.defaultPrevented) {
            left.push(ev.target.closest('.item')._item.label);
            ev.preventDefault();
        }
    });
    const click = async (idx, options) => {
        items[idx].$view.find('a')[0].dispatchEvent(new win.MouseEvent('click', {bubbles: true, cancelable: true, ...options}));
        await wait(20);
    };
    return {items, left, click};
};
const overlay = dom('#pv-overlay')[0];
const current = () => preview.item && preview.item.label;

test('ext.preview is-text tells text from a video', async () => {
    const files = {
        code,
        utf16: Uint8Array.from([0xff, 0xfe, 0x61, 0, 0x62, 0]),
        gbk: Uint8Array.from([0x2f, 0x2f, 0xd6, 0xd0, 0xce, 0xc4]),
        disc: video(192, 0x61),
        // nothing else than the counter in the header is a control character
        letters: video(188, 0x61),
        video: video(188, 0xff)
    };
    await withFiles(files, async () => {
        for (const [name, want] of Object.entries({code: true, utf16: true, gbk: true, disc: false, letters: false, video: false})) {
            assert.equal(await isText({absHref: '/' + name}), want, name);
        }
        assert.equal(requests[0].range, 'bytes=0-1023');
        assert.equal(await isText({absHref: '/none', size: 0}), true, 'empty');
        assert.equal(requests.length, 6);
    });
    await withFiles({code: new Uint8Array(1e6).fill(0x61)}, async () => {
        assert.equal(await isText({absHref: '/code'}), true);
        assert.equal(requests[0].isAborted, true);
        assert.ok(requests[0].sent < 2000, 'not the whole file');
    }, {isRangeIgnored: true});
});

test('ext.preview opens .ts files by their content', async () => {
    const files = {'a.ts': code, 'b.mts': code, 'c.ts': video(188, 0xff), 'e.m2ts': video(192, 0xff)};
    await withFiles(files, async () => {
        const {items, left, click} = show(['a.ts', 'b.mts', 'c.ts', 'gone.ts', 'e.m2ts']);

        await click(0);
        assert.equal(current(), 'a.ts');
        assert.equal(items[0].type, 'txt-ts');
        preview.exit();
        await click(0);
        assert.equal(current(), 'a.ts');
        assert.equal(requests.length, 1, 'checked once');
        preview.exit();

        await click(2);
        await click(3);
        assert.equal(current(), null);
        assert.deepEqual(left, ['c.ts', 'gone.ts'], 'left to the browser');
        await click(4);
        await click(1, {ctrlKey: true});
        assert.deepEqual(left.slice(2), ['e.m2ts', 'b.mts']);
        assert.equal(requests.length, 3, 'nothing to check');

        items[1].$view.find('a')[0].click();
        await click(1);
        assert.equal(requests.length, 4, 'a double click checks once');
        assert.equal(current(), 'b.mts');
        preview.exit();
    });
});

test('ext.preview skips videos among .ts files', async () => {
    const files = {'a.ts': code, 'b.ts': video(188, 0xff), 'c.ts': video(188, 0xff), 'd.ts': code};
    await withFiles(files, async () => {
        const {left, click} = show(['a.ts', 'b.ts', 'c.ts', 'd.ts', 'e.yml']);
        const move = async id => {
            dom(id)[0].click();
            await wait(30);
            return current() + ' ' + dom('#pv-bar-idx')[0].textContent;
        };
        await click(0);
        assert.equal(dom('#pv-bar-idx')[0].textContent, '1/5');
        assert.equal(await move('#pv-bar-next'), 'd.ts 2/3');
        assert.equal(await move('#pv-bar-prev'), 'a.ts 1/3');
        assert.equal(await move('#pv-bar-prev'), 'e.yml 3/3');
        preview.exit();

        const again = show(['a.ts', 'b.ts', 'd.ts']);
        await again.click(2);
        assert.equal(await move('#pv-bar-prev'), 'a.ts 1/2', 'backward');
        preview.exit();
        assert.deepEqual(left, []);
    });
});
