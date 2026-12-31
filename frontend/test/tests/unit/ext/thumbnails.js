import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;

// the module reads its settings when it is loaded
settings.thumbnails = {enabled: true, img: ['img-jpg'], size: 240, chunksize: 3, delay: 1};
const {default: event} = await import('../../../../src/js/lib/core/event.js');
const {default: view} = await import('../../../../src/js/lib/view/view.js');
await import('../../../../src/js/lib/ext/thumbnails.js');

const busy = {err: 'ERR_BUSY'};
const tick = () => new Promise(resolve => setTimeout(resolve, 5));

// Shows a list of photos; answer(names, number, items) is what the server
// sends. The waiting time between two tries passes at once and is noted.
const withPhotos = async (names, answer, fn) => {
    const {request} = server;
    const {setTimeout: original} = win;
    const requests = [];
    const waits = [];
    win.setTimeout = (cb, ms) => {
        if (ms > 1) {
            waits.push(ms);
        }
        return Reflect.apply(original, win, [cb, 0]);
    };
    view.setMode('details');
    doc.body.innerHTML = '<ul id="items"></ul>';
    const items = names.map(label => {
        const $view = dom('<li class="item"><a><span class="icon square"><img src="x.svg"/></span></a></li>').appTo('#items');
        const item = {label, type: 'img-jpg', absHref: '/' + label, $view};
        $view[0]._item = item;
        return item;
    });
    server.request = async ({thumbs}) => {
        const asked = thumbs.map(thumb => thumb.href.slice(1));
        requests.push(asked.join());
        return answer(asked, requests.length, items);
    };
    const shown = () => items.filter(item => item.$view.find('img').attr('src') === 't-' + item.label).map(item => item.label).join();
    const settle = async () => {
        for (let last = -1; last !== requests.length;) {
            last = requests.length;
            for (let i = 0; i < 4; i += 1) {
                await tick();
            }
        }
    };
    try {
        event.pub('view.changed', items, []);
        await settle();
        await fn({items, requests, waits, shown, settle});
    } finally {
        event.pub('view.changed', [], items);
        server.request = request;
        win.setTimeout = original;
    }
};
const all = asked => ({thumbs: asked.map(name => 't-' + name)});

test('ext.thumbnails asks a busy server again', () => withPhotos(['a', 'b', 'c', 'd'], (asked, n) => n < 9 ? busy : all(asked), ({requests, waits, shown}) => {
    assert.equal(shown(), 'a,b,c,d');
    assert.equal(requests.slice(-2).join(' '), 'a,b,c d', 'in the same chunks');
    assert.ok(waits[0] === 300 && waits.every((ms, i) => i === 0 || ms >= waits[i - 1]) && Math.max(...waits) === 3000, 'less and less often: ' + waits);
}));

test('ext.thumbnails asks for the rest of a short answer', () => withPhotos(['a', 'b', 'c'], asked => all(asked.slice(0, 1)), ({requests, shown}) => {
    assert.equal(shown(), 'a,b,c');
    assert.equal(requests.join(' '), 'a,b,c b,c c');
}));

test('ext.thumbnails accepts that there is none', () => withPhotos(['a', 'b', 'c', 'd'], asked => asked.length > 1 ? {thumbs: ['t-a', null, 't-c']} : {thumbs: []}, ({requests, shown}) => {
    assert.equal(shown(), 'a,c');
    assert.equal(requests.join(' '), 'a,b,c d', 'asked once');
}));

test('ext.thumbnails stops when the folder is left', () => withPhotos(['a', 'b'], (asked, n, items) => {
    if (n === 3) {
        event.pub('view.changed', [], items);
    }
    return n < 6 ? busy : all(asked);
}, async ({items, requests, shown, settle}) => {
    assert.equal(requests.length, 3);
    event.pub('view.changed', items, []); // and is opened again
    await settle();
    assert.equal(shown(), 'a,b');
}));

test('ext.thumbnails tries it again without a connection', () => withPhotos(['a', 'b', 'c', 'd'], (asked, n) => {
    const lost = [{err: new SyntaxError('no JSON'), txt: ''}, null, {err: new SyntaxError('no JSON'), txt: '<h1>Bad Gateway</h1>'}];
    return n <= 9 && asked.includes('a') ? lost[n % 3] : all(asked);
}, ({requests, waits, shown}) => {
    assert.equal(shown(), 'a,b,c,d');
    assert.equal(requests.slice(0, 2).join(' '), 'a,b,c d', 'the others do not wait for it');
    assert.ok(waits[0] === 1000 && waits.every((ms, i) => i === 0 || ms === Math.min(2 * waits[i - 1], 30000)), 'less and less often: ' + waits);
}));

test('ext.thumbnails does not ask again after an error of the server', () => withPhotos(['a'], () => ({err: 'ERR_DISABLED', msg: 'x'}), ({requests, shown}) => {
    assert.equal(shown(), '');
    assert.equal(requests.length, 1);
}));
