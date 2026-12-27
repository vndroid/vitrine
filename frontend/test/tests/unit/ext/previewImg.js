import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import settings from '../../../../src/js/lib/core/settings.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;

// the module reads its settings when it is loaded
settings['preview-img'] = {enabled: true, size: false, types: ['img-avif', 'img-gif', 'img-raw']};
const {default: preview} = await import('../../../../src/js/lib/ext/preview/preview.js');
await import('../../../../src/js/lib/ext/preview/preview-img.js');
const overlay = dom('#pv-overlay')[0];

const wait = ms => new Promise(resolve => setTimeout(resolve, ms));

// Opens an image in a browser that shows only the images in drawn, has the
// size but no picture of the ones in blank, and refuses the others; thumb is
// what the server sends.
const open = async (label, {drawn = [], blank = [], thumb = null}) => {
    const images = win.HTMLImageElement.prototype;
    const canvas = win.HTMLCanvasElement.prototype;
    const {setAttribute} = images;
    const {getContext} = canvas;
    const {request} = server;
    const requests = [];
    server.request = async ({thumbs = []}) => {
        requests.push(...thumbs);
        return {thumbs: [thumb]};
    };
    images.setAttribute = function set(name, value) {
        Reflect.apply(setAttribute, this, [name, value]);
        if (name === 'src' && this.id === 'pv-content-img') {
            const ok = [...drawn, ...blank].includes(value);
            setTimeout(() => this.dispatchEvent(new win.Event(ok ? 'load' : 'error')), 1);
        }
    };
    canvas.getContext = () => {
        let alpha = 0;
        return {
            drawImage: el => {
                alpha = drawn.includes(el.getAttribute('src')) ? 255 : 0;
            },
            getImageData: () => ({data: new Uint8ClampedArray([9, 9, 9, alpha, 0, 0, 0, 0])})
        };
    };
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
    const item = {label, type: 'img-' + label.split('.').pop().replace('nef', 'raw'), absHref: '/' + label, icon: 'x.svg', $view};
    $view[0]._item = item;
    event.pub('view.changed', [item], []);
    $view.find('a')[0].click();
    await wait(30);
    const shown = dom('#pv-content-img').map(el => el.getAttribute('src'))[0] || dom('#pv-content-unsupported p').map(el => el.className)[0];
    const labels = dom('#pv-buttons .bar-left').map(el => el.textContent);
    preview.exit();
    Object.assign(images, {setAttribute});
    Object.assign(canvas, {getContext});
    Object.assign(server, {request});
    return {shown, labels, requests};
};

test('ext.preview-img shows the original if the browser can', async () => {
    const {shown, labels, requests} = await open('a.avif', {drawn: ['/a.avif'], thumb: '/t.jpg'});
    assert.equal(shown, '/a.avif');
    assert.equal(labels.length, 3, 'name, size and scale');
    assert.deepEqual(requests, []);
});

test('ext.preview-img asks the server for an image the browser can\'t show', async () => {
    for (const blank of [[], ['/a.avif']]) {
        const {shown, labels, requests} = await open('a.avif', {drawn: ['/t.jpg'], blank, thumb: '/t.jpg'});
        assert.equal(shown, '/t.jpg');
        assert.deepEqual(labels, ['a.avif'], 'not the size of the sample');
        assert.deepEqual(requests, [{type: 'img', href: '/a.avif', width: 1920, height: 0}]);
    }
});

test('ext.preview-img shows a message if the server can\'t read it either', async () => {
    for (const blank of [[], ['/a.avif']]) {
        const {shown, requests} = await open('a.avif', {blank});
        assert.equal(shown, 'l10n-previewUnsupported');
        assert.equal(requests.length, 1);
    }
});

test('ext.preview-img does not ask for types the server does not convert', async () => {
    const {shown, requests} = await open('a.gif', {thumb: '/t.jpg'});
    assert.equal(shown, 'l10n-previewUnsupported');
    assert.deepEqual(requests, []);
    assert.equal((await open('b.gif', {blank: ['/b.gif']})).shown, '/b.gif', 'transparent images stay');
});

test('ext.preview-img never loads a RAW photo itself', async () => {
    // drawn: Safari can show some of them
    const {shown, labels, requests} = await open('a.nef', {drawn: ['/a.nef', '/t.jpg'], thumb: '/t.jpg'});
    assert.equal(shown, '/t.jpg');
    assert.equal(labels[1], 'JPEG 0x0', 'the size of the image in the file');
    assert.equal(labels[2], 'This file only has a small image from the camera.');
    assert.deepEqual(requests, [{type: 'img', href: '/a.nef', width: 1920, height: 0}]);

    assert.equal((await open('b.nef', {drawn: ['/b.nef']})).shown, 'l10n-previewUnsupported', 'no image in the file');
});
