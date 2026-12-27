import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import event from '../../../../src/js/lib/core/event.js';
import settings from '../../../../src/js/lib/core/settings.js';
import server from '../../../../src/js/lib/server.js';
import checksumList from '../../../../src/js/lib/ext/checksum-list.js';
import preview from '../../../../src/js/lib/ext/preview/preview.js';
import util from '../../../../src/js/lib/util/index.js';

// the other tests have registered the previews of packages, archives and images

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const sum = 'ab'.repeat(32);

config.types = {'x-disc': ['*.iso'], 'ar-tar': ['*.tar'], 'ar-deb': ['*.deb'], 'txt-html': ['*.html'], aud: ['*.mp3'], folder: []};
Object.assign(settings, {
    'preview-aud': {enabled: false, types: ['aud']},
    'preview-html': {enabled: true},
    'preview-file': {enabled: true}
});
await import('../../../../src/js/lib/ext/preview/preview-html.js');
await import('../../../../src/js/lib/ext/preview/preview-file.js');
const overlay = doc.getElementById('pv-overlay');

// Shows a list with the files; click(label, options) returns whether the click
// was left to the browser.
const show = files => {
    doc.body.innerHTML = '<ul id="items"></ul>';
    doc.body.appendChild(overlay);
    const items = Object.entries(files).map(([label, type]) => {
        const $view = dom('<li class="item"><a href="#"></a></li>').appTo('#items');
        const item = {label, type, absHref: '/' + label, size: 1000, time: 1765432100000, icon: 'x.svg', $view};
        $view[0]._item = item;
        return item;
    });
    event.pub('view.changed', items, []);
    return async (label, options) => {
        const ev = new win.MouseEvent('click', {bubbles: true, cancelable: true, ...options});
        const stop = e => {
            ev.isLeft = !e.defaultPrevented;
            e.preventDefault();
        };
        win.addEventListener('click', stop, {once: true});
        items.find(item => item.label === label).$view.find('a')[0].dispatchEvent(ev);
        win.removeEventListener('click', stop);
        await wait(5);
        return ev.isLeft;
    };
};

test('ext.preview-file shows what is known about a file', async () => {
    const click = show({'disk.iso': 'x-disc', 'a.deb': 'ar-deb', 'b.unknown': 'file'});
    assert.equal(await click('disk.iso'), false);
    assert.equal(dom('.plain .pkg-name').text(), 'disk.iso');
    assert.deepEqual(dom('.plain dt').map(el => el.textContent), ['Size', 'Last modified']);
    assert.equal(dom('.plain .pkg-foot a').attr('href'), '/disk.iso');
    assert.equal(dom('.plain .pkg-foot a').attr('download'), 'disk.iso');
    assert.equal(dom('#pv-bar-raw a').attr('download'), 'disk.iso');
    assert.equal(dom('#pv-bar-idx').text(), '1/2', 'only files without a preview');
    preview.exit();

    await click('b.unknown');
    assert.equal(dom('#pv-bar-raw a').attr('target'), '_blank', 'the browser may know it');
    preview.exit();
});

test('ext.preview-file leaves some clicks to the browser', async () => {
    const click = show({'disk.iso': 'x-disc', 'page.html': 'txt-html', 'song.mp3': 'aud', sub: 'folder'});
    for (const key of ['ctrlKey', 'metaKey', 'shiftKey']) {
        assert.equal(await click('disk.iso', {[key]: true}), true, key);
        assert.equal(await click('page.html', {[key]: true}), true, key);
    }
    assert.equal(await click('song.mp3'), true, 'its preview is switched off');
    assert.equal(await click('sub'), true);
});

test('ext.preview-html shows a page without scripts', async () => {
    const click = show({'page.html': 'txt-html'});
    assert.equal(await click('page.html'), false);
    const frame = doc.getElementById('pv-content-html');
    assert.equal(frame.getAttribute('src'), '/page.html');
    assert.equal(frame.getAttribute('sandbox'), 'allow-same-origin');
    preview.exit();
});

test('ext.checksum asks until the sum is there', async () => {
    const click = show({'it\'s.iso': 'x-disc', 'b.iso': 'x-disc'});
    const answers = [{err: 'ERR_BUSY'}, {checksum: {size: 1000, done: 250}}, {checksum: {size: 1000, done: 1000, sum}}];
    const requests = [];
    server.request = async ({checksum}) => {
        requests.push(checksum);
        await wait(20);
        return answers.shift() || {err: 'ERR_FILE_CHANGED'};
    };
    await click('it\'s.iso');
    dom('#pv-bar-checksum')[0].click();
    await wait(345);
    assert.equal(dom('#pv-checksum .sum-progress').text().startsWith('25 %'), true);
    assert.equal(dom('#pv-checksum .sum-copy').isHidden(), true);
    await wait(60);
    assert.deepEqual(requests, Array(3).fill('/it\'s.iso'));
    assert.equal(dom('#pv-checksum .sum-value').text(), sum);
    assert.equal(dom('#pv-checksum .sum-copy').isHidden(), false);
    assert.equal(dom('#pv-checksum .sum-command').text(), 'sha256sum \'it\'\\\'\'s.iso\'');

    dom('#pv-bar-next')[0].click();
    assert.equal(dom('#pv-checksum').length, 0, 'it belongs to the file');
    dom('#pv-bar-checksum')[0].click();
    await wait(40);
    assert.equal(dom('#pv-checksum .sum-error').text(), 'The file changed in the meantime, try again.');
    preview.exit();
});

test('ext.checksum stops asking when it is closed', async () => {
    const click = show({'a.iso': 'x-disc'});
    let count = 0;
    server.request = async () => {
        count += 1;
        await wait(10);
        return {checksum: {size: 1000, done: 1}};
    };
    await click('a.iso');
    dom('#pv-bar-checksum')[0].click();
    await wait(50);
    preview.exit();
    const last = count;
    await wait(60);
    assert.equal(last > 1 && count <= last + 1, true);
});

test('ext.checksum shows what a list in the folder says', async () => {
    const {request} = server;
    const {load} = checksumList;
    server.request = async () => ({checksum: {size: 1000, done: 1000, sum}});
    const list = {label: 'SHA256SUMS', absHref: '/SHA256SUMS'};
    const cases = [
        [async () => () => ({list, isSame: true}), '\u2713 The checksum matches the one in this file: SHA256SUMS', 'sum-same'],
        [async () => () => ({list, isSame: false}), '\u2717 The checksum differs from the one in this file: SHA256SUMS', 'sum-other'],
        [async () => () => null, '', ''],
        [async () => {
            throw new Error('no answer');
        }, '', '']
    ];
    const click = show({'disk.iso': 'x-disc'});
    await click('disk.iso');
    try {
        for (const [answer, text, cls] of cases) {
            checksumList.load = answer;
            dom('#pv-bar-checksum')[0].click();
            await wait(10);
            const $match = dom('#pv-checksum .sum-match');
            assert.equal(dom('#pv-checksum .sum-value').text(), sum);
            assert.equal($match.text(), text);
            assert.equal($match.isHidden(), !text);
            assert.equal(!cls || $match.hasCls(cls), true);
            assert.equal($match.find('a').attr('href'), text ? '/SHA256SUMS' : undefined);
            dom('#pv-bar-checksum')[0].click();
        }
    } finally {
        preview.exit();
        checksumList.load = load;
        server.request = request;
    }
});
