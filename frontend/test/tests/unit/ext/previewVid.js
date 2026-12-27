import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import settings from '../../../../src/js/lib/core/settings.js';
import store from '../../../../src/js/lib/core/store.js';
import util from '../../../../src/js/lib/util/index.js';
import preview from '../../../../src/js/lib/ext/preview/preview.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
const key = 'ext/preview-vid';

settings['preview-vid'] = {enabled: true, autoplay: false, types: ['vid-test'] /* not one with a thumbnail */};
await import('../../../../src/js/lib/ext/preview/preview-vid.js');
const overlay = doc.getElementById('pv-overlay');
const wait = (ms = 10) => new Promise(resolve => setTimeout(resolve, ms));

// Shows a video in a browser that can play it.
const withVideo = async (fn, labels = ['a.mp4']) => {
    const media = win.HTMLMediaElement.prototype;
    const {load, pause} = media;
    media.load = () => {/* skip */};
    media.pause = () => {/* skip */};
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const items = labels.map(label => {
        const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
        const item = {label, type: 'vid-test', absHref: '/' + label, size: 1000, icon: 'x.svg', $view};
        $view[0]._item = item;
        return item;
    });
    event.pub('view.changed', items, []);
    items[0].$view.find('a')[0].click();
    await wait();
    // it is not in the page before its size is known
    try {
        await fn();
    } finally {
        preview.exit();
        Object.assign(media, {load, pause});
    }
};

// the state of a new video: created[0] is the element
const watchVideos = async fn => {
    const created = [];
    const {setAttribute} = win.HTMLVideoElement.prototype;
    win.HTMLVideoElement.prototype.setAttribute = function set(name, value) {
        Reflect.apply(setAttribute, this, [name, value]);
        if (name === 'src') {
            created.push(this);
            setTimeout(() => this.dispatchEvent(new win.Event('loadedmetadata')), 0);
        }
    };
    try {
        await fn(created);
    } finally {
        win.HTMLVideoElement.prototype.setAttribute = setAttribute;
    }
};
const open = (labels, fn) => watchVideos(created => withVideo(() => fn(created), labels));
const change = (el, values) => {
    Object.assign(el, values);
    el.dispatchEvent(new win.Event('volumechange'));
};
const soundOf = el => [el.muted, el.volume];

test('ext.preview-vid is muted until the visitor changes it', async () => {
    store.put(key);
    await open(['a.mp4', 'b.mp4'], async created => {
        assert.deepEqual(soundOf(created[0]), [true, 1]);
        created[0].dispatchEvent(new win.Event('volumechange'));
        assert.equal(store.get(key), undefined, 'nobody changed it');
        dom('#pv-bar-next')[0].click();
        await wait();
        assert.deepEqual(soundOf(created[1]), [true, 1]);
        change(created[1], {muted: false, volume: 0.4});
        dom('#pv-bar-next')[0].click();
        await wait();
        assert.deepEqual(soundOf(created[2]), [false, 0.4]);
    });
    await open(['a.mp4'], created => {
        assert.deepEqual(soundOf(created[0]), [false, 0.4]);
        change(created[0], {muted: true});
        assert.equal(store.get(key).isMuted, true);
    });
});

test('ext.preview-vid ignores a broken choice', async () => {
    store.put(key, {isMuted: false, volume: 7});
    await open(['a.mp4'], created => assert.deepEqual(soundOf(created[0]), [false, 1]));
    store.put(key, {});
    await open(['a.mp4'], created => assert.deepEqual(soundOf(created[0]), [false, 1]));
    store.put(key);
});
