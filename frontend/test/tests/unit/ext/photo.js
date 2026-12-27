import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';
import preview from '../../../../src/js/lib/ext/preview/preview.js';

// with the preview of images from previewImg.js

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
const overlay = doc.getElementById('pv-overlay');
const wait = (ms = 10) => new Promise(resolve => setTimeout(resolve, ms));
const button = () => dom('#pv-bar-photo')[0];
const isOff = () => button().getAttribute('aria-disabled') === 'true';
const fields = () => dom('#pv-photo dt').map((el, idx) => `${el.textContent}: ${dom('#pv-photo dd')[idx].textContent}`);

// Opens the first of the files; photos has what the server says about them.
const withPhotos = async (photos, fn) => {
    const images = win.HTMLImageElement.prototype;
    const {setAttribute} = images;
    const {request} = server;
    const requests = [];
    server.request = async ({photo, thumbs}) => {
        if (!photo) {
            return thumbs ? {thumbs: ['/thumb.jpg']} : {err: 'ERR_FAILED'};
        }
        requests.push(photo);
        const answer = photos[photo.slice(1)];
        return Array.isArray(answer) ? answer.shift() : answer;
    };
    images.setAttribute = function set(name, value) {
        Reflect.apply(setAttribute, this, [name, value]);
        if (name === 'src' && this.id === 'pv-content-img') {
            Reflect.defineProperty(this, 'naturalWidth', {value: 400, configurable: true});
            setTimeout(() => this.dispatchEvent(new win.Event('load')), 0);
        }
    };
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const items = Object.keys(photos).map(label => {
        const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
        const item = {label, type: 'img-raw', absHref: '/' + label, size: 1000, icon: 'x.svg', $view};
        $view[0]._item = item;
        return item;
    });
    event.pub('view.changed', items, []);
    items[0].$view.find('a')[0].click();
    await wait(80);
    try {
        await fn(requests);
    } finally {
        preview.exit();
        server.request = request;
        images.setAttribute = setAttribute;
    }
};

test('ext.photo shows what the camera wrote', () => withPhotos({'a.cr2': {photo: {
    camera: 'SONY ILCE-7M4', lens: '<b>FE 50mm</b>', taken: '2024-05-01T12:34:56', exposure: 0.0125, aperture: 5.6, iso: 640, focalLength: 50, focalLength35: 75
}}}, async requests => {
    assert.deepEqual(requests, ['/a.cr2']);
    assert.equal(isOff(), false);
    assert.equal(dom('#pv-photo').length, 0);
    button().click();
    assert.deepEqual(fields(), ['Camera: SONY ILCE-7M4', 'Lens: <b>FE 50mm</b>', 'Taken: 2024-05-01 12:34', 'Aperture: f/5.6', 'Shutter speed: 1/80 s', 'ISO: 640', 'Focal length: 50 mm', '35 mm equivalent: 75 mm']);
    assert.equal(button().getAttribute('aria-expanded'), 'true');
    button().click();
    assert.equal(dom('#pv-photo').length, 0);
    assert.equal(button().getAttribute('aria-expanded'), 'false');
}));

test('ext.photo writes the values like cameras do', async () => {
    for (const [info, expected] of [
        [{exposure: 0.00018}, 'Shutter speed: 1/5556 s'],
        [{exposure: 0.25}, 'Shutter speed: 1/4 s'],
        [{exposure: 0.5}, 'Shutter speed: 0.5 s'],
        [{exposure: 30}, 'Shutter speed: 30 s'],
        [{aperture: 8}, 'Aperture: f/8'],
        [{aperture: 1.89}, 'Aperture: f/1.9'],
        [{focalLength: 24, focalLength35: 24}, 'Focal length: 24 mm']
    ]) {
        await withPhotos({'a.cr2': {photo: info}}, async () => {
            button().click();
            assert.deepEqual(fields(), [expected]);
        });
    }
});

test('ext.photo keeps the panel open for the next photos', () => withPhotos({
    'a.cr2': {photo: {iso: 100}},
    'b.cr2': {photo: {}},
    'c.cr2': [{err: 'ERR_BUSY'}, {photo: {iso: 300}}]
}, async requests => {
    button().click();
    dom('#pv-bar-next')[0].click();
    assert.equal(isOff(), true, 'not known yet');
    await wait(80);
    assert.equal(isOff(), true, 'nothing in the file');
    assert.equal(dom('#pv-photo').length, 0);
    dom('#pv-bar-next')[0].click();
    await wait(400);
    assert.deepEqual(requests, ['/a.cr2', '/b.cr2', '/c.cr2', '/c.cr2']);
    assert.deepEqual(fields(), ['ISO: 300']);

    // closed by the visitor
    win.dispatchEvent(Object.assign(new win.Event('keydown'), {keyCode: 27}));
    assert.equal(dom('#pv-photo').length, 0);
    assert.equal(!!preview.item, true, 'the preview is still open');
    dom('#pv-bar-next')[0].click();
    await wait(80);
    assert.equal(isOff(), false);
    assert.equal(dom('#pv-photo').length, 0);
}));

test('ext.photo has no panel without details', () => withPhotos({'a.cr2': {err: 'ERR_DISABLED'}, 'b.cr2': {photo: {iso: 100}}}, async () => {
    button().click();
    assert.equal(dom('#pv-photo').length, 0);
    dom('#pv-bar-next')[0].click();
    await wait(80);
    assert.equal(dom('#pv-photo').length, 0, 'it was not open');
    // one panel at a time
    button().click();
    dom('#pv-bar-checksum')[0].click();
    assert.equal(dom('.pv-popup').map(el => el.id).join(), 'pv-checksum');
}));
